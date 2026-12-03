//go:build windows

package pty

import (
	"errors"
	"os"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// DefaultShell returns the command interpreter of the system.
func DefaultShell() string {
	if shell := os.Getenv("ComSpec"); shell != "" {
		return shell
	}
	return "cmd.exe"
}

// winProcess is a program attached to a ConPTY, the pseudo console of
// Windows 10 version 1809 and later.
type winProcess struct {
	console windows.Handle
	in      *os.File // Where the program reads what is typed.
	out     *os.File // Where the program writes.
	process windows.Handle

	once sync.Once
}

// Start runs a program in a new pseudo console.
func Start(o Options) (Process, error) {
	var inRead, inWrite, outRead, outWrite windows.Handle
	if err := windows.CreatePipe(&inRead, &inWrite, nil, 0); err != nil {
		return nil, err
	}
	if err := windows.CreatePipe(&outRead, &outWrite, nil, 0); err != nil {
		windows.CloseHandle(inRead)
		windows.CloseHandle(inWrite)
		return nil, err
	}
	closeAll := func(handles ...windows.Handle) {
		for _, h := range handles {
			windows.CloseHandle(h)
		}
	}

	size := windows.Coord{X: int16(max(o.Cols, 1)), Y: int16(max(o.Rows, 1))}
	var console windows.Handle
	if err := windows.CreatePseudoConsole(size, inRead, outWrite, 0, &console); err != nil {
		closeAll(inRead, inWrite, outRead, outWrite)
		// Older versions of Windows do not have it.
		return nil, errors.Join(ErrUnsupported, err)
	}
	// The pseudo console keeps its own copies of these two ends.
	closeAll(inRead, outWrite)

	attributes, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		windows.ClosePseudoConsole(console)
		closeAll(inWrite, outRead)
		return nil, err
	}
	defer attributes.Delete()
	// The value of the attribute is the handle of the pseudo console itself.
	var value unsafe.Pointer
	*(*uintptr)(unsafe.Pointer(&value)) = uintptr(console)
	if err := attributes.Update(windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, value, unsafe.Sizeof(console)); err != nil {
		windows.ClosePseudoConsole(console)
		closeAll(inWrite, outRead)
		return nil, err
	}

	info := windows.StartupInfoEx{ProcThreadAttributeList: attributes.List()}
	info.Cb = uint32(unsafe.Sizeof(info))
	line, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(append([]string{o.Command}, o.Args...)))
	if err != nil {
		windows.ClosePseudoConsole(console)
		closeAll(inWrite, outRead)
		return nil, err
	}
	var dir *uint16
	if o.Dir != "" {
		if dir, err = windows.UTF16PtrFromString(o.Dir); err != nil {
			windows.ClosePseudoConsole(console)
			closeAll(inWrite, outRead)
			return nil, err
		}
	}
	env := environmentBlock(Environment(o.Env))

	var pi windows.ProcessInformation
	err = windows.CreateProcess(nil, line, nil, nil, false,
		windows.EXTENDED_STARTUPINFO_PRESENT|windows.CREATE_UNICODE_ENVIRONMENT,
		&env[0], dir, &info.StartupInfo, &pi)
	if err != nil {
		windows.ClosePseudoConsole(console)
		closeAll(inWrite, outRead)
		return nil, err
	}
	windows.CloseHandle(pi.Thread)
	return &winProcess{
		console: console,
		in:      os.NewFile(uintptr(inWrite), "conin"),
		out:     os.NewFile(uintptr(outRead), "conout"),
		process: pi.Process,
	}, nil
}

// environmentBlock turns variables into what CreateProcess takes: each one
// ends with a zero, and the list ends with another.
func environmentBlock(env []string) []uint16 {
	var block []uint16
	for _, e := range env {
		if strings.ContainsRune(e, 0) {
			continue
		}
		block = append(block, windows.StringToUTF16(e)...)
	}
	return append(block, 0)
}

func (p *winProcess) Read(b []byte) (int, error) {
	return p.out.Read(b)
}

func (p *winProcess) Write(b []byte) (int, error) {
	return p.in.Write(b)
}

func (p *winProcess) Resize(cols, rows int) error {
	return windows.ResizePseudoConsole(p.console, windows.Coord{X: int16(max(cols, 1)), Y: int16(max(rows, 1))})
}

func (p *winProcess) Wait() (int, error) {
	if _, err := windows.WaitForSingleObject(p.process, windows.INFINITE); err != nil {
		return -1, err
	}
	var code uint32
	if err := windows.GetExitCodeProcess(p.process, &code); err != nil {
		return -1, err
	}
	return int(code), nil
}

// Close ends the program and frees the pseudo console. Closing the console
// can wait for the output to be read, so it is done while it is still read.
func (p *winProcess) Close() error {
	p.once.Do(func() {
		_ = windows.TerminateProcess(p.process, 1)
		done := make(chan struct{})
		go func() {
			windows.ClosePseudoConsole(p.console)
			close(done)
		}()
		go func() {
			buf := make([]byte, 4096)
			for {
				select {
				case <-done:
					return
				default:
					if _, err := p.out.Read(buf); err != nil {
						return
					}
				}
			}
		}()
		<-done
		p.in.Close()
		p.out.Close()
		windows.CloseHandle(p.process)
	})
	return nil
}
