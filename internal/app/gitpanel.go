package app

import (
	"errors"
	"fmt"

	"github.com/aptecstudio/apcode/internal/git"
	"github.com/aptecstudio/apcode/internal/input"
	"github.com/aptecstudio/apcode/internal/keymap"
	"github.com/aptecstudio/apcode/internal/ui"
)

// gitPanel shows the repository of a project: the changes, the commit message,
// the branches and the history.
type gitPanel struct {
	p    *project
	info *git.Info // Nil until read, or when there is no repository.
	err  error

	files, refs *gitList
	message     *ui.TextField
	commit      *ui.Button
	push        *ui.Button
	pull        *ui.Button
	note        string // The last thing that happened.
}

func newGitPanel(p *project) *gitPanel {
	a := p.app
	lookup := func(k input.Key) (keymap.Command, bool) {
		b, ok := a.ui.Keys.Lookup(k)
		return b.Command, ok
	}
	g := &gitPanel{p: p, message: ui.NewTextField("")}
	g.message.Placeholder = "Commit message"
	g.message.OnChange = func(string) { g.note = "" }
	g.files = &gitList{
		lookup:   lookup,
		command:  a.gitCommand,
		activate: func(r gitRow) { a.openDiff(p, rowDiff(r)) },
		empty:    "No changes.",
		hints: []ui.Hint{{Key: "s", Text: "stage"}, {Key: "u", Text: "unstage"},
			{Key: "d", Text: "diff"}, {Key: "x", Text: "discard"}},
	}
	g.refs = &gitList{
		lookup:  lookup,
		command: a.gitCommand,
		activate: func(r gitRow) {
			switch r.kind {
			case commitRow:
				a.openDiff(p, &diffSpec{commit: r.commit.Hash, title: r.commit.Hash})
			case branchRow:
				a.switchDialog(p, r.branch)
			}
		},
		hints: []ui.Hint{{Key: "enter", Text: "open"}, {Key: "b", Text: "new branch"}},
	}
	g.commit = &ui.Button{Label: "Commit", OnPress: a.gitCommit}
	g.push = &ui.Button{Label: "Push", OnPress: a.gitPush}
	g.pull = &ui.Button{Label: "Pull", OnPress: a.gitPull}
	return g
}

// has reports whether h is one of the widgets of the panel.
func (g *gitPanel) has(h ui.Handler) bool {
	for _, w := range []ui.Handler{g.files, g.refs, g.message, g.commit, g.push, g.pull} {
		if h == w {
			return true
		}
	}
	return false
}

// set shows what was read from the repository.
func (g *gitPanel) set(info *git.Info, err error) {
	g.info, g.err = info, err
	if info == nil {
		g.files.set(nil)
		g.refs.set(nil)
		return
	}

	var staged, changes, untracked []gitRow
	for _, e := range info.Entries {
		if e.Staged != 0 {
			staged = append(staged, gitRow{kind: stagedRow, letter: e.Staged, entry: e})
		}
		switch e.Worktree {
		case 0:
		case git.Untracked:
			untracked = append(untracked, gitRow{kind: changeRow, letter: e.Worktree, entry: e})
		default:
			changes = append(changes, gitRow{kind: changeRow, letter: e.Worktree, entry: e})
		}
	}
	var rows []gitRow
	section := func(title string, list []gitRow) {
		if len(list) > 0 {
			rows = append(rows, gitRow{kind: headerRow, text: fmt.Sprintf("%s (%d)", title, len(list))})
			rows = append(rows, list...)
		}
	}
	section("Staged", staged)
	section("Changes", changes)
	section("Untracked", untracked)
	g.files.set(rows)

	rows = []gitRow{{kind: headerRow, text: fmt.Sprintf("Branches (%d)", len(info.Branches))}}
	for _, b := range info.Branches {
		rows = append(rows, gitRow{kind: branchRow, branch: b})
	}
	rows = append(rows, gitRow{kind: headerRow, text: "History"})
	for _, c := range info.Log {
		rows = append(rows, gitRow{kind: commitRow, commit: c})
	}
	g.refs.set(rows)
}

func (g *gitPanel) branchName() string {
	if g.info.Branch == "" {
		return "(detached)"
	}
	return g.info.Branch
}

func (g *gitPanel) upstreamLine() string {
	if g.info.Upstream == "" {
		return "No upstream"
	}
	return fmt.Sprintf("%d to push, %d to pull  %s", g.info.Ahead, g.info.Behind, g.info.Upstream)
}

// Draw shows the panel.
func (g *gitPanel) Draw(c ui.Canvas) {
	w, h := c.Size()
	if g.info == nil {
		// The list takes the focus, so that the panel can be resized.
		g.files.empty = "Reading the repository..."
		if g.err != nil {
			g.files.empty = ""
		}
		g.files.Draw(c)
		if g.err != nil {
			(&ui.Label{Text: g.err.Error(), Secondary: true}).Draw(c)
		}
		return
	}
	g.files.empty = "No changes."

	// A short panel only shows the changes.
	if h < 10 {
		g.files.Draw(c)
		return
	}

	x := c.Text(0, 0, "Branch ", c.Base())
	c.Text(x, 0, g.branchName(), c.Theme().Bright)
	c.Text(0, 1, g.upstreamLine(), c.Theme().Dim)

	// The header takes two rows, and the message with the buttons three.
	rest := h - 5
	refs := rest * 2 / 5
	files := rest - refs
	g.files.Draw(c.Sub(ui.Rect{Y: 2, W: w, H: files}))

	y := 2 + files
	note := g.note
	if note == "" {
		note = "Message"
	}
	c.Text(0, y, note, c.Theme().Bright)
	g.message.Draw(c.Sub(ui.Rect{Y: y + 1, W: w, H: 1}).WithScope(g))
	at := 0
	for _, b := range []*ui.Button{g.commit, g.push, g.pull} {
		b.Draw(c.Sub(ui.Rect{X: at, Y: y + 2, W: b.Width(), H: 1}))
		at += b.Width() + max(min((w-24)/2, 1), 0)
	}
	g.refs.Draw(c.Sub(ui.Rect{Y: y + 3, W: w, H: refs}))
}

// HandleKey commits with enter in the message field.
func (g *gitPanel) HandleKey(k input.Key) bool {
	if k != (input.Key{Code: input.KeyEnter}) {
		return false
	}
	g.p.app.gitCommit()
	return true
}

// failure explains why the repository cannot be used.
func (g *gitPanel) failure() error {
	switch {
	case g.info != nil:
		return nil
	case g.err != nil:
		return g.err
	}
	return errors.New("The repository has not been read yet.")
}
