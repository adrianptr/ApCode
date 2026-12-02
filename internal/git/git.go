// Package git reads and changes a repository through the installed git
// executable.
package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/aptecstudio/apcode/internal/i18n"
)

// The letters of the state of a file.
const (
	Modified  = 'M'
	Added     = 'A'
	Deleted   = 'D'
	Renamed   = 'R'
	Unmerged  = 'U'
	Untracked = '?'
)

// The reasons why there is nothing to read.
var (
	ErrMissing       = i18n.Err("git.missing")
	ErrNotRepository = i18n.Err("git.not_repository")
)

const (
	// maxEntries limits the files, and maxLog the commits, that are listed.
	maxEntries = 2000
	maxLog     = 50
	maxDiff    = 4 << 20
)

// Entry is a changed file. Its path is relative to the root of the
// repository, with forward slashes.
type Entry struct {
	Path string
	From string // The previous path of a renamed file.
	// Staged and Worktree are the letters of the changes in the index and in
	// the working tree, or zero.
	Staged   byte
	Worktree byte
}

// Commit is an entry of the history.
type Commit struct {
	Hash    string
	Summary string
}

// Branch is a local or a remote branch.
type Branch struct {
	Name    string
	Remote  bool
	Current bool
}

// Info is the state of a repository.
type Info struct {
	Root   string // The folder of the repository.
	Prefix string // The folder asked for, inside the repository.

	Branch   string // Empty when no branch is checked out.
	Upstream string
	Ahead    int
	Behind   int

	// Operation is the command that stopped before finishing, such as
	// "merge" or "rebase", or empty.
	Operation string

	Entries  []Entry
	Log      []Commit
	Branches []Branch
}

// arguments puts before a command the options used for every one. The file
// system monitor is turned off, because a repository could use it to run any
// program, and paths are never read as patterns.
func arguments(dir string, args ...string) []string {
	return append([]string{"-c", "core.fsmonitor=false", "--literal-pathspecs", "-C", dir}, args...)
}

// output runs git without a terminal and returns what it writes. The error
// holds the message of git. No optional lock is taken, to not disturb the
// user's own git commands.
func output(ctx context.Context, dir, input string, args ...string) (string, error) {
	return outputEnv(ctx, nil, dir, input, args...)
}

// outputEnv is output with more variables in the environment.
func outputEnv(ctx context.Context, env []string, dir, input string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", arguments(dir, args...)...)
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0", "GIT_EDITOR=true")
	cmd.Env = append(cmd.Env, env...)
	if input != "" {
		cmd.Stdin = strings.NewReader(input)
	}
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if errors.Is(err, exec.ErrNotFound) {
		return "", ErrMissing
	}
	if err != nil {
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			message = strings.TrimSpace(stdout.String())
		}
		if message == "" {
			message = err.Error()
		}
		err = &Error{Command: args[0], Message: message, Err: err}
	}
	return stdout.String(), err
}

// Error is a failure reported by git.
type Error struct {
	Command string
	Message string
	Err     error
}

func (e *Error) Error() string {
	return fmt.Sprintf("git %s: %s", e.Command, e.Message)
}

// Unwrap returns the error of the process.
func (e *Error) Unwrap() error {
	return e.Err
}

// Interactive returns a command that uses the terminal of the program, so
// that git and the programs it starts can ask for passwords.
func Interactive(ctx context.Context, dir string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", arguments(dir, args...)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd
}

// Read returns the state of the repository that holds dir, with the usual
// number of commits of its history.
func Read(ctx context.Context, dir string) (*Info, error) {
	return ReadHistory(ctx, dir, maxLog)
}

