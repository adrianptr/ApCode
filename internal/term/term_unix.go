//go:build unix

package term

import (
	"errors"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
	xterm "golang.org/x/term"
)

var quitSignals = []os.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT}

type unixPlatform struct {
	in, out *os.File
	state   *xterm.State
	wake    [2]int // A pipe written to interrupt read.
}

func openPlatform(in, out *os.File) (platform, error) {
	if !xterm.IsTerminal(int(in.Fd())) || !xterm.IsTerminal(int(out.Fd())) {
		return nil, ErrNotTerminal
	}

	p := &unixPlatform{in: in, out: out}
	if err := unix.Pipe(p.wake[:]); err != nil {
		return nil, os.NewSyscallError("pipe", err)
	}
	// Child processes must not inherit the pipe.
	unix.CloseOnExec(p.wake[0])
	unix.CloseOnExec(p.wake[1])

	state, err := xterm.MakeRaw(int(in.Fd()))
	if err != nil {
		unix.Close(p.wake[0])
		unix.Close(p.wake[1])
		return nil, err
	}
	p.state = state
	return p, nil
}

func (p *unixPlatform) Write(b []byte) (int, error) {
	return p.out.Write(b)
}

func (p *unixPlatform) read(b []byte, timeout time.Duration) (int, error) {
	deadline := time.Now().Add(timeout)
	for {
		ms := -1
		if timeout >= 0 {
			ms = int(max(time.Until(deadline), 0) / time.Millisecond)
		}
		fds := []unix.PollFd{
			{Fd: int32(p.in.Fd()), Events: unix.POLLIN},
			{Fd: int32(p.wake[0]), Events: unix.POLLIN},
		}

		n, err := unix.Poll(fds, ms)
		switch {
		case errors.Is(err, unix.EINTR):
			continue
		case err != nil:
			return 0, os.NewSyscallError("poll", err)
		case fds[1].Revents != 0:
			return 0, errInterrupted
		case n == 0:
			return 0, nil
		}

		n, err = unix.Read(int(p.in.Fd()), b)
		switch {
		case errors.Is(err, unix.EINTR), errors.Is(err, unix.EAGAIN):
			continue
		case err != nil:
			return 0, os.NewSyscallError("read", err)
		case n == 0:
			return 0, io.EOF
		}
		return n, nil
	}
}

func (p *unixPlatform) interrupt() error {
	// The byte is never read, so every later read is interrupted too.
	_, err := unix.Write(p.wake[1], []byte{0})
	return os.NewSyscallError("write", err)
}

func (p *unixPlatform) size() (w, h int, err error) {
	return xterm.GetSize(int(p.out.Fd()))
}

func (p *unixPlatform) watchResize(done <-chan struct{}, notify func()) {
	changed := make(chan os.Signal, 1)
	signal.Notify(changed, syscall.SIGWINCH)
	defer signal.Stop(changed)

	notify() // The size may have changed before Notify.
	for {
		select {
		case <-done:
			return
		case <-changed:
			notify()
		}
	}
}

func (p *unixPlatform) restore() error {
	err := xterm.Restore(int(p.in.Fd()), p.state)
	unix.Close(p.wake[0])
	unix.Close(p.wake[1])
	return err
}
