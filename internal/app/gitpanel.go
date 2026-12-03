package app

import (
	"errors"
	"fmt"
	"strings"

	"github.com/aptecstudio/apcode/internal/git"
	"github.com/aptecstudio/apcode/internal/i18n"
	"github.com/aptecstudio/apcode/internal/ui"
)

// gitPanel shows the repository of a project: the changes, the branches and
// the history. Its actions are in the menu of the Operations button, and in
// the menu of each file.
type gitPanel struct {
	p    *project
	info *git.Info // Nil until read, or when there is no repository.
	err  error

	files, refs *gitList
	ops         *ui.Button // Opens the menu of the actions on the repository.
	opsX, opsY  int        // Where the button is on the screen.
	note        string     // The last thing that happened.
}

func newGitPanel(p *project) *gitPanel {
	a := p.app
	g := &gitPanel{p: p}
	g.ops = &ui.Button{OnPress: func() { a.operationsMenu(p) }}
	g.files = &gitList{
		activate: func(r gitRow) {
			x, y := g.files.anchor()
			a.fileMenu(p, r, x, y)
		},
		menu:  func(r gitRow, x, y int) { a.fileMenu(p, r, x, y) },
		empty: i18n.T("git.no_changes"),
		hints: []ui.Hint{{Key: "enter", Text: "menu"}},
	}
	g.refs = &gitList{
		activate: func(r gitRow) {
			switch r.kind {
			case commitRow:
				a.openDiff(p, &diffSpec{commit: r.commit.Hash, title: r.commit.Hash})
			case branchRow:
				a.switchDialog(p, r.branch)
			}
		},
		hints: []ui.Hint{{Key: "enter", Text: "open"}},
	}
	return g
}

// translate writes the label of the button in the current language.
func (g *gitPanel) translate() {
	g.ops.Label = i18n.T("git.operations")
}

// has reports whether h is one of the widgets of the panel.
func (g *gitPanel) has(h ui.Handler) bool {
	for _, w := range []ui.Handler{g.files, g.refs, g.ops} {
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
	section(i18n.T("git.staged"), staged)
	section(i18n.T("git.changes"), changes)
	section(i18n.T("git.untracked"), untracked)
	g.files.set(rows)

	rows = []gitRow{{kind: headerRow, text: i18n.T("git.branches", len(info.Branches))}}
	for _, b := range info.Branches {
		rows = append(rows, gitRow{kind: branchRow, branch: b})
	}
	rows = append(rows, gitRow{kind: headerRow, text: i18n.T("git.history")})
	for _, c := range info.Log {
		rows = append(rows, gitRow{kind: commitRow, commit: c})
	}
	g.refs.set(rows)
}

func (g *gitPanel) branchName() string {
	if g.info.Branch == "" {
		return i18n.T("git.detached")
	}
	return g.info.Branch
}

// stateLines are the two rows below the branch: the upstream and the commits
// not shared with it, or the operation that is stopped.
func (g *gitPanel) stateLines() (string, string) {
	if op := g.info.Operation; op != "" {
		return i18n.T("git.stopped", operationName(op)), i18n.T("git.stopped_hint")
	}
	if g.info.Upstream == "" {
		return i18n.T("git.no_upstream_name"), ""
	}
	return g.info.Upstream, i18n.T("git.counts", g.info.Ahead, g.info.Behind)
}

// detail returns the whole text of the selected item of a list, which may be
// cut in the panel.
func (g *gitPanel) detail(focused ui.Handler) string {
	var list *gitList
	switch focused {
	case ui.Handler(g.files):
		list = g.files
	case ui.Handler(g.refs):
		list = g.refs
	default:
		return ""
	}
	r, ok := list.current()
	switch {
	case !ok:
		return ""
	case r.kind == commitRow:
		return r.commit.Hash + " " + r.commit.Summary
	case r.kind == branchRow:
		return r.branch.Name
	case r.kind == stagedRow && r.entry.From != "":
		return r.entry.From + " -> " + r.entry.Path
	}
	return r.entry.Path
}

// Draw shows the panel.
func (g *gitPanel) Draw(c ui.Canvas) {
	w, h := c.Size()
	if g.info == nil {
		// The list takes the focus, so that the panel can be resized.
		g.files.empty = i18n.T("git.reading")
		if g.err != nil {
			g.files.empty = ""
		}
		g.files.Draw(c)
		if g.err != nil {
			(&ui.Label{Text: g.err.Error(), Secondary: true}).Draw(c)
		}
		return
	}
	g.files.empty = i18n.T("git.no_changes")

	// A short panel only shows the button and the changes.
	if h < 9 {
		if h < 2 {
			g.files.Draw(c)
			return
		}
		g.drawOperations(c.Sub(ui.Rect{W: w, H: 1}))
		g.files.Draw(c.Sub(ui.Rect{Y: 1, W: w, H: h - 1}))
		return
	}

	// The button is on the first row. A low panel leaves out the name of the
	// upstream; a tall one also draws a line between the button, the branch,
	// the changes and the references.
	header, line := 2, 0
	if h >= 16 {
		header, line = 3, 1
	}
	g.drawOperations(c.Sub(ui.Rect{W: w, H: 1}))
	y := 1
	g.drawLine(c, y, line)
	y += line

	x := c.Text(0, y, i18n.T("git.branch")+" ", c.Base())
	c.Text(x, y, ui.Ellipsis(g.branchName(), max(w-x, 0)), c.Theme().Bright)
	first, second := g.stateLines()
	switch {
	case header == 3:
		c.Text(0, y+1, ui.Ellipsis(first, w), c.Theme().Dim)
		c.Text(0, y+2, ui.Ellipsis(second, w), c.Theme().Dim)
	case g.info.Operation != "" || second == "":
		c.Text(0, y+1, ui.Ellipsis(first, w), c.Theme().Dim)
	default:
		// With one line, the counts say more than the name.
		c.Text(0, y+1, ui.Ellipsis(second, w), c.Theme().Dim)
	}
	y += header

	rest := h - y - 2*line
	refs := rest * 2 / 5
	files := rest - refs
	g.drawLine(c, y, line)
	y += line
	g.files.Draw(c.Sub(ui.Rect{Y: y, W: w, H: files}))
	y += files
	g.drawLine(c, y, line)
	y += line
	g.refs.Draw(c.Sub(ui.Rect{Y: y, W: w, H: refs}))
}

// drawLine draws a line across the panel at row y, when n is not zero.
func (g *gitPanel) drawLine(c ui.Canvas, y, n int) {
	if n == 0 {
		return
	}
	w, _ := c.Size()
	c.Text(0, y, strings.Repeat("─", w), c.Theme().Dim)
}

// drawOperations shows the button of the menu, and the last thing that
// happened beside it.
func (g *gitPanel) drawOperations(c ui.Canvas) {
	w, _ := c.Size()
	g.opsX, g.opsY = c.Origin()
	g.ops.Draw(c.Sub(ui.Rect{W: min(g.ops.Width(), w), H: 1}))
	if x := g.ops.Width() + 1; g.note != "" && x < w {
		c.Text(x, 0, ui.Ellipsis(g.note, w-x), c.Theme().Bright)
	}
}

// failure explains why the repository cannot be used.
func (g *gitPanel) failure() error {
	switch {
	case g.info != nil:
		return nil
	case g.err != nil:
		return g.err
	}
	return errors.New(i18n.T("git.not_read"))
}
