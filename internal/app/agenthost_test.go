package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/aptecstudio/apcode/internal/agent"
	"github.com/aptecstudio/apcode/internal/settings"
	"github.com/aptecstudio/apcode/internal/tools"
)

// toolCall runs a tool in the goroutine of an agent, as a backend does.
type toolCall struct {
	out string
	err error
	end chan struct{}
}

func (h *harness) callTool(set *tools.Set, name string, args map[string]any) *toolCall {
	raw, _ := json.Marshal(args)
	c := &toolCall{end: make(chan struct{})}
	go func() {
		defer close(c.end)
		c.out, c.err = set.Call(context.Background(), name, raw)
	}()
	return c
}

// pump runs what the agent posted and draws, until the condition holds.
func (h *harness) pump(until func() bool) {
	h.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		h.a.flush()
		h.draw()
		if until() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	h.t.Fatalf("timeout:\n%s", h.text())
}

func (h *harness) pumpUntilText(text string) {
	h.t.Helper()
	h.pump(func() bool { return strings.Contains(h.text(), text) })
}

// finish waits for a call to end, running what it posts.
func (h *harness) finish(c *toolCall) {
	h.t.Helper()
	h.pump(func() bool {
		select {
		case <-c.end:
			return true
		default:
			return false
		}
	})
	h.a.flush()
	h.draw()
}

// toolHarness starts an agent with the given permissions and returns its tools.
func toolHarness(t *testing.T, perm settings.Permissions) (*harness, *tools.Set) {
	t.Helper()
	started := fakeBackend(t)
	h := start(t)
	h.profiles("web")
	h.set(func(g *settings.Global) { g.Agents.Profiles[0].Permissions = perm })
	h.press("f4")
	return h, (*started)[0].tools
}

func TestAgentToolReview(t *testing.T) {
	perm := settings.DefaultPermissions()
	h, set := toolHarness(t, perm)
	path := filepath.Join(h.root, "README.md")
	edit := map[string]any{"path": "README.md", "old_text": "readme", "new_text": "better readme"}

	// The change is shown with its lines, and Reject, the default, leaves the
	// file as it is.
	c := h.callTool(set, "edit_file", edit)
	h.pumpUntilText("Review Change")
	h.expect("Change file: README.md", "- readme", "+ better readme", "Apply", "Reject")
	h.press("enter")
	h.finish(c)
	if c.err != tools.ErrDenied {
		t.Errorf("err = %v", c.err)
	}
	if data, _ := os.ReadFile(path); string(data) != "readme\n" {
		t.Errorf("file %q", data)
	}
	h.expect("edit README.md (failed)")

	// Apply writes it, and the conversation shows what was done.
	c = h.callTool(set, "edit_file", edit)
	h.pumpUntilText("Review Change")
	h.press("tab", "enter")
	h.finish(c)
	if c.err != nil {
		t.Fatal(c.err)
	}
	if data, _ := os.ReadFile(path); string(data) != "better readme\n" {
		t.Errorf("file %q", data)
	}
	h.expect("edit README.md (done)", "+better readme")
}

func TestAgentToolReviewWarnsOfUnsavedChanges(t *testing.T) {
	h, set := toolHarness(t, settings.DefaultPermissions())
	p := h.a.current()
	p.openFile("README.md")
	h.a.ui.Focus(p.document().handler())
	h.draw()
	h.typeText("x")
	if !p.document().modified() {
		t.Fatal("the document is not modified")
	}
	c := h.callTool(set, "edit_file", map[string]any{"path": "README.md", "old_text": "readme", "new_text": "other"})
	h.pumpUntilText("Review Change")
	h.expect("The file has unsaved changes in the editor.")
	h.press("esc")
	h.finish(c)
}

func TestAgentToolWriteFollowsInTheEditor(t *testing.T) {
	perm := settings.DefaultPermissions()
	perm.Write = settings.Allow
	h, set := toolHarness(t, perm)
	p := h.a.current()
	p.openFile("README.md")
	h.press("f6")

	// With writing allowed there is no question, and a file that is open and
	// not modified follows the disk.
	c := h.callTool(set, "write_file", map[string]any{"path": "README.md", "content": "from the agent\n"})
	h.finish(c)
	if c.err != nil {
		t.Fatal(c.err)
	}
	if got := p.document().edit.Text(); got != "from the agent\n" {
		t.Errorf("editor %q", got)
	}
	h.expect("write README.md (done)")
	// A new file shows in the tree.
	c = h.callTool(set, "write_file", map[string]any{"path": "notes/new.txt", "content": "n\n"})
	h.finish(c)
	if !strings.Contains(h.text(), "notes") {
		t.Errorf("the tree lacks the new folder:\n%s", h.text())
	}
}

