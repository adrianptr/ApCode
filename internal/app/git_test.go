package app

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aptecstudio/apcode/internal/input"
	"github.com/aptecstudio/apcode/internal/state"
)

// repoHarness opens a project that is a repository with one commit and a
// remote, isolated from the settings of the user.
func repoHarness(t *testing.T) *harness {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, who := range []string{"AUTHOR", "COMMITTER"} {
		t.Setenv("GIT_"+who+"_NAME", "test")
		t.Setenv("GIT_"+who+"_EMAIL", "test@example.com")
	}

	root := newProjectDir(t, "repo")
	if err := os.RemoveAll(filepath.Join(root, ".git")); err != nil {
		t.Fatal(err)
	}
	remote := t.TempDir()
	gitIn(t, remote, "init", "-q", "--bare", "-b", "main")
	gitIn(t, root, "init", "-q", "-b", "main")
	gitIn(t, root, "add", ".")
	gitIn(t, root, "commit", "-qm", "first")
	gitIn(t, root, "remote", "add", "origin", remote)

	h := newHarness(t, state.Store{Dir: t.TempDir()}, root)
	h.a.output = io.Discard
	h.buf.Resize(110, 36)
	h.a.refresh()
	h.draw()
	return h
}

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// panel focuses the list of changes.
func (h *harness) panel() {
	h.a.ui.Focus(h.a.current().git.files)
	h.draw()
}

// file opens the menu of the selected file and runs the item whose letter is
// given.
func (h *harness) file(letter string) {
	h.t.Helper()
	h.press("enter", letter)
}

// operation opens the Operations menu and runs the item whose letter is given.
func (h *harness) operation(letter string) {
	h.t.Helper()
	h.a.ui.Focus(h.a.current().git.ops)
	h.draw()
	h.press("enter", letter)
}

func (h *harness) status() string {
	h.t.Helper()
	return gitIn(h.t, h.root, "status", "--porcelain")
}

func TestGitPanelStageAndCommit(t *testing.T) {
	h := repoHarness(t)
	h.expect("Branch main", "No upstream", "No changes.", "Branches (1)", "* main", "History", "first")
	h.reject("Message")

	h.change("README.md", "changed\n")
	h.change("new.txt", "new\n")
	h.a.refresh()
	h.draw()
	h.expect("Changes (1)", "M  README.md", "Untracked (1)", "?  new.txt")

	// Enter on a file opens its menu.
	h.panel()
	h.press("enter")
	h.expect("Stage", "Diff", "Discard", "Open", "Copy Path", "Show History")
	h.reject("Unstage")
	h.press("s")
	h.expect("Staged (1)")
	h.operation("s")
	h.expect("Staged (2)")
	if got := h.status(); got != "M  README.md\nA  new.txt" {
		t.Fatalf("status = %q", got)
	}
	h.panel()
	h.press("enter")
	h.expect("Unstage")
	h.reject("Discard")
	h.press("u")
	h.expect("Staged (1)")

	// The message is written in a tab, and a dialog confirms.
	h.operation("c")
	p := h.a.current()
	h.expect("Commit message", "# Changes to be committed:", "M  README.md")
	h.typeText("second commit")
	h.press("enter", "enter")
	h.typeText("with a body")
	h.press("ctrl+s", "ctrl+w")
	h.expect("second commit", "with a body", "<Commit>", "< Edit >")
	h.reject("Changes to be committed")

	// Editing goes back to the same text.
	h.press("e")
	h.expect("Commit message", "second commit", "# Changes to be committed:")
	h.press("ctrl+w")
	h.press("enter")
	h.expect("Committed", "second commit")
	if p.git.note != "Committed" {
		t.Errorf("note = %q", p.git.note)
	}
	if got := gitIn(t, h.root, "log", "-1", "--pretty=%B"); got != "second commit\n\nwith a body" {
		t.Errorf("last commit = %q", got)
	}
	if len(p.docs) != 0 {
		t.Errorf("docs = %d", len(p.docs))
	}

	// An empty message cancels, and so does a tab closed with no changes.
	h.panel()
	h.press("enter", "s")
	h.operation("c")
	h.expect("Commit message")
	h.press("ctrl+w")
	h.reject("<Commit>")
	if p.git.note != "Commit cancelled" {
		t.Errorf("note = %q", p.git.note)
	}
	if got := gitIn(t, h.root, "log", "--oneline"); strings.Count(got, "\n") != 1 {
		t.Errorf("log = %q", got)
	}

	// With nothing staged there is nothing to write.
	h.panel()
	h.press("enter", "u")
	h.a.gitCommit()
	h.draw()
	h.expect("Nothing is staged.")
	h.press("esc")
}