// ReadHistory is like Read, with the given number of commits of the history.
func ReadHistory(ctx context.Context, dir string, history int) (*Info, error) {
	// The message is read, so it must not be translated.
	out, err := outputEnv(ctx, []string{"LC_ALL=C"}, dir, "", "rev-parse", "--show-toplevel", "--show-prefix")
	if err != nil {
		var failure *Error
		if errors.As(err, &failure) && strings.Contains(failure.Message, "not a git repository") {
			return nil, ErrNotRepository
		}
		return nil, err
	}
	lines := strings.Split(out, "\n")
	if len(lines) < 2 {
		return nil, ErrNotRepository
	}
	info := &Info{Root: strings.TrimRight(lines[0], "\r"), Prefix: strings.TrimRight(lines[1], "\r")}

	out, err = output(ctx, info.Root, "", "status", "--porcelain=v2", "-z", "--branch", "--untracked-files=all")
	if err != nil {
		return nil, err
	}
	info.parseStatus(out)
	if info.Operation, err = operation(ctx, info.Root); err != nil {
		return nil, err
	}

	// A repository with no commit has no history.
	if out, err := output(ctx, info.Root, "", "log", "-n", strconv.Itoa(max(history, 1)), "--no-show-signature",
		"--pretty=format:%h%x00%s"); err == nil {
		for _, line := range strings.Split(out, "\n") {
			if hash, summary, ok := strings.Cut(line, "\x00"); ok {
				info.Log = append(info.Log, Commit{hash, summary})
			}
		}
	}

	out, err = output(ctx, info.Root, "", "for-each-ref", "--format=%(refname)%00%(HEAD)",
		"refs/heads", "refs/remotes")
	if err != nil {
		return nil, err
	}
	info.parseBranches(out)
	return info, nil
}

// operation finds the command that is waiting to be continued or aborted.
func operation(ctx context.Context, root string) (string, error) {
	out, err := output(ctx, root, "", "rev-parse", "--absolute-git-dir")
	if err != nil {
		return "", err
	}
	dir := strings.TrimRight(out, "\r\n")
	for _, mark := range []struct{ file, name string }{
		{"rebase-merge", "rebase"},
		{"rebase-apply", "rebase"},
		{"MERGE_HEAD", "merge"},
		{"CHERRY_PICK_HEAD", "cherry-pick"},
		{"REVERT_HEAD", "revert"},
	} {
		if _, err := os.Stat(filepath.Join(dir, mark.file)); err == nil {
			return mark.name, nil
		}
	}
	return "", nil
}

// operations are the commands that can be continued or aborted.
var operations = map[string]bool{"merge": true, "rebase": true, "cherry-pick": true, "revert": true}

// Continue goes on with a stopped operation, after its conflicts are solved
// and staged.
func Continue(ctx context.Context, root, operation string) error {
	if !operations[operation] {
		return errors.New(i18n.T("git.nothing_to_continue"))
	}
	return run(ctx, root, operation, "--continue")
}

// Abort gives up a stopped operation and goes back to how things were before.
func Abort(ctx context.Context, root, operation string) error {
	if !operations[operation] {
		return errors.New(i18n.T("git.nothing_to_abort"))
	}
	return run(ctx, root, operation, "--abort")
}

// Skip leaves out the step that stopped a rebase, a cherry-pick or a revert.
// A merge has no step to leave out.
func Skip(ctx context.Context, root, operation string) error {
	if !operations[operation] || operation == "merge" {
		return errors.New(i18n.T("git.nothing_to_skip"))
	}
	return run(ctx, root, operation, "--skip")
}

// Keep solves a conflicted file with one of its two versions and stages it.
// Mine is the work of the person who stopped the operation, and the other one
// comes from outside. In a rebase, the commits being applied are mine and the
// branch they are applied onto is the other one, the opposite of the names
// that git uses. A version in which the file does not exist deletes it.
func Keep(ctx context.Context, root, operation, path string, mine bool) error {
	if !operations[operation] {
		return errors.New(i18n.T("git.nothing_to_solve"))
	}
	side, stage := "--ours", "2"
	if mine == (operation == "rebase") {
		side, stage = "--theirs", "3"
	}
	// The index holds a version of the file for each side that has it.
	out, err := output(ctx, root, "", "ls-files", "-u", "--", path)
	if err != nil {
		return err
	}
	has := false
	for _, line := range strings.Split(out, "\n") {
		if fields := strings.Fields(line); len(fields) >= 3 && fields[2] == stage {
			has = true
		}
	}
	if !has {
		return run(ctx, root, "rm", "-q", "--", path)
	}
	if err := run(ctx, root, "checkout", side, "--", path); err != nil {
		return err
	}
	return Stage(ctx, root, path)
}

