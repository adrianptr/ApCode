package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aptecstudio/apcode/internal/settings"
)

// fakeHost answers the requests as the test says, and records what it was asked.
type fakeHost struct {
	mu        sync.Mutex
	decision  Decision
	review    bool
	answer    Answer
	requests  []Request
	changes   []Change
	activity  []Activity
	changed   []string
	opened    []string
	polls     []Poll
	openError error
	handoffs  []string
	onReview  func() // Runs while a change is being reviewed.
}

func (h *fakeHost) Approve(_ context.Context, r Request) (Decision, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.requests = append(h.requests, r)
	return h.decision, nil
}
func (h *fakeHost) Review(_ context.Context, c Change) (bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.changes = append(h.changes, c)
	if h.onReview != nil {
		h.onReview()
	}
	return h.review, nil
}
func (h *fakeHost) Show(a Activity) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.activity = append(h.activity, a)
}
func (h *fakeHost) Changed(path string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.changed = append(h.changed, path)
}
func (h *fakeHost) Open(rel string) error {
	h.opened = append(h.opened, rel)
	return h.openError
}
func (h *fakeHost) Ask(_ context.Context, p Poll) (Answer, error) {
	h.polls = append(h.polls, p)
	return h.answer, nil
}

func (h *fakeHost) Handoff(_ context.Context, to, task string) (string, error) {
	h.handoffs = append(h.handoffs, to+": "+task)
	return "handed over to " + to, nil
}

func newSet(t *testing.T, perm settings.Permissions) (*Set, *fakeHost, string) {
	t.Helper()
	root := t.TempDir()
	h := &fakeHost{}
	s, err := New(Config{Root: root, Permissions: perm, Host: h})
	if err != nil {
		t.Fatal(err)
	}
	return s, h, s.root
}