func TestAgentToolApprovals(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("these commands are for a Unix shell")
	}
	h, set := toolHarness(t, settings.DefaultPermissions())

	// Enter denies, as the default is Deny.
	c := h.callTool(set, "run_command", map[string]any{"command": "echo hello-agent"})
	h.pumpUntilText("Run Command")
	h.expect("web wants to run this command", "echo hello-agent", "Allow Once", "Allow for This Session", "Deny")
	h.press("enter")
	h.finish(c)
	if c.err != tools.ErrDenied {
		t.Errorf("err = %v", c.err)
	}

	// Allow Once runs it, and the output is in the conversation.
	c = h.callTool(set, "run_command", map[string]any{"command": "echo hello-agent"})
	h.pumpUntilText("Run Command")
	h.press("shift+tab", "shift+tab", "enter")
	h.finish(c)
	if c.err != nil || !strings.Contains(c.out, "hello-agent") {
		t.Fatalf("out %q, err %v", c.out, c.err)
	}
	h.expect("$ echo hello-agent (done)", "exit code: 0")

	// Allow for This Session is not asked again.
	c = h.callTool(set, "run_command", map[string]any{"command": "echo again"})
	h.pumpUntilText("Run Command")
	h.press("shift+tab", "enter")
	h.finish(c)
	c = h.callTool(set, "run_command", map[string]any{"command": "echo more"})
	h.finish(c)
	if c.err != nil {
		t.Errorf("asked again: %v", c.err)
	}

	// A path outside the project asks too.
	outside := filepath.Join(t.TempDir(), "o.txt")
	os.WriteFile(outside, []byte("outside\n"), 0o644)
	c = h.callTool(set, "read_file", map[string]any{"path": outside})
	h.pumpUntilText("Outside the Project")
	h.expect(outside)
	h.press("esc")
	h.finish(c)
	if c.err != tools.ErrDenied {
		t.Errorf("err = %v", c.err)
	}
}

func TestAgentToolPollAndOpen(t *testing.T) {
	h, set := toolHarness(t, settings.DefaultPermissions())
	agentInput := h.a.current().agents[0].input

	c := h.callTool(set, "ask_user", map[string]any{"question": "Which one?", "options": []string{"first", "second"}})
	h.pumpUntilText("Which one?")
	h.expect("Question From web", "first", "second")
	h.press("down", "enter")
	h.finish(c)
	if c.err != nil || !strings.Contains(c.out, "second") || strings.Contains(c.out, "first") {
		t.Errorf("out %q, err %v", c.out, c.err)
	}
	h.expect("ask Which one? (done)")

	// Opening a file does not take the focus from the box of the agent.
	c = h.callTool(set, "open_file", map[string]any{"path": "docs/guide.md"})
	h.finish(c)
	if c.err != nil {
		t.Fatal(c.err)
	}
	if d := h.a.current().document(); d == nil || d.rel != "docs/guide.md" {
		t.Errorf("document %v", d)
	}
	if h.a.ui.Focused() != agentInput {
		t.Errorf("focus = %T", h.a.ui.Focused())
	}
}

func TestAgentToolCancelClosesTheDialog(t *testing.T) {
	h, set := toolHarness(t, settings.DefaultPermissions())
	ctx, cancel := context.WithCancel(context.Background())
	raw, _ := json.Marshal(map[string]any{"command": "echo x"})
	c := &toolCall{end: make(chan struct{})}
	go func() {
		defer close(c.end)
		c.out, c.err = set.Call(ctx, "run_command", raw)
	}()
	h.pumpUntilText("Run Command")
	cancel()
	h.finish(c)
	if c.err == nil {
		t.Error("a cancelled call went on")
	}
	h.reject("Allow Once")
}

func TestAgentActivityAndPermission(t *testing.T) {
	started := fakeBackend(t)
	h := start(t)
	h.profiles("web")
	h.press("f4")
	ag := (*started)[0]
	h.typeText("go")
	h.press("enter")

	// The tool calls of an agent that runs its own tools show as blocks, and the
	// updates of one call change the same block.
	ag.events <- agent.Event{Turn: ag.turn, Kind: agent.Activity, Call: 1, Title: "edit a.txt", Text: "-old\n+new", State: agent.ToolRunning}
	h.draw()
	h.expect("edit a.txt (running)", "+new")
	ag.events <- agent.Event{Turn: ag.turn, Kind: agent.Activity, Call: 1, Title: "edit a.txt", Text: "-old\n+newer", State: agent.ToolDone}
	h.draw()
	h.expect("edit a.txt (done)", "+newer")
	h.reject("edit a.txt (running)", "+new\n")

	// A permission that the agent asks for has its own window.
	c := h.callPermission(ag.tools, "edit: Edit a.txt")
	h.pumpUntilText("Permission")
	h.expect("web asks for permission", "edit: Edit a.txt", "Allow Once")
	h.press("shift+tab", "shift+tab", "enter")
	h.pump(func() bool {
		select {
		case <-c:
			return true
		default:
			return false
		}
	})
}

// callPermission asks the user for a permission, in the goroutine of an agent.
func (h *harness) callPermission(set *tools.Set, detail string) chan tools.Decision {
	out := make(chan tools.Decision, 1)
	go func() {
		d, _ := set.Permission(context.Background(), detail, "k:"+detail)
		out <- d
	}()
	return out
}
