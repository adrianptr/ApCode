package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aptecstudio/apcode/internal/input"
	"github.com/aptecstudio/apcode/internal/keymap"
	"github.com/aptecstudio/apcode/internal/screen"
	"github.com/aptecstudio/apcode/internal/state"
)

type harness struct {
	t     *testing.T
	a     *App
	buf   *screen.Buffer
	store state.Store
	root  string
}

// newProjectDir creates a small project.
func newProjectDir(t *testing.T, name string) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), name)
	for path, content := range map[string]string{
		"cmd/tool/main.go": "package main\n\nfunc main() {\n\tprintln()\n}\n",
		"docs/guide.md":    "guide\n",
		"README.md":        "readme\n",
		"go.mod":           "module x\n",
		".git/config":      "",
		".editorconfig":    "root = true\n",
	} {
		full := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// The fake repository must not be read by git.
	if err := os.RemoveAll(filepath.Join(root, ".git", "config")); err != nil {
		t.Fatal(err)
	}
	return root
}

func newHarness(t *testing.T, store state.Store, roots ...string) *harness {
	t.Helper()
	a, err := New(store, nil)
	if err != nil {
		t.Fatal(err)
	}
	a.inline = true
	for _, root := range roots {
		if err := a.open(root); err != nil {
			t.Fatal(err)
		}
	}
	h := &harness{t: t, a: a, buf: screen.NewBuffer(100, 30), store: store}
	if len(roots) > 0 {
		h.root = roots[0]
		a.activate(0)
	}
	h.draw()
	return h
}

func start(t *testing.T) *harness {
	t.Helper()
	return newHarness(t, state.Store{Dir: t.TempDir()}, newProjectDir(t, "demo"))
}

func (h *harness) draw() {
	h.a.ui.Draw(h.buf)
}

func (h *harness) press(keys ...string) {
	h.t.Helper()
	for _, name := range keys {
		k, err := keymap.Parse(name)
		if err != nil {
			h.t.Fatal(err)
		}
		h.a.ui.Handle(k)
		h.draw()
	}
}

func (h *harness) typeText(s string) {
	for _, r := range s {
		h.a.ui.Handle(input.Key{Code: input.KeyRune, Rune: r})
		h.draw()
	}
}

