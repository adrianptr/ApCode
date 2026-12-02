package ui

import "github.com/aptecstudio/apcode/internal/input"

// List is a column of items with one selected, with a scroll bar when they do
// not fit.
type List struct {
	Items      []string
	Selected   int
	OnSelect   func(int)
	OnActivate func(int) // Called by enter or by a click on the selection.

	offset int
	height int
	bar    ScrollBar
	follow bool // Whether the selection moved since the last frame.
}

// Select changes the selection and scrolls to it.
func (l *List) Select(i int) {
	i = max(min(i, len(l.Items)-1), 0)
	l.follow = true
	if i != l.Selected {
		l.Selected = i
		if l.OnSelect != nil {
			l.OnSelect(i)
		}
	}
}

// Draw shows the visible items.
func (l *List) Draw(c Canvas) {
	w, h := c.Size()
	l.height = h
	focused := c.Interactive(l)

	l.Selected = max(min(l.Selected, len(l.Items)-1), 0)
	if l.follow {
		l.offset = max(min(l.offset, l.Selected), l.Selected-h+1)
		l.follow = false
	}
	l.offset = max(min(l.offset, len(l.Items)-h), 0)

	overflow := len(l.Items) > h && w > 1
	if overflow {
		w--
	}
	for y := range h {
		i := l.offset + y
		if i >= len(l.Items) {
			break
		}
		style := c.Base()
		switch {
		case i == l.Selected && focused:
			style = c.Theme().Selection
		case i == l.Selected:
			style = c.Theme().MenuSelected
		}
		row := c.Sub(Rect{Y: y, W: w, H: 1})
		row.Clear(style)
		row.Text(1, 0, Ellipsis(l.Items[i], max(w-2, 0)), style)
	}

	if overflow {
		l.bar.Total, l.bar.Visible, l.bar.Offset = len(l.Items), h, l.offset
		l.bar.OnScroll = func(offset int) { l.offset = offset }
		l.bar.Draw(c.Sub(Rect{X: w, W: 1, H: h}))
	}
}

// Handle moves the selection.
func (l *List) Handle(ev input.Event) bool {
	if d := wheelDelta(ev); d != 0 {
		l.offset = max(min(l.offset+3*d, len(l.Items)-l.height), 0)
		return true
	}
	if m, click := isClick(ev); click {
		i := l.offset + m.Y
		switch {
		case i >= len(l.Items):
		case i == l.Selected:
			l.activate()
		default:
			l.Select(i)
		}
		return true
	}

	page := max(l.height-1, 1)
	switch {
	case isKey(ev, input.KeyUp):
		l.Select(l.Selected - 1)
	case isKey(ev, input.KeyDown):
		l.Select(l.Selected + 1)
	case isKey(ev, input.KeyPageUp):
		l.Select(l.Selected - page)
	case isKey(ev, input.KeyPageDown):
		l.Select(l.Selected + page)
	case isKey(ev, input.KeyHome):
		l.Select(0)
	case isKey(ev, input.KeyEnd):
		l.Select(len(l.Items) - 1)
	case isKey(ev, input.KeyEnter):
		l.activate()
	default:
		return false
	}
	return true
}

func (l *List) activate() {
	if l.OnActivate != nil && l.Selected < len(l.Items) {
		l.OnActivate(l.Selected)
	}
}

// Hints describes the keys of the list.
func (l *List) Hints() []Hint {
	return []Hint{{"up/down", "select"}, {"enter", "open"}}
}
