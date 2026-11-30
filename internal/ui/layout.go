package ui

import (
	"github.com/aptecstudio/apcode/internal/input"
	"github.com/aptecstudio/apcode/internal/width"
)

// Pane is one part of a split.
type Pane struct {
	Widget Widget
	// Size is the number of columns or rows of the pane. A pane of size zero
	// takes an equal share of what the others leave.
	Size   int
	Min    int // The smallest size reached by resizing.
	Hidden bool
}

// Split places panes side by side, or one above the other. The boundary
// between two panes can be dragged with the mouse.
type Split struct {
	Vertical bool // Whether the panes are one above the other.
	Gap      int  // The empty cells between two panes.
	Panes    []*Pane

	sizes    []int // The sizes of the last frame, zero for hidden panes.
	dividers []*divider
}

// layout computes the size of every pane inside a space of total cells.
func (s *Split) layout(total int) []int {
	sizes := make([]int, len(s.Panes))
	visible, flexible, fixed := 0, 0, 0
	for i, p := range s.Panes {
		if p.Hidden {
			continue
		}
		visible++
		if p.Size > 0 {
			sizes[i] = p.Size
			fixed += p.Size
		} else {
			flexible++
		}
	}
	free := max(total-s.Gap*max(visible-1, 0), 0)

	// A flexible pane keeps at least its minimum size, so fixed panes are
	// made smaller, starting from the last one.
	reserved := 0
	for _, p := range s.Panes {
		if !p.Hidden && p.Size == 0 {
			reserved += max(p.Min, 1)
		}
	}
	for i := len(sizes) - 1; i >= 0 && fixed+reserved > free; i-- {
		cut := min(sizes[i], fixed+reserved-free)
		sizes[i] -= cut
		fixed -= cut
	}

	rest := max(free-fixed, 0)
	for i, p := range s.Panes {
		if !p.Hidden && p.Size == 0 {
			sizes[i] = rest / flexible
			rest -= sizes[i]
			flexible--
		}
	}
	return sizes
}

// Resize moves the boundary after the pane at index i by delta cells. The pane
// that follows it, among the visible ones, changes by the opposite amount.
func (s *Split) Resize(i, delta int) {
	if i < 0 || i >= len(s.sizes) || s.Panes[i].Hidden {
		return
	}
	j := i + 1
	for j < len(s.Panes) && s.Panes[j].Hidden {
		j++
	}
	if j >= len(s.sizes) {
		return
	}

	a, b := s.Panes[i], s.Panes[j]
	delta = max(delta, max(a.Min, 1)-s.sizes[i])
	delta = min(delta, s.sizes[j]-max(b.Min, 1))
	s.sizes[i] += delta
	s.sizes[j] -= delta

	// Flexible panes stay flexible when the other side can record the size.
	switch {
	case a.Size > 0 && b.Size > 0:
		a.Size, b.Size = s.sizes[i], s.sizes[j]
	case a.Size > 0:
		a.Size = s.sizes[i]
	case b.Size > 0:
		b.Size = s.sizes[j]
	default:
		a.Size = s.sizes[i]
	}
}

// Draw lays out and draws the visible panes.
func (s *Split) Draw(c Canvas) {
	w, h := c.Size()
	total := w
	if s.Vertical {
		total = h
	}
	s.sizes = s.layout(total)
	for len(s.dividers) < len(s.Panes) {
		s.dividers = append(s.dividers, &divider{split: s, index: len(s.dividers)})
	}

	rect := func(at, size int) Rect {
		if s.Vertical {
			return Rect{Y: at, W: w, H: size}
		}
		return Rect{X: at, W: size, H: h}
	}

	at, previous := 0, -1
	var boundaries []func()
	for i, p := range s.Panes {
		if p.Hidden {
			continue
		}
		if previous >= 0 {
			// The divider is the gap, or the first cell of the next pane. It
			// is registered last, so that it wins the click.
			r := rect(at, s.Gap)
			if s.Gap == 0 {
				r = rect(at, 1)
			}
			d := s.dividers[previous]
			boundaries = append(boundaries, func() { c.Sub(r).Clickable(d) })
			at += s.Gap
		}
		p.Widget.Draw(c.Sub(rect(at, s.sizes[i])))
		at += s.sizes[i]
		previous = i
	}
	for _, register := range boundaries {
		register()
	}
}

// divider is the draggable boundary after a pane.
type divider struct {
	split *Split
	index int
	moved int // How far the current drag has moved the boundary.
}

// Draw does nothing: the boundary is the space between the panes.
func (d *divider) Draw(Canvas) {}

// Handle resizes the panes while the mouse is dragged.
func (d *divider) Handle(ev input.Event) bool {
	m, ok := ev.(input.Mouse)
	if !ok || m.Button != input.ButtonLeft {
		return false
	}
	position := m.X
	if d.split.Vertical {
		position = m.Y
	}
	switch m.Action {
	case input.Press:
		d.moved = 0
	case input.Drag:
		// Positions are relative to the boundary at the time of the press.
		before := d.split.sizes[d.index]
		d.split.Resize(d.index, position-d.moved)
		d.moved += d.split.sizes[d.index] - before
	}
	return true
}

// Frame is a box with a title around a widget. It is highlighted when the
// focus is inside it. Its lines are double on the screen and single inside a
// dialog.
type Frame struct {
	Title string
	Body  Widget
}

// Draw shows the body, then the border.
func (f *Frame) Draw(c Canvas) {
	w, h := c.Size()
	mark := c.mark()
	if f.Body != nil {
		f.Body.Draw(c.Sub(Rect{X: 2, Y: 1, W: max(w-4, 0), H: max(h-2, 0)}))
	}

	focused := f.Body != nil && c.focusedSince(mark)
	lines, title := c.Theme().Frame, c.Theme().FrameTitle
	if focused {
		lines, title = c.Theme().FrameFocused, c.Theme().FrameTitleFocused
	}
	if c.dialog {
		c.LineBox(c.Bounds(), c.Base())
		if !focused {
			title = c.Base()
		}
	} else {
		c.Box(c.Bounds(), lines)
	}
	if f.Title != "" && w > 4 {
		text := truncate(f.Title, w-4)
		c.Sub(Rect{X: 1, W: width.String(text) + 2, H: 1}).Text(0, 0, " "+text+" ", title)
	}
}
