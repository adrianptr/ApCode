package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

var ctx = context.Background()

func TestParseStatus(t *testing.T) {
	h := "0000000000000000000000000000000000000000"
	out := "# branch.oid " + h + "\x00# branch.head main\x00# branch.upstream origin/main\x00# branch.ab +2 -3\x00" +
		"1 .M N... 100644 100644 100644 " + h + " " + h + " sub/a b.go\x00" +
		"1 AM N... 000000 100644 100644 " + h + " " + h + " sub/new\x00" +
		"2 R. N... 100644 100644 100644 " + h + " " + h + " R100 sub/to\x00sub/from\x00" +
		"u UU N... 100644 100644 100644 100644 " + h + " " + h + " " + h + " sub/c\x00" +
		"? sub/dir/x\x00? elsewhere\x00"

	info := &Info{Prefix: "sub/"}
	info.parseStatus(out)
	if info.Branch != "main" || info.Upstream != "origin/main" || info.Ahead != 2 || info.Behind != 3 {
		t.Errorf("branch = %+v", info)
	}
	want := []Entry{
		{Path: "sub/a b.go", Worktree: 'M'},
		{Path: "sub/new", Staged: 'A', Worktree: 'M'},
		{Path: "sub/to", From: "sub/from", Staged: 'R'},
		{Path: "sub/c", Worktree: 'U'},
		{Path: "sub/dir/x", Worktree: '?'},
		{Path: "elsewhere", Worktree: '?'},
	}
	if !reflect.DeepEqual(info.Entries, want) {
		t.Errorf("entries = %+v", info.Entries)
	}
	status := map[string]byte{"a b.go": 'M', "new": 'M', "to": 'R', "c": 'U', "dir/x": '?'}
	if got := info.Status(); !reflect.DeepEqual(got, status) {
		t.Errorf("Status = %v", got)
	}
}

// repository creates an empty repository, isolated from the settings of the
// user.
func repository(t *testing.T) string {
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
	dir := t.TempDir()
	command(t, dir, "init", "-q", "-b", "main")
	return dir
}

