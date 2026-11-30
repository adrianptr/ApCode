package syntax

import (
	"regexp"
	"strings"
)

// The tokenizers of the languages that the general one does not fit.

var markdown = &Language{Name: "markdown", line: markdownLine}

var (
	markdownInline = regexp.MustCompile("`[^`]*`" + `|\[[^\]]*\]\([^)]*\)|\*\*[^*]+\*\*|<!--.*?-->`)
	markdownList   = regexp.MustCompile(`^\s*([-*+]|\d+\.)\s`)
)

// The states of Markdown: inside a fenced block of code.
const (
	backtickFence State = 1
	tildeFence    State = 2
)

func markdownLine(s string, state State) ([]Span, State) {
	trimmed := strings.TrimLeft(s, " ")
	whole := func(kind Kind) []Span {
		if s == "" {
			return nil
		}
		return []Span{{0, len(s), kind}}
	}

	switch {
	case state == backtickFence && strings.HasPrefix(trimmed, "```"),
		state == tildeFence && strings.HasPrefix(trimmed, "~~~"):
		return whole(String), 0
	case state != 0:
		return whole(String), state
	case strings.HasPrefix(trimmed, "```"):
		return whole(String), backtickFence
	case strings.HasPrefix(trimmed, "~~~"):
		return whole(String), tildeFence
	case strings.HasPrefix(trimmed, "#"):
		return whole(Keyword), 0
	case strings.HasPrefix(trimmed, ">"):
		return whole(Comment), 0
	}

	var spans []Span
	from := 0
	if m := markdownList.FindStringSubmatchIndex(s); m != nil {
		spans = append(spans, Span{m[2], m[3], Number})
		from = m[1]
	}
	for _, m := range markdownInline.FindAllStringIndex(s[from:], -1) {
		start, end := from+m[0], from+m[1]
		kind := String
		switch s[start] {
		case '*':
			kind = Keyword
		case '<':
			kind = Comment
		case '[':
			kind = Number
		}
		spans = append(spans, Span{start, end, kind})
	}
	return spans, 0
}

var html = &Language{Name: "html", line: htmlLine}

// The states of HTML.
const (
	htmlText    State = iota
	htmlComment       // Inside <!-- -->.
	htmlTag           // Inside a tag.
	htmlDouble        // Inside a double quoted attribute.
	htmlSingle        // Inside a single quoted attribute.
)

func htmlLine(s string, state State) ([]Span, State) {
	var spans []Span
	add := func(start, end int, kind Kind) {
		if end > start {
			spans = append(spans, Span{start, end, kind})
		}
	}
	// until consumes the text up to and including mark, from at.
	until := func(at int, mark string) (int, bool) {
		if n := strings.Index(s[at:], mark); n >= 0 {
			return at + n + len(mark), true
		}
		return len(s), false
	}
	isName := func(c byte) bool {
		return c == '-' || c == ':' || c == '_' || c == '.' || isDigitByte(c)
	}

	i := 0
	for i < len(s) {
		switch state {
		case htmlComment:
			end, found := until(i, "-->")
			add(i, end, Comment)
			i = end
			if found {
				state = htmlText
			}
		case htmlDouble, htmlSingle:
			quote := `"`
			if state == htmlSingle {
				quote = "'"
			}
			end, found := until(i, quote)
			add(i, end, String)
			i = end
			if found {
				state = htmlTag
			}
		case htmlTag:
			switch s[i] {
			case '>':
				add(i, i+1, Keyword)
				state = htmlText
			case '"', '\'':
				state = htmlDouble
				if s[i] == '\'' {
					state = htmlSingle
				}
				add(i, i+1, String)
			case '/':
				add(i, i+1, Keyword)
			}
			i++
		default:
			if strings.HasPrefix(s[i:], "<!--") {
				add(i, i+4, Comment)
				i += 4
				state = htmlComment
				continue
			}
			if s[i] == '<' && i+1 < len(s) && (isName(s[i+1]) || strings.IndexByte("/!?", s[i+1]) >= 0) {
				end := i + 2
				for end < len(s) && isName(s[end]) {
					end++
				}
				add(i, end, Keyword)
				i = end
				state = htmlTag
				continue
			}
			if s[i] == '&' {
				if n := strings.IndexByte(s[i:min(len(s), i+12)], ';'); n > 1 {
					add(i, i+n+1, Number)
					i += n + 1
					continue
				}
			}
			i++
		}
	}
	return spans, state
}

// diff highlights the differences between two versions of a file.
var diff = &Language{Name: "diff", line: func(s string, _ State) ([]Span, State) {
	var kind Kind
	switch {
	case strings.HasPrefix(s, "+++"), strings.HasPrefix(s, "---"),
		strings.HasPrefix(s, "diff "), strings.HasPrefix(s, "commit "):
		kind = Keyword
	case strings.HasPrefix(s, "+"):
		kind = Added
	case strings.HasPrefix(s, "-"):
		kind = Removed
	case strings.HasPrefix(s, "@@"):
		kind = Number
	default:
		return nil, 0
	}
	return []Span{{0, len(s), kind}}, 0
}}

var yaml = &Language{Name: "yaml", line: yamlLine}

var (
	yamlKey    = regexp.MustCompile(`^(\s*(?:-\s+)*)("[^"]*"|'[^']*'|[^\s#"'][^:#]*)(?::(?:\s|$))`)
	yamlValues = general("yaml", rules{
		lineComments: []string{"#"},
		wordComments: true,
		quotes:       `"'`,
		wordChars:    "-",
		keywords:     words("true false null yes no on off"),
	})
)

func yamlLine(s string, _ State) ([]Span, State) {
	var spans []Span
	from := 0
	if m := yamlKey.FindStringSubmatchIndex(s); m != nil {
		spans = append(spans, Span{m[4], m[5], Keyword})
		from = m[5]
	}
	rest, _ := yamlValues.Line(s[from:], 0)
	for _, sp := range rest {
		spans = append(spans, Span{sp.Start + from, sp.End + from, sp.Kind})
	}
	return spans, 0
}

var toml = settings("toml", []string{"#"}, []block{
	{open: `"""`, close: `"""`, kind: String, escape: true},
	{open: `'''`, close: `'''`, kind: String},
})

var ini = settings("ini", []string{"#", ";"}, nil)

var settingsKey = regexp.MustCompile(`^\s*(\[.*\]|[A-Za-z0-9_."'*{},-]+\s*=)`)

// settings highlights files made of sections and of "key = value" lines.
func settings(name string, comments []string, blocks []block) *Language {
	values := general(name, rules{
		lineComments: comments,
		wordComments: true,
		blocks:       blocks,
		quotes:       `"'`,
		wordChars:    "-",
		keywords:     words("true false yes no on off"),
	})
	return &Language{Name: name, line: func(s string, state State) ([]Span, State) {
		var spans []Span
		from := 0
		if state == 0 {
			if m := settingsKey.FindStringSubmatchIndex(s); m != nil {
				end := m[3]
				if s[end-1] == '=' {
					end--
				}
				spans = append(spans, Span{m[2], end, Keyword})
				from = m[3]
			}
		}
		rest, next := values.Line(s[from:], state)
		for _, sp := range rest {
			spans = append(spans, Span{sp.Start + from, sp.End + from, sp.Kind})
		}
		return spans, next
	}}
}