// newSetAt makes another set of tools for the same project, as another agent has.
func newSetAt(t *testing.T, root string, perm ...settings.Permissions) (*Set, *fakeHost, string) {
	t.Helper()
	p := permissive()
	if len(perm) > 0 {
		p = perm[0]
	}
	h := &fakeHost{}
	s, err := New(Config{Root: root, Permissions: p, Host: h})
	if err != nil {
		t.Fatal(err)
	}
	return s, h, root
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func use(t *testing.T, s *Set, name string, args map[string]any) (string, error) {
	t.Helper()
	raw, _ := json.Marshal(args)
	return s.Call(context.Background(), name, raw)
}

func permissive() settings.Permissions {
	return settings.Permissions{Read: settings.Allow, Write: settings.Allow, Run: settings.Allow, Outside: settings.Deny}
}

func TestDiff(t *testing.T) {
	lines := Diff("a\nb\nc\nd\ne\nf\ng\nh\n", "a\nb\nC\nd\ne\nf\ng\nh\ni\n")
	got := Unified(lines, 1)
	want := "@@ -2,3 +2,3 @@\n b\n-c\n+C\n d\n@@ -8,1 +8,2 @@\n h\n+i\n"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if Changed(Diff("x\n", "x\n")) {
		t.Error("equal texts differ")
	}
	if got := Unified(Diff("", "new\n"), 3); got != "@@ -1,0 +1,1 @@\n+new\n" {
		t.Errorf("new file: %q", got)
	}
}

func TestReadAndList(t *testing.T) {
	s, _, root := newSet(t, permissive())
	write(t, filepath.Join(root, "a.txt"), "one\ntwo\nthree\n")
	write(t, filepath.Join(root, "sub", "b.txt"), "x")

	out, err := use(t, s, "read_file", map[string]any{"path": "a.txt", "offset": 2, "limit": 1})
	if err != nil || !strings.Contains(out, "2\ttwo") || strings.Contains(out, "three") || !strings.Contains(out, "1 more lines") {
		t.Errorf("read: %q, %v", out, err)
	}
	out, err = use(t, s, "list_dir", map[string]any{})
	if err != nil || out != "a.txt\nsub/" {
		t.Errorf("list: %q, %v", out, err)
	}
	if _, err := use(t, s, "read_file", map[string]any{"path": "missing.txt"}); err == nil {
		t.Error("a missing file was read")
	}
	write(t, filepath.Join(root, "bin"), "a\x00b")
	if _, err := use(t, s, "read_file", map[string]any{"path": "bin"}); err == nil {
		t.Error("a binary file was read")
	}
}

func TestSearch(t *testing.T) {
	s, _, root := newSet(t, permissive())
	write(t, filepath.Join(root, "a.go"), "package a\nfunc Hello() {}\n")
	write(t, filepath.Join(root, "b.txt"), "hello world\n")
	write(t, filepath.Join(root, ".git", "x.go"), "hello\n")
	write(t, filepath.Join(root, "bin.dat"), "hello\x00")

	out, err := use(t, s, "search", map[string]any{"pattern": "hello", "ignore_case": true})
	if err != nil || out != "a.go:2:func Hello() {}\nb.txt:1:hello world" {
		t.Errorf("search: %q, %v", out, err)
	}
	out, _ = use(t, s, "search", map[string]any{"pattern": "hel+o", "regex": true, "glob": "*.txt"})
	if out != "b.txt:1:hello world" {
		t.Errorf("regex: %q", out)
	}
	if out, _ = use(t, s, "search", map[string]any{"pattern": "nothing"}); out != "no matches" {
		t.Errorf("none: %q", out)
	}
	// A pattern with regular expression characters is a text by default.
	write(t, filepath.Join(root, "c.txt"), "a(b\n")
	if out, _ = use(t, s, "search", map[string]any{"pattern": "a(b"}); out != "c.txt:1:a(b" {
		t.Errorf("literal: %q", out)
	}
}

func TestPaths(t *testing.T) {
	s, h, root := newSet(t, permissive())
	outside := t.TempDir()
	write(t, filepath.Join(outside, "secret.txt"), "s")

	// Outside the project, with the permission set to deny.
	for _, p := range []string{"../x", filepath.Join(outside, "secret.txt")} {
		if _, err := use(t, s, "read_file", map[string]any{"path": p}); err == nil {
			t.Errorf("%s was read", p)
		}
	}
	// A link that leaves the project does not get around it.
	if err := os.Symlink(outside, filepath.Join(root, "link")); err == nil {
		if _, err := use(t, s, "read_file", map[string]any{"path": "link/secret.txt"}); err == nil {
			t.Error("a link led out of the project")
		}
	}
	if len(h.requests) != 0 {
		t.Errorf("requests %v", h.requests)
	}

	// With ask, the user decides, and an answer for the session is kept.
	perm := permissive()
	perm.Outside = settings.Ask
	s, h, _ = newSet(t, perm)
	h.decision = Session
	abs := filepath.Join(outside, "secret.txt")
	if out, err := use(t, s, "read_file", map[string]any{"path": abs}); err != nil || !strings.Contains(out, "s") {
		t.Fatalf("read: %q, %v", out, err)
	}
	if _, err := use(t, s, "read_file", map[string]any{"path": abs}); err != nil {
		t.Fatal(err)
	}
	if len(h.requests) != 1 || h.requests[0].Kind != OutsideProject {
		t.Errorf("requests %v", h.requests)
	}
	h.decision = Denied
	write(t, filepath.Join(outside, "sub", "z.txt"), "z")
	if _, err := use(t, s, "read_file", map[string]any{"path": filepath.Join(outside, "sub", "z.txt")}); err != ErrDenied {
		t.Errorf("err = %v", err)
	}
	// An answer with outside allowed does not ask.
	perm.Outside = settings.Allow
	s, h, _ = newSet(t, perm)
	if _, err := use(t, s, "read_file", map[string]any{"path": abs}); err != nil || len(h.requests) != 0 {
		t.Errorf("err %v, requests %v", err, h.requests)
	}
}

func TestWriteAndProtected(t *testing.T) {
	s, h, root := newSet(t, permissive())
	write(t, filepath.Join(root, "a.txt"), "one\r\ntwo\r\n")

	// The file keeps its line endings, and the text can use plain newlines.
	if _, err := use(t, s, "edit_file", map[string]any{"path": "a.txt", "old_text": "one\ntwo", "new_text": "1\ntwo"}); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(root, "a.txt")); string(data) != "1\r\ntwo\r\n" {
		t.Errorf("file %q", data)
	}
	if len(h.changed) != 1 {
		t.Errorf("changed %v", h.changed)
	}
	// An ambiguous text and a missing one are refused.
	write(t, filepath.Join(root, "b.txt"), "x x\n")
	if _, err := use(t, s, "edit_file", map[string]any{"path": "b.txt", "old_text": "x", "new_text": "y"}); err == nil {
		t.Error("an ambiguous edit was done")
	}
	if _, err := use(t, s, "edit_file", map[string]any{"path": "b.txt", "old_text": "x", "new_text": "y", "replace_all": true}); err != nil {
		t.Fatal(err)
	}
	if _, err := use(t, s, "edit_file", map[string]any{"path": "b.txt", "old_text": "zzz", "new_text": "y"}); err == nil {
		t.Error("a missing text was replaced")
	}
	// New files, in new folders, and deletion.
	if _, err := use(t, s, "write_file", map[string]any{"path": "new/dir/c.txt", "content": "c\n"}); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(root, "new", "dir", "c.txt")); string(data) != "c\n" {
		t.Errorf("new file %q", data)
	}
	if _, err := use(t, s, "delete_file", map[string]any{"path": "new/dir/c.txt"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "new", "dir", "c.txt")); err == nil {
		t.Error("the file is still there")
	}
	// The data of git and of ApCode are read only.
	write(t, filepath.Join(root, ".git", "config"), "x")
	write(t, filepath.Join(root, ".apcode", "config.json"), "{}")
	for _, p := range []string{".git/config", ".apcode/config.json", ".git/new"} {
		if _, err := use(t, s, "write_file", map[string]any{"path": p, "content": "y"}); err == nil {
			t.Errorf("%s was written", p)
		}
	}
	if _, err := use(t, s, "read_file", map[string]any{"path": ".git/config"}); err != nil {
		t.Errorf("reading .git: %v", err)
	}
}

