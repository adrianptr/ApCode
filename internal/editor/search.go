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
		if i = m.candidate(text, i); i < 0 {
			break
		}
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

// candidate returns the first offset at or after i where a match of a plain
// search may start, or -1 when there is none. The fast searches of the library
// do the skipping: for the whole pattern when the case matters, and for the
// first character, in both cases, when it is an ASCII one.
func (m matcher) candidate(text string, i int) int {
	pattern := m.search.Pattern
	if m.search.MatchCase {
		j := strings.Index(text[i:], pattern)
		if j < 0 {
			return -1
		}
		return i + j
	}
	first := pattern[0]
	if first >= utf8.RuneSelf {
		return i
	}
	set := string(first)
	if lower := unicode.ToLower(rune(first)); lower != rune(first) {
		set = string(lower) + set
	} else if upper := unicode.ToUpper(rune(first)); upper != rune(first) {
		set += string(upper)
	}
	// The Kelvin sign is the capital of a "k" for the comparison that is made.
	if set == "k" || set == "K" || set == "kK" {
		set += "\u212a"
	}
	j := strings.IndexAny(text[i:], set)
	if j < 0 {
		return -1
	}
	return i + j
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
	text := e.Text()
	start, end, _ := e.Selection()
	var pick []int
	if backwards {
		found := m.find(text)
		if len(found) == 0 {
			return false
		}
		// Without a match before the cursor, the search goes around the text.
		pick = found[len(found)-1]
		for _, x := range slices.Backward(found) {
			if x[1] <= start {
				pick = x
				break
			}
		}
	} else {
		// Only what follows the cursor is searched, and the start of the text
		// when there is no match there.
		if pick = m.next(text, end); pick == nil {
			if pick = m.next(text, 0); pick == nil {
				return false
			}
		}
	}
	e.moveTo(pick[0], false)
	e.moveTo(pick[1], true)
	return true
}

// next returns the first match that starts at or after an offset, or nil. It
// reads only as much of the text as it needs, so that the next match of a
// large file comes at once.
func (m matcher) next(text string, from int) []int {
	if m.search.Pattern == "" || from > len(text) {
		return nil
	}
	if m.expression != nil {
		// The search starts at a line start, where ^ and \b mean what they mean
		// in the whole text; a few matches are enough to get past the cursor.
		begin := strings.LastIndexByte(text[:from], '\n') + 1
		const few = 64
		for _, x := range m.expression.FindAllStringSubmatchIndex(text[begin:], few) {
			if x[0] == x[1] {
				continue
			}
			if x[0]+begin >= from {
				return shifted(x, begin)
			}
		}
		// A line with many matches before the cursor: look at all of them.
		for _, x := range m.expression.FindAllStringSubmatchIndex(text[begin:], -1) {
			if x[0] != x[1] && x[0]+begin >= from {
				return shifted(x, begin)
			}
		}
		return nil
	}
	pattern := m.search.Pattern
	for i := from; i < len(text); {
		if i = m.candidate(text, i); i < 0 {
			return nil
		}
		if end, ok := matchAt(text, i, pattern, m.search.MatchCase); ok &&
			(!m.search.WholeWord || wholeWord(text, i, end)) {
			return []int{i, end}
		}
		_, n := utf8.DecodeRuneInString(text[i:])
		i += n
	}
	return nil
}

// shifted moves the offsets of a match by delta.
func shifted(match []int, delta int) []int {
	out := make([]int, len(match))
	for i, v := range match {
		if v >= 0 {
			v += delta
		}
		out[i] = v
	}
	return out
}

// CountUpTo returns the number of matches, and reports whether there are more
// than limit of them, in which case the count stops there. Counting every match
// of a very large file takes long, and nobody reads a number that big.
func (e *Editor) CountUpTo(s Search, limit int) (n int, more bool, err error) {
	m, err := s.compile()
	if err != nil {
		return 0, false, err
	}
	text := e.Text()
	if m.expression != nil {
		all := m.expression.FindAllStringSubmatchIndex(text, limit+1)
		all = slices.DeleteFunc(all, func(x []int) bool { return x[0] == x[1] })
		return min(len(all), limit), len(all) > limit, nil
	}
	if m.search.Pattern == "" {
		return 0, false, nil
	}
	for at := 0; n <= limit; {
		x := m.next(text, at)
		if x == nil {
			break
		}
		n++
		at = x[1]
	}
	return min(n, limit), n > limit, nil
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
	if len(found) == 0 {
		return 0, nil
	}
	if len(found) > bulkReplace {
		// Replacing one match after the other costs more with every piece that
		// they leave in the buffer, which is too much for thousands of them. The
		// part of the text that holds them all is replaced in one change.
		first, last := found[0], found[len(found)-1]
		var b strings.Builder
		at := first[0]
		firstEnd := 0
		for i, x := range found {
			b.WriteString(text[at:x[0]])
			r := m.replacement(text, x, with)
			b.WriteString(r)
			if i == 0 {
				firstEnd = b.Len()
			}
			at = x[1]
		}
		e.begin()
		e.replace(first[0], last[1], b.String())
		// The cursor is after the first replacement, as when they are one by one.
		e.moveTo(first[0]+firstEnd, false)
		e.end()
		return len(found), nil
	}
	e.begin()
	// From the end, so that the earlier offsets do not move.
	for _, x := range slices.Backward(found) {
		e.replace(x[0], x[1], m.replacement(text, x, with))
	}
	e.end()
	return len(found), nil
}

// bulkReplace is the number of matches above which a replacement is done in one
// change.
const bulkReplace = 256
