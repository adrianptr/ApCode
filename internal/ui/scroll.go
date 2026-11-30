package ui

import "github.com/aptecstudio/apcode/internal/input"

// ScrollBar is a vertical bar, one column wide, that shows which part of a
// content is visible and moves it with the mouse.
type ScrollBar struct {
	Total    int // The number of rows of the content.
	Visible  int // The number of rows shown.
	Offset   int // The first row shown.
	OnScroll func(offset int)

	height int
}

// thumb returns the position and size of the thumb inside a track.
func (s *ScrollBar) thumb(track int) (start, size int) {
	if track <= 0 || s.Total <= s.Visible {
		return 0, max(track, 0)
	}
	size = max(track*s.Visible/s.Total, 1)
	last := s.Total - s.Visible
	return ((track-size)*min(s.Offset, last) + last/2) / last, size
}

// Draw shows the arrows, the track and the thumb.
func (s *ScrollBar) Draw(c Canvas) {
	_, h := c.Size()
	s.height = h
	c = c.Sub(Rect{W: 1, H: h})
	c.Clickable(s)

	style := c.Base()
	start, size := s.thumb(h - 2)
	c.Text(0, 0, "▲", style)
	for y := range max(h-2, 0) {
		mark := "│"
		if y >= start && y < start+size {
			mark = "█"
		}
		c.Text(0, y+1, mark, style)
	}
	c.Text(0, h-1, "▼", style)
}

// Handle scrolls by one row with the arrows, by one page with a click on the
// track, and follows a drag.
func (s *ScrollBar) Handle(ev input.Event) bool {
	m, ok := ev.(input.Mouse)
	if !ok {
		return false
	}

	offset := s.Offset
	start, size := s.thumb(s.height - 2)
	switch {
	case wheelDelta(ev) != 0:
		offset += 3 * wheelDelta(ev)
	case m.Action == input.Drag:
		if free := s.height - 2 - size; free > 0 {
			offset = (m.Y - 1 - size/2) * (s.Total - s.Visible) / free
		}
	case m.Action != input.Press || m.Button != input.ButtonLeft:
		return true
	case m.Y == 0:
		offset--
	case m.Y == s.height-1:
		offset++
	case m.Y-1 < start:
		offset -= s.Visible
	case m.Y-1 >= start+size:
		offset += s.Visible
	}

	offset = max(min(offset, s.Total-s.Visible), 0)
	if offset != s.Offset {
		s.Offset = offset
		if s.OnScroll != nil {
			s.OnScroll(offset)
		}
	}
	return true
}
