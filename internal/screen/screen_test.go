package screen

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

// row returns the text of a row, with "~" for the second half of a wide
// character.
func row(b *Buffer, y int) string {
	var s strings.Builder
	for x := range b.width {
		if c := b.Cell(x, y); c.Text != "" {
			s.WriteString(c.Text)
		} else {
			s.WriteString("~")
		}
	}
	return s.String()
}

func TestSetString(t *testing.T) {
	tests := []struct {
		x    int
		s    string
		want string
		n    int
	}{
		{0, "abc", "abc   ", 3},
		{4, "abc", "    ab", 3},
		{-1, "abc", "bc    ", 3},
		{0, "漢a", "漢~a   ", 3},
		{5, "漢", "      ", 2},
		{-1, "漢a", " a    ", 3},
		{0, "éx", "éx    ", 2},
		{0, "a\x1b[2J\n", "a�[2J�", 6},
		{0, "́a", "a     ", 1},
	}
	for _, tt := range tests {
		b := NewBuffer(6, 1)
		if n := b.SetString(tt.x, 0, tt.s, Style{}); n != tt.n {
			t.Errorf("SetString(%d, %q) = %d, want %d", tt.x, tt.s, n, tt.n)
		}
		if got := row(b, 0); got != tt.want {
			t.Errorf("SetString(%d, %q) wrote %q, want %q", tt.x, tt.s, got, tt.want)
		}
	}
}

func TestOverwriteWide(t *testing.T) {
	for x, want := range []string{"x 漢~", " x漢~"} {
		b := NewBuffer(4, 1)
		b.SetString(0, 0, "漢漢", Style{})
		b.SetString(x, 0, "x", Style{})
		if got := row(b, 0); got != want {
			t.Errorf("overwrite at %d = %q, want %q", x, got, want)
		}
	}
}

func TestOutside(t *testing.T) {
	b := NewBuffer(2, 2)
	b.SetString(0, -1, "ab", Style{})
	b.SetString(0, 2, "ab", Style{})
	b.Fill(-5, -5, 100, 100, Style{Bg: Blue})
	if b.Cell(5, 5) != (Cell{}) || b.Cell(1, 1).Style.Bg != Blue {
		t.Error("clipping failed")
	}
}

// render returns the bytes sent for one frame.
func render(t *testing.T, r *Renderer, out *bytes.Buffer, b *Buffer, c Cursor) string {
	t.Helper()
	out.Reset()
	if err := r.Render(b, c); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestRenderDiff(t *testing.T) {
	var out bytes.Buffer
	r := NewRenderer(&out, Colors16)
	b := NewBuffer(5, 2)
	b.SetString(0, 0, "hello", Style{Fg: White, Bg: Blue})

	first := render(t, r, &out, b, Cursor{})
	for _, want := range []string{beginSync, "\x1b[2J", "\x1b[0;97;44mhello", endSync} {
		if !strings.Contains(first, want) {
			t.Errorf("first frame %q does not contain %q", first, want)
		}
	}

	if got := render(t, r, &out, b, Cursor{}); got != "" {
		t.Errorf("unchanged frame sent %q", got)
	}

	b.SetString(1, 0, "a", Style{Fg: White, Bg: Blue})
	want := beginSync + hideCursor + "\x1b[1;2H\x1b[0;97;44ma" + resetStyle + endSync
	if got := render(t, r, &out, b, Cursor{}); got != want {
		t.Errorf("changed cell sent %q, want %q", got, want)
	}

	want = beginSync + hideCursor + "\x1b[2;3H" + showCursor + endSync
	if got := render(t, r, &out, b, Cursor{X: 2, Y: 1, Visible: true}); got != want {
		t.Errorf("cursor move sent %q, want %q", got, want)
	}

	r.Invalidate()
	if got := render(t, r, &out, b, Cursor{}); !strings.Contains(got, "\x1b[2J") {
		t.Errorf("invalidated frame %q does not clear the screen", got)
	}
}

func TestRenderWide(t *testing.T) {
	var out bytes.Buffer
	r := NewRenderer(&out, Colors16)
	b := NewBuffer(4, 1)
	b.SetString(0, 0, "漢ab", Style{})

	if got := render(t, r, &out, b, Cursor{}); !strings.Contains(got, "漢\x1b[1;3Hab") {
		t.Errorf("frame %q does not reposition after a wide character", got)
	}

	b.SetString(0, 0, "xy", Style{})
	if got := render(t, r, &out, b, Cursor{}); !strings.Contains(got, "\x1b[0mxy") {
		t.Errorf("frame %q does not draw both halves", got)
	}
}

type failingWriter struct{ fail bool }

func (w *failingWriter) Write(p []byte) (int, error) {
	if w.fail {
		return 0, errors.New("write failed")
	}
	return len(p), nil
}

func TestRenderError(t *testing.T) {
	w := &failingWriter{}
	r := NewRenderer(w, Colors16)
	b := NewBuffer(1, 1)
	if err := r.Render(b, Cursor{}); err != nil {
		t.Fatal(err)
	}

	w.fail = true
	b.SetString(0, 0, "a", Style{})
	if r.Render(b, Cursor{}) == nil {
		t.Fatal("Render did not report the error")
	}
	if r.valid {
		t.Error("renderer must redraw everything after an error")
	}
}

func TestColorSequences(t *testing.T) {
	tests := []struct {
		level Level
		color Color
		want  string
	}{
		{Colors16, Red, ";31m"},
		{Colors16, White, ";97m"},
		{Colors16, RGB(250, 250, 250), ";97m"},
		{Colors16, Index(21), ";34m"},
		{Colors256, Index(200), ";38;5;200m"},
		{Colors256, RGB(255, 0, 0), ";38;5;196m"},
		{Colors256, RGB(128, 128, 128), ";38;5;244m"},
		{TrueColor, RGB(1, 2, 3), ";38;2;1;2;3m"},
		{TrueColor, Color{}, "\x1b[0m"},
	}
	for _, tt := range tests {
		r := NewRenderer(nil, tt.level)
		r.setStyle(Style{Fg: tt.color})
		if got := string(r.frame); !strings.HasSuffix(got, tt.want) {
			t.Errorf("%v %+v = %q, want suffix %q", tt.level, tt.color, got, tt.want)
		}
	}
}

func TestDetectLevel(t *testing.T) {
	tests := []struct {
		goos string
		env  map[string]string
		want Level
	}{
		{"linux", map[string]string{"TERM": "xterm"}, Colors16},
		{"linux", map[string]string{"TERM": "linux", "COLORTERM": "truecolor"}, Colors16},
		{"linux", map[string]string{"TERM": "xterm-256color"}, Colors256},
		{"linux", map[string]string{"TERM": "xterm-256color", "COLORTERM": "truecolor"}, TrueColor},
		{"darwin", map[string]string{"TERM": "xterm-256color", "TERM_PROGRAM": "Apple_Terminal"}, Colors256},
		{"windows", map[string]string{}, TrueColor},
		{"linux", map[string]string{}, Colors16},
	}
	for _, tt := range tests {
		got := DetectLevel(tt.goos, func(k string) string { return tt.env[k] })
		if got != tt.want {
			t.Errorf("DetectLevel(%s, %v) = %v, want %v", tt.goos, tt.env, got, tt.want)
		}
	}
}
