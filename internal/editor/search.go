package editor

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/aptecstudio/apcode/internal/i18n"
)

// Search says what to look for. The text is searched as a whole, so a
// pattern can contain line breaks and its matches can span several lines.
// Empty matches are ignored.
type Search struct {
	Pattern   string
	MatchCase bool
	WholeWord bool // Whether a match cannot be part of a longer word.
	Regexp    bool // Whether the pattern is a regular expression.
}

// ErrExpression reports an invalid regular expression.
var ErrExpression = i18n.Err("search.invalid_expression")

// matcher is a compiled search.
type matcher struct {
	search     Search
	expression *regexp.Regexp // Set for a regular expression.
}

// compile prepares a search. In an expression, ^ and $ stand for the start and
// the end of every line, and a whole word is limited by \b on both sides.
func (s Search) compile() (matcher, error) {
	m := matcher{search: s}
	if !s.Regexp {
		return m, nil
	}
	pattern := s.Pattern
	if s.WholeWord {
		pattern = `\b(?:` + pattern + `)\b`
	}
	flags := "(?m)"
	if !s.MatchCase {
		flags = "(?mi)"
	}
	var err error
	if m.expression, err = regexp.Compile(flags + pattern); err != nil {
		return m, ErrExpression
	}
	return m, nil
}

// find returns the matches inside a text, without overlaps. Each one starts
// with its first and last byte; those of an expression go on with its groups.
func (m matcher) find(text string) [][]int {
	if m.search.Pattern == "" {
		return nil
	}
	if m.expression != nil {
		all := m.expression.FindAllStringSubmatchIndex(text, -1)
		return slices.DeleteFunc(all, func(x []int) bool { return x[0] == x[1] })
	}

	var found [][]int
	for i := 0; i < len(text); {
		if end, ok := matchAt(text, i, m.search.Pattern, m.search.MatchCase); ok &&
			(!m.search.WholeWord || wholeWord(text, i, end)) {
			found = append(found, []int{i, end})
			i = end
			continue
		}
		_, n := utf8.DecodeRuneInString(text[i:])
		i += n
	}
	return found
}

// isWordRune reports whether r is part of a word.
func isWordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

// wholeWord reports whether text[start:end] is not glued to a word on a side
// where it starts or ends with a letter, a digit or an underscore.
func wholeWord(text string, start, end int) bool {
	first, _ := utf8.DecodeRuneInString(text[start:end])
	last, _ := utf8.DecodeLastRuneInString(text[start:end])
	if before, _ := utf8.DecodeLastRuneInString(text[:start]); isWordRune(first) && isWordRune(before) {
		return false
	}
	after, _ := utf8.DecodeRuneInString(text[end:])
	return !(isWordRune(last) && isWordRune(after))
}

// replacement returns the text that replaces a match of text. For an
// expression, $1 and ${name} stand for its groups.
func (m matcher) replacement(text string, match []int, with string) string {
	if m.expression == nil {
		return with
	}
	return string(m.expression.ExpandString(nil, with, text, match))
}

func matchAt(text string, at int, query string, matchCase bool) (int, bool) {
	if matchCase {
		return at + len(query), strings.HasPrefix(text[at:], query)
	}
	for _, q := range query {
		if at >= len(text) {
			return 0, false
		}
		r, n := utf8.DecodeRuneInString(text[at:])
		if unicode.ToLower(r) != unicode.ToLower(q) {
			return 0, false
		}
		at += n
	}
	return at, true
}

// Find selects the next match after the cursor, or the previous one, going
// around the end of the text.
func (e *Editor) Find(s Search, backwards bool) (bool, error) {
	m, err := s.compile()
	if err != nil {
		return false, err
	}
	return e.find(m, backwards), nil
}

func (e *Editor) find(m matcher, backwards bool) bool {
	found := m.find(e.Text())
	if len(found) == 0 {
		return false
	}
	start, end, _ := e.Selection()
	// Without a match after the cursor, the search goes around the text.
	pick := found[0]
	if backwards {
		pick = found[len(found)-1]
		for _, x := range slices.Backward(found) {
			if x[1] <= start {
				pick = x
				break
			}
		}
	} else {
		for _, x := range found {
			if x[0] >= end {
				pick = x
				break
			}
		}
	}
	e.moveTo(pick[0], false)
	e.moveTo(pick[1], true)
	return true
}

// Count returns the number of matches.
func (e *Editor) Count(s Search) (int, error) {
	m, err := s.compile()
	if err != nil {
		return 0, err
	}
	return len(m.find(e.Text())), nil
}

// Replace replaces the selection when it is a match, then selects the next
// one. It reports whether something was replaced.
func (e *Editor) Replace(s Search, with string) (bool, error) {
	m, err := s.compile()
	if err != nil {
		return false, err
	}
	replaced := false
	if start, end, ok := e.Selection(); ok {
		// The match is searched in the whole text, where ^, $ and \b have a
		// meaning.
		text := e.Text()
		for _, x := range m.find(text) {
			if x[0] == start && x[1] == end {
				e.Insert(m.replacement(text, x, with))
				replaced = true
				break
			}
		}
	}
	e.find(m, false)
	return replaced, nil
}

// ReplaceAll replaces every match, as a single step, and returns how many.
func (e *Editor) ReplaceAll(s Search, with string) (int, error) {
	m, err := s.compile()
	if err != nil {
		return 0, err
	}
	text := e.Text()
	found := m.find(text)
	e.begin()
	// From the end, so that the earlier offsets do not move.
	for _, x := range slices.Backward(found) {
		e.replace(x[0], x[1], m.replacement(text, x, with))
	}
	e.end()
	return len(found), nil
}
