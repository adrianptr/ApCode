package ui

import (
	"github.com/aptecstudio/apcode/internal/input"
	"github.com/aptecstudio/apcode/internal/width"
)

// TabStrip is a row of tabs with one active.
type TabStrip struct {
	Tabs     []string
	Active   int
	OnChange func(int)

	first int // The first tab shown.
	spans []Rect
}

// Select activates a tab. The index wraps around.
func (s *TabStrip) Select(i int) {
	if len(s.Tabs) == 0 {
		return
	}
	i = (i%len(s.Tabs) + len(s.Tabs)) % len(s.Tabs)
	if i != s.Active {
		s.Active = i
		if s.OnChange != nil {
			s.OnChange(i)
		}
	}
}

// Draw shows the tabs, scrolled so that the active one is visible.
func (s *TabStrip) Draw(c Canvas) {
	w, _ := c.Size()
	c = c.Sub(Rect{W: w, H: 1})
	focused := c.Interactive(s)

	size := func(i int) int { return width.String(s.Tabs[i]) + 2 }
	s.Active = max(min(s.Active, len(s.Tabs)-1), 0)
	s.first = max(min(s.first, s.Active), 0)
	for used := 0; s.first < s.Active; s.first++ {
		used = 0
		for i := s.first; i <= s.Active; i++ {
			used += size(i)
		}
		if used <= w {
			break
		}
	}

	s.spans = make([]Rect, len(s.Tabs))
	x := 0
	for i := s.first; i < len(s.Tabs) && x < w; i++ {
		style := c.Base()
		switch {
		case i == s.Active && focused:
			style = c.Theme().Selection
		case i == s.Active:
			style = c.Theme().FrameTitleFocused
		}
		n := c.Text(x, 0, Ellipsis(" "+s.Tabs[i]+" ", w-x), style)
		s.spans[i] = Rect{X: x, W: n, H: 1}
		x += n
	}
}

// Handle changes the active tab with the arrows or with a click.
func (s *TabStrip) Handle(ev input.Event) bool {
	if m, click := isClick(ev); click {
		for i, r := range s.spans {
			if r.Contains(m.X, m.Y) {
				s.Select(i)
			}
		}
		return true
	}
	switch {
	case isKey(ev, input.KeyLeft):
		s.Select(s.Active - 1)
	case isKey(ev, input.KeyRight):
		s.Select(s.Active + 1)
	default:
		return false
	}
	return true
}

// Hints describes the keys of the strip.
func (s *TabStrip) Hints() []Hint {
	return []Hint{{"left/right", "change tab"}}
}