// parseStatus reads the output of "status --porcelain=v2 -z --branch".
func (info *Info) parseStatus(out string) {
	records := strings.Split(out, "\x00")
	for i := 0; i < len(records); i++ {
		record := records[i]
		if len(record) < 3 {
			continue
		}

		if header, ok := strings.CutPrefix(record, "# branch."); ok {
			name, value, _ := strings.Cut(header, " ")
			switch name {
			case "head":
				if value != "(detached)" {
					info.Branch = value
				}
			case "upstream":
				info.Upstream = value
			case "ab":
				fmt.Sscanf(value, "+%d -%d", &info.Ahead, &info.Behind)
			}
			continue
		}

		// The number of fields before the path, by kind of record.
		var fields int
		var from string
		switch record[0] {
		case '1':
			fields = 8
		case '2':
			fields = 9
			if i+1 < len(records) {
				i++ // The next record is the previous path.
				from = records[i]
			}
		case 'u':
			fields = 10
		case '?':
			fields = 1
		default:
			continue
		}
		parts := strings.SplitN(record, " ", fields+1)
		if len(parts) <= fields || len(info.Entries) >= maxEntries {
			continue
		}

		e := Entry{Path: parts[fields], From: from}
		switch record[0] {
		case '?':
			e.Worktree = Untracked
		case 'u':
			e.Worktree = Unmerged
		default:
			letter := func(c byte) byte {
				if c == '.' {
					return 0
				}
				return c
			}
			e.Staged, e.Worktree = letter(parts[1][0]), letter(parts[1][1])
		}
		info.Entries = append(info.Entries, e)
	}
}

func (info *Info) parseBranches(out string) {
	for _, line := range strings.Split(out, "\n") {
		ref, head, ok := strings.Cut(strings.TrimRight(line, "\r"), "\x00")
		if !ok {
			continue
		}
		if name, ok := strings.CutPrefix(ref, "refs/heads/"); ok {
			info.Branches = append(info.Branches, Branch{Name: name, Current: head == "*"})
		} else if name, ok := strings.CutPrefix(ref, "refs/remotes/"); ok && !strings.HasSuffix(name, "/HEAD") {
			info.Branches = append(info.Branches, Branch{Name: name, Remote: true})
		}
	}
}

// Status returns the state of the files under the folder asked for, by their
// path relative to it.
func (info *Info) Status() map[string]byte {
	status := make(map[string]byte)
	for _, e := range info.Entries {
		path, ok := strings.CutPrefix(e.Path, info.Prefix)
		if !ok || path == "" {
			continue
		}
		letter := e.Worktree
		if letter == 0 {
			letter = e.Staged
		}
		status[path] = letter
	}
	return status
}

func run(ctx context.Context, dir string, args ...string) error {
	_, err := output(ctx, dir, "", args...)
	return err
}

// Stage adds the changes of the paths to the index.
func Stage(ctx context.Context, root string, paths ...string) error {
	return run(ctx, root, append([]string{"add", "-A", "--"}, paths...)...)
}

// Unstage removes the changes of the paths from the index, and leaves the
// working tree as it is.
func Unstage(ctx context.Context, root string, paths ...string) error {
	// Before the first commit there is nothing to go back to.
	if run(ctx, root, "rev-parse", "--quiet", "--verify", "HEAD") != nil {
		return run(ctx, root, append([]string{"rm", "--cached", "-r", "-q", "-f", "--"}, paths...)...)
	}
	return run(ctx, root, append([]string{"reset", "-q", "--"}, paths...)...)
}

// Restore gives up the changes of a tracked file that are not staged. They
// are lost.
func Restore(ctx context.Context, root, path string) error {
	return run(ctx, root, "checkout", "-q", "--", path)
}

// Create records the staged changes.
func Create(ctx context.Context, root, message string) error {
	_, err := output(ctx, root, message+"\n", "commit", "-q", "-F", "-")
	return err
}

// MessagePath returns the file where the message of the next commit is
// written, in the git directory of the working tree.
func MessagePath(ctx context.Context, root string) (string, error) {
	out, err := output(ctx, root, "", "rev-parse", "--absolute-git-dir")
	if err != nil {
		return "", err
	}
	return filepath.Join(strings.TrimRight(out, "\r\n"), "COMMIT_EDITMSG"), nil
}

// History returns the commits that changed a file, newest first, following
// its renames.
func History(ctx context.Context, root, path string) (string, error) {
	out, err := output(ctx, root, "", "log", "--no-show-signature", "--follow", "--date=short",
		"--pretty=format:%h  %ad  %an  %s", "--", path)
	return limit(out), err
}

