package app

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/aptecstudio/apcode/internal/editor"
	"github.com/aptecstudio/apcode/internal/files"
	"github.com/aptecstudio/apcode/internal/git"
	"github.com/aptecstudio/apcode/internal/i18n"
	"github.com/aptecstudio/apcode/internal/settings"
	"github.com/aptecstudio/apcode/internal/syntax"
	"github.com/aptecstudio/apcode/internal/ui"
)

// operationTimeout limits a change of the repository, which may run hooks.
const operationTimeout = 5 * time.Minute

// diffSpec says which differences a tab shows.
type diffSpec struct {
	entry   git.Entry
	staged  bool
	commit  string // Show a commit instead of a file.
	history bool   // Show the commits of a file.
	title   string
}

// key identifies the tab of a diff. It cannot be the path of a file.
func (s *diffSpec) key() string {
	return fmt.Sprintf("\x00diff %s %t %s%s", s.commit, s.staged, s.entry.Path, s.title)
}

func rowDiff(r gitRow) *diffSpec {
	staged := r.kind == stagedRow
	title := i18n.T("tab.diff", filepath.Base(r.entry.Path))
	if staged {
		title = i18n.T("tab.staged", filepath.Base(r.entry.Path))
	}
	return &diffSpec{entry: r.entry, staged: staged, title: title}
}

// read returns the text of the differences.
func (s *diffSpec) read(ctx context.Context, root string) string {
	var text string
	var err error
	switch {
	case s.commit != "":
		text, err = git.Show(ctx, root, s.commit)
	case s.history:
		text, err = git.History(ctx, root, s.entry.Path)
	default:
		text, err = git.Diff(ctx, root, s.entry, s.staged)
	}
	switch {
	case err != nil:
		return err.Error()
	case text == "":
		return i18n.T("git.no_differences")
	}
	return strings.ToValidUTF8(text, "�")
}

// showDiff puts the differences in the document of their tab.
func (d *document) showDiff(text string) {
	if d.edit == nil {
		e := editor.New(text, syntax.ForFile("changes.diff", ""))
		e.ReadOnly = true
		e.Wrap = d.app.editorOptions(d).SoftWrap
		e.Clipboard = &d.app.clipboard
		d.newLookup(e)
		d.edit = e
		return
	}
	if d.edit.Text() != text {
		d.edit.Reset(text)
	}
}

// openDiff shows differences in the editor area.
func (a *App) openDiff(p *project, spec *diffSpec) {
	info := p.git.info
	if info == nil {
		return
	}
	root := info.Root
	a.background(func() func() {
		ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
		defer cancel()
		text := spec.read(ctx, root)
		return func() {
			key := spec.key()
			i := slices.IndexFunc(p.docs, func(d *document) bool { return d.rel == key })
			if i < 0 {
				p.docs = append(p.docs, &document{app: a, rel: key, diff: spec})
				i = len(p.docs) - 1
			}
			p.docs[i].diff = spec
			p.docs[i].showDiff(text)
			p.updateTabs()
			p.selectTab(i)
			if a.current() == p {
				a.ui.Focus(p.docs[i].handler())
			}
		}
	})
}

// selectedChange returns the selected file of the git panel.
func (a *App) selectedChange() (gitRow, bool) {
	p := a.current()
	if p == nil {
		return gitRow{}, false
	}
	r, ok := p.git.files.current()
	return r, ok
}

// repository returns the active project when it has a repository, and tells
// the user otherwise.
func (a *App) repository() (*project, *git.Info, bool) {
	p := a.current()
	if p == nil {
		return nil, nil, false
	}
	if err := p.git.failure(); err != nil {
		a.report(err)
		return nil, nil, false
	}
	return p, p.git.info, true
}

