package editor

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/aptecstudio/apcode/internal/syntax"
)

// maxUndo is the number of steps kept in the history.
const maxUndo = 10000

// change replaces a part of the text.
type change struct {
	at                int
	removed, inserted string
}

// step is what one undo reverses.
type step struct {
	changes                []change
	cursorBefore, anchor   int
	cursorAfter            int
	revisionBefore, number int
}

// replace changes the text between start and end, and records it. The cursor
// is left after the new text.
func (e *Editor) replace(start, end int, text string) {
	c := change{at: start, removed: e.buf.Slice(start, end), inserted: text}
	if e.ReadOnly || c.removed == "" && c.inserted == "" {
		return
	}
	s := e.group
	if s == nil {
		s = &step{cursorBefore: e.cursor, anchor: e.anchor, revisionBefore: e.revision}
	}
	s.changes = append(s.changes, c)
	e.apply(start, len(c.removed), text)
	e.cursor, e.anchor, e.goal = start+len(text), -1, -1
	if e.group == nil {
		e.push(*s)
	}
}

// apply changes the buffer and what depends on it.
func (e *Editor) apply(at, remove int, insert string) {
	e.view.changed(e.buf.LineOf(at))
	e.buf.Delete(at, remove)
	e.buf.Insert(at, insert)
	e.view.follow = true
}

// push adds a step to the history.
func (e *Editor) push(s step) {
	e.last++
	s.number, s.cursorAfter = e.last, e.cursor
	e.undo = append(e.undo, s)
	if len(e.undo) > maxUndo {
		e.undo = slices.Delete(e.undo, 0, len(e.undo)-maxUndo)
	}
	e.redo = nil
	e.revision = s.number
	e.merge = false
	e.notify()
}

func (e *Editor) notify() {
	if e.OnChange != nil {
		e.OnChange()
	}
}

// begin and end make the changes between them a single step.
func (e *Editor) begin() {
	e.group = &step{cursorBefore: e.cursor, anchor: e.anchor, revisionBefore: e.revision}
}

func (e *Editor) end() {
	s := e.group
	e.group = nil
	if len(s.changes) > 0 {
		e.push(*s)
	}
}

// typeText inserts a character typed by the user. The characters of a word are
// undone together.
func (e *Editor) typeText(text string) {
	start, end, selected := e.Selection()
	if e.merge && !selected && len(e.undo) > 0 {
		top := &e.undo[len(e.undo)-1]
		c := &top.changes[len(top.changes)-1]
		previous, _ := utf8.DecodeLastRuneInString(c.inserted)
		first, _ := utf8.DecodeRuneInString(text)
		if len(top.changes) == 1 && c.at+len(c.inserted) == start &&
			(unicode.IsSpace(first) || !unicode.IsSpace(previous)) {
			e.apply(start, 0, text)
			c.inserted += text
			e.cursor, e.anchor, e.goal = start+len(text), -1, -1
			e.last++
			top.number, top.cursorAfter, e.revision = e.last, e.cursor, e.last
			e.redo = nil
			e.notify()
			return
		}
	}
	e.replace(start, end, text)
	e.merge = true
}

// Insert replaces the selection with text. Line endings are normalized.
func (e *Editor) Insert(text string) {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	start, end, _ := e.Selection()
	e.replace(start, end, strings.ToValidUTF8(text, "�"))
}

// Undo reverses the last step.
func (e *Editor) Undo() {
	if len(e.undo) == 0 {
		return
	}
	s := e.undo[len(e.undo)-1]
	e.undo = e.undo[:len(e.undo)-1]
	for i := len(s.changes) - 1; i >= 0; i-- {
		c := s.changes[i]
		e.apply(c.at, len(c.inserted), c.removed)
	}
	e.redo = append(e.redo, s)
	e.cursor, e.anchor, e.revision = s.cursorBefore, s.anchor, s.revisionBefore
	e.merge, e.goal = false, -1
	e.notify()
}

// Redo applies again the last step undone.
func (e *Editor) Redo() {
	if len(e.redo) == 0 {
		return
	}
	s := e.redo[len(e.redo)-1]
	e.redo = e.redo[:len(e.redo)-1]
	for _, c := range s.changes {
		e.apply(c.at, len(c.removed), c.inserted)
	}
	e.undo = append(e.undo, s)
	e.cursor, e.anchor, e.revision = s.cursorAfter, -1, s.number
	e.merge, e.goal = false, -1
	e.notify()
}

// wholeLine returns the range of the current line with its line break.
func (e *Editor) wholeLine() (start, end int) {
	l := e.buf.LineOf(e.cursor)
	return e.buf.LineStart(l), e.buf.LineStart(l + 1)
}

// Copy puts the selection, or else the current line, on the clipboard.
func (e *Editor) Copy() {
	start, end, ok := e.Selection()
	if !ok {
		start, end = e.wholeLine()
	}
	if end > start {
		e.Clipboard.Set(e.buf.Slice(start, end))
	}
}

// Cut copies and removes.
func (e *Editor) Cut() {
	e.Copy()
	start, end, ok := e.Selection()
	if !ok {
		start, end = e.wholeLine()
	}
	e.replace(start, end, "")
}