func TestGitPanelDiff(t *testing.T) {
	h := repoHarness(t)
	h.change("README.md", "changed\n")
	h.a.refresh()
	h.panel()
	h.file("d")
	p := h.a.current()
	d := p.document()
	h.expect("README.md (diff)", "-readme", "+changed", "read only")

	h.typeText("zzz")
	h.press("ctrl+x", "ctrl+s")
	if d.modified() || strings.Contains(d.edit.Text(), "zzz") {
		t.Fatal("a diff must not change")
	}

	// The tab follows the file.
	h.change("README.md", "again\n")
	h.a.refresh()
	h.draw()
	h.expect("+again")

	// The history of the file.
	h.panel()
	h.file("h")
	h.expect("README.md (history)", "first")

	// A commit from the history.
	h.a.ui.Focus(p.git.refs)
	h.draw()
	h.press("end", "enter")
	h.expect("first")
	if !strings.Contains(p.document().edit.Text(), "+module x") {
		t.Errorf("show = %q", p.document().edit.Text())
	}

	// Differences are not part of the session.
	h.open("go.mod")
	s := p.session()
	if len(s.Open) != 1 || s.Open[0] != "go.mod" || s.Active != 0 {
		t.Errorf("session = %+v", s)
	}
	h.a.ui.Focus(p.document().handler())
	h.draw()
	h.press("ctrl+w", "ctrl+w", "ctrl+w", "ctrl+w")
	if len(p.docs) != 0 {
		t.Errorf("docs = %d", len(p.docs))
	}
}

func TestGitPanelDiscard(t *testing.T) {
	h := repoHarness(t)
	h.change("README.md", "changed\n")
	h.change("new.txt", "new\n")
	h.a.refresh()
	h.panel()

	// Enter alone cancels.
	h.file("i")
	h.expect("Discard the changes of README.md?")
	h.press("enter")
	if h.read("README.md") != "changed\n" {
		t.Fatal("enter must not discard")
	}
	h.panel()
	h.file("i")
	h.press("d")
	if h.read("README.md") != "readme\n" {
		t.Fatal("not restored")
	}
	h.panel()
	h.file("i")
	h.expect("Delete the untracked file new.txt?")
	h.press("d")
	if h.exists("new.txt") || h.status() != "" {
		t.Errorf("status = %q", h.status())
	}
}

func TestGitPanelBranches(t *testing.T) {
	h := repoHarness(t)
	h.panel()
	h.operation("n")
	h.typeText("feature")
	h.press("enter")
	h.expect("Branch feature", "Branches (2)")

	p := h.a.current()
	h.a.ui.Focus(p.git.refs)
	h.draw()
	h.press("home", "down", "enter")
	h.expect("Switch to main?")
	h.press("enter")
	h.expect("Branch main")

	h.operation("n")
	h.typeText("a..b")
	h.press("enter")
	h.expect("not a valid branch name")
}

