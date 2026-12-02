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

var html = &Language{Name: "html"}

func init() { html.line = htmlLine }

// The modes of HTML.
const (
	htmlText    = iota
	htmlComment // Inside <!-- -->.
	htmlTag     // Inside a tag.
	htmlDouble  // Inside a double quoted attribute.
	htmlSingle  // Inside a single quoted attribute.
	htmlRaw     // Inside a script or a style.

	htmlStyleDouble // Inside a double quoted style attribute.
	htmlStyleSingle // Inside a single quoted style attribute.
)

// The elements whose content is another language.
const (
	otherElement  = iota
	scriptElement // JavaScript, unless the attributes say otherwise.
	styleElement
	jsonElement  // A script that holds JSON.
	tsElement    // A script written in TypeScript.
	plainElement // A script of a kind that is not highlighted.
)

var embedded = map[string]int{"<script": scriptElement, "<style": styleElement}

// closingTag returns the end of the content of an element.
func closingTag(element int) string {
	if element == styleElement {
		return "</style"
	}
	return "</script"
}

// scriptKind returns the element that a script becomes because of the value of
// one of its attributes. A value that does not change anything gives current.
func scriptKind(current int, attribute, value string) int {
	value = strings.ToLower(strings.TrimSpace(value))
	switch attribute {
	case "lang":
		switch value {
		case "ts", "tsx", "typescript":
			return tsElement
		case "json":
			return jsonElement
		}
	case "type":
		switch {
		case value == "", value == "module", strings.Contains(value, "javascript"),
			strings.Contains(value, "ecmascript"):
		case strings.Contains(value, "json"):
			return jsonElement
		case strings.Contains(value, "typescript"):
			return tsElement
		default:
			return plainElement
		}
	}
	return current
}

// attributeName returns the name of the attribute whose value starts at byte i
// of s, in lower case, or an empty string.
func attributeName(s string, i int) string {
	j := i
	for j > 0 && s[j-1] == ' ' {
		j--
	}
	if j == 0 || s[j-1] != '=' {
		return ""
	}
	j--
	for j > 0 && s[j-1] == ' ' {
		j--
	}
	end := j
	for j > 0 && (s[j-1] == '-' || s[j-1] == ':' || s[j-1] == '_' || isDigitByte(s[j-1])) {
		j--
	}
	return strings.ToLower(s[j:end])
}

// indexFold is strings.Index ignoring the case of the ASCII mark.
func indexFold(s, mark string) int {
	for i := 0; i+len(mark) <= len(s); i++ {
		if strings.EqualFold(s[i:i+len(mark)], mark) {
			return i
		}
	}
	return -1
}

// htmlLine highlights a line of HTML. The state holds the mode, then the kind
// of element, then the state of the embedded language.
func htmlLine(s string, state State) ([]Span, State) {
	mode, element, inner := int(state)&7, int(state)>>3&7, state>>6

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
		switch mode {
		case htmlRaw:
			language := map[int]*Language{
				scriptElement: javascript, styleElement: css, jsonElement: jsonLanguage,
				tsElement: typescript,
			}[element]
			end := len(s)
			closing := indexFold(s[i:], closingTag(element))
			if closing >= 0 {
				end = i + closing
			}
			next := inner
			if language != nil {
				var part []Span
				part, next = language.Line(s[i:end], inner)
				for _, sp := range part {
					add(i+sp.Start, i+sp.End, sp.Kind)
				}
			}
			i, inner = end, next
			if closing >= 0 {
				mode, element, inner = htmlText, otherElement, 0
			}
		case htmlComment:
			end, found := until(i, "-->")
			add(i, end, Comment)
			i = end
			if found {
				mode = htmlText
			}
		case htmlDouble, htmlSingle:
			quote := `"`
			if mode == htmlSingle {
				quote = "'"
			}
			end, found := until(i, quote)
			add(i, end, String)
			i = end
			if found {
				mode = htmlTag
			}
		case htmlStyleDouble, htmlStyleSingle:
			quote := `"`
			if mode == htmlStyleSingle {
				quote = "'"
			}
			end, found := until(i, quote)
			if found {
				end--
			}
			part, next := css.Line(s[i:end], inner)
			for _, sp := range part {
				add(i+sp.Start, i+sp.End, sp.Kind)
			}
			i, inner = end, next
			if found {
				add(i, i+1, String)
				i++
				mode, inner = htmlTag, 0
			}
		case htmlTag:
			switch s[i] {
			case '>':
				add(i, i+1, Keyword)
				mode = htmlText
				// A tag closed by itself has no content.
				if element != otherElement && (i == 0 || s[i-1] != '/') {
					mode = htmlRaw
				} else {
					element = otherElement
				}
			case '"', '\'':
				single := s[i] == '\''
				name := attributeName(s, i)
				mode = htmlDouble
				if single {
					mode = htmlSingle
				}
				switch {
				case name == "style":
					mode = htmlStyleDouble
					if single {
						mode = htmlStyleSingle
					}
					inner = 0
				case element >= scriptElement && element != styleElement:
					// The value is read here only if it ends on this line.
					if n := strings.IndexByte(s[i+1:], s[i]); n >= 0 {
						element = scriptKind(element, name, s[i+1:i+1+n])
					}
				}
				add(i, i+1, String)
			case '/':
				add(i, i+1, Keyword)
			default:
				// A value without quotes.
				if element >= scriptElement && element != styleElement && isName(s[i]) && attributeName(s, i) != "" {
					end := i
					for end < len(s) && s[end] != ' ' && s[end] != '>' && s[end] != '"' && s[end] != '\'' {
						end++
					}
					element = scriptKind(element, attributeName(s, i), s[i:end])
					add(i, end, String)
					i = end - 1
				}
			}
			i++
		default:
			if strings.HasPrefix(s[i:], "<!--") {
				add(i, i+4, Comment)
				i += 4
				mode = htmlComment
				continue
			}
			if s[i] == '<' && i+1 < len(s) && (isName(s[i+1]) || strings.IndexByte("/!?", s[i+1]) >= 0) {
				end := i + 2
				for end < len(s) && isName(s[end]) {
					end++
				}
				add(i, end, Keyword)
				element = embedded[strings.ToLower(s[i:end])]
				i = end
				mode = htmlTag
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
	return spans, State(mode) | State(element)<<3 | inner<<6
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
