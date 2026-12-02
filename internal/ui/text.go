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

// ellipsis marks the place where a text was cut.
const ellipsis = "..."

// Ellipsis returns s if it takes at most the given number of cells. Otherwise
// it cuts the end of s and adds three dots. With too few cells for the dots,
// the start of s is returned.
func Ellipsis(s string, cells int) string {
	if width.String(s) <= cells {
		return s
	}
	if cells < len(ellipsis) {
		return truncate(s, max(cells, 0))
	}
	return truncate(s, cells-len(ellipsis)) + ellipsis
}

// Middle is like Ellipsis, but cuts the middle of s and keeps its start and its
// end. It suits paths, whose last part says the most.
func Middle(s string, cells int) string {
	if width.String(s) <= cells {
		return s
	}
	if cells < len(ellipsis)+2 {
		return Ellipsis(s, cells)
	}
	room := cells - len(ellipsis)
	head := truncate(s, room/2)
	for i := range s {
		if width.String(s[i:]) <= room-width.String(head) {
			return head + ellipsis + s[i:]
		}
	}
	return head + ellipsis
}