// gitRun changes the repository without blocking the screen, one change at a
// time. Then runs after a success.
func (a *App) gitRun(p *project, run func(ctx context.Context, root string) error, then func()) {
	if a.gitWorking {
		a.report(errors.New(i18n.T("git.busy")))
		return
	}
	a.autoSave(0)
	a.gitWorking = true
	root := p.git.info.Root
	a.background(func() func() {
		ctx, cancel := context.WithTimeout(context.Background(), operationTimeout)
		defer cancel()
		err := run(ctx, root)
		return func() {
			a.gitWorking = false
			if err != nil {
				a.report(err)
			} else if then != nil {
				then()
			}
			a.refresh()
		}
	})
}

func (a *App) gitStage(e git.Entry) {
	if p, _, ok := a.repository(); ok {
		a.gitRun(p, func(ctx context.Context, root string) error {
			return git.Stage(ctx, root, e.Path)
		}, nil)
	}
}

func (a *App) gitStageAll() {
	p, info, ok := a.repository()
	if !ok {
		return
	}
	var paths []string
	for _, e := range info.Entries {
		if e.Worktree != 0 && e.Worktree != git.Unmerged {
			paths = append(paths, e.Path)
		}
	}
	if len(paths) > 0 {
		a.gitRun(p, func(ctx context.Context, root string) error {
			return git.Stage(ctx, root, paths...)
		}, nil)
	}
}

func (a *App) gitUnstage(e git.Entry) {
	if p, _, ok := a.repository(); ok {
		paths := []string{e.Path}
		// Both names of a renamed file go back together.
		if e.From != "" {
			paths = append(paths, e.From)
		}
		a.gitRun(p, func(ctx context.Context, root string) error {
			return git.Unstage(ctx, root, paths...)
		}, nil)
	}
}

// confirm asks before an action. With careful, pressing enter at once cancels.
func (a *App) confirm(title, text, action string, careful bool, run func()) {
	d := a.ui.Message(title, text, &ui.Button{Label: action, OnPress: run}, &ui.Button{Label: i18n.T("button.cancel")})
	if careful {
		d.Default = 1
		a.ui.Focus(d.Buttons[1])
	}
}

func (a *App) discardDialog(r gitRow) {
	p, info, ok := a.repository()
	if !ok || r.kind != changeRow || r.entry.Worktree == git.Unmerged {
		return
	}
	e := r.entry
	if e.Worktree == git.Untracked {
		full := filepath.Join(info.Root, filepath.FromSlash(e.Path))
		a.confirm(i18n.T("discard.title"), i18n.T("discard.untracked", e.Path), i18n.T("button.delete"), true, func() {
			a.gitRun(p, func(context.Context, string) error { return files.Delete(full) }, nil)
		})
		return
	}
	a.confirm(i18n.T("discard.title"), i18n.T("discard.changes", e.Path), i18n.T("button.discard"), true, func() {
		a.gitRun(p, func(ctx context.Context, root string) error {
			return git.Restore(ctx, root, e.Path)
		}, nil)
	})
}

// gitCommit opens the tab where the message of the commit is written. The
// commit is made after the tab is closed, when a dialog asks to confirm.
func (a *App) gitCommit() {
	p, info, ok := a.repository()
	if !ok {
		return
	}
	if !slices.ContainsFunc(info.Entries, func(e git.Entry) bool { return e.Staged != 0 }) {
		a.report(errors.New(i18n.T("git.nothing_staged")))
		return
	}
	a.openCommitTab(p, true)
}

// commitMessage records the staged changes with a message.
func (a *App) commitMessage(p *project, message string) {
	info := p.git.info
	if info == nil {
		return
	}
	done := func() { p.git.note = i18n.T("note.committed") }
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()
	// Signing may ask for a passphrase, which needs the terminal.
	if git.Signs(ctx, info.Root) {
		path, err := writeMessage(message)
		if err != nil {
			a.report(err)
			return
		}
		a.inTerminal(func(run runner) error {
			defer os.Remove(path)
			return run("commit", "-F", path)
		}, done)
		return
	}
	a.gitRun(p, func(ctx context.Context, root string) error {
		return git.Create(ctx, root, message)
	}, done)
}

