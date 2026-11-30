// Package syntax highlights source code with small tokenizers that work one
// line at a time.
package syntax

import (
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Kind is the class of a part of a line. Plain text has no span.
type Kind int

// The classes.
const (
	Keyword Kind = iota + 1
	String
	Comment
	Number
	Added   // A line added, in a list of differences.
	Removed // A line removed.
)

// Span is a part of a line, as byte offsets.
type Span struct {
	Start, End int
	Kind       Kind
}

// State is what a line leaves open for the next one, such as a block comment.
// The zero value is the state at the start of a file.
type State int

// Language highlights the lines of one language.
type Language struct {
	Name string
	line func(s string, state State) ([]Span, State)
}

// Line returns the spans of a line that starts in the given state, in order
// and without overlaps, and the state at its end.
func (l *Language) Line(s string, state State) ([]Span, State) {
	return l.line(s, state)
}

// block is a construct that may continue on the following lines.
type block struct {
	open, close string
	kind        Kind
	escape      bool // Whether a backslash escapes the next character.
}

// rules describes a language for the general tokenizer.
type rules struct {
	lineComments []string
	// wordComments requires a space, or the start of the line, before a line
	// comment.
	wordComments bool
	blocks       []block // Longer openings come first.
	quotes       string  // The delimiters of strings that end with the line.
	keywords     map[string]bool
	ignoreCase   bool   // Whether keywords match in any case.
	wordChars    string // Characters of words, besides letters and digits.
	// charQuote is a quote that makes a string only around a single
	// character, because it has other uses too.
	charQuote byte
}

func words(list string) map[string]bool {
	set := make(map[string]bool)
	for _, w := range strings.Fields(list) {
		set[w] = true
	}
	return set
}

func (r *rules) isWord(c rune) bool {
	return c == '_' || unicode.IsLetter(c) || unicode.IsDigit(c) || strings.ContainsRune(r.wordChars, c)
}

// closing returns the position after the end of a block, searching from at,
// and whether it was found.
func closing(s string, at int, b block) (int, bool) {
	for i := at; i < len(s); i++ {
		if b.escape && s[i] == '\\' {
			i++
			continue
		}
		if strings.HasPrefix(s[i:], b.close) {
			return i + len(b.close), true
		}
	}
	return len(s), false
}

// charLiteral returns the length of a quoted single character at the start of
// s, or zero.
func charLiteral(s string) int {
	if len(s) < 3 {
		return 0
	}
	if s[1] == '\\' {
		if end := strings.IndexByte(s[3:min(len(s), 14)], s[0]); end >= 0 {
			return end + 4
		}
		return 0
	}
	_, n := utf8.DecodeRuneInString(s[1:])
	if 1+n < len(s) && s[1+n] == s[0] {
		return n + 2
	}
	return 0
}

func (r *rules) tokenize(s string, state State) ([]Span, State) {
	var spans []Span
	add := func(start, end int, kind Kind) {
		if end > start {
			spans = append(spans, Span{start, end, kind})
		}
	}

	i := 0
	if state > 0 && int(state) <= len(r.blocks) {
		b := r.blocks[state-1]
		end, found := closing(s, 0, b)
		add(0, end, b.kind)
		if !found {
			return spans, state
		}
		i = end
	}

next:
	for i < len(s) {
		rest := s[i:]

		for k, b := range r.blocks {
			if !strings.HasPrefix(rest, b.open) {
				continue
			}
			end, found := closing(s, i+len(b.open), b)
			add(i, end, b.kind)
			if !found {
				return spans, State(k + 1)
			}
			i = end
			continue next
		}
		for _, mark := range r.lineComments {
			if strings.HasPrefix(rest, mark) &&
				(!r.wordComments || i == 0 || s[i-1] == ' ' || s[i-1] == '\t' || s[i-1] == ';') {
				add(i, len(s), Comment)
				return spans, 0
			}
		}

		c, n := utf8.DecodeRuneInString(rest)
		switch {
		case r.charQuote != 0 && rest[0] == r.charQuote:
			if n := charLiteral(rest); n > 0 {
				add(i, i+n, String)
				i += n
				continue
			}
		case strings.ContainsRune(r.quotes, c):
			end, _ := closing(s, i+n, block{close: string(c), escape: true})
			add(i, end, String)
			i = end
			continue
		case c == '\\':
			// An escaped character never starts a string or a comment.
			_, m := utf8.DecodeRuneInString(s[i+1:])
			i += 1 + m
			continue
		case unicode.IsDigit(c):
			end := i
			for end < len(s) && (isDigitByte(s[end]) || s[end] == '.' && end+1 < len(s) && isDigitByte(s[end+1])) {
				end++
			}
			add(i, end, Number)
			i = end
			continue
		case r.isWord(c):
			end := i
			for end < len(s) {
				c, m := utf8.DecodeRuneInString(s[end:])
				if !r.isWord(c) {
					break
				}
				end += m
			}
			word := s[i:end]
			if r.ignoreCase {
				word = strings.ToLower(word)
			}
			if r.keywords[word] {
				add(i, end, Keyword)
			}
			i = end
			continue
		}
		i += n
	}
	return spans, 0
}

// isDigitByte reports whether c can be part of a number, such as 0x1F or 1_000.
func isDigitByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func general(name string, r rules) *Language {
	return &Language{Name: name, line: r.tokenize}
}

// ForFile returns the language of a file, judged by its name and by its first
// line, or nil.
func ForFile(path, firstLine string) *Language {
	name := strings.ToLower(filepath.Base(path))
	if l, ok := byName[name]; ok {
		return l
	}
	if l, ok := byExtension[filepath.Ext(name)]; ok {
		return l
	}
	if strings.HasPrefix(firstLine, "#!") {
		switch {
		case strings.Contains(firstLine, "python"):
			return python
		case strings.Contains(firstLine, "node"):
			return javascript
		case strings.Contains(firstLine, "sh"):
			return shell
		}
	}
	return nil
}