func TestReview(t *testing.T) {
	perm := permissive()
	perm.Write = settings.Ask
	s, h, root := newSet(t, perm)
	write(t, filepath.Join(root, "a.txt"), "one\ntwo\n")

	// A rejection leaves the file as it is, and the model hears it.
	h.review = false
	_, err := use(t, s, "edit_file", map[string]any{"path": "a.txt", "old_text": "two", "new_text": "2"})
	if err != ErrDenied {
		t.Errorf("err = %v", err)
	}
	if data, _ := os.ReadFile(filepath.Join(root, "a.txt")); string(data) != "one\ntwo\n" {
		t.Errorf("file %q", data)
	}
	if len(h.changes) != 1 || !Changed(h.changes[0].Lines) || h.changes[0].Path != "a.txt" {
		t.Errorf("changes %+v", h.changes)
	}
	// An acceptance writes it.
	h.review = true
	if _, err := use(t, s, "edit_file", map[string]any{"path": "a.txt", "old_text": "two", "new_text": "2"}); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(root, "a.txt")); string(data) != "one\n2\n" {
		t.Errorf("file %q", data)
	}
	// With writing denied, the tools are not even offered.
	perm.Write = settings.Deny
	s, _, _ = newSet(t, perm)
	for _, spec := range s.Definitions() {
		if spec.Name == "edit_file" || spec.Name == "write_file" || spec.Name == "delete_file" {
			t.Errorf("%s is offered", spec.Name)
		}
	}
	if _, err := use(t, s, "write_file", map[string]any{"path": "x", "content": "y"}); err != ErrNotAllowed {
		t.Errorf("err = %v", err)
	}
}

func shellTest(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the commands of this test are for a Unix shell")
	}
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("no shell")
	}
}

