package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aptecstudio/apcode/internal/activity"
	"github.com/aptecstudio/apcode/internal/settings"
	"github.com/aptecstudio/apcode/internal/tools"
)

func TestHandoff(t *testing.T) {
	started := fakeBackend(t)
	h := start(t)
	h.profiles("web", "other")
	p := h.a.current()
	h.press("f4")
	other, _ := h.a.config.Agents.Profile("other")
	h.a.startAgent(p, other)
	web, second := (*started)[0], (*started)[1]
	if len(p.agents) != 2 {
		t.Fatalf("agents %d", len(p.agents))
	}

	// The user is asked, and Deny, the default, refuses.
	c := h.callTool(web.tools, "handoff", map[string]any{"agent": "other", "task": "review a.go"})
	h.pumpUntilText("Hand Over a Task")
	h.expect("web wants to hand this task to other", "review a.go", "Hand Over", "Deny")
	h.press("enter")
	h.finish(c)
	if c.err != tools.ErrDenied || len(second.sent) != 0 {
		t.Errorf("err %v, sent %v", c.err, second.sent)
	}

	// Accepted, the task is a message in the panel of the other agent.
	c = h.callTool(web.tools, "handoff", map[string]any{"agent": "other", "task": "review a.go"})
	h.pumpUntilText("Hand Over a Task")
	h.press("shift+tab", "enter")
	h.finish(c)
	if c.err != nil || !strings.Contains(c.out, "handed over to other") {
		t.Fatalf("out %q, err %v", c.out, c.err)
	}
	if len(second.sent) != 1 || second.sent[0] != "Task from web:\n\nreview a.go" {
		t.Errorf("sent %q", second.sent)
	}
	h.expect("other (answering)", "Task from web")

	// The other agent is busy now, so it is told at once, without asking.
	c = h.callTool(web.tools, "handoff", map[string]any{"agent": "other", "task": "again"})
	h.finish(c)
	if c.err == nil || !strings.Contains(c.err.Error(), "still answering") {
		t.Errorf("busy: %v", c.err)
	}
	// An agent that does not exist, and itself, are told too.
	c = h.callTool(web.tools, "handoff", map[string]any{"agent": "nobody", "task": "x"})
	h.finish(c)
	if c.err == nil || !strings.Contains(c.err.Error(), "other") {
		t.Errorf("unknown: %v", c.err)
	}
	c = h.callTool(web.tools, "handoff", map[string]any{"agent": "web", "task": "x"})
	h.finish(c)
	if c.err == nil || !strings.Contains(c.err.Error(), "itself") {
		t.Errorf("itself: %v", c.err)
	}

	// A profile with no panel gets a new one, which starts with the task.
	h.set(func(g *settings.Global) {
		g.Agents.Profiles = append(g.Agents.Profiles, settings.Profile{
			Name: "third", Backend: settings.BackendHTTP, Protocol: settings.ProtocolOpenAI, Model: "m",
			OnLimit: settings.LimitStop, Permissions: settings.DefaultPermissions(),
		})
	})
	c = h.callTool(web.tools, "handoff", map[string]any{"agent": "third", "task": "new job"})
	h.pumpUntilText("Hand Over a Task")
	h.press("shift+tab", "enter")
	h.finish(c)
	if c.err != nil || len(p.agents) != 3 || len(*started) != 3 || len((*started)[2].sent) != 1 {
		t.Fatalf("err %v, agents %d, started %d", c.err, len(p.agents), len(*started))
	}
}

func TestSendToAgentAndActivity(t *testing.T) {
	started := fakeBackend(t)
	h := start(t)
	h.profiles("web", "other")
	p := h.a.current()
	h.press("f4")
	other, _ := h.a.config.Agents.Profile("other")
	h.a.startAgent(p, other)
	web, second := (*started)[0], (*started)[1]
	h.a.ui.Focus(p.agents[0].input)

	// The user sends a message to the other agent.
	h.a.sendToAgent(p)
	h.draw()
	h.expect("Send to other")
	h.press("enter")
	h.expect("Send to Agent", "Message for other")
	h.typeText("please look at this")
	h.press("enter")
	if len(second.sent) != 1 || second.sent[0] != "please look at this" {
		t.Errorf("sent %q", second.sent)
	}

	// What the agents did is in the log, and the window shows it.
	path := filepath.Join(h.root, "README.md")
	c := h.callTool(web.tools, "write_file", map[string]any{"path": "README.md", "content": "x\n"})
	h.pumpUntilText("Review Change")
	h.press("tab", "enter")
	h.finish(c)
	if data, _ := os.ReadFile(path); string(data) != "x\n" {
		t.Fatalf("file %q", data)
	}
	events, _ := p.log.Recent(50)
	seen := map[string]bool{}
	for _, e := range events {
		seen[e.Kind+" "+e.Agent] = true
		if strings.Contains(e.Detail, "\n") {
			t.Errorf("detail %q", e.Detail)
		}
	}
	for _, want := range []string{activity.Agent + " web", activity.Agent + " other", activity.Review + " web", activity.Write + " web", activity.Tool + " web"} {
		if !seen[want] {
			t.Errorf("no event %q in %v", want, events)
		}
	}
	h.a.activityDialog(p)
	h.draw()
	h.expect("Activity", "write", "README.md", "review", "accepted")
	h.press("esc")
}

func TestConflictBetweenAgentsAndTheUser(t *testing.T) {
	perm := settings.DefaultPermissions()
	perm.Write = settings.Allow
	h, set := toolHarness(t, perm)
	path := filepath.Join(h.root, "README.md")

	c := h.callTool(set, "read_file", map[string]any{"path": "README.md"})
	h.finish(c)
	// The user saves a change from the editor, or a program changes the file.
	os.WriteFile(path, []byte("changed by someone\n"), 0o644)
	c = h.callTool(set, "write_file", map[string]any{"path": "README.md", "content": "from the old view\n"})
	h.finish(c)
	if c.err != tools.ErrChanged {
		t.Errorf("err = %v", c.err)
	}
	if data, _ := os.ReadFile(path); string(data) != "changed by someone\n" {
		t.Errorf("file %q", data)
	}
	h.expect("write README.md (failed)", "changed after you last read it")
}