// Signs reports whether commits are signed, which may ask for a passphrase.
func Signs(ctx context.Context, root string) bool {
	out, err := output(ctx, root, "", "config", "--type=bool", "--get", "commit.gpgsign")
	return err == nil && strings.TrimSpace(out) == "true"
}

// diffOptions keeps a repository from running its own programs to show
// differences.
var diffOptions = []string{"--no-color", "--no-ext-diff", "--no-textconv"}

func limit(text string) string {
	if len(text) > maxDiff {
		return text[:maxDiff] + "\n" + i18n.T("git.too_large") + "\n"
	}
	return text
}

// Diff returns the differences of a file: the staged ones, or those not
// staged yet. An untracked file is shown as added.
func Diff(ctx context.Context, root string, e Entry, staged bool) (string, error) {
	args := append([]string{"diff"}, diffOptions...)
	switch {
	case !staged && e.Worktree == Untracked:
		args = append(args, "--no-index", "--", "/dev/null", e.Path)
	case staged:
		args = append(args, "--cached", "--", e.Path)
		if e.From != "" {
			args = append(args, e.From)
		}
	default:
		args = append(args, "--", e.Path)
	}

	out, err := output(ctx, root, "", args...)
	// With no index, git reports a difference with its exit status.
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 && out != "" {
		err = nil
	}
	return limit(out), err
}

// Show returns the message and the differences of a commit.
func Show(ctx context.Context, root, hash string) (string, error) {
	args := append([]string{"show", "--no-show-signature", "--stat", "--patch"}, diffOptions...)
	out, err := output(ctx, root, "", append(args, hash, "--")...)
	return limit(out), err
}

// checkName refuses the names that git does not accept for a branch.
func checkName(ctx context.Context, root, name string) error {
	if strings.HasPrefix(name, "-") || run(ctx, root, "check-ref-format", "--branch", name) != nil {
		return errors.New(i18n.T("git.invalid_branch"))
	}
	return nil
}

// NewBranch creates a branch at the current commit and switches to it.
func NewBranch(ctx context.Context, root, name string) error {
	if err := checkName(ctx, root, name); err != nil {
		return err
	}
	return run(ctx, root, "switch", "-q", "-c", name)
}

// Switch checks out a branch. A remote branch gets a local one that follows
// it, unless it exists already.
func Switch(ctx context.Context, root string, b Branch) error {
	if !b.Remote {
		return run(ctx, root, "switch", "-q", "--no-guess", b.Name)
	}
	_, local, ok := strings.Cut(b.Name, "/")
	if !ok {
		return errors.New(i18n.T("git.not_remote_branch"))
	}
	if err := checkName(ctx, root, local); err != nil {
		return err
	}
	if run(ctx, root, "show-ref", "--quiet", "--verify", "refs/heads/"+local) == nil {
		return run(ctx, root, "switch", "-q", local)
	}
	return run(ctx, root, "switch", "-q", "-c", local, "--track", b.Name)
}

// Remote returns the remote that a new branch is pushed to: "origin", or else
// the first one. It is empty when there is none.
func Remote(ctx context.Context, root string) (string, error) {
	out, err := output(ctx, root, "", "remote")
	if err != nil {
		return "", err
	}
	names := strings.Fields(out)
	for _, name := range names {
		if name == "origin" {
			return name, nil
		}
	}
	if len(names) > 0 {
		return names[0], nil
	}
	return "", nil
}

// Divergence returns the number of commits that the current branch and its
// upstream do not share.
func Divergence(ctx context.Context, root string) (ahead, behind int, err error) {
	out, err := output(ctx, root, "", "rev-list", "--left-right", "--count", "HEAD...@{upstream}", "--")
	if err != nil {
		return 0, 0, err
	}
	_, err = fmt.Sscanf(out, "%d %d", &ahead, &behind)
	return ahead, behind, err
}

// Merge joins the upstream of the current branch with a merge commit.
func Merge(ctx context.Context, root string) error {
	return run(ctx, root, "merge", "--no-edit", "@{upstream}")
}

// Rebase moves the commits of the current branch after those of its
// upstream.
func Rebase(ctx context.Context, root string) error {
	return run(ctx, root, "rebase", "@{upstream}")
}
