package ui

import (
	"github.com/aptecstudio/apcode/internal/i18n"
	"github.com/aptecstudio/apcode/internal/keymap"
	"github.com/aptecstudio/apcode/internal/width"
)

// Hint is a shortcut shown in the status bar.
type Hint struct {
	Key  string
	Text string
}

// Hinter is a widget that tells which keys it uses.
type Hinter interface {
	Hints() []Hint
}

// StatusBar is the last row of the screen. It shows the keys of the focused
// widget and of its containers and, when no window is open, the main
// shortcuts.
type StatusBar struct {
	Commands []keymap.Command // The main shortcuts, in order.
	Right    func() string    // Optional text on the right.
	// Detail is shown on the right instead of Right when it is not empty. It
	// is cut, never left out, and takes up to two thirds of the bar.
	Detail func() string
}

func (s *StatusBar) draw(c Canvas, hints []Hint) {
	style := c.Theme().Status
	c.Clear(style)
	w, _ := c.Size()

	detail := ""
	if s.Detail != nil {
		detail = s.Detail()
	}
	if detail != "" {
		if room := w*2/3 - 1; width.String(detail) > room {
			detail = Ellipsis(detail, max(room, 0))
		}
		n := width.String(detail) + 1
		c.Text(w-n, 0, detail, style)
		// A wider gap tells the detail apart from the shortcuts.
		w -= n + 3
	} else if s.Right != nil {
		if text := s.Right(); text != "" {
			if n := width.String(text) + 1; n < w/2 {
				c.Text(w-n, 0, text, style)
				w -= n + 1
			}
		}
	}

	seen := make(map[string]bool)
	x := 1
	for _, h := range hints {
		if seen[h.Key] {
			continue
		}
		seen[h.Key] = true
		text := h.Key + " " + i18n.Word("hint", h.Text)
		// A hint that does not fit is left out, never cut.
		if n := width.String(text); x+n <= w {
			c.Text(x, 0, text, style)
			x += n + 2
		}
	}
}