func TestGitPushAndPull(t *testing.T) {
	h := repoHarness(t)

	h.a.gitPull()
	h.draw()
	h.expect("does not follow")
	h.press("esc")

	h.a.gitPush()
	h.draw()
	h.expect("Push main to origin and follow it there?")
	h.press("enter")
	h.expect("origin/main", "0 to push, 0 to pull")

	// Another clone moves the remote.
	other := filepath.Join(t.TempDir(), "other")
	gitIn(t, h.root, "clone", "-q", gitIn(t, h.root, "remote", "get-url", "origin"), other)
	push := func(name string) {
		if err := os.WriteFile(filepath.Join(other, name), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
		gitIn(t, other, "add", ".")
		gitIn(t, other, "commit", "-qm", name)
		gitIn(t, other, "push", "-q")
	}

	push("one")
	h.a.gitPull()
	h.draw()
	if !h.exists("one") {
		t.Fatalf("not pulled:\n%s", h.text())
	}
	h.expect("Pulled")

	// Both sides have new commits.
	push("two")
	h.change("mine", "mine")
	gitIn(t, h.root, "add", "mine")
	gitIn(t, h.root, "commit", "-qm", "mine")
	h.a.refresh()
	h.a.gitPull()
	h.draw()
	h.expect("<Merge >", "<Rebase>", "The local and the remote branch")
	h.press("enter")
	if h.exists("two") {
		t.Fatal("enter must not join the branches")
	}
	h.a.gitPull()
	h.draw()
	h.press("r")
	if !h.exists("two") || gitIn(t, h.root, "log", "-1", "--pretty=%s") != "mine" {
		t.Fatalf("not rebased:\n%s", h.text())
	}
	h.expect("1 to push, 0 to pull")
}

func TestGitPanelWithoutRepository(t *testing.T) {
	h := start(t)
	if err := os.RemoveAll(filepath.Join(h.root, ".git")); err != nil {
		t.Fatal(err)
	}
	h.a.refresh()
	h.draw()
	h.expect("not a git")
	h.panel()
	h.press("enter", "esc")
	h.a.gitCommit()
	h.draw()
	h.expect("This folder is not a git repository.")
}

// TestGitPanelStandardTerminal checks that the panel and its button fit in the
// usual size of a terminal.
func TestGitPanelStandardTerminal(t *testing.T) {
	h := repoHarness(t)
	h.change("README.md", "changed\n")
	h.a.refresh()
	for _, rows := range []int{24, 30, 40} {
		h.buf.Resize(80, rows)
		h.draw()
		h.expect("Branch main", "Changes (1)", "<Operations>", "Branches (1)")
	}
}

// TestGitPanelSizes checks that drawing never fails.
func TestGitPanelSizes(t *testing.T) {
	h := repoHarness(t)
	h.change("README.md", "changed\n")
	h.a.refresh()
	for w := 20; w < 120; w += 7 {
		for rows := 4; rows < 30; rows += 3 {
			h.buf.Resize(w, rows)
			h.draw()
		}
	}
}

func TestGitPanelStoppedMerge(t *testing.T) {
	h := repoHarness(t)
	gitIn(t, h.root, "switch", "-qc", "side")
	h.change("README.md", "side\n")
	gitIn(t, h.root, "commit", "-qam", "side")
	gitIn(t, h.root, "switch", "-q", "main")
	h.change("README.md", "main\n")
	gitIn(t, h.root, "commit", "-qam", "main")
	merge := func() {
		t.Helper()
		if exec.Command("git", "-C", h.root, "merge", "side").Run() == nil {
			t.Fatal("the merge did not stop")
		}
		h.a.refresh()
		h.draw()
	}

	merge()
	h.expect("The merge is stopped.", "Operations", "U  README.md")
	h.a.ui.Focus(h.a.current().git.ops)
	h.draw()
	h.press("enter")
	h.expect("Continue", "Abort", "Skip", "Commit")
	h.press("esc")

	h.a.gitContinue()
	h.draw()
	h.expect("Error")
	h.press("esc")

	// Enter alone does not abort.
	h.a.gitAbort()
	h.draw()
	h.press("enter")
	h.expect("The merge is stopped.")
	h.a.gitAbort()
	h.draw()
	h.press("a")
	h.expect("Aborted", "No changes.")
	h.reject("The merge is stopped.")

	merge()
	h.change("README.md", "both\n")
	h.panel()
	h.file("s")
	h.a.gitContinue()
	h.draw()
	h.expect("Continued")
	if got := gitIn(t, h.root, "log", "-1", "--pretty=%P"); !strings.Contains(got, " ") {
		t.Errorf("not a merge commit: %q", got)
	}
}

func TestGitPanelDetail(t *testing.T) {
	h := repoHarness(t)
	name := "a-very-long-name-that-does-not-fit-in-the-panel.txt"
	h.change(name, "x")
	h.a.refresh()
	h.panel()
	h.expect("...")
	if !strings.Contains(h.text(), name) {
		t.Errorf("the whole name is not in the status bar:\n%s", h.text())
	}
}

func TestGitMissing(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	h := start(t)
	h.a.refresh()
	h.draw()
	h.expect("Git is not installed.", "README.md")

	h.open("README.md")
	h.typeText("x")
	h.press("ctrl+s")
	if h.read("README.md") != "xreadme\n" {
		t.Error("the file was not saved")
	}
	h.panel()
	h.press("s", "u", "a", "d", "x", "b", "space", "enter")
	h.a.gitCommit()
	h.draw()
	h.expect("Error", "Git is not installed.")
}

func TestGitPanelConflictChoices(t *testing.T) {
	h := repoHarness(t)
	gitIn(t, h.root, "switch", "-qc", "side")
	h.change("README.md", "side\n")
	gitIn(t, h.root, "commit", "-qam", "side")
	gitIn(t, h.root, "switch", "-q", "main")
	h.change("README.md", "main\n")
	gitIn(t, h.root, "commit", "-qam", "main")
	stop := func(operation string) {
		t.Helper()
		if exec.Command("git", "-C", h.root, operation, "side").Run() == nil {
			t.Fatalf("the %s did not stop", operation)
		}
		h.a.refresh()
		h.panel()
	}

	// The menu of a conflicted file keeps one of its versions, after saying
	// where they come from.
	stop("merge")
	h.press("enter")
	h.expect("Keep Mine", "Keep Incoming", "Stage", "Open")
	h.press("e")
	h.expect("Resolve Conflict", "Keep the incoming version of README.md?",
		"Incoming: the branch being merged.")
	h.press("enter")
	h.draw()
	if p := h.a.current(); p.git.note != "Kept the incoming version" {
		t.Errorf("note = %q", p.git.note)
	}
	if got := h.status(); !strings.HasPrefix(got, "M  README.md") {
		t.Errorf("status %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(h.root, "README.md")); string(got) != "side\n" {
		t.Errorf("README.md = %q", got)
	}
	h.a.gitAbort()
	h.draw()
	h.press("a")

	// A merge has nothing to skip. A rebase can be skipped, after asking.
	stop("rebase")
	h.operation("k")
	h.expect("Skip this step of the rebase?")
	h.press("s")
	h.draw()
	if p := h.a.current(); p.git.note != "Skipped" {
		t.Errorf("note = %q", p.git.note)
	}
	if got := h.status(); got != "" {
		t.Errorf("status %q", got)
	}
}

func TestGitPanelRightClick(t *testing.T) {
	h := repoHarness(t)
	h.change("README.md", "changed\n")
	h.a.refresh()
	h.draw()

	// A right click selects the file and opens its menu where it was.
	x, y := h.a.current().git.files.x, h.a.current().git.files.y
	h.a.ui.Handle(input.Mouse{X: x + 6, Y: y + 1, Button: input.ButtonRight, Action: input.Press})
	h.draw()
	h.expect("Stage", "Copy Path", "Show History")
	h.press("esc")
	h.reject("Copy Path")
}
