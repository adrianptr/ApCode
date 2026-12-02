package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/aptecstudio/apcode/internal/git"
	"github.com/aptecstudio/apcode/internal/i18n"
	"github.com/aptecstudio/apcode/internal/ui"
)

// operationName returns the name of a git operation that can stop, in the
// current language.
func operationName(operation string) string {
	switch operation {
	case "merge":
		return i18n.T("operation.merge")
	case "rebase":
		return i18n.T("operation.rebase")
	case "cherry-pick":
		return i18n.T("operation.cherry_pick")
	case "revert":
		return i18n.T("operation.revert")
	}
	return operation
}

// operationItems lists the actions on the whole repository, for the
// Operations menu of the git panel and for the Git menu.
func (a *App) operationItems() []ui.MenuItem {
	noRepository := func() bool {
		p := a.current()
		return p == nil || p.git.info == nil
	}
	notStopped := func() bool {
		p := a.current()
		return p == nil || p.git.info == nil || p.git.info.Operation == ""
	}
	noSkip := func() bool {
		return notStopped() || a.current().git.info.Operation == "merge"
	}
	action := func(label string, run func()) ui.MenuItem {
		return ui.MenuItem{Label: label, Disabled: noRepository, Run: run}
	}
	return []ui.MenuItem{
		{Label: i18n.T("git.commit"), Command: cmdCommit, Disabled: noRepository, Run: a.gitCommit},
		action(i18n.T("git.stage_all"), a.gitStageAll),
		{Separator: true},
		{Label: i18n.T("git.fetch"), Command: cmdFetch, Disabled: noRepository, Run: a.gitFetch},
		{Label: i18n.T("push.title"), Command: cmdPush, Disabled: noRepository, Run: a.gitPush},
		{Label: i18n.T("pull.title"), Command: cmdPull, Disabled: noRepository, Run: a.gitPull},
		{Separator: true},
		action(i18n.T("branch.new_title"), a.newBranchDialog),
		{Label: i18n.T("git.refresh"), Command: cmdRefresh, Disabled: func() bool { return a.current() == nil }, Run: a.refresh},
		{Separator: true},
		{Label: i18n.T("git.continue"), Disabled: notStopped, Run: a.gitContinue},
		{Label: i18n.T("abort.title"), Disabled: notStopped, Run: a.gitAbort},
		{Label: i18n.T("button.skip"), Disabled: noSkip, Run: a.gitSkip},
	}
}

// gitMenuItems lists the actions of the Git menu: those on the file selected
// in the git panel, then those on the repository.
func (a *App) gitMenuItems() []ui.MenuItem {
	onFile := func(label string, applies func(gitRow) bool, run func(*project, gitRow)) ui.MenuItem {
		return ui.MenuItem{Label: label,
			Disabled: func() bool {
				r, ok := a.selectedChange()
				return !ok || !applies(r)
			},
			Run: func() {
				if r, ok := a.selectedChange(); ok {
					run(a.current(), r)
				}
			}}
	}
	changed := func(r gitRow) bool { return r.kind == changeRow }
	staged := func(r gitRow) bool { return r.kind == stagedRow }
	any := func(gitRow) bool { return true }
	items := []ui.MenuItem{
		onFile(i18n.T("git.stage"), changed, func(_ *project, r gitRow) { a.gitStage(r.entry) }),
		onFile(i18n.T("git.unstage"), staged, func(_ *project, r gitRow) { a.gitUnstage(r.entry) }),
		onFile(i18n.T("git.diff"), any, func(p *project, r gitRow) { a.openDiff(p, rowDiff(r)) }),
		onFile(i18n.T("discard.title"), changed, func(_ *project, r gitRow) { a.discardDialog(r) }),
		{Separator: true},
	}
	return append(items, a.operationItems()...)
}

// operationsMenu opens the menu of the Operations button of the git panel.
func (a *App) operationsMenu(p *project) {
	a.ui.ContextMenu(p.git.opsX, p.git.opsY+1, a.operationItems())
}

// fileItems lists the actions on a file of the git panel.
func (a *App) fileItems(p *project, r gitRow) []ui.MenuItem {
	path := r.entry.Path
	var items []ui.MenuItem
	if r.letter == git.Unmerged && p.git.info != nil && p.git.info.Operation != "" {
		items = append(items,
			ui.MenuItem{Label: i18n.T("git.keep_mine"), Run: func() { a.keepVersion(p, path, true) }},
			ui.MenuItem{Label: i18n.T("git.keep_incoming"), Run: func() { a.keepVersion(p, path, false) }},
			ui.MenuItem{Separator: true})
	}
	if r.kind == stagedRow {
		items = append(items, ui.MenuItem{Label: i18n.T("git.unstage"), Run: func() { a.gitUnstage(r.entry) }})
	} else {
		items = append(items, ui.MenuItem{Label: i18n.T("git.stage"), Run: func() { a.gitStage(r.entry) }})
	}
	items = append(items, ui.MenuItem{Label: i18n.T("git.diff"), Run: func() { a.openDiff(p, rowDiff(r)) }})
	if r.kind == changeRow {
		items = append(items, ui.MenuItem{Label: i18n.T("discard.title"), Run: func() { a.discardDialog(r) }})
	}
	deleted := r.letter == 'D'
	return append(items,
		ui.MenuItem{Separator: true},
		ui.MenuItem{Label: i18n.T("menu.project.open"), Disabled: func() bool { return deleted }, Run: func() { a.openRepositoryFile(p, path) }},
		ui.MenuItem{Label: i18n.T("git.copy_path"), Run: func() { a.clipboard.Set(path) }},
		ui.MenuItem{Label: i18n.T("git.show_history"), Run: func() { a.openDiff(p, historySpec(path)) }})
}