func (h *harness) text() string {
	var b strings.Builder
	w, rows := h.buf.Size()
	for y := range rows {
		for x := range w {
			b.WriteString(h.buf.Cell(x, y).Text)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func (h *harness) expect(want ...string) {
	h.t.Helper()
	for _, s := range want {
		if !strings.Contains(h.text(), s) {
			h.t.Fatalf("%q is not on the screen:\n%s", s, h.text())
		}
	}
}

func (h *harness) reject(unwanted ...string) {
	h.t.Helper()
	for _, s := range unwanted {
		if strings.Contains(h.text(), s) {
			h.t.Fatalf("%q must not be on the screen:\n%s", s, h.text())
		}
	}
}

// choose selects a path in the tree.
func (h *harness) choose(rel string) {
	h.t.Helper()
	p := h.a.current()
	p.tree.reveal(rel)
	h.a.ui.Focus(p.tree)
	h.draw()
	if got := p.tree.selection().rel; got != rel {
		h.t.Fatalf("selected %q, want %q", got, rel)
	}
}

func (h *harness) exists(rel string) bool {
	_, err := os.Lstat(filepath.Join(h.root, filepath.FromSlash(rel)))
	return err == nil
}

func TestLayoutAndTree(t *testing.T) {
	h := start(t)
	h.expect("Projects", "demo", "Explorer", "Editor", "Git", "Agents",
		"▾ demo/", "├─▸ cmd/", "├─▸ docs/", "├── .editorconfig", "└── README.md",
		"Open a file from the explorer.", "f1 help")
	h.reject(".git/", "main.go")

	// Folders are read when they are expanded.
	h.press("down", "right", "right", "right")
	h.expect("│ └─▾ tool/", "│   └── main.go")
	h.press("left")
	h.expect("└─▸ tool/")
	h.press("left", "left")
	h.reject("tool/")
}

func TestPreviewAndTabs(t *testing.T) {
	h := start(t)
	h.choose("README.md")
	h.press("enter")
	h.expect("README.md", "  1  readme", "line 1 of 1")

	h.choose("cmd/tool/main.go")
	h.press("enter")
	h.expect("  4      println()", "line 1 of 5")

	p := h.a.current()
	h.press("alt+left")
	if p.document().rel != "README.md" {
		t.Errorf("active = %q", p.document().rel)
	}
	h.press("ctrl+w")
	if len(p.docs) != 1 || p.document().rel != "cmd/tool/main.go" {
		t.Errorf("docs = %d", len(p.docs))
	}
	h.press("ctrl+w")
	h.expect("Open a file from the explorer.")
}

func TestUnreadableDocuments(t *testing.T) {
	dir := t.TempDir()
	check := func(content, want string) {
		t.Helper()
		path := filepath.Join(dir, "f")
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if d := openDocument("f", path); !strings.Contains(d.message, want) {
			t.Errorf("message = %q, want %q", d.message, want)
		}
	}
	check("a\x00b", "binary")
	check(strings.Repeat("a", maxPreview+1), "too large")
	if d := openDocument("d", dir); !strings.Contains(d.message, "not a regular file") {
		t.Errorf("folder message = %q", d.message)
	}
	if got := display("a\tb\x1b"); got != "a   b�" {
		t.Errorf("display = %q", got)
	}
}

func TestNewRenameMove(t *testing.T) {
	h := start(t)

	h.choose("docs")
	h.press("n")
	h.expect("New File", "demo/docs/")
	h.typeText("new.md")
	h.press("enter")
	if !h.exists("docs/new.md") || h.a.current().document().rel != "docs/new.md" {
		t.Fatalf("the file was not created and opened:\n%s", h.text())
	}

	h.choose("")
	h.press("f")
	h.typeText("../bad")
	h.press("enter")
	h.expect("This is not a valid name.")
	h.press("esc")

	h.press("f")
	h.typeText("lib")
	h.press("enter")
	if !h.exists("lib") {
		t.Fatal("the folder was not created")
	}

	// Renaming a folder moves the tabs of its files.
	h.choose("docs")
	h.press("r")
	for range 4 {
		h.press("backspace")
	}
	h.typeText("manual")
	h.press("enter")
	if !h.exists("manual/new.md") || h.a.current().document().rel != "manual/new.md" {
		t.Fatalf("rename failed:\n%s", h.text())
	}

	// An existing file is never replaced.
	h.choose("go.mod")
	h.press("r")
	for range len("go.mod") {
		h.press("backspace")
	}
	h.typeText("README.md")
	h.press("enter")
	h.expect("already exists")
	h.press("esc")

	// Moving into a folder.
	h.choose("go.mod")
	h.press("m")
	for range len("go.mod") {
		h.press("backspace")
	}
	h.typeText("lib")
	h.press("enter")
	if !h.exists("lib/go.mod") || h.exists("go.mod") {
		t.Fatalf("move failed:\n%s", h.text())
	}

	h.press("m")
	h.press("ctrl+backspace")
	h.typeText("../out")
	h.press("enter")
	h.expect("must stay inside the project")
}

func TestDelete(t *testing.T) {
	h := start(t)

	h.choose("")
	h.press("delete")
	h.expect("Select a file or a folder inside the project.")
	h.press("esc")

	// Enter alone cancels.
	h.choose("README.md")
	h.press("enter")
	h.choose("README.md")
	h.press("delete")
	h.expect("Delete the file README.md?", "[ ] Delete Permanently")
	h.press("enter")
	if !h.exists("README.md") {
		t.Fatal("enter must not delete")
	}

	// To the trash.
	h.press("delete", "d")
	if h.exists("README.md") || len(h.a.current().docs) != 0 {
		t.Fatalf("not deleted:\n%s", h.text())
	}
	trashed, err := filepath.Glob(filepath.Join(h.store.Trash(), "*", "README.md"))
	if err != nil || len(trashed) != 1 {
		t.Fatalf("trash = %v, %v", trashed, err)
	}

	// For ever.
	h.choose("docs")
	h.press("delete")
	h.expect("everything in it")
	h.press("shift+tab", "shift+tab", "space")
	h.expect("[x] Delete Permanently")
	h.press("d")
	if h.exists("docs") {
		t.Fatalf("not deleted:\n%s", h.text())
	}
	if kept, _ := filepath.Glob(filepath.Join(h.store.Trash(), "*", "docs")); len(kept) != 0 {
		t.Errorf("a permanent deletion went to the trash: %v", kept)
	}
}

func TestProjects(t *testing.T) {
	first, second := newProjectDir(t, "alpha"), newProjectDir(t, "beta")
	h := newHarness(t, state.Store{Dir: t.TempDir()}, first)

	h.press("ctrl+o")
	h.typeText(second)
	h.press("enter")
	h.expect("alpha", "beta", "▾ beta/")
	if len(h.a.projects) != 2 {
		t.Fatalf("projects = %d", len(h.a.projects))
	}

	h.press("alt+pgdn")
	h.expect("▾ alpha/")
	h.press("alt+p")
	h.expect("( ) beta", "(*) alpha")
	h.press("esc")

	// A click on the project bar.
	b := h.a.bar.spans[1]
	h.a.ui.Handle(input.Mouse{X: b.X + 1, Y: 1, Button: input.ButtonLeft, Action: input.Press})
	h.draw()
	h.expect("▾ beta/")

	h.press("ctrl+o")
	h.typeText("/does/not/exist")
	h.press("enter")
	h.expect("Open Project", "no such")
	h.press("esc")

	h.a.closeProject()
	h.a.closeProject()
	h.draw()
	h.expect("No project is open.")
	h.press("n", "delete", "ctrl+w", "alt+right", "ctrl+b", "alt+shift+right", "alt+pgdn")
}

func TestSections(t *testing.T) {
	h := start(t)
	p := h.a.current()

	h.press("ctrl+b")
	h.reject("Explorer")
	h.press("ctrl+g", "f8", "f7")
	h.reject("Git ═", "Agents ═", "Projects")
	h.press("ctrl+b", "ctrl+g", "f8", "f7")
	h.expect("Explorer", "Git ═", "Agents ═", "Projects")

	h.choose("")
	h.press("alt+shift+right", "alt+shift+up")
	if p.explorer.Size != explorerWidth+2 || p.agentsPane.Size != agentsHeight+1 {
		t.Errorf("explorer %d, agents %d", p.explorer.Size, p.agentsPane.Size)
	}

	h.a.ui.Focus(p.gitPanel)
	h.draw()
	h.press("alt+shift+right")
	if p.gitPane.Size != gitWidth+2 {
		t.Errorf("git = %d", p.gitPane.Size)
	}
}

func TestSessionRestore(t *testing.T) {
	h := start(t)
	h.choose("cmd/tool/main.go")
	h.press("enter")
	h.choose("README.md")
	h.press("enter", "alt+left", "ctrl+g")
	h.choose("docs")
	h.press("right")
	h.choose("go.mod")
	if err := h.a.saveSessions(); err != nil {
		t.Fatal(err)
	}

	again := newHarness(t, h.store, h.root)
	p := again.a.current()
	again.expect("▾ cmd/", "▾ tool/", "▾ docs/", "guide.md", "main.go", "README.md")
	again.reject("Git ═")
	if len(p.docs) != 2 || p.document().rel != "cmd/tool/main.go" || p.tree.selection().rel != "go.mod" {
		t.Errorf("docs %d, selection %q", len(p.docs), p.tree.selection().rel)
	}
}

func TestProjectSettings(t *testing.T) {
	h := start(t)

	h.a.settingsDialog()
	h.draw()
	h.expect("Store the Session in .apcode")
	h.press("space", "s")
	if !h.exists(".apcode/session.json") || !h.exists(".apcode/config.json") {
		t.Fatalf("the session is not in the project:\n%s", h.text())
	}
	h.expect(".apcode/")

	h.a.settingsDialog()
	h.draw()
	h.press("space", "s")
	if h.exists(".apcode/session.json") {
		t.Error("the session stayed in the project")
	}
}

// TestHostileSession checks that a session cannot reach outside the project.
func TestHostileSession(t *testing.T) {
	root := newProjectDir(t, "demo")
	store := state.Store{Dir: t.TempDir()}
	err := store.SaveSession(root, state.Session{
		Open:     []string{"../../etc/passwd", "/etc/passwd", "README.md"},
		Expanded: []string{"..", "/"},
		Selected: "../x",
		Active:   99,
	})
	if err != nil {
		t.Fatal(err)
	}

	p := newHarness(t, store, root).a.current()
	if len(p.docs) != 1 || p.docs[0].rel != "README.md" || p.tabs.Active != 0 {
		t.Errorf("docs = %d, active %d", len(p.docs), p.tabs.Active)
	}
}

func TestExternalChanges(t *testing.T) {
	h := start(t)
	h.choose("README.md")
	h.press("enter")

	path := filepath.Join(h.root, "README.md")
	if err := os.WriteFile(path, []byte("changed outside\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(h.root, "added.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	h.a.ui.Handle(input.Focus{Gained: true})
	h.draw()
	h.expect("changed outside", "added.txt")

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	h.a.refresh()
	h.draw()
	h.expect("README.md (deleted)", "changed outside")
}

func TestGitLetters(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	root := newProjectDir(t, "repo")
	if err := os.RemoveAll(filepath.Join(root, ".git")); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) {
		t.Helper()
		args = append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git: %v: %s", err, out)
		}
	}
	git("init", "-q")
	git("add", ".")
	git("commit", "-qm", "first")
	for _, rel := range []string{"cmd/tool/main.go", "extra/inner.txt"} {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("new"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	h := newHarness(t, state.Store{Dir: t.TempDir()}, root)
	tree := h.a.current().tree
	for rel, want := range map[string]byte{
		"cmd": 'M', "cmd/tool/main.go": 'M', "extra": '?', "extra/inner.txt": '?', "docs": 0,
	} {
		h.choose(rel)
		if got := tree.letter(tree.selection()); got != want {
			t.Errorf("letter of %s = %q, want %q", rel, got, want)
		}
	}
}

// TestSmallScreens checks that drawing never fails.
func TestSmallScreens(t *testing.T) {
	h := start(t)
	h.choose("README.md")
	h.press("enter")
	for w := 0; w < 90; w += 3 {
		for rows := range 14 {
			h.buf.Resize(w, rows)
			h.draw()
		}
	}
}
