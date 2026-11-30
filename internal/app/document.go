package app

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/aptecstudio/apcode/internal/input"
	"github.com/aptecstudio/apcode/internal/ui"
	"github.com/aptecstudio/apcode/internal/width"
)

const (
	// maxPreview is the largest file shown.
	maxPreview = 2 << 20
	tabSize    = 4
)

// document is the read only preview of a file.
type document struct {
	rel     string // The path from the root of the project, with slashes.
	path    string
	lines   []string
	message string // Shown instead of the content.
	modTime time.Time
	size    int64
	deleted bool

	top, left int // The first line and column shown.
	height    int
}

func openDocument(rel, path string) *document {
	d := &document{rel: rel, path: path}
	d.load()
	return d
}

// load reads the file. Only regular files are opened, because opening a pipe
// or a device could block the program.
func (d *document) load() {
	d.lines, d.message, d.deleted = nil, "", false

	info, err := os.Stat(d.path)
	if err != nil {
		d.message = "The file cannot be read: " + err.Error()
		return
	}
	d.modTime, d.size = info.ModTime(), info.Size()
	switch {
	case !info.Mode().IsRegular():
		d.message = "This is not a regular file."
		return
	case info.Size() > maxPreview:
		d.message = "The file is too large to preview."
		return
	}

	f, err := os.Open(d.path)
	if err != nil {
		d.message = "The file cannot be read: " + err.Error()
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxPreview))
	switch {
	case err != nil:
		d.message = "The file cannot be read: " + err.Error()
	case bytes.IndexByte(data, 0) >= 0:
		d.message = "This is a binary file."
	default:
		text := strings.TrimSuffix(string(data), "\n")
		for _, line := range strings.Split(text, "\n") {
			d.lines = append(d.lines, display(strings.TrimSuffix(line, "\r")))
		}
	}
}

// display replaces tabs with spaces and control characters with U+FFFD.
func display(line string) string {
	var b strings.Builder
	column := 0
	for _, r := range line {
		if r == '\t' {
			n := tabSize - column%tabSize
			b.WriteString(strings.Repeat(" ", n))
			column += n
			continue
		}
		if unicode.IsControl(r) {
			r = unicode.ReplacementChar
		}
		b.WriteRune(r)
		column += width.Rune(r)
	}
	return b.String()
}

// refresh reads the file again if it changed on the disk.
func (d *document) refresh() {
	info, err := os.Stat(d.path)
	switch {
	case os.IsNotExist(err):
		// The last content stays visible.
		d.deleted = true
	case err != nil:
	case d.deleted || !info.ModTime().Equal(d.modTime) || info.Size() != d.size:
		d.load()
	}
}

func (d *document) position() string {
	if d.message != "" {
		return ""
	}
	return fmt.Sprintf("line %d of %d", d.top+1, len(d.lines))
}

// Draw shows the line numbers and the text.
func (d *document) Draw(c ui.Canvas) {
	w, h := c.Size()
	d.height = h
	c.Interactive(d)
	if d.message != "" {
		(&ui.Label{Text: d.message, Secondary: true}).Draw(c)
		return
	}

	d.top = max(min(d.top, len(d.lines)-h), 0)
	digits := max(len(strconv.Itoa(len(d.lines))), 3)
	text := c.Sub(ui.Rect{X: digits + 2, W: max(w-digits-2, 0), H: h})
	for y := range h {
		i := d.top + y
		if i >= len(d.lines) {
			break
		}
		c.Text(0, y, fmt.Sprintf("%*d", digits, i+1), c.Theme().LineNumber)
		text.Text(-d.left, y, d.lines[i], c.Theme().Screen)
	}
}

func (d *document) scroll(lines, columns int) {
	d.top = max(min(d.top+lines, len(d.lines)-d.height), 0)
	d.left = max(d.left+columns, 0)
}

// Handle scrolls the text.
func (d *document) Handle(ev input.Event) bool {
	switch ev := ev.(type) {
	case input.Mouse:
		switch ev.Button {
		case input.WheelUp:
			d.scroll(-3, 0)
		case input.WheelDown:
			d.scroll(3, 0)
		case input.WheelLeft:
			d.scroll(0, -tabSize)
		case input.WheelRight:
			d.scroll(0, tabSize)
		}
		return true
	case input.Key:
		if ev.Mod != 0 {
			return false
		}
		page := max(d.height-1, 1)
		switch ev.Code {
		case input.KeyUp:
			d.scroll(-1, 0)
		case input.KeyDown:
			d.scroll(1, 0)
		case input.KeyLeft:
			d.scroll(0, -tabSize)
		case input.KeyRight:
			d.scroll(0, tabSize)
		case input.KeyPageUp:
			d.scroll(-page, 0)
		case input.KeyPageDown:
			d.scroll(page, 0)
		case input.KeyHome:
			d.top, d.left = 0, 0
		case input.KeyEnd:
			d.scroll(len(d.lines), 0)
		default:
			return false
		}
		return true
	}
	return false
}

// Hints describes the keys of the preview.
func (d *document) Hints() []ui.Hint {
	return []ui.Hint{{Key: "up/down", Text: "scroll"}, {Key: "ctrl+w", Text: "close tab"}}
}
