package term

import (
	"bytes"
	"io"
	"os"
	"reflect"
	"syscall"
	"testing"
	"time"

	"github.com/aptecstudio/apcode/internal/input"
)

// fakePlatform feeds the terminal from a channel.
type fakePlatform struct {
	input       chan []byte
	interrupted chan struct{}
	resized     chan input.Resize
	current     input.Resize
	output      bytes.Buffer
	restored    int
}

func newFake() *fakePlatform {
	return &fakePlatform{
		input:       make(chan []byte),
		interrupted: make(chan struct{}),
		resized:     make(chan input.Resize),
		current:     input.Resize{Width: 80, Height: 24},
	}
}

func (f *fakePlatform) Write(p []byte) (int, error) { return f.output.Write(p) }

func (f *fakePlatform) read(p []byte, timeout time.Duration) (int, error) {
	var expired <-chan time.Time
	if timeout >= 0 {
		expired = time.After(timeout)
	}
	select {
	case b, ok := <-f.input:
		if !ok {
			return 0, io.EOF
		}
		return copy(p, b), nil
	case <-f.interrupted:
		return 0, errInterrupted
	case <-expired:
		return 0, nil
	}
}

func (f *fakePlatform) interrupt() error {
	close(f.interrupted)
	return nil
}

// size is only called by start and by the resize goroutine.
func (f *fakePlatform) size() (int, int, error) {
	return f.current.Width, f.current.Height, nil
}

func (f *fakePlatform) watchResize(done <-chan struct{}, notify func()) {
	for {
		select {
		case <-done:
			return
		case f.current = <-f.resized:
			notify()
		}
	}
}

func (f *fakePlatform) restore() error {
	f.restored++
	return nil
}

func next(t *testing.T, term *Terminal) input.Event {
	t.Helper()
	select {
	case ev := <-term.Events():
		return ev
	case <-time.After(5 * time.Second):
		t.Fatal("no event")
		return nil
	}
}

func TestTerminal(t *testing.T) {
	f := newFake()
	signals := make(chan os.Signal, 1)
	term, err := start(f, signals)
	if err != nil {
		t.Fatal(err)
	}

	check := func(want input.Event) {
		t.Helper()
		if got := next(t, term); !reflect.DeepEqual(got, want) {
			t.Errorf("event = %#v, want %#v", got, want)
		}
	}

	f.input <- []byte("a")
	check(input.Key{Code: input.KeyRune, Rune: 'a'})

	// A lone escape is delivered after a timeout.
	f.input <- []byte("\x1b")
	check(input.Key{Code: input.KeyEscape})

	f.resized <- input.Resize{Width: 80, Height: 24} // Unchanged: no event.
	f.resized <- input.Resize{Width: 100, Height: 30}
	check(input.Resize{Width: 100, Height: 30})

	signals <- syscall.SIGTERM
	check(input.Quit{Signal: syscall.SIGTERM})

	close(f.input)
	check(input.Quit{})

	if err := term.Close(); err != nil {
		t.Fatal(err)
	}
	if err := term.Close(); err != nil {
		t.Fatal(err)
	}
	if f.restored != 1 {
		t.Errorf("restored %d times, want 1", f.restored)
	}
	if got, want := f.output.String(), enterSequence+leaveSequence; got != want {
		t.Errorf("output = %q, want %q", got, want)
	}
	if _, err := term.Write([]byte("x")); err != os.ErrClosed {
		t.Errorf("Write after Close = %v, want os.ErrClosed", err)
	}
}

// TestCloseWithUnreadEvents checks that Close does not wait for a reader of
// the events.
func TestCloseWithUnreadEvents(t *testing.T) {
	f := newFake()
	term, err := start(f, make(chan os.Signal))
	if err != nil {
		t.Fatal(err)
	}
	f.input <- bytes.Repeat([]byte("a"), 200)

	if err := term.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestAppendKey(t *testing.T) {
	down := func(char uint16) keyRecord {
		return keyRecord{keyDown: 1, repeatCount: 1, char: char}
	}
	tests := []struct {
		name    string
		records []keyRecord
		want    string
	}{
		{"characters", []keyRecord{down('a'), down('è'), down('漢')}, "aè漢"},
		{"surrogate pair", []keyRecord{down(0xD83D), down(0xDE00)}, "\U0001F600"},
		{"repeat", []keyRecord{{keyDown: 1, repeatCount: 3, char: 'x'}}, "xxx"},
		{"key up", []keyRecord{{char: 'a'}}, ""},
		{"modifier", []keyRecord{{keyDown: 1, virtualKeyCode: 0x10}}, ""},
		{"ctrl+space", []keyRecord{{keyDown: 1, virtualKeyCode: vkSpace, controlKeyState: 0x0008}}, "\x00"},
		{"alt code", []keyRecord{{virtualKeyCode: vkMenu, char: 'é'}}, "é"},
	}
	for _, tt := range tests {
		var got []byte
		var high uint16
		for _, k := range tt.records {
			got = appendKey(got, k, &high)
		}
		if string(got) != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}
}
