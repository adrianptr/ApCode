package acp

import (
	"regexp"
	"strings"
	"sync"
)

// tail keeps the last bytes that a program wrote on its error output, and tells
// the lines to a hook.
type tail struct {
	mu      sync.Mutex
	data    []byte
	partial string
	hook    func(line string)
}

const tailSize = 4 << 10

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	t.data = append(t.data, p...)
	if len(t.data) > tailSize {
		t.data = append([]byte(nil), t.data[len(t.data)-tailSize:]...)
	}
	text := t.partial + string(p)
	lines := strings.Split(text, "\n")
	t.partial = lines[len(lines)-1]
	hook := t.hook
	t.mu.Unlock()
	if hook != nil {
		for _, line := range lines[:len(lines)-1] {
			hook(line)
		}
	}
	return len(p), nil
}

// setHook sets the function that gets each line from now on.
func (t *tail) setHook(f func(string)) {
	t.mu.Lock()
	t.hook = f
	t.mu.Unlock()
}

// last returns the last lines written, at most n of them.
func (t *tail) last(n int) string {
	t.mu.Lock()
	text := strings.TrimSpace(string(t.data))
	t.mu.Unlock()
	lines := strings.Split(text, "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

var addressPattern = regexp.MustCompile(`https?://[^\s"'<>)\]]+`)

// addresses finds the web addresses in a line.
func addresses(line string) []string {
	return addressPattern.FindAllString(line, -1)
}