// fileMenu opens the menu of a file of the git panel at a position.
func (a *App) fileMenu(p *project, r gitRow, x, y int) {
	a.ui.ContextMenu(x, y, a.fileItems(p, r))
}

// historySpec describes the tab with the history of a file.
func historySpec(path string) *diffSpec {
	return &diffSpec{entry: git.Entry{Path: path}, history: true, title: i18n.T("tab.history", filepath.Base(path))}
}

// openRepositoryFile opens a file of the repository, if it is in the project.
func (a *App) openRepositoryFile(p *project, path string) {
	if p.git.info == nil {
		return
	}
	full := filepath.Join(p.git.info.Root, filepath.FromSlash(path))
	rel, err := filepath.Rel(p.root, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		a.report(errors.New(i18n.T("git.outside_project", path)))
		return
	}
	p.openFile(filepath.ToSlash(rel))
}

// keepVersion solves a conflicted file with one of its versions, after saying
// where each version comes from.
func (a *App) keepVersion(p *project, path string, mine bool) {
	if p.git.info == nil || p.git.info.Operation == "" {
		return
	}
	operation := p.git.info.Operation
	note := i18n.T("note.kept_incoming")
	question := i18n.T("conflict.keep_incoming_text", path, conflictSides(operation))
	if mine {
		note = i18n.T("note.kept_mine")
		question = i18n.T("conflict.keep_mine_text", path, conflictSides(operation))
	}
	a.confirm(i18n.T("conflict.title"), question, i18n.T("conflict.keep"), false, func() {
		a.gitRun(p, func(ctx context.Context, root string) error {
			return git.Keep(ctx, root, operation, path, mine)
		}, func() { p.git.note = note })
	})
}

// commitTemplate is the text of a new commit message: an empty first line and
// a comment that lists what is committed.
func commitTemplate(info *git.Info) string {
	var b strings.Builder
	b.WriteString(i18n.T("commit.template"))
	for _, e := range info.Entries {
		if e.Staged != 0 {
			b.WriteString("#\t" + string(rune(e.Staged)) + "  " + e.Path + "\n")
		}
	}
	return b.String()
}

// cleanMessage removes the comments and the blank lines around a message.
func cleanMessage(text string) string {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		if !strings.HasPrefix(line, "#") {
			lines = append(lines, strings.TrimRight(line, " \t\r"))
		}
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// openCommitTab shows the message of the next commit in a tab. A new message
// starts from the template, and an old one is shown as it was left.
func (a *App) openCommitTab(p *project, fresh bool) {
	info := p.git.info
	for i, d := range p.docs {
		if d.commit {
			p.selectTab(i)
			a.ui.Focus(d.handler())
			return
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()
	path, err := git.MessagePath(ctx, info.Root)
	if err == nil && fresh {
		err = os.WriteFile(path, []byte(commitTemplate(info)), 0o600)
	}
	if err != nil {
		a.report(err)
		return
	}
	d := openDocument(a, "\x00commit", path)
	d.commit = true
	p.docs = append(p.docs, d)
	p.updateTabs()
	p.selectTab(len(p.docs) - 1)
	if d.edit != nil {
		a.ui.Focus(d.handler())
	}
}

// commitClosed asks to confirm a commit after its message tab was closed.
func (a *App) commitClosed(p *project, d *document) {
	text, err := os.ReadFile(d.path)
	if err != nil {
		a.report(err)
		return
	}
	message := cleanMessage(string(text))
	if message == "" {
		p.git.note = i18n.T("note.commit_cancelled")
		return
	}
	preview := message
	if lines := strings.Split(message, "\n"); len(lines) > 6 {
		preview = strings.Join(lines[:6], "\n") + "\n..."
	}
	a.ui.Message(i18n.T("git.commit"), preview,
		&ui.Button{Label: i18n.T("git.commit"), OnPress: func() { a.commitMessage(p, message) }},
		&ui.Button{Label: i18n.T("commit.edit"), OnPress: func() { a.openCommitTab(p, false) }},
		&ui.Button{Label: i18n.T("button.cancel"), OnPress: func() { p.git.note = i18n.T("note.commit_cancelled") }})
}