func writeMessage(message string) (string, error) {
	f, err := os.CreateTemp("", "apcode-message-*")
	if err != nil {
		return "", err
	}
	_, err = io.WriteString(f, message+"\n")
	return f.Name(), errors.Join(err, f.Close())
}

// runner runs a git command in the terminal.
type runner func(args ...string) error

// inTerminal suspends the interface, so that git can talk to the user, and
// then runs after a success.
func (a *App) inTerminal(work func(run runner) error, then func()) {
	p, info, ok := a.repository()
	if !ok {
		return
	}
	a.autoSave(0)
	a.syncDrafts(true)
	root := info.Root

	session := func() {
		err := work(func(args ...string) error {
			fmt.Fprintln(a.output, "git "+strings.Join(args, " "))
			cmd := git.Interactive(context.Background(), root, args...)
			cmd.Stdout, cmd.Stderr = a.output, a.output
			return cmd.Run()
		})
		if a.inline {
			if err != nil {
				a.report(err)
			} else if then != nil {
				then()
			}
			a.refresh()
			return
		}
		if err != nil {
			fmt.Fprintln(a.output, err)
		}
		fmt.Fprint(a.output, "\n"+i18n.T("terminal.press_enter"))
		// One byte at a time, to leave what follows for the interface.
		bufio.NewReaderSize(oneByte{os.Stdin}, 16).ReadString('\n')
		if err == nil && then != nil {
			then()
		}
		if a.current() == p {
			a.refresh()
		}
	}
	if a.inline {
		session()
		return
	}
	a.ui.Suspend(session)
}

type oneByte struct{ r io.Reader }

func (o oneByte) Read(p []byte) (int, error) {
	return o.r.Read(p[:min(len(p), 1)])
}

func (a *App) gitFetch() {
	a.inTerminal(func(run runner) error { return run("fetch") }, nil)
}

