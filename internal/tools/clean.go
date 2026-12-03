package tools

import "strings"

// cleanOutput turns what a program wrote in a terminal into plain text: the
// escape sequences are dropped, a carriage return goes back to the start of the
// line, and the lines end with a newline.
func cleanOutput(data []byte) string {
	var lines []string
	var line []rune
	cursor := 0
	flush := func() {
		lines = append(lines, string(line))
		line, cursor = line[:0], 0
	}
	runes := []rune(string(data))
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		switch {
		case r == 0x1b:
			i = skipEscape(runes, i)
		case r == '\n':
			flush()
		case r == '\r':
			cursor = 0
		case r == '\b':
			cursor = max(cursor-1, 0)
		case r == '\t':
			for ok := true; ok; ok = cursor%8 != 0 {
				put(&line, &cursor, ' ')
			}
		case r < 0x20 || r == 0x7f:
		default:
			put(&line, &cursor, r)
		}
	}
	if len(line) > 0 {
		flush()
	}
	return strings.Join(lines, "\n")
}

// put writes a character at the cursor of a line.
func put(line *[]rune, cursor *int, r rune) {
	if *cursor < len(*line) {
		(*line)[*cursor] = r
	} else {
		*line = append(*line, r)
	}
	*cursor++
}

// skipEscape returns the index of the last character of the escape sequence
// that starts at i.
func skipEscape(r []rune, i int) int {
	if i+1 >= len(r) {
		return i
	}
	switch r[i+1] {
	case '[':
		for j := i + 2; j < len(r); j++ {
			if r[j] >= 0x40 && r[j] <= 0x7e {
				return j
			}
		}
		return len(r) - 1
	case ']', 'P', '_', '^':
		for j := i + 2; j < len(r); j++ {
			if r[j] == 0x07 {
				return j
			}
			if r[j] == 0x1b && j+1 < len(r) && r[j+1] == '\\' {
				return j + 1
			}
		}
		return len(r) - 1
	case '(', ')', '*', '+', '#':
		return min(i+2, len(r)-1)
	}
	return i + 1
}
