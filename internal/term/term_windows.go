package term

import (
	"errors"
	"os"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	xterm "golang.org/x/term"
)

var quitSignals = []os.Signal{os.Interrupt, syscall.SIGTERM}

const (
	utf8CodePage = 65001
	keyEvent     = 0x0001
	waitTimeout  = 0x0102

	// resizeInterval is how often the window size is checked.
	resizeInterval = 200 * time.Millisecond
)

var procReadConsoleInput = windows.NewLazySystemDLL("kernel32.dll").NewProc("ReadConsoleInputW")

// inputRecord mirrors the INPUT_RECORD structure. The event is a union whose
// largest member has the size of keyRecord.
type inputRecord struct {
	eventType uint16
	_         uint16
	event     keyRecord
}

type windowsPlatform struct {
	out           *os.File
	input         windows.Handle
	output        windows.Handle
	wake          windows.Handle // An event set to interrupt read.
	inputMode     uint32
	outputMode    uint32
	inputPage     uint32
	outputPage    uint32
	pending       []byte // Converted input that did not fit in the buffer.
	highSurrogate uint16
}

func openPlatform(in, out *os.File) (platform, error) {
	p := &windowsPlatform{
		out:    out,
		input:  windows.Handle(in.Fd()),
		output: windows.Handle(out.Fd()),
	}
	if windows.GetConsoleMode(p.input, &p.inputMode) != nil ||
		windows.GetConsoleMode(p.output, &p.outputMode) != nil {
		return nil, ErrNotTerminal
	}

	var err error
	if p.inputPage, err = windows.GetConsoleCP(); err != nil {
		return nil, os.NewSyscallError("GetConsoleCP", err)
	}
	if p.outputPage, err = windows.GetConsoleOutputCP(); err != nil {
		return nil, os.NewSyscallError("GetConsoleOutputCP", err)
	}
	if p.wake, err = windows.CreateEvent(nil, 1, 0, nil); err != nil {
		return nil, os.NewSyscallError("CreateEvent", err)
	}

	// Line input, echo, ctrl+c processing and quick edit are all turned off.
	// Quick edit would take the mouse away from the program.
	inputMode := uint32(windows.ENABLE_VIRTUAL_TERMINAL_INPUT |
		windows.ENABLE_EXTENDED_FLAGS | windows.ENABLE_WINDOW_INPUT)
	outputMode := p.outputMode | windows.ENABLE_PROCESSED_OUTPUT |
		windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING | windows.DISABLE_NEWLINE_AUTO_RETURN

	err = errors.Join(
		windows.SetConsoleMode(p.input, inputMode),
		windows.SetConsoleMode(p.output, outputMode),
		windows.SetConsoleCP(utf8CodePage),
		windows.SetConsoleOutputCP(utf8CodePage),
	)
	if err != nil {
		return nil, errors.Join(err, p.restore())
	}
	return p, nil
}

func (p *windowsPlatform) Write(b []byte) (int, error) {
	return p.out.Write(b)
}

// read takes input records instead of reading characters, so that it never
// blocks after being woken by an event that produces no text.
func (p *windowsPlatform) read(b []byte, timeout time.Duration) (int, error) {
	deadline := time.Now().Add(timeout)
	handles := []windows.Handle{p.wake, p.input}
	var records [128]inputRecord

	for len(p.pending) == 0 {
		ms := uint32(windows.INFINITE)
		if timeout >= 0 {
			ms = uint32(max(time.Until(deadline), 0) / time.Millisecond)
		}

		event, err := windows.WaitForMultipleObjects(handles, false, ms)
		switch {
		case err != nil:
			return 0, os.NewSyscallError("WaitForMultipleObjects", err)
		case event == windows.WAIT_OBJECT_0:
			return 0, errInterrupted
		case event == waitTimeout:
			return 0, nil
		}

		var count uint32
		ok, _, err := procReadConsoleInput.Call(
			uintptr(p.input),
			uintptr(unsafe.Pointer(&records[0])),
			uintptr(len(records)),
			uintptr(unsafe.Pointer(&count)),
		)
		if ok == 0 {
			return 0, os.NewSyscallError("ReadConsoleInput", err)
		}
		for _, r := range records[:count] {
			if r.eventType == keyEvent {
				p.pending = appendKey(p.pending, r.event, &p.highSurrogate)
			}
		}
		if timeout >= 0 && !time.Now().Before(deadline) && len(p.pending) == 0 {
			return 0, nil
		}
	}

	n := copy(b, p.pending)
	p.pending = p.pending[n:]
	return n, nil
}

func (p *windowsPlatform) interrupt() error {
	return os.NewSyscallError("SetEvent", windows.SetEvent(p.wake))
}

func (p *windowsPlatform) size() (w, h int, err error) {
	return xterm.GetSize(int(p.output))
}

// watchResize polls, because the console reports changes of the buffer size
// but not every change of the window size.
func (p *windowsPlatform) watchResize(done <-chan struct{}, notify func()) {
	ticker := time.NewTicker(resizeInterval)
	defer ticker.Stop()

	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			notify()
		}
	}
}

func (p *windowsPlatform) restore() error {
	return errors.Join(
		windows.SetConsoleMode(p.input, p.inputMode),
		windows.SetConsoleMode(p.output, p.outputMode),
		windows.SetConsoleCP(p.inputPage),
		windows.SetConsoleOutputCP(p.outputPage),
		windows.CloseHandle(p.wake),
	)
}
