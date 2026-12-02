// Package term controls the terminal: raw mode, screen setup, input events and
// size changes. It restores the terminal when it is closed.
package term

import (
	"errors"
	"io"
	"os"
	"os/signal"
	"sync"
	"time"

	"github.com/aptecstudio/apcode/internal/i18n"
	"github.com/aptecstudio/apcode/internal/input"
)

const (
	// enterSequence selects the alternate screen, turns off line wrapping,
	// turns on bracketed paste, focus reports and mouse reports (buttons and
	// drag, with extended coordinates), hides the cursor and clears.
	enterSequence = "\x1b[?1049h\x1b[?7l\x1b[?2004h\x1b[?1004h" +
		"\x1b[?1000h\x1b[?1002h\x1b[?1006h\x1b[?25l\x1b[2J\x1b[H"

	// leaveSequence undoes enterSequence. It also ends a synchronized
	// update that may have been interrupted. The screen is cleared before
	// leaving it, for consoles that have no alternate screen.
	leaveSequence = "\x1b[?2026l\x1b[?1006l\x1b[?1002l\x1b[?1000l" +
		"\x1b[?1004l\x1b[?2004l\x1b[0m\x1b[2J\x1b[H\x1b[?7h\x1b[?25h\x1b[?1049l"

	// escapeTimeout is how long an incomplete escape sequence is waited for.
	escapeTimeout = 50 * time.Millisecond

	// pasteTimeout is how long a silent bracketed paste is waited for.
	pasteTimeout = 2 * time.Second
)

// ErrNotTerminal reports that the standard input or output is not a terminal.
var ErrNotTerminal = i18n.Err("term.not_terminal")

// errInterrupted is returned by read after interrupt was called.
var errInterrupted = errors.New("read interrupted")

// platform is the part of the terminal that depends on the operating system.
type platform interface {
	io.Writer

	// read waits for input. A negative timeout waits forever. It returns
	// zero bytes and no error when the timeout expires.
	read(p []byte, timeout time.Duration) (int, error)

	// interrupt makes the current and every later call to read return
	// errInterrupted.
	interrupt() error

	// size returns the size of the terminal in cells.
	size() (w, h int, err error)

	// watchResize calls notify when the size may have changed, until done is
	// closed.
	watchResize(done <-chan struct{}, notify func())

	// restore puts the terminal modes back as they were.
	restore() error
}

// Terminal is an open terminal in raw mode. It must be closed to give the
// terminal back to the shell: callers defer Close, which also restores the
// terminal when the calling goroutine panics. Other goroutines are started
// with Go for the same reason.
type Terminal struct {
	p       platform
	events  chan input.Event
	done    chan struct{}
	signals chan os.Signal
	readers sync.WaitGroup

	closeOnce sync.Once
	closeErr  error

	mu     sync.Mutex // Guards writes and closed.
	closed bool
}

// Open puts the terminal of the standard input and output in raw mode and
// starts reading events.
func Open() (*Terminal, error) {
	p, err := openPlatform(os.Stdin, os.Stdout)
	if err != nil {
		return nil, err
	}
	signals := make(chan os.Signal, 2)
	signal.Notify(signals, quitSignals...)

	t, err := start(p, signals)
	if err != nil {
		signal.Stop(signals)
		return nil, err
	}
	return t, nil
}

// start sets up the screen and the goroutines that produce events.
func start(p platform, signals chan os.Signal) (*Terminal, error) {
	t := &Terminal{
		p:       p,
		events:  make(chan input.Event, 64),
		done:    make(chan struct{}),
		signals: signals,
	}
	w, h, err := p.size()
	if err == nil {
		_, err = io.WriteString(p, enterSequence)
	}
	if err != nil {
		return nil, errors.Join(err, p.restore())
	}

	t.readers.Add(2)
	t.Go(t.readInput)
	t.Go(func() { t.watchSize(input.Resize{Width: w, Height: h}) })
	go t.watchSignals()
	return t, nil
}

// Events returns the channel of input events. It is never closed.
//
// An input.Quit event asks the program to close the terminal and exit. If
// another termination signal arrives before it does, the terminal is restored
// and the program is terminated.
func (t *Terminal) Events() <-chan input.Event {
	return t.events
}

// Size returns the size of the terminal in cells.
func (t *Terminal) Size() (w, h int, err error) {
	return t.p.size()
}

// Write sends output to the terminal. After Close it fails with os.ErrClosed,
// so that nothing is drawn over the restored screen.
func (t *Terminal) Write(b []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.closed {
		return 0, os.ErrClosed
	}
	return t.p.Write(b)
}

// Go runs f in a new goroutine. If f panics, the terminal is restored before
// the program crashes, so that the report is readable.
func (t *Terminal) Go(f func()) {
	go func() {
		defer func() {
			if v := recover(); v != nil {
				t.mu.TryLock() // The panic may come from inside Write.
				t.closed = true
				io.WriteString(t.p, leaveSequence)
				t.p.restore()
				panic(v)
			}
		}()
		f()
	}()
}

// Close restores the terminal. It is safe to call it more than once and from
// any goroutine.
func (t *Terminal) Close() error {
	t.closeOnce.Do(func() {
		close(t.done)
		interruptErr := t.p.interrupt()
		if interruptErr == nil {
			t.readers.Wait()
		}

		t.mu.Lock()
		defer t.mu.Unlock()
		t.closed = true
		_, writeErr := io.WriteString(t.p, leaveSequence)
		t.closeErr = errors.Join(interruptErr, writeErr, t.p.restore())
		signal.Stop(t.signals)
	})
	return t.closeErr
}

// send delivers an event. It reports false when the terminal is closing.
func (t *Terminal) send(ev input.Event) bool {
	select {
	case t.events <- ev:
		return true
	case <-t.done:
		return false
	}
}

func (t *Terminal) readInput() {
	defer t.readers.Done()

	var decoder input.Decoder
	buf := make([]byte, 4096)
	for {
		timeout := time.Duration(-1)
		switch {
		case decoder.Pasting():
			timeout = pasteTimeout
		case decoder.Pending():
			timeout = escapeTimeout
		}

		n, err := t.p.read(buf, timeout)
		var events []input.Event
		switch {
		case errors.Is(err, errInterrupted):
			return
		case err != nil:
			events = append(decoder.Flush(), input.Quit{})
		case n == 0:
			events = decoder.Flush()
		default:
			events = decoder.Feed(buf[:n])
		}

		for _, ev := range events {
			if !t.send(ev) {
				return
			}
		}
		if err != nil {
			return // The input is gone.
		}
	}
}

// watchSize sends an event each time the size differs from the last one.
func (t *Terminal) watchSize(last input.Resize) {
	defer t.readers.Done()

	t.p.watchResize(t.done, func() {
		w, h, err := t.p.size()
		size := input.Resize{Width: w, Height: h}
		if err != nil || size == last {
			return
		}
		last = size
		t.send(size)
	})
}

// watchSignals turns the first termination signal into an event. A second one
// means that the program did not react, so it is terminated here.
func (t *Terminal) watchSignals() {
	received := 0
	for {
		select {
		case <-t.done:
			return
		case s := <-t.signals:
			received++
			if received > 1 {
				t.Close()
				os.Exit(1)
			}
			go t.send(input.Quit{Signal: s})
		}
	}
}
