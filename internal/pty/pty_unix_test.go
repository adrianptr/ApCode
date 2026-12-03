//go:build linux || darwin

package pty

import (
	"io"
	"strings"
	"testing"
	"time"
)

// readUntil reads until the output has a text, or the time is up.
func readUntil(t *testing.T, p Process, want string) string {
	t.Helper()
	type result struct {
		text string
		err  error
	}
	done := make(chan result, 1)
	go func() {
		var got strings.Builder
		buf := make([]byte, 4096)
		for {
			n, err := p.Read(buf)
			got.Write(buf[:n])
			if strings.Contains(got.String(), want) || err != nil {
				done <- result{got.String(), err}
				return
			}
		}
	}()
	select {
	case r := <-done:
		if !strings.Contains(r.text, want) {
			t.Fatalf("output %q has no %q (error %v)", r.text, want, r.err)
		}
		return r.text
	case <-time.After(10 * time.Second):
		t.Fatalf("no %q in time", want)
		return ""
	}
}

func TestStartAndExit(t *testing.T) {
	p, err := Start(Options{Command: "sh", Args: []string{"-c", "echo hello; exit 3"}, Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	// What is written to the terminal arrives with a carriage return.
	readUntil(t, p, "hello\r\n")
	code, err := p.Wait()
	if err != nil || code != 3 {
		t.Errorf("Wait = %d, %v", code, err)
	}
	// After the end, what is left is read, then the end of the file.
	if _, err := io.ReadAll(p); err != nil {
		t.Errorf("ReadAll: %v", err)
	}
}

func TestInteractiveAndResize(t *testing.T) {
	p, err := Start(Options{Command: "sh", Cols: 100, Rows: 30, Dir: t.TempDir(),
		Env: []string{"PATH=/usr/bin:/bin", "PS1=$ "}})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()

	// Typed text reaches the program, which sees a terminal of the size asked.
	if _, err := p.Write([]byte("echo $((20+22)); stty size; echo $TERM\r")); err != nil {
		t.Fatal(err)
	}
	text := readUntil(t, p, "xterm-256color")
	for _, want := range []string{"42", "30 100"} {
		if !strings.Contains(text, want) {
			t.Errorf("output %q has no %q", text, want)
		}
	}
	if err := p.Resize(60, 20); err != nil {
		t.Fatal(err)
	}
	p.Write([]byte("stty size\r"))
	readUntil(t, p, "20 60")
}

func TestClose(t *testing.T) {
	p, err := Start(Options{Command: "sh", Args: []string{"-c", "sleep 100"}, Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		p.Wait()
		close(done)
	}()
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the program did not end")
	}
	// Closing twice is harmless.
	if err := p.Close(); err != nil {
		t.Error(err)
	}
}

func TestStartMissing(t *testing.T) {
	if _, err := Start(Options{Command: "/no/such/program", Cols: 80, Rows: 24}); err == nil {
		t.Error("a missing program was started")
	}
}

func TestEnvironment(t *testing.T) {
	env := Environment([]string{"A=1", "term=old", "COLORTERM=none"})
	joined := strings.Join(env, "\n")
	for _, want := range []string{"A=1", "TERM=xterm-256color", "COLORTERM=truecolor"} {
		if !strings.Contains(joined, want) {
			t.Errorf("%q is not in %q", want, joined)
		}
	}
	if strings.Contains(joined, "term=old") || strings.Contains(joined, "none") {
		t.Errorf("old values stayed: %q", joined)
	}
	if got := Environment(nil); len(got) < 2 {
		t.Errorf("the environment of the program is not used: %v", got)
	}
}
