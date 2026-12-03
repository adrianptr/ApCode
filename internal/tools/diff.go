package tools

import (
	"fmt"
	"strings"
)

// Op says what a line of a difference is.
type Op byte

// The operations of a difference.
const (
	Keep   Op = ' '
	Insert Op = '+'
	Remove Op = '-'
	// Hunk marks a line that says where a group of changes is, such as
	// "@@ -12,5 +12,6 @@". It comes from Hunks.
	Hunk Op = '@'
)

// Line is a line of a difference.
type Line struct {
	Op   Op
	Text string
}

// maxCells limits the work of a difference. Past it, the whole text is shown
// as replaced.
const maxCells = 4 << 20

// splitLines cuts a text in lines, without their endings.
func splitLines(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

// Diff compares two texts line by line.
func Diff(oldText, newText string) []Line {
	a, b := splitLines(oldText), splitLines(newText)
	prefix := 0
	for prefix < len(a) && prefix < len(b) && a[prefix] == b[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < len(a)-prefix && suffix < len(b)-prefix && a[len(a)-1-suffix] == b[len(b)-1-suffix] {
		suffix++
	}

	var out []Line
	for _, s := range a[:prefix] {
		out = append(out, Line{Keep, s})
	}
	out = append(out, middle(a[prefix:len(a)-suffix], b[prefix:len(b)-suffix])...)
	for _, s := range a[len(a)-suffix:] {
		out = append(out, Line{Keep, s})
	}
	return out
}

// middle compares the lines that the ends do not share, with the longest
// common subsequence.
func middle(a, b []string) []Line {
	var out []Line
	if len(a)*len(b) > maxCells {
		for _, s := range a {
			out = append(out, Line{Remove, s})
		}
		for _, s := range b {
			out = append(out, Line{Insert, s})
		}
		return out
	}
	// table[i][j] is the length of the common subsequence of a[i:] and b[j:].
	width := len(b) + 1
	table := make([]int32, (len(a)+1)*width)
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				table[i*width+j] = table[(i+1)*width+j+1] + 1
			} else {
				table[i*width+j] = max(table[(i+1)*width+j], table[i*width+j+1])
			}
		}
	}
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		switch {
		case a[i] == b[j]:
			out = append(out, Line{Keep, a[i]})
			i++
			j++
		case table[(i+1)*width+j] >= table[i*width+j+1]:
			out = append(out, Line{Remove, a[i]})
			i++
		default:
			out = append(out, Line{Insert, b[j]})
			j++
		}
	}
	for ; i < len(a); i++ {
		out = append(out, Line{Remove, a[i]})
	}
	for ; j < len(b); j++ {
		out = append(out, Line{Insert, b[j]})
	}
	return out
}

// Changed reports whether a difference has any line that is not kept.
func Changed(lines []Line) bool {
	for _, l := range lines {
		if l.Op != Keep {
			return true
		}
	}
	return false
}

// Unified writes a difference in the unified form, with some lines of context
// around each change.
func Unified(lines []Line, context int) string {
	// The position of each line in the old and in the new text.
	type pos struct{ old, new int }
	at := make([]pos, len(lines)+1)
	for i, l := range lines {
		at[i+1] = at[i]
		if l.Op != Insert {
			at[i+1].old++
		}
		if l.Op != Remove {
			at[i+1].new++
		}
	}

	var b strings.Builder
	for i := 0; i < len(lines); {
		if lines[i].Op == Keep {
			i++
			continue
		}
		start := max(i-context, 0)
		end := i
		// A hunk goes on while the next change is within reach of its context.
		for j := i; j < len(lines); j++ {
			if lines[j].Op != Keep {
				end = j + 1
			} else if j-end >= 2*context {
				break
			}
		}
		end = min(end+context, len(lines))
		oldLen, newLen := at[end].old-at[start].old, at[end].new-at[start].new
		fmt.Fprintf(&b, "@@ -%d,%d +%d,%d @@\n", at[start].old+1, oldLen, at[start].new+1, newLen)
		for _, l := range lines[start:end] {
			b.WriteByte(byte(l.Op))
			b.WriteString(l.Text)
			b.WriteByte('\n')
		}
		i = end
	}
	return b.String()
}

// Hunks cuts a difference to the lines that changed with some lines of context
// around them, and puts a line of the kind Hunk before each group. A file where
// only a few lines changed is shown by those, and not whole.
func Hunks(lines []Line, context int) []Line {
	type pos struct{ old, new int }
	at := make([]pos, len(lines)+1)
	for i, l := range lines {
		at[i+1] = at[i]
		if l.Op != Insert {
			at[i+1].old++
		}
		if l.Op != Remove {
			at[i+1].new++
		}
	}
	var out []Line
	for i := 0; i < len(lines); {
		if lines[i].Op == Keep {
			i++
			continue
		}
		start := max(i-context, 0)
		end := i
		for j := i; j < len(lines); j++ {
			if lines[j].Op != Keep {
				end = j + 1
			} else if j-end >= 2*context {
				break
			}
		}
		end = min(end+context, len(lines))
		out = append(out, Line{Hunk, fmt.Sprintf("@@ -%d,%d +%d,%d @@", at[start].old+1, at[end].old-at[start].old, at[start].new+1, at[end].new-at[start].new)})
		out = append(out, lines[start:end]...)
		i = end
	}
	return out
}
