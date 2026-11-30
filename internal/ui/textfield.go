package ui

import (
	"slices"
	"strings"
	"unicode"

	"github.com/aptecstudio/apcode/internal/input"
	"github.com/aptecstudio/apcode/internal/width"
)

// TextField is a one line text input. Given three rows or more, it is shown
// inside a box.
type TextField struct {
	Placeholder string // Shown while the field is empty.
	OnChange    func(string)

	text   []rune
	cursor int // The index in text.
	scroll int // The index of the first character shown.
}

// NewTextField returns a field that holds the given text.
func NewTextField(text string) *TextField {
	f := &TextField{}
	f.SetText(text)
	return f
}

// Text returns the content of the field.
func (f *TextField) Text() string {
	return string(f.text)
}

// SetText replaces the content and puts the cursor at the end.
func (f *TextField) SetText(s string) {
	f.text, f.cursor, f.scroll = nil, 0, 0
	f.insert(s)
}

// next and previous return the boundaries of characters, keeping each one
// together with its combining marks.
func (f *TextField) next(i int) int {
	for i < len(f.text) {
		i++
		if i == len(f.text) || width.Rune(f.text[i]) > 0 {
			break
		}
	}
	return i
}

func (f *TextField) previous(i int) int {
	for i > 0 {
		i--
		if width.Rune(f.text[i]) > 0 {
			break
		}
	}
	return i
}

func (f *TextField) nextWord(i int) int {
	for i < len(f.text) && unicode.IsSpace(f.text[i]) {
		i++
	}
	for i < len(f.text) && !unicode.IsSpace(f.text[i]) {
		i++
	}
	return i
}

func (f *TextField) previousWord(i int) int {
	for i > 0 && unicode.IsSpace(f.text[i-1]) {
		i--
	}
	for i > 0 && !unicode.IsSpace(f.text[i-1]) {
		i--
	}
	return i
}

// insert adds text at the cursor. Line breaks and tabs become spaces, and
// other control characters are dropped.
func (f *TextField) insert(s string) {
	s = strings.NewReplacer("\n", " ", "\t", " ").Replace(strings.TrimRight(s, "\r\n"))
	var runes []rune
	for _, r := range s {
		if !unicode.IsControl(r) {
			runes = append(runes, r)
		}
	}
	f.text = slices.Insert(f.text, f.cursor, runes...)
	f.cursor += len(runes)
}

// Handle edits the text.
func (f *TextField) Handle(ev input.Event) bool {
	before := f.Text()
	switch ev := ev.(type) {
	case input.Paste:
		f.insert(ev.Text)
	case input.Mouse:
		if ev.Action != input.Press || ev.Button != input.ButtonLeft {
			return false
		}
		x := 0
		for f.cursor = f.scroll; f.cursor < len(f.text); f.cursor = f.next(f.cursor) {
			x += width.Rune(f.text[f.cursor])
			if x > ev.X {
				break
			}
		}
	case input.Key:
		if !f.handleKey(ev) {
			return false
		}
	default:
		return false
	}

	if after := f.Text(); after != before && f.OnChange != nil {
		f.OnChange(after)
	}
	return true
}

func (f *TextField) handleKey(k input.Key) bool {
	switch {
	case k.Code == input.KeyRune && k.Mod&(input.Ctrl|input.Alt) == 0:
		f.insert(string(k.Rune))
	case k.Mod == input.Ctrl && k.Code == input.KeyLeft:
		f.cursor = f.previousWord(f.cursor)
	case k.Mod == input.Ctrl && k.Code == input.KeyRight:
		f.cursor = f.nextWord(f.cursor)
	case k.Mod == input.Ctrl && k.Code == input.KeyBackspace,
		k.Mod == input.Ctrl && k.Code == input.KeyRune && k.Rune == 'w':
		start := f.previousWord(f.cursor)
		f.text = slices.Delete(f.text, start, f.cursor)
		f.cursor = start
	case k.Mod != 0:
		return false
	case k.Code == input.KeyLeft:
		f.cursor = f.previous(f.cursor)
	case k.Code == input.KeyRight:
		f.cursor = f.next(f.cursor)
	case k.Code == input.KeyHome:
		f.cursor = 0
	case k.Code == input.KeyEnd:
		f.cursor = len(f.text)
	case k.Code == input.KeyBackspace:
		start := f.previous(f.cursor)
		f.text = slices.Delete(f.text, start, f.cursor)
		f.cursor = start
	case k.Code == input.KeyDelete:
		f.text = slices.Delete(f.text, f.cursor, f.next(f.cursor))
	default:
		return false
	}
	return true
}

// Draw shows the part of the text around the cursor.
func (f *TextField) Draw(c Canvas) {
	w, h := c.Size()
	style := c.Field()
	boxed := h >= 3 && w >= 3
	if boxed {
		style = c.Base()
		c.LineBox(Rect{W: w, H: 3}, style)
		c = c.Sub(Rect{X: 1, Y: 1, W: w - 2, H: 1})
		w -= 2
	} else {
		c = c.Sub(Rect{W: w, H: 1})
	}
	focused := c.Interactive(f)
	c.Clear(style)

	// Keep the cursor, which takes one cell, inside the field.
	f.scroll = min(f.scroll, f.cursor)
	for f.scroll < f.cursor && width.String(string(f.text[f.scroll:f.cursor])) >= w {
		f.scroll = f.next(f.scroll)
	}

	if len(f.text) == 0 {
		dim := style
		dim.Fg = c.Secondary().Fg
		if dim.Fg == dim.Bg {
			dim.Fg = style.Fg
		}
		c.Text(0, 0, f.Placeholder, dim)
	} else {
		c.Text(0, 0, string(f.text[f.scroll:]), style)
	}
	if focused {
		c.SetCursor(width.String(string(f.text[f.scroll:f.cursor])), 0)
	}
}
