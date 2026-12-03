package ui

import (
	"slices"
	"strings"
	"unicode"

	"github.com/aptecstudio/apcode/internal/input"
	"github.com/aptecstudio/apcode/internal/width"
)

// Clipboard keeps the text copied.
type Clipboard interface {
	Get() string
	Set(string)
}

type memoryClipboard struct{ text string }

func (c *memoryClipboard) Get() string  { return c.text }
func (c *memoryClipboard) Set(s string) { c.text = s }

// sharedClipboard is used by the fields that are not given another one.
var sharedClipboard memoryClipboard

// TextField is a one line text input. Given three rows or more, it is shown
// inside a box.
type TextField struct {
	Placeholder string // Shown while the field is empty.
	OnChange    func(string)
	Clipboard   Clipboard // Where copies go, instead of one of this package.
	// Mask, when not zero, is shown in place of every character, as in the field
	// of a secret. A masked field cannot be copied from.
	Mask rune

	text   []rune
	anchor int  // The other end of the selection, when selected is set.
	marked bool // Whether there is a selection.
	cursor int  // The index in text.
	scroll int  // The index of the first character shown.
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
	f.text, f.cursor, f.scroll, f.marked = nil, 0, 0, false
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

// selection returns the selected range, and false when nothing is selected.
func (f *TextField) selection() (start, end int, ok bool) {
	if !f.marked || f.anchor == f.cursor {
		return f.cursor, f.cursor, false
	}
	return min(f.anchor, f.cursor), max(f.anchor, f.cursor), true
}

// Selected returns the selected text.
func (f *TextField) Selected() string {
	start, end, _ := f.selection()
	return string(f.text[start:end])
}

// move puts the cursor at i, extending the selection or dropping it.
func (f *TextField) move(i int, selecting bool) {
	if selecting && !f.marked {
		f.anchor = f.cursor
	}
	f.cursor, f.marked = i, selecting
}

// remove deletes the characters between two positions.
func (f *TextField) remove(start, end int) {
	f.text = slices.Delete(f.text, start, end)
	f.cursor, f.marked = start, false
}

func (f *TextField) clipboard() Clipboard {
	if f.Clipboard != nil {
		return f.Clipboard
	}
	return &sharedClipboard
}

// insert replaces the selection with text. Line breaks and tabs become spaces, and
// other control characters are dropped.
func (f *TextField) insert(s string) {
	s = strings.NewReplacer("\n", " ", "\t", " ").Replace(strings.TrimRight(s, "\r\n"))
	var runes []rune
	for _, r := range s {
		if !unicode.IsControl(r) {
			runes = append(runes, r)
		}
	}
	if start, end, ok := f.selection(); ok {
		f.remove(start, end)
	}
	f.marked = false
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
		if ev.Button != input.ButtonLeft || ev.Action != input.Press && ev.Action != input.Drag {
			return ev.Button == input.ButtonLeft
		}
		at, x := f.scroll, 0
		for ; at < len(f.text); at = f.next(at) {
			x += width.Rune(f.text[at])
			if x > ev.X {
				break
			}
		}
		// A drag selects from where the button was pressed.
		f.move(at, ev.Action == input.Drag || ev.Mod&input.Shift != 0)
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
	start, end, selected := f.selection()
	selecting := k.Mod&input.Shift != 0
	switch mod := k.Mod &^ input.Shift; {
	case k.Code == input.KeyRune && mod == 0:
		f.insert(string(k.Rune))
	case mod == input.Ctrl && k.Code == input.KeyLeft:
		f.move(f.previousWord(f.cursor), selecting)
	case mod == input.Ctrl && k.Code == input.KeyRight:
		f.move(f.nextWord(f.cursor), selecting)
	case mod == input.Ctrl && k.Code == input.KeyBackspace,
		mod == input.Ctrl && k.Code == input.KeyRune && k.Rune == 'w':
		if !selected {
			start = f.previousWord(f.cursor)
		}
		f.remove(start, end)
	case mod == input.Ctrl && k.Code == input.KeyRune && k.Rune == 'a':
		f.anchor, f.cursor, f.marked = 0, len(f.text), true
	// With nothing selected, copy and cut are left to others.
	case mod == input.Ctrl && k.Code == input.KeyRune && k.Rune == 'c' && selected:
		if f.Mask == 0 {
			f.clipboard().Set(f.Selected())
		}
	case mod == input.Ctrl && k.Code == input.KeyRune && k.Rune == 'x' && selected:
		if f.Mask == 0 {
			f.clipboard().Set(f.Selected())
		}
		f.remove(start, end)
	case mod == input.Ctrl && k.Code == input.KeyRune && k.Rune == 'v':
		f.insert(f.clipboard().Get())
	case mod != 0:
		return false
	case k.Code == input.KeyLeft && selected && !selecting:
		f.move(start, false)
	case k.Code == input.KeyRight && selected && !selecting:
		f.move(end, false)
	case k.Code == input.KeyLeft:
		f.move(f.previous(f.cursor), selecting)
	case k.Code == input.KeyRight:
		f.move(f.next(f.cursor), selecting)
	case k.Code == input.KeyHome:
		f.move(0, selecting)
	case k.Code == input.KeyEnd:
		f.move(len(f.text), selecting)
	case k.Code == input.KeyBackspace:
		if !selected {
			start = f.previous(f.cursor)
		}
		f.remove(start, end)
	case k.Code == input.KeyDelete:
		if !selected {
			end = f.next(f.cursor)
		}
		f.remove(start, end)
	default:
		return false
	}
	return true
}

// shown returns what is drawn for some characters of the text.
func (f *TextField) shown(runes []rune) string {
	if f.Mask == 0 {
		return string(runes)
	}
	return strings.Repeat(string(f.Mask), len(runes))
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
	for f.scroll < f.cursor && width.String(f.shown(f.text[f.scroll:f.cursor])) >= w {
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
		c.Text(0, 0, f.shown(f.text[f.scroll:]), style)
	}
	if start, end, ok := f.selection(); ok && focused && end > f.scroll {
		start = max(start, f.scroll)
		x := width.String(f.shown(f.text[f.scroll:start]))
		c.Text(x, 0, f.shown(f.text[start:end]), c.Theme().Selection)
	}
	if focused {
		c.SetCursor(width.String(f.shown(f.text[f.scroll:f.cursor])), 0)
	}
}
