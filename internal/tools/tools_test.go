package tools

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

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
