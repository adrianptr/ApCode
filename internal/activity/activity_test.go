package activity

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestAddAndRecent(t *testing.T) {
	base := t.TempDir()
	l := Open(base, "/p")
	if events, err := l.Recent(10); err != nil || len(events) != 0 {
		t.Fatalf("empty: %v %v", events, err)
	}
	for i, text := range []string{"one", "two\nlines  here", strings.Repeat("x", 1000)} {
		if err := l.Add(Event{Agent: "web", Kind: Tool, Detail: text, Time: time.Now().Add(time.Duration(i) * time.Second)}); err != nil {
			t.Fatal(err)
		}
	}
	events, err := l.Recent(2)
	if err != nil || len(events) != 2 || events[0].Detail[:3] != "xxx" || len(events[0].Detail) > maxDetail+3 {
		t.Fatalf("events %+v, %v", events, err)
	}
	if events[1].Detail != "two lines here" {
		t.Errorf("detail %q", events[1].Detail)
	}
	if info, _ := os.Stat(l.path); info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", info.Mode())
	}
	// Another project has its own log, and a new run goes on in the same file.
	if other, _ := Open(base, "/q").Recent(10); len(other) != 0 {
		t.Error("the logs are shared")
	}
	again := Open(base, "/p")
	again.Add(Event{Agent: "web", Kind: Write, Detail: "a.go"})
	if events, _ := again.Recent(10); len(events) != 4 || events[0].Kind != Write {
		t.Errorf("events %+v", events)
	}
}

func TestKeepsTheLastEvents(t *testing.T) {
	l := Open(t.TempDir(), "/p")
	for i := range Keep + Keep/10 + 5 {
		l.Add(Event{Agent: "a", Kind: Tool, Detail: strings.Repeat("n", 1) + string(rune('0'+i%10))})
	}
	l.mu.Lock()
	n := l.lines
	l.mu.Unlock()
	if n > Keep+Keep/10 || n < Keep {
		t.Errorf("lines %d", n)
	}
	events, _ := l.Recent(Keep * 2)
	if len(events) < Keep || len(events) > Keep+Keep/10 {
		t.Errorf("events %d", len(events))
	}
}
