package agent

import (
	"strings"
	"testing"

	"github.com/aptecstudio/apcode/internal/settings"
)

func TestConversation(t *testing.T) {
	var c Conversation
	c.Add(User, "hello")
	c.Append("Hi")
	c.Append(" there")
	if got := c.Messages(); len(got) != 2 || got[1] != (Message{Role: Assistant, Text: "Hi there"}) || !c.Writing() {
		t.Fatalf("messages %+v, writing %t", got, c.Writing())
	}
	// A message ends the answer, and the next text starts another.
	revision := c.Revision()
	c.Add(Note, "cancelled")
	c.Append("again")
	if got := c.Messages(); len(got) != 4 || got[3].Text != "again" || c.Revision() == revision {
		t.Errorf("messages %+v", got)
	}
	c.Close()
	c.Append("more")
	if got := c.Messages(); len(got) != 5 || got[3].Text != "again" {
		t.Errorf("a closed answer grew: %+v", got)
	}
}

type fake struct{ events chan Event }

func (f *fake) Send(int, string) error { return nil }
func (f *fake) Cancel()                {}
func (f *fake) Stop()                  { close(f.events) }
func (f *fake) Events() <-chan Event   { return f.events }

func TestRegistry(t *testing.T) {
	profile := settings.Profile{Name: "a", Backend: "demo"}
	if _, err := New(profile, Env{}); err == nil || !strings.Contains(err.Error(), `"demo"`) {
		t.Fatalf("error = %v", err)
	}
	restore := Register("demo", func(settings.Profile, Env) (Agent, error) {
		return &fake{events: make(chan Event)}, nil
	})
	a, err := New(profile, Env{})
	if err != nil || a == nil {
		t.Fatalf("New = %v, %v", a, err)
	}
	a.Stop()
	restore()
	if _, err := New(profile, Env{}); err == nil {
		t.Error("the backend stayed after restore")
	}

	// Restoring puts back a backend that was there before.
	first := Register("demo", func(settings.Profile, Env) (Agent, error) { return &fake{}, nil })
	second := Register("demo", func(settings.Profile, Env) (Agent, error) { return nil, nil })
	second()
	if a, err := New(profile, Env{}); err != nil || a == nil {
		t.Errorf("the first backend was lost: %v, %v", a, err)
	}
	first()
}
