// Package editor is the text editor widget: cursor, selection, undo, soft
// wrap, indentation and highlighting over a piece table.
package editor

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/aptecstudio/apcode/internal/buffer"
	"github.com/aptecstudio/apcode/internal/input"
	"github.com/aptecstudio/apcode/internal/keymap"
	"github.com/aptecstudio/apcode/internal/syntax"
	"github.com/aptecstudio/apcode/internal/ui"
)

// The commands that the editor reads from the keymap while it has the focus.
const (
	Copy      keymap.Command = "copy"
	Cut       keymap.Command = "cut"
	Paste     keymap.Command = "paste"
	Undo      keymap.Command = "undo"
	Redo      keymap.Command = "redo"
	SelectAll keymap.Command = "select all"
)

// Clipboard keeps the text copied.
type Clipboard interface {
	Get() string
	Set(string)
}

type memoryClipboard struct{ text string }

func (c *memoryClipboard) Get() string  { return c.text }
func (c *memoryClipboard) Set(s string) { c.text = s }

// textCache is the text of the buffer, kept until the buffer changes.
type textCache struct {
	value   string
	buf     *buffer.Buffer
	version uint64
	valid   bool
}

// Editor edits one text. Offsets are bytes of the UTF-8 content, whose lines
// end with "\n".
type Editor struct {
	text textCache
	// ReadOnly keeps the text from being changed by the user.
	ReadOnly bool
	// Plain makes a text box of the editor: no line numbers, no current line,
	// and the tab key moves the focus.
	Plain       bool
	Placeholder string    // Shown while a plain editor is empty.
	Keys        []ui.Hint // Replaces the usual hints, when set.
	// Wrap breaks long lines on the screen, without changing the text.
	Wrap bool
	// IndentTabs and IndentWidth say what the tab key inserts. TabWidth is
	// the width of a tab character on the screen.
	IndentTabs  bool
	IndentWidth int
	TabWidth    int
	// Lookup finds the command bound to a key.
	Lookup    func(input.Key) (keymap.Command, bool)
	Clipboard Clipboard
	// Before, when set, sees every key first. A key that it returns true for is
	// not used by the editor.
	Before func(input.Key) bool
	// Submit, when set, takes enter, or shift+enter with its argument true,
	// and alt+enter adds the line break instead.
	Submit func(shift bool)
	// OnChange is called after every change of the text.
	OnChange func()

	buf    *buffer.Buffer
	lang   *syntax.Language
	cursor int
	anchor int // The other end of the selection, or -1.
	goal   int // The column kept while moving up and down, or -1.

	undo, redo []step
	revision   int // The number of the current content.
	saved      int // The number of the content on the disk.
	last       int // The number given to the latest content.
	merge      bool
	group      *step

	view view
}

// New returns an editor of text. The language may be nil. The indentation is
// the one found in the text, or else the usual one of the language.
func New(text string, lang *syntax.Language) *Editor {
	e := &Editor{
		TabWidth:  4,
		Clipboard: &memoryClipboard{},
		buf:       buffer.New(text),
		lang:      lang,
		anchor:    -1,
		goal:      -1,
	}
	e.IndentTabs, e.IndentWidth = detectIndent(text, lang)
	return e
}

// AutoIndent makes the tab key insert what the text and the language say, as
// when the editor was made.
func (e *Editor) AutoIndent() {
	e.IndentTabs, e.IndentWidth = detectIndent(e.Text(), e.lang)
}

// Language returns the language used for highlighting, or nil.
func (e *Editor) Language() *syntax.Language {
	return e.lang
}

// Text returns the whole content.
func (e *Editor) Text() string {
	// The text of a large file is copied once for each change, not for each use.
	if e.text.valid && e.text.buf == e.buf && e.text.version == e.buf.Version() {
		return e.text.value
	}
	value := e.buf.String()
	e.text.value, e.text.buf, e.text.version, e.text.valid = value, e.buf, e.buf.Version(), true
	return value
}

// Lines returns the number of lines.
func (e *Editor) Lines() int {
	return e.buf.Lines()
}

// Modified reports whether the text differs from the saved one.
func (e *Editor) Modified() bool {
	return e.revision != e.saved
}

// Revision identifies the current content: it changes with every change of
// the text.
func (e *Editor) Revision() int {
	return e.revision
}

// MarkSaved records that the current text is on the disk.
func (e *Editor) MarkSaved() {
	e.saved = e.revision
	e.merge = false
}

// MarkModified records that the text is not on the disk, for example because
// the file was removed.
func (e *Editor) MarkModified() {
	e.saved = -1
	e.merge = false
}

// Reset replaces the content with a text read again from the disk. The cursor
// stays at the same line and column when possible, and the history is lost.
func (e *Editor) Reset(text string) {
	line, column := e.Position()
	top := e.view.top
	e.buf = buffer.New(text)
	e.undo, e.redo, e.group = nil, nil, nil
	e.revision, e.saved, e.last, e.merge = 0, 0, 0, false
	e.anchor, e.goal = -1, -1
	e.view.reset()
	e.GoTo(line, column)
	e.view.top = min(top, e.buf.Lines()-1)
}

