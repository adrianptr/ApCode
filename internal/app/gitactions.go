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
	"github.com/aptecstudio/apcode/internal/keymap"
	"github.com/aptecstudio/apcode/internal/syntax"
	"github.com/aptecstudio/apcode/internal/ui"
)

// operationTimeout limits a change of the repository, which may run hooks.
const operationTimeout = 5 * time.Minute

// diffSpec says which differences a tab shows.
type diffSpec struct {
	entry  git.Entry
	staged bool
	commit string // Show a commit instead of a file.
	title  string
}

// key identifies the tab of a diff. It cannot be the path of a file.
func (s *diffSpec) key() string {
	return fmt.Sprintf("\x00diff %s %t %s%s", s.commit, s.staged, s.entry.Path, s.title)
}

func rowDiff(r gitRow) *diffSpec {
	staged := r.kind == stagedRow
	title := filepath.Base(r.entry.Path) + " (diff)"
	if staged {
		title = filepath.Base(r.entry.Path) + " (staged)"
	}
	return &diffSpec{entry: r.entry, staged: staged, title: title}
}

// read returns the text of the differences.
func (s *diffSpec) read(ctx context.Context, root string) string {
	var text string
	var err error
	if s.commit != "" {
		text, err = git.Show(ctx, root, s.commit)
	} else {
		text, err = git.Diff(ctx, root, s.entry, s.staged)
	}
	switch {
	case err != nil:
		return err.Error()
	case text == "":
		return "No differences."
	}
	return strings.ToValidUTF8(text, "�")
}

// showDiff puts the differences in the document of their tab.
func (d *document) showDiff(text string) {
	if d.edit == nil {
		e := editor.New(text, syntax.ForFile("changes.diff", ""))
		e.ReadOnly = true
		e.Wrap = d.app.config.SoftWrap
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

// gitCommand runs a command of the lists of the git panel.
func (a *App) gitCommand(cmd keymap.Command, r gitRow) bool {
	switch cmd {
	case cmdStage:
		if r.kind == changeRow {
			a.gitStage(r.entry)
		}
	case cmdUnstage:
		if r.kind == stagedRow {
			a.gitUnstage(r.entry)
		}
	case cmdToggleStage:
		switch r.kind {
		case changeRow:
			a.gitStage(r.entry)
		case stagedRow:
			a.gitUnstage(r.entry)
		}
	case cmdStageAll:
		a.gitStageAll()
	case cmdDiff:
		if p := a.current(); p != nil && (r.kind == stagedRow || r.kind == changeRow) {
			a.openDiff(p, rowDiff(r))
		}
	case cmdDiscard:
		a.discardDialog(r)
	case cmdNewBranch:
		a.newBranchDialog()
	default:
		return false
	}
	return true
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
		a.report(errors.New("Git is still working. Try again in a moment."))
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
	d := a.ui.Message(title, text, &ui.Button{Label: action, OnPress: run}, &ui.Button{Label: "Cancel"})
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
		a.confirm("Discard", "Delete the untracked file "+e.Path+"? It is lost for good.", "Delete", true, func() {
			a.gitRun(p, func(context.Context, string) error { return files.Delete(full) }, nil)
		})
		return
	}
	a.confirm("Discard", "Discard the changes of "+e.Path+"? They are lost for good.", "Discard", true, func() {
		a.gitRun(p, func(ctx context.Context, root string) error {
			return git.Restore(ctx, root, e.Path)
		}, nil)
	})
}

func (a *App) gitCommit() {
	p, info, ok := a.repository()
	if !ok {
		return
	}
	message := strings.TrimSpace(p.git.message.Text())
	staged := slices.ContainsFunc(info.Entries, func(e git.Entry) bool { return e.Staged != 0 })
	switch {
	case message == "":
		a.report(errors.New("Write a commit message."))
		return
	case !staged:
		a.report(errors.New("Nothing is staged."))
		return
	}

	done := func() {
		p.git.message.SetText("")
		p.git.note = "Committed"
	}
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
		fmt.Fprint(a.output, "\nPress enter to return to ApCode. ")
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
		a.report(errors.New("No branch is checked out."))
		return
	}
	push := func(args ...string) {
		a.inTerminal(func(run runner) error { return run(args...) }, func() { p.git.note = "Pushed" })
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
		a.report(errors.New("There is no remote to push to."))
	default:
		branch := info.Branch
		a.confirm("Push", fmt.Sprintf("Push %s to %s and follow it there?", branch, remote), "Push", false,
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
		a.report(errors.New("The branch does not follow a remote branch."))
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
			fmt.Fprintln(a.output, "Already up to date.")
		case ahead == 0:
			return run("merge", "--ff-only", "@{upstream}")
		default:
			diverged = true
			fmt.Fprintln(a.output, "Both branches have new commits: choose how to join them in ApCode.")
		}
		return nil
	}, func() {
		if diverged {
			a.divergedDialog(p)
			return
		}
		p.git.note = "Pulled"
	})
}

func (a *App) divergedDialog(p *project) {
	join := func(name string, run func(context.Context, string) error, args ...string) func() {
		return func() {
			if p.git.info == nil {
				return
			}
			done := func() { p.git.note = name + " done" }
			ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
			defer cancel()
			if git.Signs(ctx, p.git.info.Root) {
				a.inTerminal(func(r runner) error { return r(args...) }, done)
				return
			}
			a.gitRun(p, run, done)
		}
	}
	d := a.ui.Message("Pull",
		"The local and the remote branch both have new commits.\n\n"+
			"Merge joins them with a new commit. Rebase moves your commits after the remote ones.",
		&ui.Button{Label: "Merge", OnPress: join("Merge", git.Merge, "merge", "--no-edit", "@{upstream}")},
		&ui.Button{Label: "Rebase", OnPress: join("Rebase", git.Rebase, "rebase", "@{upstream}")},
		&ui.Button{Label: "Cancel"})
	d.Default = 2
	a.ui.Focus(d.Buttons[2])
}

func (a *App) newBranchDialog() {
	p, _, ok := a.repository()
	if !ok {
		return
	}
	a.prompt("New Branch", "Name, starting from the current commit", "", func(name string) error {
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
	a.confirm("Switch Branch", "Switch to "+b.Name+"?", "Switch", false, func() {
		a.gitRun(p, func(ctx context.Context, root string) error {
			return git.Switch(ctx, root, b)
		}, nil)
	})
}
