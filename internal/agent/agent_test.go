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

func TestConversationLoadAndActivity(t *testing.T) {
	var c Conversation
	c.Append("partial")
	rev := c.Revision()
	c.Load([]Message{{Role: User, Text: "q"}, {Role: Assistant, Text: "a"}})
	if len(c.Messages()) != 2 || c.Writing() || c.Revision() == rev {
		t.Errorf("after Load: %+v writing %t", c.Messages(), c.Writing())
	}
	// The messages that were loaded are not shared with the caller.
	source := []Message{{Role: User, Text: "x"}}
	c.Load(source)
	source[0].Text = "changed"
	if c.Messages()[0].Text != "x" {
		t.Error("Load kept the slice of the caller")
	}

	// A call starts a block, which later updates with the same number change.
	c.Append("an answer arriving")
	c.Activity(7, "$ ls", "", ToolRunning)
	if c.Writing() {
		t.Error("a tool block left the answer open")
	}
	c.Activity(7, "$ ls", "a.go", ToolDone)
	c.Activity(8, "read a.go", "", ToolRunning)
	msgs := c.Messages()
	if len(msgs) != 4 || msgs[2].Role != Tool || msgs[2].Text != "a.go" || msgs[2].State != ToolDone || msgs[3].Call != 8 {
		t.Errorf("messages %+v", msgs)
	}
	// What the agent says next is a new answer, after the blocks.
	c.Append("more")
	if msgs = c.Messages(); len(msgs) != 5 || msgs[4].Role != Assistant {
		t.Errorf("messages %+v", msgs)
	}
	c.Close()
}
