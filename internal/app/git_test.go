package app

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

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

func (h *harness) status() string {
	h.t.Helper()
	return gitIn(h.t, h.root, "status", "--porcelain")
}

func TestGitPanelStageAndCommit(t *testing.T) {
	h := repoHarness(t)
	h.expect("Branch main", "No upstream", "No changes.", "Branches (1)", "* main", "History", "first")

	h.change("README.md", "changed\n")
	h.change("new.txt", "new\n")
	h.a.refresh()
	h.draw()
	h.expect("Changes (1)", "M  README.md", "Untracked (1)", "?  new.txt")

	h.panel()
	h.press("s")
	h.expect("Staged (1)")
	h.press("a")
	h.expect("Staged (2)")
	if got := h.status(); got != "M  README.md\nA  new.txt" {
		t.Fatalf("status = %q", got)
	}
	h.press("u")
	h.expect("Staged (1)")
	h.press("space", "space")

	h.a.gitCommit()
	h.draw()
	h.expect("Write a commit message.")
	h.press("esc")

	p := h.a.current()
	h.a.ui.Focus(p.git.message)
	h.draw()
	h.typeText("second commit")
	h.press("enter")
	h.expect("Committed", "second commit")
	if p.git.message.Text() != "" {
		t.Error("the message stayed")
	}
	if got := gitIn(t, h.root, "log", "-1", "--pretty=%s"); got != "second commit" {
		t.Errorf("last commit = %q", got)
	}
}

func TestGitPanelDiff(t *testing.T) {
	h := repoHarness(t)
	h.change("README.md", "changed\n")
	h.a.refresh()
	h.panel()
	h.press("d")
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
	h.press("ctrl+w", "ctrl+w", "ctrl+w")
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
	h.press("x")
	h.expect("Discard the changes of README.md?")
	h.press("enter")
	if h.read("README.md") != "changed\n" {
		t.Fatal("enter must not discard")
	}
	h.press("x", "d")
	if h.read("README.md") != "readme\n" {
		t.Fatal("not restored")
	}
	h.press("x")
	h.expect("Delete the untracked file new.txt?")
	h.press("d")
	if h.exists("new.txt") || h.status() != "" {
		t.Errorf("status = %q", h.status())
	}
}

func TestGitPanelBranches(t *testing.T) {
	h := repoHarness(t)
	h.panel()
	h.press("b")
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

	h.press("b")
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
	h.press("s", "u", "a", "d", "x", "enter")
	h.a.gitCommit()
	h.draw()
	h.expect("This folder is not a git repository.")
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