func (a *App) gitPush() {
	p, info, ok := a.repository()
	if !ok {
		return
	}
	if info.Branch == "" {
		a.report(errors.New(i18n.T("git.no_branch")))
		return
	}
	push := func(args ...string) {
		a.inTerminal(func(run runner) error { return run(args...) }, func() { p.git.note = i18n.T("note.pushed") })
	}
	if info.Upstream != "" {
		push("push")
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()
	remote, err := git.Remote(ctx, info.Root)
	switch {
	case err != nil:
		a.report(err)
	case remote == "":
		a.report(errors.New(i18n.T("git.no_remote")))
	default:
		branch := info.Branch
		a.confirm(i18n.T("push.title"), i18n.T("push.text", branch, remote), i18n.T("push.title"), false,
			func() { push("push", "-u", remote, branch) })
	}
}

// gitPull fetches, and advances the branch when that is enough. When both
// sides have new commits, the user chooses how to join them.
func (a *App) gitPull() {
	p, info, ok := a.repository()
	if !ok {
		return
	}
	if info.Upstream == "" {
		a.report(errors.New(i18n.T("git.no_upstream")))
		return
	}

	root := info.Root
	diverged := false
	a.inTerminal(func(run runner) error {
		if err := run("fetch"); err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
		defer cancel()
		ahead, behind, err := git.Divergence(ctx, root)
		switch {
		case err != nil:
			return err
		case behind == 0:
			fmt.Fprintln(a.output, i18n.T("terminal.up_to_date"))
		case ahead == 0:
			return run("merge", "--ff-only", "@{upstream}")
		default:
			diverged = true
			fmt.Fprintln(a.output, i18n.T("terminal.diverged"))
		}
		return nil
	}, func() {
		if diverged {
			a.divergedDialog(p)
			return
		}
		p.git.note = i18n.T("note.pulled")
	})
}

func (a *App) divergedDialog(p *project) {
	join := func(name string, run func(context.Context, string) error, args ...string) func() {
		return func() {
			if p.git.info == nil {
				return
			}
			done := func() { p.git.note = i18n.T("note.done", name) }
			ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
			defer cancel()
			if git.Signs(ctx, p.git.info.Root) {
				a.inTerminal(func(r runner) error { return r(args...) }, done)
				return
			}
			a.gitRun(p, run, done)
		}
	}
	merge := join(i18n.T("button.merge"), git.Merge, "merge", "--no-edit", "@{upstream}")
	rebase := join(i18n.T("button.rebase"), git.Rebase, "rebase", "@{upstream}")
	// The settings may say how to join the branches, without asking.
	switch a.config.Git.Diverged {
	case settings.PullMerge:
		merge()
		return
	case settings.PullRebase:
		rebase()
		return
	}
	d := a.ui.Message(i18n.T("pull.title"),
		i18n.T("pull.diverged"),
		&ui.Button{Label: i18n.T("button.merge"), OnPress: merge},
		&ui.Button{Label: i18n.T("button.rebase"), OnPress: rebase},
		&ui.Button{Label: i18n.T("button.cancel")})
	d.Default = 2
	a.ui.Focus(d.Buttons[2])
}

// gitContinue goes on with a stopped merge, rebase or similar.
func (a *App) gitContinue() {
	p, info, ok := a.repository()
	if !ok || info.Operation == "" {
		return
	}
	op := info.Operation
	done := func() { p.git.note = i18n.T("note.continued") }
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()
	if git.Signs(ctx, info.Root) {
		a.inTerminal(func(run runner) error { return run(op, "--continue") }, done)
		return
	}
	a.gitRun(p, func(ctx context.Context, root string) error {
		return git.Continue(ctx, root, op)
	}, done)
}

func (a *App) gitAbort() {
	p, info, ok := a.repository()
	if !ok || info.Operation == "" {
		return
	}
	op := info.Operation
	a.confirm(i18n.T("abort.title"), i18n.T("abort.text", operationName(op)), i18n.T("abort.title"), true, func() {
		a.gitRun(p, func(ctx context.Context, root string) error {
			return git.Abort(ctx, root, op)
		}, func() { p.git.note = i18n.T("note.aborted") })
	})
}

// gitSkip leaves out the step that stopped a rebase, a cherry-pick or a revert.
func (a *App) gitSkip() {
	p, info, ok := a.repository()
	if !ok || info.Operation == "" || info.Operation == "merge" {
		return
	}
	op := info.Operation
	a.confirm(i18n.T("button.skip"), i18n.T("skip.text", operationName(op)), i18n.T("button.skip"), true, func() {
		a.gitRun(p, func(ctx context.Context, root string) error {
			return git.Skip(ctx, root, op)
		}, func() { p.git.note = i18n.T("note.skipped") })
	})
}

// conflictSides says where the two versions of a conflicted file come from.
func conflictSides(operation string) string {
	switch operation {
	case "rebase":
		return i18n.T("sides.rebase")
	case "cherry-pick":
		return i18n.T("sides.cherry_pick")
	case "revert":
		return i18n.T("sides.revert")
	}
	return i18n.T("sides.merge")
}

func (a *App) newBranchDialog() {
	p, _, ok := a.repository()
	if !ok {
		return
	}
	a.prompt(i18n.T("branch.new_title"), i18n.T("branch.new_label"), "", func(name string) error {
		a.gitRun(p, func(ctx context.Context, root string) error {
			return git.NewBranch(ctx, root, name)
		}, nil)
		return nil
	})
}

func (a *App) switchDialog(p *project, b git.Branch) {
	if b.Current || p.git.info == nil {
		return
	}
	a.confirm(i18n.T("branch.switch_title"), i18n.T("branch.switch_text", b.Name), i18n.T("branch.switch"), false, func() {
		a.gitRun(p, func(ctx context.Context, root string) error {
			return git.Switch(ctx, root, b)
		}, nil)
	})
}