func TestRunCommand(t *testing.T) {
	shellTest(t)
	perm := permissive()
	perm.Run = settings.Ask
	s, h, root := newSet(t, perm)
	t.Setenv("APCODE_TEST_KEY", "secret")
	s.cfg.HideEnv = []string{"APCODE_TEST_KEY"}

	h.decision = Denied
	if _, err := use(t, s, "run_command", map[string]any{"command": "echo no"}); err != ErrDenied {
		t.Errorf("err = %v", err)
	}
	h.decision = Session
	out, err := use(t, s, "run_command", map[string]any{"command": "echo hello; echo key=[$APCODE_TEST_KEY]; pwd; exit 3"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"hello", "key=[]", root, "exit code: 3"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	// A simple command is allowed by its program for the session, and a
	// compound one only as a whole.
	if _, err := use(t, s, "run_command", map[string]any{"command": "echo again"}); err != nil {
		t.Fatal(err)
	}
	n := len(h.requests)
	if _, err := use(t, s, "run_command", map[string]any{"command": "echo other thing"}); err != nil || len(h.requests) != n {
		t.Errorf("a command of an allowed program asked again: %v", h.requests)
	}
	if _, err := use(t, s, "run_command", map[string]any{"command": "echo a && echo b"}); err != nil || len(h.requests) != n+1 {
		t.Errorf("a compound command did not ask: %v", h.requests)
	}
	// The folder is checked as a path.
	write(t, filepath.Join(root, "sub", "f"), "")
	out, err = use(t, s, "run_command", map[string]any{"command": "ls", "dir": "sub"})
	if err != nil || !strings.Contains(out, "f") {
		t.Errorf("ls: %q, %v", out, err)
	}
	// The activity shows the command and the output.
	last := h.activity[len(h.activity)-1]
	if last.State != Done || !strings.HasPrefix(last.Title, "$ ls") || !strings.Contains(last.Text, "f") {
		t.Errorf("activity %+v", last)
	}
}

func TestRunTimeoutAndCancel(t *testing.T) {
	shellTest(t)
	if _, err := exec.LookPath("sleep"); err != nil {
		t.Skip("no sleep")
	}
	s, _, _ := newSet(t, permissive())
	out, err := use(t, s, "run_command", map[string]any{"command": "echo start; sleep 30", "timeout_seconds": 1})
	if err != nil || !strings.Contains(out, "start") || !strings.Contains(out, "stopped after") {
		t.Errorf("timeout: %q, %v", out, err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	raw, _ := json.Marshal(map[string]any{"command": "sleep 30"})
	if _, err := s.Call(ctx, "run_command", raw); err == nil {
		t.Error("a cancelled call ran to the end")
	}
}

func TestOutputIsClean(t *testing.T) {
	got := cleanOutput([]byte("\x1b[31mred\x1b[0m\r\nprogress 10%\rprogress 100%\r\n\x1b]0;title\x07ok\ttab\n"))
	want := "red\nprogress 100%\nok     tab"
	if !strings.HasPrefix(got, "red\nprogress 100%\nok") || strings.Contains(got, "\x1b") || strings.Contains(got, "10%") {
		t.Errorf("got %q, want like %q", got, want)
	}
}

func TestInteraction(t *testing.T) {
	s, h, root := newSet(t, permissive())
	write(t, filepath.Join(root, "a.txt"), "x")
	if _, err := use(t, s, "open_file", map[string]any{"path": "a.txt"}); err != nil || len(h.opened) != 1 || h.opened[0] != "a.txt" {
		t.Errorf("open: %v %v", err, h.opened)
	}
	if _, err := use(t, s, "open_file", map[string]any{"path": "../a.txt"}); err == nil {
		t.Error("a file outside was opened")
	}
	h.answer = Answer{Selected: []string{"red", "blue"}, Other: "and green"}
	out, err := use(t, s, "ask_user", map[string]any{"question": "Color?", "options": []string{"red", "blue"}, "multiple": true})
	if err != nil || out != "the user answered: red; blue; and green" || !h.polls[0].Multiple {
		t.Errorf("ask: %q, %v", out, err)
	}
	h.answer = Answer{Skipped: true}
	if out, _ = use(t, s, "ask_user", map[string]any{"question": "Color?"}); !strings.Contains(out, "skipped") {
		t.Errorf("skip: %q", out)
	}
}

func TestGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	s, _, root := newSet(t, permissive())
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.org", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-q")
	write(t, filepath.Join(root, "a.txt"), "one\n")
	run("add", ".")
	run("commit", "-q", "-m", "first")
	write(t, filepath.Join(root, "a.txt"), "one\ntwo\n")
	write(t, filepath.Join(root, "new.txt"), "n\n")

	out, err := use(t, s, "git_status", nil)
	if err != nil || !strings.Contains(out, " M a.txt") || !strings.Contains(out, "?? new.txt") {
		t.Errorf("status: %q, %v", out, err)
	}
	out, err = use(t, s, "git_diff", map[string]any{"path": "a.txt"})
	if err != nil || !strings.Contains(out, "+two") {
		t.Errorf("diff: %q, %v", out, err)
	}
	out, _ = use(t, s, "git_diff", nil)
	if !strings.Contains(out, "+two") || !strings.Contains(out, "+n") {
		t.Errorf("diff of all: %q", out)
	}
	out, err = use(t, s, "git_log", nil)
	if err != nil || !strings.Contains(out, "first") {
		t.Errorf("log: %q, %v", out, err)
	}
	out, err = use(t, s, "git_log", map[string]any{"path": "a.txt"})
	if err != nil || !strings.Contains(out, "first") {
		t.Errorf("file log: %q, %v", out, err)
	}
}

func TestUnknownAndReadPermission(t *testing.T) {
	perm := permissive()
	perm.Read = settings.Ask
	s, h, root := newSet(t, perm)
	write(t, filepath.Join(root, "a.txt"), "x\n")
	if _, err := use(t, s, "nope", nil); err == nil {
		t.Error("an unknown tool ran")
	}
	h.decision = Session
	use(t, s, "read_file", map[string]any{"path": "a.txt"})
	use(t, s, "list_dir", nil)
	if len(h.requests) != 1 || h.requests[0].Kind != ReadFiles {
		t.Errorf("requests %v", h.requests)
	}
	perm.Read = settings.Deny
	s, _, _ = newSet(t, perm)
	if _, err := use(t, s, "read_file", map[string]any{"path": "a.txt"}); err != ErrNotAllowed {
		t.Errorf("err = %v", err)
	}
}

func TestConflicts(t *testing.T) {
	s, h, root := newSet(t, permissive())
	path := filepath.Join(root, "a.txt")
	write(t, path, "one\ntwo\n")

	// The agent reads the file, and someone else changes it.
	if _, err := use(t, s, "read_file", map[string]any{"path": "a.txt"}); err != nil {
		t.Fatal(err)
	}
	write(t, path, "one\ntwo\nthree\n")
	if _, err := use(t, s, "write_file", map[string]any{"path": "a.txt", "content": "from the old view\n"}); err != ErrChanged {
		t.Errorf("write: %v", err)
	}
	if _, err := use(t, s, "delete_file", map[string]any{"path": "a.txt"}); err != ErrChanged {
		t.Errorf("delete: %v", err)
	}
	if data, _ := os.ReadFile(path); string(data) != "one\ntwo\nthree\n" {
		t.Errorf("file %q", data)
	}
	// An edit works on the text that it reads at that moment.
	if _, err := use(t, s, "edit_file", map[string]any{"path": "a.txt", "old_text": "three", "new_text": "3"}); err != nil {
		t.Errorf("edit: %v", err)
	}
	// After reading again, a whole write is fine; and the agent sees its own write.
	use(t, s, "read_file", map[string]any{"path": "a.txt"})
	if _, err := use(t, s, "write_file", map[string]any{"path": "a.txt", "content": "new\n"}); err != nil {
		t.Errorf("write after reading: %v", err)
	}
	if _, err := use(t, s, "write_file", map[string]any{"path": "a.txt", "content": "newer\n"}); err != nil {
		t.Errorf("a second write: %v", err)
	}

	// Another agent that wrote in between is a change too.
	other, _, _ := newSetAt(t, root)
	use(t, other, "read_file", map[string]any{"path": "a.txt"})
	use(t, s, "edit_file", map[string]any{"path": "a.txt", "old_text": "newer", "new_text": "mine"})
	if _, err := use(t, other, "write_file", map[string]any{"path": "a.txt", "content": "theirs\n"}); err != ErrChanged {
		t.Errorf("the other agent: %v", err)
	}

	// A change during the review is caught after it.
	perm := permissive()
	perm.Write = settings.Ask
	asking, ah, _ := newSetAt(t, root, perm)
	use(t, asking, "read_file", map[string]any{"path": "a.txt"})
	ah.review = true
	ah.onReview = func() { write(t, path, "changed while reviewing\n") }
	if _, err := use(t, asking, "write_file", map[string]any{"path": "a.txt", "content": "x\n"}); err != ErrChanged {
		t.Errorf("during the review: %v", err)
	}
	if data, _ := os.ReadFile(path); string(data) != "changed while reviewing\n" {
		t.Errorf("file %q", data)
	}
	_ = h
}

func TestNotesAndHandoff(t *testing.T) {
	s, h, root := newSet(t, permissive())
	if s.Notes() != "" {
		t.Error("notes from nowhere")
	}
	if out, _ := use(t, s, "read_notes", nil); !strings.Contains(out, "no notes") {
		t.Errorf("read: %q", out)
	}
	if _, err := use(t, s, "write_notes", map[string]any{"content": "# Notes\n\nUse tabs.\n"}); err != nil {
		t.Fatal(err)
	}
	if got := s.Notes(); got != "# Notes\n\nUse tabs." {
		t.Errorf("notes %q", got)
	}
	if out, _ := use(t, s, "read_notes", nil); !strings.Contains(out, "Use tabs.") {
		t.Errorf("read: %q", out)
	}
	if data, _ := os.ReadFile(filepath.Join(root, NotesPath)); !strings.Contains(string(data), "Use tabs.") {
		t.Errorf("file %q", data)
	}
	// A change made by the user is not overwritten from an old view.
	use(t, s, "read_notes", nil)
	if _, err := use(t, s, "write_notes", map[string]any{"content": strings.Repeat("x", maxNotes+1)}); err == nil {
		t.Error("long notes were accepted")
	}
	// Other files of the folder stay read only.
	if _, err := use(t, s, "write_file", map[string]any{"path": ".apcode/other.md", "content": "x"}); err == nil {
		t.Error(".apcode was written by write_file")
	}
	// A folder that is a link is not used.
	linked := t.TempDir()
	set2, _, root2 := newSet(t, permissive())
	os.Symlink(linked, filepath.Join(root2, ".apcode"))
	if _, err := use(t, set2, "write_notes", map[string]any{"content": "x"}); err == nil {
		t.Error("notes were written through a link")
	}
	os.WriteFile(filepath.Join(linked, "context.md"), []byte("leak"), 0o644)
	if set2.Notes() != "" {
		t.Error("notes were read through a link")
	}

	out, err := use(t, s, "handoff", map[string]any{"agent": "reviewer", "task": "check the tabs"})
	if err != nil || out != "handed over to reviewer" || len(h.handoffs) != 1 || h.handoffs[0] != "reviewer: check the tabs" {
		t.Errorf("handoff: %q, %v, %v", out, err, h.handoffs)
	}
	if _, err := use(t, s, "handoff", map[string]any{"agent": "", "task": "x"}); err == nil {
		t.Error("a handoff without an agent")
	}
}

func TestDirectAccess(t *testing.T) {
	perm := permissive()
	perm.Write = settings.Ask
	s, h, root := newSet(t, perm)
	write(t, filepath.Join(root, "a.txt"), "one\ntwo\nthree\nfour\n")
	ctx := context.Background()

	// Reading all, or a part, or nothing at all.
	if got, err := s.ReadText(ctx, "a.txt", 0, 0); err != nil || got != "one\ntwo\nthree\nfour\n" {
		t.Errorf("all: %q, %v", got, err)
	}
	if got, _ := s.ReadText(ctx, filepath.Join(root, "a.txt"), 2, 2); got != "two\nthree\n" {
		t.Errorf("part: %q", got)
	}
	if got, _ := s.ReadText(ctx, "a.txt", 3, 0); got != "three\nfour\n" {
		t.Errorf("from a line: %q", got)
	}
	if got, _ := s.ReadText(ctx, "a.txt", 99, 5); got != "" {
		t.Errorf("past the end: %q", got)
	}
	if _, err := s.ReadText(ctx, "missing.txt", 0, 0); err != ErrNotFound {
		t.Errorf("missing: %v", err)
	}
	if _, err := s.ReadText(ctx, "../outside.txt", 0, 0); err == nil {
		t.Error("outside the project")
	}

	// Writing is reviewed, and a rejection leaves the file.
	h.review = false
	if err := s.WriteText(ctx, "a.txt", "new\n"); err != ErrDenied {
		t.Errorf("rejected write: %v", err)
	}
	h.review = true
	if err := s.WriteText(ctx, "a.txt", "one\ntwo\nthree\nfour\n"); err != nil {
		t.Errorf("a write that changes nothing: %v", err)
	}
	if len(h.changes) != 1 {
		t.Errorf("changes %d: an equal text was reviewed", len(h.changes))
	}
	if err := s.WriteText(ctx, "sub/dir/b.txt", "b\r\nc\n"); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(root, "sub", "dir", "b.txt")); string(data) != "b\nc\n" {
		t.Errorf("new file %q", data)
	}
	if err := s.WriteText(ctx, ".git/config", "x"); err == nil {
		t.Error("the data of git was written")
	}
	// Writing denied.
	perm.Write = settings.Deny
	denied, _, _ := newSetAt(t, root, perm)
	if err := denied.WriteText(ctx, "created.txt", "x"); err != ErrNotAllowed {
		t.Errorf("denied: %v", err)
	}
}

func TestPermissionAndChoose(t *testing.T) {
	s, h, _ := newSet(t, permissive())
	ctx := context.Background()
	h.decision = Session
	if d, err := s.Permission(ctx, "edit a.go", "k1"); err != nil || d != Session {
		t.Errorf("first: %v %v", d, err)
	}
	// The same key is not asked again, and another one is.
	if d, _ := s.Permission(ctx, "edit a.go", "k1"); d != Once || len(h.requests) != 1 {
		t.Errorf("second: %v, %d requests", d, len(h.requests))
	}
	h.decision = Denied
	if d, _ := s.Permission(ctx, "run it", "k2"); d != Denied || h.requests[1].Kind != AgentPermission {
		t.Errorf("other key: %v %+v", d, h.requests)
	}
	bare := &Set{cfg: Config{}, allowed: map[string]bool{}}
	if d, err := bare.Permission(ctx, "x", "k"); d != Denied || err != nil {
		t.Errorf("no host: %v %v", d, err)
	}

	h.answer = Answer{Selected: []string{"b"}}
	if i, ok, err := s.Choose(ctx, "which?", []string{"a", "b", "c"}); err != nil || !ok || i != 1 {
		t.Errorf("choose: %d %t %v", i, ok, err)
	}
	h.answer = Answer{Skipped: true}
	if _, ok, _ := s.Choose(ctx, "which?", []string{"a"}); ok {
		t.Error("a skipped question was answered")
	}
	h.answer = Answer{Selected: []string{"zzz"}}
	if _, ok, _ := s.Choose(ctx, "which?", []string{"a"}); ok {
		t.Error("an unknown option was chosen")
	}
	if _, _, err := bare.Choose(ctx, "q", nil); err == nil {
		t.Error("no one to ask")
	}
}

func TestTerminals(t *testing.T) {
	shellTest(t)
	perm := permissive()
	perm.Run = settings.Ask
	s, h, root := newSet(t, perm)
	ctx := context.Background()

	h.decision = Denied
	if _, err := s.StartTerminal(ctx, "sh", []string{"-c", "true"}, "", 0); err != ErrDenied {
		t.Errorf("denied: %v", err)
	}
	h.decision = Once
	term, err := s.StartTerminal(ctx, "sh", []string{"-c", "echo out-1; echo err-1 >&2; exit 3"}, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	code, err := term.Wait(ctx)
	if err != nil || code != 3 {
		t.Errorf("wait: %d %v", code, err)
	}
	text, truncated, exited, exitCode := term.Output()
	if !strings.Contains(text, "out-1") || !strings.Contains(text, "err-1") || truncated || !exited || exitCode != 3 {
		t.Errorf("output %q truncated %t exited %t code %d", text, truncated, exited, exitCode)
	}
	term.Release()
	term.Release()

	// A command that runs is read while it runs, and can be killed.
	h.decision = Session
	slow, err := s.StartTerminal(ctx, "sh", []string{"-c", "echo started; sleep 30"}, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		text, _, exited, _ := slow.Output()
		if strings.Contains(text, "started") {
			if exited {
				t.Error("exited too soon")
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no output: %q", text)
		}
		time.Sleep(10 * time.Millisecond)
	}
	waitCtx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	if _, err := slow.Wait(waitCtx); err == nil {
		t.Error("waited for a command that runs")
	}
	cancel()
	slow.Kill()
	if _, err := slow.Wait(ctx); err != nil {
		t.Errorf("wait after kill: %v", err)
	}
	slow.Release()

	// The folder is checked like any path, and the output has a limit.
	write(t, filepath.Join(root, "sub", "f"), "")
	in, err := s.StartTerminal(ctx, "ls", nil, "sub", 0)
	if err != nil {
		t.Fatal(err)
	}
	in.Wait(ctx)
	if text, _, _, _ := in.Output(); !strings.Contains(text, "f") {
		t.Errorf("ls: %q", text)
	}
	if _, err := s.StartTerminal(ctx, "ls", nil, "../..", 0); err == nil {
		t.Error("a folder outside the project")
	}
	big, _ := s.StartTerminal(ctx, "sh", []string{"-c", "head -c 5000 /dev/zero | tr '\\0' 'x'"}, "", 100)
	big.Wait(ctx)
	if text, truncated, _, _ := big.Output(); len(text) > 100 || !truncated {
		t.Errorf("limit: %d bytes, truncated %t", len(text), truncated)
	}
	if _, err := s.StartTerminal(ctx, "no-such-program-here", nil, "", 0); err == nil {
		t.Error("a missing program started")
	}
}

func TestSmallPieces(t *testing.T) {
	// Escape sequences of every kind are cleaned.
	got := cleanOutput([]byte("\x1b(0box\x1b)B\x1b]0;title\x1b\\text\x1bPdevice\x07rest\x1b[?25l\x1b7\x1b"))
	if strings.Contains(got, "\x1b") || !strings.Contains(got, "box") || !strings.Contains(got, "text") {
		t.Errorf("cleaned %q", got)
	}
	if got := cleanOutput([]byte("ab\bc\x00\x7f\n")); got != "ac" {
		t.Errorf("backspace %q", got)
	}
	if orDash("") != "(none)" || orDash("main") != "main" || orSpace(0) != ' ' || orSpace('M') != 'M' {
		t.Error("git helpers")
	}
	if !protected(".git/x") || !protected(".apcode") || protected("src/.git") {
		t.Error("protected")
	}
	if prog, args := shell("echo hi"); prog == "" || len(args) != 2 || args[1] != "echo hi" {
		t.Errorf("shell %q %v", prog, args)
	}
	// Notes are cut at their limit without breaking a character.
	s, _, root := newSet(t, permissive())
	write(t, filepath.Join(root, NotesPath), strings.Repeat("é", maxNotes))
	if n := s.Notes(); len(n) > maxNotes || !utf8valid(n) {
		t.Errorf("notes of %d bytes", len(n))
	}
	// The arguments of a call must be JSON.
	if _, err := s.Call(context.Background(), "read_file", []byte("{not json")); err == nil {
		t.Error("bad arguments were accepted")
	}
	if _, err := s.Call(context.Background(), "read_file", nil); err == nil {
		t.Error("missing arguments were accepted")
	}
	// A host that is not there denies what needs the user.
	bare, err := New(Config{Root: root, Permissions: settings.Permissions{Read: settings.Allow, Write: settings.Ask, Run: settings.Ask, Outside: settings.Ask}})
	if err != nil {
		t.Fatal(err)
	}
	for name, args := range map[string]map[string]any{
		"write_file": {"path": "x.txt", "content": "y"}, "run_command": {"command": "echo"}, "open_file": {"path": "a"},
		"ask_user": {"question": "q"}, "handoff": {"agent": "a", "task": "t"},
	} {
		if _, err := use(t, bare, name, args); err == nil {
			t.Errorf("%s worked without a host", name)
		}
	}
	if _, err := New(Config{Root: filepath.Join(root, "missing")}); err == nil {
		t.Error("a missing root")
	}
}

func utf8valid(s string) bool { return strings.ToValidUTF8(s, "") == s }

func TestHunks(t *testing.T) {
	var old, new strings.Builder
	for i := range 40 {
		fmt.Fprintf(&old, "line %d\n", i)
		switch i {
		case 5:
			new.WriteString("line five\n")
		case 30:
			new.WriteString("line 30\nextra\n")
		default:
			fmt.Fprintf(&new, "line %d\n", i)
		}
	}
	got := Hunks(Diff(old.String(), new.String()), 2)
	var text []string
	for _, l := range got {
		text = append(text, string(rune(l.Op))+l.Text)
	}
	joined := strings.Join(text, "|")
	for _, want := range []string{"@@ -4,5 +4,5 @@", "-line 5", "+line five", "@@ -30,4 +30,5 @@", "+extra"} {
		if !strings.Contains(joined, want) {
			t.Errorf("no %q in %s", want, joined)
		}
	}
	// What is far from the changes is left out.
	if strings.Contains(joined, "line 15") || len(got) > 20 {
		t.Errorf("too much: %d lines", len(got))
	}
	if len(Hunks(Diff("a\n", "a\n"), 3)) != 0 {
		t.Error("hunks of nothing")
	}
}