// Position returns the line and the column of the cursor, counted from one.
// The column counts characters.
func (e *Editor) Position() (line, column int) {
	l := e.buf.LineOf(e.cursor)
	return l + 1, utf8.RuneCountInString(e.buf.Slice(e.buf.LineStart(l), e.cursor)) + 1
}

// GoTo moves the cursor to a line and a column, counted from one.
func (e *Editor) GoTo(line, column int) {
	l := max(min(line-1, e.buf.Lines()-1), 0)
	text := e.buf.Line(l)
	at := 0
	for i := 1; i < column && at < len(text); i++ {
		at += clusterEnd(text, at) - at
	}
	e.moveTo(e.buf.LineStart(l)+at, false)
}

// Selection returns the selected range, and false when nothing is selected.
func (e *Editor) Selection() (start, end int, ok bool) {
	if e.anchor < 0 || e.anchor == e.cursor {
		return e.cursor, e.cursor, false
	}
	return min(e.anchor, e.cursor), max(e.anchor, e.cursor), true
}

// Selected returns the selected text.
func (e *Editor) Selected() string {
	start, end, _ := e.Selection()
	return e.buf.Slice(start, end)
}

// SelectAll selects the whole text.
func (e *Editor) SelectAll() {
	e.anchor, e.cursor = 0, e.buf.Len()
	e.merge, e.goal = false, -1
}

// moveTo moves the cursor, extending the selection or dropping it.
func (e *Editor) moveTo(offset int, selecting bool) {
	switch {
	case !selecting:
		e.anchor = -1
	case e.anchor < 0:
		e.anchor = e.cursor
	}
	e.cursor = max(min(offset, e.buf.Len()), 0)
	e.merge, e.goal = false, -1
	e.view.follow = true
}

// clusterEnd returns the end of the character that starts at i, with its
// combining marks.
func clusterEnd(line string, i int) int {
	_, n := utf8.DecodeRuneInString(line[i:])
	i += n
	for i < len(line) {
		r, n := utf8.DecodeRuneInString(line[i:])
		if !combines(r) {
			break
		}
		i += n
	}
	return i
}

// maxCluster is the number of bytes looked at to find a character and its
// combining marks.
const maxCluster = 128

// next returns the offset of the character after the one at offset.
func (e *Editor) next(offset int) int {
	l := e.buf.LineOf(offset)
	end := e.buf.LineEnd(l)
	if offset >= end {
		return min(offset+1, e.buf.Len())
	}
	// A window is enough to hold a character with its marks.
	window := e.buf.Slice(offset, min(offset+maxCluster, end))
	return offset + clusterEnd(window, 0)
}

// previous returns the offset of the character before offset.
func (e *Editor) previous(offset int) int {
	l := e.buf.LineOf(offset)
	start := e.buf.LineStart(l)
	if offset <= start {
		return max(offset-1, 0)
	}
	from := max(offset-maxCluster, start)
	text := e.buf.Slice(from, offset)
	i := len(text)
	for i > 0 {
		r, n := utf8.DecodeLastRuneInString(text[:i])
		i -= n
		if !combines(r) {
			break
		}
	}
	return from + i
}

// class tells words, spaces and the rest apart.
func class(r rune) int {
	switch {
	case unicode.IsSpace(r):
		return 0
	case r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) || combines(r):
		return 1
	}
	return 2
}

func (e *Editor) runeAt(offset int) rune {
	r, _ := utf8.DecodeRuneInString(e.buf.Slice(offset, offset+utf8.UTFMax))
	return r
}

func (e *Editor) runeBefore(offset int) rune {
	r, _ := utf8.DecodeLastRuneInString(e.buf.Slice(offset-utf8.UTFMax, offset))
	return r
}

// nextWord returns the end of the word after offset.
func (e *Editor) nextWord(offset int) int {
	n := e.buf.Len()
	if offset < n && e.runeAt(offset) == '\n' {
		offset++
	}
	for offset < n && e.runeAt(offset) != '\n' && class(e.runeAt(offset)) == 0 {
		offset = e.next(offset)
	}
	if offset < n && e.runeAt(offset) != '\n' {
		for c := class(e.runeAt(offset)); offset < n && class(e.runeAt(offset)) == c; {
			offset = e.next(offset)
		}
	}
	return offset
}

// previousWord returns the start of the word before offset.
func (e *Editor) previousWord(offset int) int {
	if offset > 0 && e.runeBefore(offset) == '\n' {
		offset--
	}
	for offset > 0 && e.runeBefore(offset) != '\n' && class(e.runeBefore(offset)) == 0 {
		offset = e.previous(offset)
	}
	if offset > 0 && e.runeBefore(offset) != '\n' {
		for c := class(e.runeBefore(offset)); offset > 0 && class(e.runeBefore(offset)) == c; {
			offset = e.previous(offset)
		}
	}
	return offset
}

// home returns the first character of the line that is not a space, or the
// start of the line when the cursor is already there.
func (e *Editor) home() int {
	l := e.buf.LineOf(e.cursor)
	start := e.buf.LineStart(l)
	text := e.buf.Line(l)
	indented := start + len(text) - len(strings.TrimLeft(text, " \t"))
	if e.cursor == indented {
		return start
	}
	return indented
}