// Paste inserts the clipboard.
func (e *Editor) Paste() {
	if text := e.Clipboard.Get(); text != "" {
		e.Insert(text)
	}
}

// backspace removes the selection or the character before the cursor. In an
// indentation made of spaces it goes back to the previous step.
func (e *Editor) backspace() {
	start, end, ok := e.Selection()
	if !ok {
		start = e.previous(e.cursor)
		l := e.buf.LineOf(e.cursor)
		before := e.buf.Slice(e.buf.LineStart(l), e.cursor)
		if !e.IndentTabs && before != "" && strings.Trim(before, " ") == "" {
			n := (len(before)-1)%e.IndentWidth + 1
			start = e.cursor - n
		}
	}
	e.replace(start, end, "")
}

// newline starts a line with the indentation of the current one.
func (e *Editor) newline() {
	start, end, _ := e.Selection()
	l := e.buf.LineOf(start)
	before := e.buf.Slice(e.buf.LineStart(l), start)
	indent := before[:len(before)-len(strings.TrimLeft(before, " \t"))]
	e.replace(start, end, "\n"+indent)
}

func (e *Editor) indentUnit() string {
	if e.IndentTabs {
		return "\t"
	}
	return strings.Repeat(" ", e.IndentWidth)
}

// selectedLines returns the first and the last line touched by the selection.
func (e *Editor) selectedLines() (first, last int) {
	start, end, ok := e.Selection()
	first, last = e.buf.LineOf(start), e.buf.LineOf(end)
	// A selection that ends at the start of a line does not include it.
	if ok && last > first && end == e.buf.LineStart(last) {
		last--
	}
	return first, last
}

// indent handles the tab key: it inserts one step of indentation, or indents
// every line of a selection that spans several.
func (e *Editor) indent() {
	first, last := e.selectedLines()
	start, end, ok := e.Selection()
	if !ok || e.buf.LineOf(start) == e.buf.LineOf(end) {
		unit := e.indentUnit()
		if !e.IndentTabs {
			l := e.buf.LineOf(start)
			column := columns(e.buf.Slice(e.buf.LineStart(l), start), e.TabWidth)
			unit = unit[:e.IndentWidth-column%e.IndentWidth]
		}
		e.Insert(unit)
		return
	}
	e.eachLine(first, last, func(text string) (remove int, insert string) {
		if text == "" {
			return 0, ""
		}
		return 0, e.indentUnit()
	})
}

// outdent removes one step of indentation from the selected lines.
func (e *Editor) outdent() {
	first, last := e.selectedLines()
	e.eachLine(first, last, func(text string) (remove int, insert string) {
		if strings.HasPrefix(text, "\t") {
			return 1, ""
		}
		n := 0
		for n < len(text) && n < e.IndentWidth && text[n] == ' ' {
			n++
		}
		return n, ""
	})
}

// eachLine changes the start of the lines, as one step, keeping the selection
// over the same text.
func (e *Editor) eachLine(first, last int, edit func(text string) (int, string)) {
	cursor, anchor := e.cursor, e.anchor
	e.begin()
	for l := first; l <= last; l++ {
		at := e.buf.LineStart(l)
		remove, insert := edit(e.buf.Line(l))
		if remove == 0 && insert == "" {
			continue
		}
		// Positions after the change move with the text.
		shift := func(p int) int {
			switch {
			case p < 0 || p < at:
				return p
			case p < at+remove:
				return at + len(insert)
			case p == at && remove == 0:
				return p
			}
			return p - remove + len(insert)
		}
		e.replace(at, at+remove, insert)
		cursor, anchor = shift(cursor), shift(anchor)
	}
	e.end()
	e.cursor, e.anchor = cursor, anchor
	if n := len(e.undo); n > 0 {
		e.undo[n-1].cursorAfter = cursor
	}
}

// detectIndent finds how the text is indented.
func detectIndent(text string, lang *syntax.Language) (tabs bool, size int) {
	name := ""
	if lang != nil {
		name = lang.Name
	}
	tabs, size = true, 4
	switch name {
	case "yaml", "json", "html", "css", "scss", "javascript", "typescript":
		tabs, size = false, 2
	case "python", "rust", "php", "java", "sql", "markdown", "toml", "c", "c++":
		tabs = false
	}

	// The width of a space indentation is the most common growth between a
	// line and the next.
	tabbed, spaced, previous := 0, 0, 0
	steps := make(map[int]int)
	for i, line := range strings.SplitN(text, "\n", 2001) {
		if i == 2000 {
			break
		}
		if strings.HasPrefix(line, "\t") {
			tabbed++
			continue
		}
		n := len(line) - len(strings.TrimLeft(line, " "))
		if n == len(line) {
			continue
		}
		// A single space is usually the body of a comment.
		if n > 1 {
			spaced++
		}
		// A growth of one column is usually the body of a comment.
		if d := n - previous; d >= 2 && d <= 8 {
			steps[d]++
		}
		previous = n
	}

	switch {
	case tabbed == 0 && spaced == 0:
		return tabs, size
	case tabbed >= spaced:
		return true, 4
	}
	best := 0
	for d := 2; d <= 8; d++ {
		if steps[d] > steps[best] {
			best = d
		}
	}
	if best == 0 {
		best = size
	}
	return false, best
}
