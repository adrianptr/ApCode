// Package activity keeps the log of what the agents of a project did: the tools
// they used, the files they wrote, the permissions they were given, the tasks
// they handed over. A line holds titles and paths, never the content of files.
package activity

import (
	"bufio"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// The kinds of events.
const (
	Tool       = "tool"       // A tool call that ended.
	Write      = "write"      // A file written or deleted.
	Review     = "review"     // A change that the user accepted or rejected.
	Permission = "permission" // A permission asked of the user, with the answer.
	Handoff    = "handoff"    // A task handed over to another agent.
	Agent      = "agent"      // An agent that started, stopped or was started again.
)

// Keep is how many events are kept.
const Keep = 5000

// maxDetail is the longest detail of an event.
const maxDetail = 300

// Event is a line of the log.
type Event struct {
	Time   time.Time `json:"t"`
	Agent  string    `json:"agent"`
	Kind   string    `json:"kind"`
	Detail string    `json:"detail"`
}

// Log is the log of a project.
type Log struct {
	path string

	mu    sync.Mutex
	lines int // How many lines the file has, or -1 before it was counted.
}

// Open returns the log of a project. base is the configuration folder of
// ApCode for the user.
func Open(base, root string) *Log {
	sum := sha256.Sum256([]byte(root))
	return &Log{path: filepath.Join(base, "activity", fmt.Sprintf("%x.jsonl", sum[:12])), lines: -1}
}

// Add writes an event at the end of the log. The oldest events go when there
// are more than Keep.
func (l *Log) Add(e Event) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if e.Time.IsZero() {
		e.Time = time.Now()
	}
	e.Time = e.Time.UTC()
	e.Detail = oneLine(e.Detail)
	data, err := json.Marshal(e)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(l.path), 0o700); err != nil {
		return err
	}
	if l.lines < 0 {
		l.lines = l.count()
	}
	f, err := os.OpenFile(l.path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(append(data, '\n'))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	l.lines++
	// The file is cut a little past the limit, not at every line.
	if l.lines > Keep+Keep/10 {
		return l.cut()
	}
	return nil
}

// oneLine makes a detail a single line that is not too long.
func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > maxDetail {
		s = string(r[:maxDetail]) + "..."
	}
	return s
}

func (l *Log) count() int {
	f, err := os.Open(l.path)
	if err != nil {
		return 0
	}
	defer f.Close()
	n := 0
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		n++
	}
	return n
}

// cut keeps the last Keep events.
func (l *Log) cut() error {
	events, err := l.read()
	if err != nil {
		return err
	}
	if len(events) > Keep {
		events = events[len(events)-Keep:]
	}
	var b strings.Builder
	for _, e := range events {
		data, _ := json.Marshal(e)
		b.Write(data)
		b.WriteByte('\n')
	}
	tmp := l.path + ".tmp"
	if err := os.WriteFile(tmp, []byte(b.String()), 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, l.path); err != nil {
		return err
	}
	l.lines = len(events)
	return nil
}

// read returns every event, oldest first. A line that cannot be read is left
// out.
func (l *Log) read() ([]Event, error) {
	f, err := os.Open(l.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var events []Event
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		var e Event
		if json.Unmarshal(sc.Bytes(), &e) == nil {
			events = append(events, e)
		}
	}
	return events, sc.Err()
}

// Recent returns the last n events, the newest first.
func (l *Log) Recent(n int) ([]Event, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	events, err := l.read()
	if err != nil {
		return nil, err
	}
	if len(events) > n {
		events = events[len(events)-n:]
	}
	for i, j := 0, len(events)-1; i < j; i, j = i+1, j-1 {
		events[i], events[j] = events[j], events[i]
	}
	return events, nil
}
