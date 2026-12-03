package acp

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aptecstudio/apcode/internal/agent"
	"github.com/aptecstudio/apcode/internal/settings"
	"github.com/aptecstudio/apcode/internal/tools"
)

func TestMain(m *testing.M) {
	if fakeMain() {
		return
	}
	os.Exit(m.Run())
}

// host answers what the tools ask, as the test says.
type host struct {
	mu        sync.Mutex
	decision  tools.Decision
	review    bool
	choice    string
	requests  []tools.Request
	reviews   []tools.Change
	polls     []tools.Poll
	hold      chan struct{} // When set, approvals wait for it.
	approving chan struct{} // Receives a value when an approval starts.
}

func (h *host) Approve(ctx context.Context, r tools.Request) (tools.Decision, error) {
	h.mu.Lock()
	h.requests = append(h.requests, r)
	hold, approving := h.hold, h.approving
	d := h.decision
	h.mu.Unlock()
	if approving != nil {
		approving <- struct{}{}
	}
	if hold != nil {
		select {
		case <-hold:
		case <-ctx.Done():
			return tools.Denied, ctx.Err()
		}
	}
	return d, nil
}
func (h *host) Review(_ context.Context, c tools.Change) (bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.reviews = append(h.reviews, c)
	return h.review, nil
}
func (h *host) Handoff(context.Context, string, string) (string, error) { return "", nil }
func (h *host) Show(tools.Activity)                                     {}
func (h *host) Changed(string)                                          {}
func (h *host) Open(string) error                                       { return nil }
func (h *host) Ask(_ context.Context, p tools.Poll) (tools.Answer, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.polls = append(h.polls, p)
	return tools.Answer{Selected: []string{h.choice}}, nil
}

type fixture struct {
	t    *testing.T
	root string
	host *host
	b    agent.Agent
	turn int
}

func skipWithoutShell(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("these tests use a Unix shell")
	}
}

// newFixture starts the fake agent in a mode.
func newFixture(t *testing.T, mode string, perm settings.Permissions, mutate func(*agent.Env)) *fixture {
	t.Helper()
	t.Setenv("APCODE_FAKE_ACP", mode)
	restartDelay = 20 * time.Millisecond
	t.Cleanup(func() { restartDelay = time.Second })
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h := &host{decision: tools.Once, review: true}
	set, err := tools.New(tools.Config{Root: root, Permissions: perm, Host: h})
	if err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	env := agent.Env{Tools: set, Root: root}
	if mutate != nil {
		mutate(&env)
	}
	p := settings.Profile{Name: "fake", Backend: settings.BackendProcess, Command: `"` + exe + `"`, CredentialsEnv: "APCODE_ACP_KEY"}
	b, err := New(p, env)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(b.Stop)
	return &fixture{t: t, root: root, host: h, b: b}
}

func askAllow() settings.Permissions {
	return settings.Permissions{Read: settings.Allow, Write: settings.Ask, Run: settings.Allow, Outside: settings.Deny}
}

// turnResult is what a turn produced.
type turnResult struct {
	text       string
	notes      []string
	activities []agent.Event
	last       agent.Event
}

func (f *fixture) ask(text string) turnResult {
	f.t.Helper()
	f.turn++
	if err := f.b.Send(f.turn, text); err != nil {
		f.t.Fatal(err)
	}
	return f.collect(f.turn)
}

// collect reads the events until the end of a turn.
func (f *fixture) collect(turn int) turnResult {
	f.t.Helper()
	var r turnResult
	timeout := time.After(20 * time.Second)
	for {
		select {
		case ev, ok := <-f.b.Events():
			if !ok {
				f.t.Fatalf("the events closed; notes %v", r.notes)
			}
			switch ev.Kind {
			case agent.Text:
				r.text += ev.Text
			case agent.Info:
				r.notes = append(r.notes, ev.Text)
			case agent.Activity:
				r.activities = append(r.activities, ev)
			case agent.Done, agent.Error:
				r.last = ev
				return r
			}
		case <-timeout:
			f.t.Fatalf("the turn did not end; text %q, notes %v", r.text, r.notes)
		}
	}
}

