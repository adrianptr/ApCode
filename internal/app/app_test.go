package app

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/adrianptr/apcode/internal/files"
	"github.com/adrianptr/apcode/internal/input"
	"github.com/adrianptr/apcode/internal/keymap"
	"github.com/adrianptr/apcode/internal/screen"
	"github.com/adrianptr/apcode/internal/state"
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
	// The tests never start an agent of the machine, and a window asking to
	// deliver a message opens at once.
	a.lookPath = onlyPaths
	a.quiet = 0
	t.Cleanup(a.shutdown)
	for _, root := range roots {
		if err := a.open(root); err != nil {
			// Settings that are not valid are reported, as the program does.
			var soft *problemsError
			if !errors.As(err, &soft) {
				t.Fatal(err)
			}
			a.report(err)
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

// onlyPaths finds only the programs given by their path.
func onlyPaths(program string) (string, error) {
	if !filepath.IsAbs(program) {
		return "", exec.ErrNotFound
	}
	return exec.LookPath(program)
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

func TestOpenAndTabs(t *testing.T) {
	h := start(t)
	h.choose("README.md")
	h.press("enter")
	h.expect("README.md", "  1  readme", "ln 1, col 1  utf-8  lf  markdown")

	h.choose("cmd/tool/main.go")
	h.press("enter")
	h.expect("  4      println()", "  go")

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
	h := start(t)
	path := filepath.Join(h.root, "data.bin")
	if err := os.WriteFile(path, []byte("a\x00b"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.a.refresh()
	h.choose("data.bin")
	h.press("enter")
	h.expect("This is a binary file.")
	h.press("x", "ctrl+s", "ctrl+f", "ctrl+l", "ctrl+w")
	h.expect("Open a file from the explorer.")
}

// open opens a file of the project and returns its document.
func (h *harness) open(rel string) *document {
	h.t.Helper()
	h.choose(rel)
	h.press("enter")
	return h.a.current().document()
}

func (h *harness) read(rel string) string {
	h.t.Helper()
	data, err := os.ReadFile(filepath.Join(h.root, filepath.FromSlash(rel)))
	if err != nil {
		h.t.Fatal(err)
	}
	return string(data)
}

// change writes a file as another program would.
func (h *harness) change(rel, content string) {
	h.t.Helper()
	if err := os.WriteFile(filepath.Join(h.root, filepath.FromSlash(rel)), []byte(content), 0o644); err != nil {
		h.t.Fatal(err)
	}
}

func TestEditAndSave(t *testing.T) {
	h := start(t)
	d := h.open("README.md")

	h.typeText("my ")
	h.expect("README.md*", "my readme")
	if h.read("README.md") != "readme\n" {
		t.Fatal("the file changed without being saved")
	}
	h.press("ctrl+s")
	h.reject("README.md*")
	if h.read("README.md") != "my readme\n" || d.modified() {
		t.Fatalf("saved %q", h.read("README.md"))
	}

	h.press("ctrl+z")
	h.expect("README.md*")
	h.press("ctrl+y")
	h.reject("README.md*")

	// Copy in one file and paste in another.
	h.press("ctrl+a", "ctrl+c")
	h.open("go.mod")
	h.press("ctrl+v")
	h.expect("my readme", "go.mod*")

	h.a.ui.Exec(cmdSaveAll)
	h.draw()
	if h.read("go.mod") != "my readme\nmodule x\n" {
		t.Errorf("go.mod = %q", h.read("go.mod"))
	}
}

func TestCloseAsks(t *testing.T) {
	h := start(t)
	h.open("README.md")
	p := h.a.current()

	// A file without changes closes at once.
	h.press("ctrl+w")
	if len(p.docs) != 0 {
		t.Fatal("the tab did not close")
	}

	h.open("README.md")
	h.typeText("x")
	h.press("ctrl+w")
	h.expect("Unsaved Changes", "Save the changes to README.md?")
	h.press("esc")
	if len(p.docs) != 1 {
		t.Fatal("cancel must keep the tab")
	}
	h.press("ctrl+w", "d")
	if len(p.docs) != 0 || h.read("README.md") != "readme\n" {
		t.Fatal("discard failed")
	}

	h.open("README.md")
	h.typeText("x")
	h.press("ctrl+w", "enter")
	if len(p.docs) != 0 || h.read("README.md") != "xreadme\n" {
		t.Fatalf("save failed: %q", h.read("README.md"))
	}
}

func TestQuitAndCloseProjectAsk(t *testing.T) {
	h := start(t)
	h.open("README.md")
	h.typeText("1")
	h.open("go.mod")
	h.typeText("2")

	// Quitting twice asks only once.
	h.press("ctrl+q", "ctrl+q")
	h.expect("2 files have unsaved changes:", "README.md", "go.mod", "Save All")
	h.press("esc")
	h.reject("Unsaved Changes")

	h.a.closeProject()
	h.draw()
	h.expect("Unsaved Changes")
	h.press("s")
	if len(h.a.projects) != 0 || h.read("README.md") != "1readme\n" || h.read("go.mod") != "2module x\n" {
		t.Fatalf("save all failed:\n%s", h.text())
	}
}

func TestConflict(t *testing.T) {
	h := start(t)
	d := h.open("README.md")

	// Without local changes the new content is read at once.
	h.change("README.md", "from outside\n")
	h.a.refresh()
	h.draw()
	h.expect("from outside")

	h.typeText("mine ")
	h.change("README.md", "changed again\n")
	h.a.refresh()
	h.draw()
	h.expect("mine from outside", "changed on disk")

	// Enter alone cancels.
	h.press("ctrl+s")
	h.expect("File Changed", "Overwrite", "Reload")
	h.press("enter")
	if h.read("README.md") != "changed again\n" || !d.modified() {
		t.Fatal("enter must not overwrite")
	}
	h.press("ctrl+s", "o")
	if h.read("README.md") != "mine from outside\n" || d.modified() || d.conflict {
		t.Fatalf("overwrite failed: %q", h.read("README.md"))
	}

	// The check also happens when the periodic one has not run yet.
	h.typeText("again ")
	h.change("README.md", "third\n")
	h.press("ctrl+s", "r")
	h.expect("third")
	if d.modified() || h.read("README.md") != "third\n" {
		t.Error("reload failed")
	}
}

func TestDeletedWhileOpen(t *testing.T) {
	h := start(t)
	d := h.open("README.md")
	h.typeText("kept ")

	// Deleting from the tree keeps a tab with unsaved changes.
	h.choose("README.md")
	h.press("delete")
	h.expect("Unsaved changes stay open")
	h.press("d")
	h.expect("README.md* (deleted)", "kept readme")
	h.a.ui.Focus(d.handler())
	h.draw()
	h.press("ctrl+s")
	if h.read("README.md") != "kept readme\n" {
		t.Errorf("saved %q", h.read("README.md"))
	}

	// Renaming keeps the changes too.
	h.a.ui.Focus(d.handler())
	h.draw()
	h.typeText("new ")
	h.choose("README.md")
	h.press("r")
	for range len("README.md") {
		h.press("backspace")
	}
	h.typeText("NOTES.md")
	h.press("enter")
	h.expect("NOTES.md*", "kept new readme")
}

func TestAutoSave(t *testing.T) {
	h := start(t)
	h.press("f9", "down", "tab", "tab")
	h.expect("Settings", "All projects", "[ ] Auto Save")
	h.press("space", "o")
	if c, _, err := h.store.Config(); err != nil || !c.Editor.AutoSave {
		t.Fatalf("config = %+v, %v", c, err)
	}

	d := h.open("README.md")
	h.typeText("auto ")
	h.a.autoSave(time.Hour) // Not idle for long enough.
	if h.read("README.md") != "readme\n" {
		t.Fatal("saved while typing")
	}
	h.a.ui.Handle(input.Focus{})
	if h.read("README.md") != "auto readme\n" || d.modified() {
		t.Fatalf("not saved: %q", h.read("README.md"))
	}

	// A change made outside is never overwritten.
	h.typeText("x")
	h.change("README.md", "outside\n")
	h.a.autoSave(0)
	if h.read("README.md") != "outside\n" || !d.conflict {
		t.Fatal("automatic saving overwrote a file")
	}

	// Closing a file in conflict still asks.
	h.press("ctrl+w")
	h.expect("Unsaved Changes")
	h.press("d")

	// A saved file closes without questions, and a deleted one is not
	// created again.
	h.open("go.mod")
	h.typeText("y")
	h.press("ctrl+w")
	h.reject("Unsaved Changes")
	h.open("go.mod")
	h.typeText("z")
	if err := os.Remove(filepath.Join(h.root, "go.mod")); err != nil {
		t.Fatal(err)
	}
	h.a.refresh()
	h.a.autoSave(0)
	if h.exists("go.mod") {
		t.Error("a deleted file was created again")
	}
}

// crash makes drafts as the periodic work does, and forgets the application.
func (h *harness) crash() {
	h.a.syncDrafts(false)
}

func (h *harness) drafts() int {
	h.t.Helper()
	list, err := h.store.Drafts(h.root)
	if err != nil {
		h.t.Fatal(err)
	}
	return len(list)
}

func TestDraftRecovery(t *testing.T) {
	h := start(t)
	h.open("README.md")
	h.typeText("draft ")
	h.crash()
	if h.drafts() != 1 || h.read("README.md") != "readme\n" {
		t.Fatalf("drafts = %d", h.drafts())
	}

	again := newHarness(t, h.store, h.root)
	again.expect("Recover Changes", "README.md has unsaved changes")
	again.press("enter")
	again.expect("README.md*", "draft readme")
	d := again.a.current().document()
	if d.conflict || again.drafts() != 1 {
		t.Fatalf("conflict %t, drafts %d", d.conflict, again.drafts())
	}
	// Undo gives the file on disk, and then no draft is needed.
	again.press("ctrl+z")
	again.a.syncDrafts(false)
	if d.modified() || again.drafts() != 0 {
		t.Fatalf("modified %t, drafts %d", d.modified(), again.drafts())
	}
	again.press("ctrl+y", "ctrl+s")
	if again.read("README.md") != "draft readme\n" || again.drafts() != 0 {
		t.Errorf("saved %q, drafts %d", again.read("README.md"), again.drafts())
	}
}

func TestDraftOfChangedAndDeletedFiles(t *testing.T) {
	h := start(t)
	h.open("README.md")
	h.typeText("one ")
	h.open("go.mod")
	h.typeText("two ")
	h.crash()
	h.change("README.md", "newer\n")
	if err := os.Remove(filepath.Join(h.root, "go.mod")); err != nil {
		t.Fatal(err)
	}

	again := newHarness(t, h.store, h.root)
	// Escape recovers too, so that nothing is lost.
	again.press("esc", "esc")
	again.expect("go.mod* (deleted)", "README.md*")
	for _, d := range again.a.current().docs {
		switch d.rel {
		case "README.md":
			if !d.conflict || d.edit.Text() != "one readme\n" {
				t.Errorf("README.md: conflict %t, text %q", d.conflict, d.edit.Text())
			}
			again.a.save(d, nil)
			again.draw()
			again.expect("File Changed")
			again.press("esc")
		case "go.mod":
			if d.edit.Text() != "two module x\n" {
				t.Errorf("go.mod text %q", d.edit.Text())
			}
			again.a.save(d, nil)
		}
	}
	if again.read("README.md") != "newer\n" || again.read("go.mod") != "two module x\n" {
		t.Error("wrong content on disk")
	}
}

func TestDraftRemoved(t *testing.T) {
	h := start(t)

	// Discarding when closing a tab.
	h.open("README.md")
	h.typeText("x")
	h.crash()
	h.press("ctrl+w", "d")
	if h.drafts() != 0 {
		t.Fatal("the draft of a discarded tab stayed")
	}

	// Discarding when quitting, even if drafts are written once more.
	h.open("README.md")
	h.typeText("x")
	h.crash()
	h.press("ctrl+q", "d")
	h.a.syncDrafts(true)
	if h.drafts() != 0 {
		t.Fatal("the draft of a discarded file stayed")
	}

	// Discarding the offer.
	other := newHarness(t, h.store, h.root)
	other.open("go.mod")
	other.typeText("x")
	other.crash()
	again := newHarness(t, h.store, h.root)
	again.expect("Recover Changes")
	again.press("d")
	again.reject("go.mod*")
	if again.drafts() != 0 {
		t.Error("the discarded draft stayed")
	}
}

func TestFindReplaceAndGoTo(t *testing.T) {
	h := start(t)
	d := h.open("cmd/tool/main.go")

	// The dialog stays open while searching. Enter searches, and alt+enter
	// adds a line to the field.
	h.press("ctrl+f")
	h.typeText("main")
	h.press("enter")
	h.expect("Find and Replace", "Matches: 2", "Match Case", "Whole Word", "Regular Expression")
	if d.edit.Selected() != "main" {
		t.Fatalf("selected %q", d.edit.Selected())
	}
	h.press("enter", "f3", "shift+f3")
	h.typeText("x")
	h.press("alt+enter")
	h.typeText("y")
	if got := h.a.current().find.query.Text(); got != "mainx\ny" {
		t.Errorf("query %q", got)
	}
	h.press("esc")
	h.reject("Find and Replace")

	// The replacement is the field that has the focus.
	h.press("ctrl+r")
	h.expect("Replace", "Previous", "All")
	p := h.a.current()
	p.find.query.Reset("println")
	h.typeText("print")
	p.find.replaceAll()
	h.draw()
	h.expect("Replaced: 1")
	h.press("esc")
	h.expect("print()")

	// A regular expression, with its groups.
	h.press("ctrl+r")
	p.find.query.Reset(`func (\w+)\(\)`)
	p.find.replacement.Reset("func ${1}2()")
	p.find.expression.Checked = true
	p.find.replaceAll()
	h.draw()
	h.expect("Replaced: 1")
	p.find.query.Reset("(")
	p.find.find(false)
	h.draw()
	h.expect("Invalid expression")
	h.press("esc")
	h.expect("func main2()")

	// A whole word, and a match over two lines.
	h.press("ctrl+f")
	p.find.expression.Checked = false
	p.find.wholeWord.Checked = true
	p.find.query.Reset("main")
	p.find.find(false)
	h.draw()
	h.expect("Matches: 1")
	p.find.wholeWord.Checked = false
	p.find.query.Reset("package main\n\nfunc")
	p.find.find(false)
	h.draw()
	if got := d.edit.Selected(); got != "package main\n\nfunc" {
		t.Errorf("selected %q", got)
	}
	h.press("esc")

	h.press("ctrl+l")
	h.typeText("3:6")
	h.press("enter")
	if line, column := d.edit.Position(); line != 3 || column != 6 {
		t.Errorf("position %d:%d", line, column)
	}
	h.press("ctrl+l")
	h.typeText("x")
	h.press("enter")
	h.expect("Write a number")
}

func TestSectionsCycleAndWrap(t *testing.T) {
	h := start(t)
	d := h.open("README.md")
	p := h.a.current()

	// Tab belongs to the editor, and f6 leaves it.
	h.press("tab")
	h.expect("README.md*")
	for _, want := range []any{p.git.files, p.placeholder, p.tree, d.edit} {
		h.press("f6")
		if h.a.ui.Focused() != want {
			t.Fatalf("focus = %T, want %T", h.a.ui.Focused(), want)
		}
	}

	h.press("alt+z")
	if !d.edit.Wrap || !h.a.config.Editor.SoftWrap {
		t.Error("soft wrap was not turned on")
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

func TestTrashDialog(t *testing.T) {
	h := start(t)
	h.a.trashDialog()
	h.draw()
	h.expect("The trash is empty.")
	h.press("enter")

	for _, rel := range []string{"README.md", "go.mod", "docs"} {
		h.choose(rel)
		h.press("delete", "d")
	}
	open := func() {
		h.a.trashDialog()
		h.draw()
		h.expect("Restore", "Delete", "Empty")
	}
	open()
	h.expect("README.md", "go.mod", "docs")

	// Enter restores the selected entry, and the tree shows it.
	list, err := files.List(h.store.Trash())
	if err != nil || len(list) != 3 {
		t.Fatalf("trash = %v, %v", list, err)
	}
	h.press("enter")
	if _, err := os.Lstat(list[0].Origin); err != nil {
		t.Fatal("not restored:", err)
	}
	h.expect(filepath.Base(list[0].Origin))

	// Deleting and emptying ask first, and enter alone cancels.
	open()
	h.press("d")
	h.expect("for good")
	h.press("enter", "esc")
	open()
	h.press("e", "enter", "esc")
	if left, _ := files.List(h.store.Trash()); len(left) != 2 {
		t.Fatalf("left %d", len(left))
	}
	open()
	h.press("d", "d", "esc")
	if left, _ := files.List(h.store.Trash()); len(left) != 1 {
		t.Fatalf("left %d", len(left))
	}
	open()
	h.press("e", "e")
	if left, _ := files.List(h.store.Trash()); len(left) != 0 {
		t.Fatalf("left %d", len(left))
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

	h.a.ui.Focus(p.git.files)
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

	h.a.settingsDialog(0)
	h.draw()
	h.expect("Store the Session in .apcode")
	h.press("tab", "tab", "tab", "space", "o")
	if !h.exists(".apcode/session.json") || !h.exists(".apcode/config.json") {
		t.Fatalf("the session is not in the project:\n%s", h.text())
	}
	h.expect(".apcode/")

	h.a.settingsDialog(0)
	h.draw()
	h.press("tab", "tab", "tab", "space", "o")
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
