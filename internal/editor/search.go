package editor

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// matches returns the ranges of query inside a line, without overlaps.
func matches(line, query string, matchCase bool) [][2]int {
	if query == "" {
		return nil
	}
	var found [][2]int
	for i := 0; i < len(line); {
		if end, ok := matchAt(line, i, query, matchCase); ok {
			found = append(found, [2]int{i, end})
			i = end
			continue
		}
		_, n := utf8.DecodeRuneInString(line[i:])
		i += n
	}
	return found
}

func matchAt(line string, at int, query string, matchCase bool) (int, bool) {
	if matchCase {
		return at + len(query), strings.HasPrefix(line[at:], query)
	}
	for _, q := range query {
		if at >= len(line) {
			return 0, false
		}
		r, n := utf8.DecodeRuneInString(line[at:])
		if unicode.ToLower(r) != unicode.ToLower(q) {
			return 0, false
		}
		at += n
	}
	return at, true
}

// Find selects the next occurrence of query after the cursor, or the previous
// one, going around the end of the text. A query holds no line break.
func (e *Editor) Find(query string, matchCase, backwards bool) bool {
	start, end, _ := e.Selection()
	from := end
	if backwards {
		from = start
	}
	first := e.buf.LineOf(from)
	n := e.buf.Lines()

	// The first line is visited again at the end, for the other part of it.
	for i := 0; i <= n; i++ {
		l := (first + i) % n
		if backwards {
			l = ((first-i)%n + n) % n
		}
		base := e.buf.LineStart(l)
		found := matches(e.buf.Line(l), query, matchCase)
		if backwards {
			slices.Reverse(found)
		}
		for _, m := range found {
			if i == 0 && (backwards && base+m[1] > from || !backwards && base+m[0] < from) {
				continue
			}
			e.moveTo(base+m[0], false)
			e.moveTo(base+m[1], true)
			return true
		}
	}
	return false
}

// Count returns the number of occurrences of query.
func (e *Editor) Count(query string, matchCase bool) int {
	total := 0
	for l := range e.buf.Lines() {
		total += len(matches(e.buf.Line(l), query, matchCase))
	}
	return total
}

// Replace replaces the selection when it is an occurrence of query, then
// selects the next one. It reports whether something was replaced.
func (e *Editor) Replace(query, replacement string, matchCase bool) bool {
	selected := e.Selected()
	end, ok := 0, false
	if selected != "" {
		end, ok = matchAt(selected, 0, query, matchCase)
		ok = ok && end == len(selected)
	}
	if ok {
		e.Insert(replacement)
	}
	e.Find(query, matchCase, false)
	return ok
}

// ReplaceAll replaces every occurrence, as a single step, and returns how
// many.
func (e *Editor) ReplaceAll(query, replacement string, matchCase bool) int {
	total := 0
	e.begin()
	// From the end, so that the earlier offsets do not move.
	for l := e.buf.Lines() - 1; l >= 0; l-- {
		base := e.buf.LineStart(l)
		found := matches(e.buf.Line(l), query, matchCase)
		for i := len(found) - 1; i >= 0; i-- {
			e.replace(base+found[i][0], base+found[i][1], replacement)
			total++
		}
	}
	e.end()
	return total
}