func TestChatAndEnvironment(t *testing.T) {
	t.Setenv("APCODE_OTHER_KEY", "other-secret")
	f := newFixture(t, "chat", askAllow(), func(e *agent.Env) {
		e.Key = "my-key"
		e.HideEnv = []string{"APCODE_OTHER_KEY"}
	})
	r := f.ask("hello")
	if r.last.Kind != agent.Done || r.text != "Hi there" {
		t.Fatalf("result %+v", r)
	}
	// The program has its own key and not the key of another profile, and it
	// starts in the folder of the project.
	r = f.ask("env")
	if !strings.Contains(r.text, "key=my-key") || !strings.Contains(r.text, "other= ") || !strings.Contains(r.text, "cwd="+f.root) {
		t.Errorf("environment: %q", r.text)
	}
	r = f.ask("nonsense")
	if !strings.Contains(r.text, "unknown: nonsense") {
		t.Errorf("text %q", r.text)
	}
}

func TestFilesPermissionsAndDiff(t *testing.T) {
	f := newFixture(t, "chat", askAllow(), nil)
	path := filepath.Join(f.root, "a.txt")
	if err := os.WriteFile(path, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// The user allows the permission once, and accepts the change.
	r := f.ask("edit " + path)
	if r.last.Kind != agent.Done {
		t.Fatalf("last %+v", r.last)
	}
	if !strings.Contains(r.text, `read="old\n"`) || !strings.Contains(r.text, "perm=yes-once") || !strings.Contains(r.text, "wrote=yes") || !strings.Contains(r.text, "missing=-32002") {
		t.Errorf("text %q", r.text)
	}
	if data, _ := os.ReadFile(path); string(data) != "new\n" {
		t.Errorf("file %q", data)
	}
	if len(f.host.reviews) != 1 || f.host.reviews[0].Path != "a.txt" || !tools.Changed(f.host.reviews[0].Lines) {
		t.Errorf("reviews %+v", f.host.reviews)
	}
	if len(f.host.requests) != 1 || f.host.requests[0].Kind != tools.AgentPermission || !strings.Contains(f.host.requests[0].Detail, "Edit file") {
		t.Errorf("requests %+v", f.host.requests)
	}
	// The calls of the agent show as blocks, with the change in it.
	last := r.activities[len(r.activities)-1]
	if last.Title != "edit Edit file" || last.State != agent.ToolDone || !strings.Contains(last.Text, "+new") || !strings.Contains(last.Text, "-old") {
		t.Errorf("activity %+v", last)
	}
	if r.activities[0].Call != last.Call {
		t.Error("the updates of one call have different numbers")
	}

	// A rejection of the change leaves the file, and the agent is told.
	f.host.review = false
	os.WriteFile(path, []byte("old\n"), 0o644)
	r = f.ask("edit " + path)
	if !strings.Contains(r.text, "wrote=error") {
		t.Errorf("text %q", r.text)
	}
	if data, _ := os.ReadFile(path); string(data) != "old\n" {
		t.Errorf("file %q", data)
	}

	// A denied permission gets the reject option, and nothing is written.
	f.host.decision = tools.Denied
	r = f.ask("edit " + path)
	if !strings.Contains(r.text, "perm=no") || !strings.Contains(r.text, "wrote=no") {
		t.Errorf("text %q", r.text)
	}
	// For the session, the agent gets "always", and the next one is not asked.
	f.host.decision = tools.Session
	f.host.review = true
	n := len(f.host.requests)
	r = f.ask("edit " + path)
	if !strings.Contains(r.text, "perm=yes-always") {
		t.Errorf("text %q", r.text)
	}
	f.ask("edit " + path)
	if len(f.host.requests) != n+1 {
		t.Errorf("asked again: %d requests", len(f.host.requests)-n)
	}
}

func TestPathsOutsideTheProjectAreRefused(t *testing.T) {
	f := newFixture(t, "chat", askAllow(), nil)
	other := filepath.Join(t.TempDir(), "secret.txt")
	os.WriteFile(other, []byte("secret"), 0o644)
	r := f.ask("edit " + other)
	if !strings.Contains(r.text, `read=""`) || !strings.Contains(r.text, "wrote=") {
		t.Errorf("text %q", r.text)
	}
	if strings.Contains(r.text, "secret") {
		t.Error("a file outside the project was read")
	}
}

func TestTerminal(t *testing.T) {
	skipWithoutShell(t)
	f := newFixture(t, "chat", askAllow(), nil)
	r := f.ask("run")
	if r.last.Kind != agent.Done || !strings.Contains(r.text, `exit=4 output="term-out" status=true`) {
		t.Fatalf("result %+v", r)
	}
	last := r.activities[len(r.activities)-1]
	if last.Title != "$ echo term-out" || last.State != agent.ToolDone {
		t.Errorf("activity %+v", last)
	}

	// With running commands denied, the agent is refused.
	perm := askAllow()
	perm.Run = settings.Deny
	f = newFixture(t, "chat", perm, nil)
	r = f.ask("run")
	if !strings.Contains(r.text, "create failed") {
		t.Errorf("text %q", r.text)
	}
}

func TestLogin(t *testing.T) {
	f := newFixture(t, "auth", askAllow(), nil)
	r := f.ask("hello")
	if r.last.Kind != agent.Done || r.text != "Hi there" {
		t.Fatalf("result %+v", r)
	}
	notes := strings.Join(r.notes, "\n")
	if !strings.Contains(notes, "Logging in with Browser login") || !strings.Contains(notes, "https://example.org/login?code=42") {
		t.Errorf("notes %q", notes)
	}
}

func TestRestartAndGiveUp(t *testing.T) {
	// A program that ends while answering is started again, and the next
	// message goes to the new one.
	f := newFixture(t, "chat", askAllow(), nil)
	r := f.ask("crash")
	if r.last.Kind != agent.Error || !strings.Contains(r.last.Err.Error(), "ended while it was answering") {
		t.Fatalf("result %+v", r)
	}
	f.turn++
	if err := f.b.Send(f.turn, "hello"); err != nil {
		t.Fatal(err)
	}
	r = f.collect(f.turn)
	if r.last.Kind != agent.Done || r.text != "Hi there" {
		t.Errorf("after the restart: %+v", r)
	}

	// A program that never starts is tried three times, and then the agent ends.
	f = newFixture(t, "alwayscrash", askAllow(), nil)
	var notes []string
	timeout := time.After(20 * time.Second)
loop:
	for {
		select {
		case ev, ok := <-f.b.Events():
			if !ok {
				break loop
			}
			if ev.Kind == agent.Info {
				notes = append(notes, ev.Text)
			}
		case <-timeout:
			t.Fatalf("the agent did not give up: %v", notes)
		}
	}
	restarts := 0
	for _, n := range notes {
		if strings.Contains(n, "Starting it again") {
			restarts++
		}
	}
	if restarts != 3 {
		t.Errorf("restarts %d, notes %v", restarts, notes)
	}
	if err := f.b.Send(1, "hello"); err == nil {
		t.Error("a message was taken by an agent that ended")
	}
}

func TestStartErrors(t *testing.T) {
	root := t.TempDir()
	set, _ := tools.New(tools.Config{Root: root, Permissions: askAllow()})
	if _, err := New(settings.Profile{Backend: settings.BackendProcess}, agent.Env{Tools: set, Root: root}); err == nil {
		t.Error("a profile without a command started")
	}
	b, err := New(settings.Profile{Backend: settings.BackendProcess, Command: filepath.Join(root, "no-such-program")}, agent.Env{Tools: set, Root: root})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Stop()
	select {
	case ev := <-b.Events():
		if ev.Kind != agent.Error {
			t.Errorf("event %+v", ev)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no error")
	}
	if _, ok := <-b.Events(); ok {
		t.Error("the events did not close")
	}

	t.Setenv("APCODE_FAKE_ACP", "badversion")
	f := newFixture(t, "badversion", askAllow(), nil)
	f.turn++
	f.b.Send(f.turn, "hello")
	deadline := time.After(10 * time.Second)
	for {
		select {
		case ev := <-f.b.Events():
			if ev.Kind == agent.Info && strings.Contains(ev.Text, "version 7") {
				return
			}
		case <-deadline:
			t.Fatal("the version was not refused")
		}
	}
}

func TestCancelAnswersThePermission(t *testing.T) {
	skipWithoutShell(t)
	f := newFixture(t, "chat", askAllow(), nil)
	path := filepath.Join(f.root, "a.txt")
	os.WriteFile(path, []byte("old\n"), 0o644)
	f.host.hold = make(chan struct{})
	f.host.approving = make(chan struct{}, 1)
	f.turn++
	if err := f.b.Send(f.turn, "edit "+path); err != nil {
		t.Fatal(err)
	}
	<-f.host.approving
	f.b.Cancel()
	// The permission got the outcome that says cancelled, so the agent did not write.
	time.Sleep(200 * time.Millisecond)
	if data, _ := os.ReadFile(path); string(data) != "old\n" {
		t.Errorf("file %q", data)
	}
	// The next message works, once the agent is done with the one cancelled.
	f.host.hold = nil
	f.turn++
	if err := f.b.Send(f.turn, "hello"); err != nil {
		t.Fatal(err)
	}
	var text string
	deadline := time.After(20 * time.Second)
	for done := false; !done; {
		select {
		case ev := <-f.b.Events():
			if ev.Turn == f.turn && ev.Kind == agent.Text {
				text += ev.Text
			}
			if ev.Turn == f.turn && ev.Kind == agent.Done {
				done = true
			}
		case <-deadline:
			t.Fatalf("no answer; text %q", text)
		}
	}
	if text != "Hi there" {
		t.Errorf("text %q", text)
	}
}

func TestCancelHangingTurn(t *testing.T) {
	f := newFixture(t, "chat", askAllow(), nil)
	f.turn++
	f.b.Send(f.turn, "hang")
	for ev := range f.b.Events() {
		if ev.Kind == agent.Text {
			break
		}
	}
	f.b.Cancel()
	r := f.ask("hello")
	if r.last.Kind != agent.Done || !strings.HasSuffix(r.text, "Hi there") {
		t.Errorf("result %+v", r)
	}
}

func TestRPCStrayLinesAndUnknownMethods(t *testing.T) {
	// A line that is not a message is ignored, and a method that is not known
	// gets the error of the protocol.
	f := newFixture(t, "chat", askAllow(), nil)
	f.ask("hello")
	b := f.b.(*backend)
	b.mu.Lock()
	s := b.sess
	b.mu.Unlock()
	if _, err := s.handleRequest("nope/nothing", nil); err == nil {
		t.Error("an unknown method was answered")
	} else if re, ok := err.(*rpcError); !ok || re.Code != codeMethodNotFound {
		t.Errorf("err = %v", err)
	}
	if _, err := s.handleRequest("fs/read_text_file", []byte(`{"path": "relative.txt"}`)); err == nil {
		t.Error("a relative path was accepted")
	}
}

func TestNotesGoWithTheFirstMessage(t *testing.T) {
	f := newFixture(t, "chat", askAllow(), nil)
	if err := os.MkdirAll(filepath.Join(f.root, ".apcode"), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(f.root, ".apcode", "context.md"), []byte("Use tabs.\n"), 0o644)
	r := f.ask("blocks")
	if !strings.Contains(r.text, "blocks=2") || !strings.Contains(r.text, "Use tabs.") {
		t.Errorf("first message: %q", r.text)
	}
	// The next messages of the session do not repeat them.
	r = f.ask("blocks")
	if !strings.Contains(r.text, "blocks=1") {
		t.Errorf("second message: %q", r.text)
	}
}
