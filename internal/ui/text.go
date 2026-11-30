package ui

import (
	"strings"

	"github.com/aptecstudio/apcode/internal/width"
)

// Wrap breaks text into lines of at most the given number of cells, between
// words when possible. Line breaks in the text are kept.
func Wrap(text string, cells int) []string {
	cells = max(cells, 1)
	var lines []string
	for _, paragraph := range strings.Split(text, "\n") {
		line, used := "", 0
		for _, word := range strings.Fields(paragraph) {
			n := width.String(word)
			if used > 0 && used+1+n <= cells {
				line, used = line+" "+word, used+1+n
				continue
			}
			if used > 0 {
				lines = append(lines, line)
			}
			// A word longer than a line is cut.
			for width.String(word) > cells {
				head := truncate(word, cells)
				if head == "" {
					break
				}
				lines = append(lines, head)
				word = word[len(head):]
			}
			line, used = word, width.String(word)
		}
		lines = append(lines, line)
	}
	return lines
}

// truncate returns the longest start of s that takes at most the given number
// of cells.
func truncate(s string, cells int) string {
	used := 0
	for i, r := range s {
		used += width.Rune(r)
		if used > cells {
			return s[:i]
		}
	}
	return s
}