func command(t *testing.T, dir string, args ...string) {
	t.Helper()
	if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, dir string) *Info {
	t.Helper()
	info, err := Read(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	return info
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestNotRepository(t *testing.T) {
	repository(t)
	if _, err := Read(ctx, t.TempDir()); !errors.Is(err, ErrNotRepository) {
		t.Errorf("Read = %v", err)
	}
}

func TestWorkflow(t *testing.T) {
	dir := repository(t)
	// A name that git would read as a pattern.
	const odd = "è [x]*.txt"
	write(t, dir, "a", "one\n")
	if os.PathSeparator == '/' {
		write(t, dir, odd, "odd\n")
	}

	info := read(t, dir)
	if info.Branch != "main" || len(info.Log) != 0 || info.Entries[0].Worktree != Untracked {
		t.Fatalf("info = %+v", info)
	}
	// Unstaging works before the first commit.
	check(t, Stage(ctx, dir, "a"))
	check(t, Unstage(ctx, dir, "a"))
	if read(t, dir).Entries[0].Worktree != Untracked {
		t.Fatal("a was not unstaged")
	}
	diff, err := Diff(ctx, dir, Entry{Path: "a", Worktree: Untracked}, false)
	check(t, err)
	if !strings.Contains(diff, "+one") {
		t.Errorf("diff of an untracked file = %q", diff)
	}

	for _, e := range read(t, dir).Entries {
		check(t, Stage(ctx, dir, e.Path))
	}
	check(t, Create(ctx, dir, "first\n\nbody"))
	info = read(t, dir)
	if len(info.Entries) != 0 || len(info.Log) != 1 || info.Log[0].Summary != "first" {
		t.Fatalf("after the commit: %+v", info)
	}
	show, err := Show(ctx, dir, info.Log[0].Hash)
	check(t, err)
	if !strings.Contains(show, "body") || !strings.Contains(show, "+one") {
		t.Errorf("show = %q", show)
	}

	write(t, dir, "a", "two\n")
	check(t, Stage(ctx, dir, "a"))
	write(t, dir, "a", "three\n")
	e := read(t, dir).Entries[0]
	if e.Staged != Modified || e.Worktree != Modified {
		t.Fatalf("entry = %+v", e)
	}
	staged, _ := Diff(ctx, dir, e, true)
	worktree, _ := Diff(ctx, dir, e, false)
	if !strings.Contains(staged, "+two") || !strings.Contains(worktree, "+three") {
		t.Errorf("diffs = %q, %q", staged, worktree)
	}
	check(t, Restore(ctx, dir, "a"))
	check(t, Unstage(ctx, dir, "a"))
	if data, _ := os.ReadFile(filepath.Join(dir, "a")); string(data) != "two\n" {
		t.Errorf("a = %q", data)
	}

	if Create(ctx, dir, "nothing") == nil {
		t.Error("a commit with nothing staged must fail")
	}
}

func TestBranchesAndRemote(t *testing.T) {
	dir := repository(t)
	write(t, dir, "a", "a\n")
	command(t, dir, "add", ".")
	command(t, dir, "commit", "-qm", "first")

	remote := t.TempDir()
	command(t, remote, "init", "-q", "--bare")
	if name, err := Remote(ctx, dir); err != nil || name != "" {
		t.Fatalf("Remote = %q, %v", name, err)
	}
	command(t, dir, "remote", "add", "origin", remote)
	command(t, dir, "push", "-qu", "origin", "main")
	command(t, dir, "push", "-q", "origin", "main:other")

	check(t, NewBranch(ctx, dir, "feature"))
	for _, bad := range []string{"-x", "a..b", "a b", ""} {
		if NewBranch(ctx, dir, bad) == nil {
			t.Errorf("branch %q was accepted", bad)
		}
	}
	check(t, Switch(ctx, dir, Branch{Name: "origin/other", Remote: true}))
	info := read(t, dir)
	if info.Branch != "other" || info.Upstream != "origin/other" {
		t.Fatalf("branch %q, upstream %q", info.Branch, info.Upstream)
	}
	check(t, Switch(ctx, dir, Branch{Name: "main"}))
	var names []string
	for _, b := range read(t, dir).Branches {
		names = append(names, b.Name)
	}
	want := []string{"feature", "main", "other", "origin/main", "origin/other"}
	if !reflect.DeepEqual(names, want) {
		t.Errorf("branches = %v", names)
	}

	write(t, dir, "b", "b\n")
	command(t, dir, "add", ".")
	command(t, dir, "commit", "-qm", "local")
	if ahead, behind, err := Divergence(ctx, dir); err != nil || ahead != 1 || behind != 0 {
		t.Errorf("Divergence = %d, %d, %v", ahead, behind, err)
	}
}

func TestStoppedOperations(t *testing.T) {
	for _, operation := range []string{"merge", "rebase"} {
		t.Run(operation, func(t *testing.T) {
			dir := repository(t)
			commit := func(content, message string) {
				write(t, dir, "a", content)
				command(t, dir, "add", "a")
				command(t, dir, "commit", "-qm", message)
			}
			commit("base\n", "base")
			command(t, dir, "switch", "-qc", "side")
			commit("side\n", "side")
			command(t, dir, "switch", "-q", "main")
			commit("main\n", "main")

			stop := func() {
				t.Helper()
				if exec.Command("git", "-C", dir, operation, "side").Run() == nil {
					t.Fatal("git did not stop")
				}
				info := read(t, dir)
				if info.Operation != operation || info.Entries[0].Worktree != Unmerged {
					t.Fatalf("operation %q, %+v", info.Operation, info.Entries)
				}
			}
			over := func() {
				t.Helper()
				if info := read(t, dir); info.Operation != "" || info.Branch != "main" || len(info.Entries) != 0 {
					t.Fatalf("not over: %+v", info)
				}
			}

			stop()
			if Continue(ctx, dir, operation) == nil {
				t.Error("continued with conflicts")
			}
			check(t, Abort(ctx, dir, operation))
			over()

			stop()
			write(t, dir, "a", "solved\n")
			check(t, Stage(ctx, dir, "a"))
			check(t, Continue(ctx, dir, operation))
			over()
		})
	}
	if Continue(ctx, t.TempDir(), "push") == nil || Abort(ctx, t.TempDir(), "") == nil {
		t.Error("an unknown operation was accepted")
	}
}

func TestKeepVersionAndSkip(t *testing.T) {
	// In both operations the work of the branch main is mine, and the side
	// branch is incoming, although git swaps its names in a rebase.
	for _, operation := range []string{"merge", "rebase"} {
		for _, mine := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s mine %t", operation, mine), func(t *testing.T) {
				dir := repository(t)
				commit := func(content, message string) {
					write(t, dir, "a", content)
					command(t, dir, "add", "a")
					command(t, dir, "commit", "-qm", message)
				}
				commit("base\n", "base")
				command(t, dir, "switch", "-qc", "side")
				commit("side\n", "side")
				command(t, dir, "switch", "-q", "main")
				commit("main\n", "main")
				if exec.Command("git", "-C", dir, operation, "side").Run() == nil {
					t.Fatal("git did not stop")
				}

				check(t, Keep(ctx, dir, operation, "a", mine))
				want := "side\n"
				if mine {
					want = "main\n"
				}
				got, err := os.ReadFile(filepath.Join(dir, "a"))
				if err != nil || string(got) != want {
					t.Errorf("a = %q, %v, want %q", got, err, want)
				}
				for _, e := range read(t, dir).Entries {
					if e.Worktree == Unmerged {
						t.Errorf("still in conflict: %+v", e)
					}
				}
			})
		}
	}

	t.Run("deleted", func(t *testing.T) {
		dir := repository(t)
		write(t, dir, "a", "base\n")
		command(t, dir, "add", "a")
		command(t, dir, "commit", "-qm", "base")
		command(t, dir, "switch", "-qc", "side")
		command(t, dir, "rm", "-q", "a")
		command(t, dir, "commit", "-qm", "delete")
		command(t, dir, "switch", "-q", "main")
		write(t, dir, "a", "main\n")
		command(t, dir, "commit", "-qam", "change")
		if exec.Command("git", "-C", dir, "merge", "side").Run() == nil {
			t.Fatal("git did not stop")
		}
		check(t, Keep(ctx, dir, "merge", "a", false))
		if _, err := os.Stat(filepath.Join(dir, "a")); !os.IsNotExist(err) {
			t.Errorf("the file was not deleted: %v", err)
		}
		if info := read(t, dir); info.Entries[0].Staged != 'D' {
			t.Errorf("entries %+v", info.Entries)
		}
	})

	t.Run("skip", func(t *testing.T) {
		dir := repository(t)
		write(t, dir, "a", "base\n")
		command(t, dir, "add", "a")
		command(t, dir, "commit", "-qm", "base")
		command(t, dir, "switch", "-qc", "side")
		write(t, dir, "a", "side\n")
		command(t, dir, "commit", "-qam", "side")
		command(t, dir, "switch", "-q", "main")
		write(t, dir, "a", "main\n")
		command(t, dir, "commit", "-qam", "main")
		if exec.Command("git", "-C", dir, "rebase", "side").Run() == nil {
			t.Fatal("git did not stop")
		}
		check(t, Skip(ctx, dir, "rebase"))
		if info := read(t, dir); info.Operation != "" || len(info.Entries) != 0 {
			t.Errorf("not over: %+v", info)
		}
		if Skip(ctx, dir, "merge") == nil || Skip(ctx, dir, "") == nil || Keep(ctx, dir, "push", "a", true) == nil {
			t.Error("an operation without that step was accepted")
		}
	})
}
