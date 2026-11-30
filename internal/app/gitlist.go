package app

import (
	"github.com/aptecstudio/apcode/internal/git"
	"github.com/aptecstudio/apcode/internal/input"
	"github.com/aptecstudio/apcode/internal/keymap"
	"github.com/aptecstudio/apcode/internal/screen"
	"github.com/aptecstudio/apcode/internal/theme"
	"github.com/aptecstudio/apcode/internal/ui"
	"github.com/aptecstudio/apcode/internal/width"
)

type rowKind int

const (
	headerRow rowKind = iota // A title, which cannot be selected.
	stagedRow
	changeRow // A change that is not staged, or an untracked file.
	commitRow
	branchRow
)

type gitRow struct {
	kind   rowKind
	text   string
	letter byte
	entry  git.Entry
	commit git.Commit
	branch git.Branch
}

// key identifies a row, to keep it selected when the list is read again.
func (r gitRow) key() string {
	switch r.kind {
	case stagedRow, changeRow:
		return string(rune('0'+r.kind)) + r.entry.Path
	case commitRow:
		return "c" + r.commit.Hash
	case branchRow:
		return "b" + r.branch.Name
	}
	return "h" + r.text
}

// gitList is a list of the git panel, with titles between the items.
type gitList struct {
	rows     []gitRow
	selected int
	offset   int
	height   int
	follow   bool

	activate func(gitRow)
	command  func(keymap.Command, gitRow) bool
	lookup   func(input.Key) (keymap.Command, bool)
	hints    []ui.Hint
	empty    string
}

// set replaces the rows, keeping the selection.
func (l *gitList) set(rows []gitRow) {
	var key string
	if r, ok := l.current(); ok {
		key = r.key()
	}
	l.rows = rows
	for i, r := range rows {
		if r.kind != headerRow && r.key() == key {
			l.selected = i
			return
		}
	}
	l.selected = max(min(l.selected, len(rows)-1), 0)
	l.settle(1)
}

// settle moves the selection off a title, first in the given direction.
func (l *gitList) settle(direction int) {
	for _, d := range []int{direction, -direction} {
		for i := l.selected; i >= 0 && i < len(l.rows); i += d {
			if l.rows[i].kind != headerRow {
				l.selected = i
				return
			}
		}
	}
}

// current returns the selected item.
func (l *gitList) current() (gitRow, bool) {
	if l.selected < 0 || l.selected >= len(l.rows) || l.rows[l.selected].kind == headerRow {
		return gitRow{}, false
	}
	return l.rows[l.selected], true
}

func (l *gitList) move(delta int) {
	direction := 1
	if delta < 0 {
		direction = -1
	}
	previous := l.selected
	l.selected = max(min(l.selected+delta, len(l.rows)-1), 0)
	l.settle(direction)
	// At the end, the selection does not go back.
	if (l.selected-previous)*direction < 0 {
		l.selected = previous
	}
	l.follow = true
}

func letterStyle(th *theme.Theme, r gitRow) screen.Style {
	switch {
	case r.kind == stagedRow:
		return th.Added
	case r.letter == git.Untracked:
		return th.Untracked
	case r.letter == git.Unmerged:
		return th.Removed
	}
	return th.Modified
}

// shorten cuts the start of a path that does not fit, because its end says
// more.
func shorten(s string, cells int) string {
	if width.String(s) <= cells {
		return s
	}
	runes := []rune(s)
	for len(runes) > 0 && width.String(string(runes))+3 > cells {
		runes = runes[1:]
	}
	return "..." + string(runes)
}

// Draw shows the visible rows.
func (l *gitList) Draw(c ui.Canvas) {
	w, h := c.Size()
	l.height = h
	focused := c.Interactive(l)
	th := c.Theme()
	if len(l.rows) == 0 {
		c.Text(0, 0, l.empty, th.Dim)
		return
	}

	if l.follow {
		l.offset = max(min(l.offset, l.selected), l.selected-h+1)
		// The title above the first item stays visible.
		if l.selected > 0 && l.offset == l.selected && l.rows[l.selected-1].kind == headerRow {
			l.offset--
		}
		l.follow = false
	}
	l.offset = max(min(l.offset, len(l.rows)-h), 0)

	for y := range h {
		i := l.offset + y
		if i >= len(l.rows) {
			break
		}
		r := l.rows[i]
		line := c.Sub(ui.Rect{Y: y, W: w, H: 1})
		style := th.Screen
		selected := i == l.selected && focused && r.kind != headerRow
		if selected {
			style = th.Selection
			line.Clear(style)
		}
		pick := func(s screen.Style) screen.Style {
			if selected {
				return style
			}
			return s
		}

		switch r.kind {
		case headerRow:
			line.Text(0, 0, r.text, th.Bright)
		case stagedRow, changeRow:
			line.Text(2, 0, string(rune(r.letter)), pick(letterStyle(th, r)))
			line.Text(5, 0, shorten(r.entry.Path, w-5), style)
		case commitRow:
			x := line.Text(0, 0, r.commit.Hash, pick(th.Number))
			line.Text(x+1, 0, r.commit.Summary, style)
		case branchRow:
			if r.branch.Current {
				line.Text(2, 0, "*", style)
			}
			x := 4
			if r.branch.Remote {
				x = 6
			}
			line.Text(x, 0, r.branch.Name, style)
		}
	}
}

// Handle moves the selection and runs the commands.
func (l *gitList) Handle(ev input.Event) bool {
	switch ev := ev.(type) {
	case input.Mouse:
		switch {
		case ev.Button == input.WheelUp:
			l.offset = max(l.offset-3, 0)
		case ev.Button == input.WheelDown:
			l.offset = max(min(l.offset+3, len(l.rows)-l.height), 0)
		case ev.Button == input.ButtonLeft && ev.Action == input.Press:
			i := l.offset + ev.Y
			if i >= len(l.rows) || l.rows[i].kind == headerRow {
				return true
			}
			if i == l.selected {
				l.activate(l.rows[i])
			}
			l.selected = i
		default:
			return false
		}
		return true
	case input.Key:
		r, ok := l.current()
		if cmd, found := l.lookup(ev); found && l.command(cmd, r) {
			return true
		}
		if ev.Mod != 0 {
			return false
		}
		page := max(l.height-1, 1)
		switch ev.Code {
		case input.KeyUp:
			l.move(-1)
		case input.KeyDown:
			l.move(1)
		case input.KeyPageUp:
			l.move(-page)
		case input.KeyPageDown:
			l.move(page)
		case input.KeyHome:
			l.move(-len(l.rows))
		case input.KeyEnd:
			l.move(len(l.rows))
		case input.KeyEnter:
			if ok {
				l.activate(r)
			}
		default:
			return false
		}
		return true
	}
	return false
}

// Hints describes the keys of the list.
func (l *gitList) Hints() []ui.Hint {
	return l.hints
}
