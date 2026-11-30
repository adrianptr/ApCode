// Command termdemo is a development tool that exercises the terminal layer: it
// shows the events received, the colors and some wide characters. It is not
// part of the releases.
package main

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"strconv"

	"github.com/aptecstudio/apcode/internal/input"
	"github.com/aptecstudio/apcode/internal/screen"
	"github.com/aptecstudio/apcode/internal/term"
)

const help = " ctrl+q quit  ctrl+l color level  ctrl+r redraw  ctrl+p test panic"

var (
	plain = screen.Style{Fg: screen.LightGray, Bg: screen.Blue}
	title = screen.Style{Fg: screen.Black, Bg: screen.LightGray}
	bar   = screen.Style{Fg: screen.Black, Bg: screen.Cyan}
)

// demo is the state shown on the screen.
type demo struct {
	level    screen.Level
	log      []string
	mouse    input.Mouse
	hasMouse bool
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "termdemo:", err)
		os.Exit(1)
	}
}

func run() (err error) {
	t, err := term.Open()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, t.Close()) }()

	w, h, err := t.Size()
	if err != nil {
		return err
	}
	d := demo{level: screen.DetectLevel(runtime.GOOS, os.Getenv)}
	buf := screen.NewBuffer(w, h)
	renderer := screen.NewRenderer(t, d.level)

	for {
		d.draw(buf)
		if err := renderer.Render(buf, screen.Cursor{}); err != nil {
			return err
		}

		ev := <-t.Events()
		switch ev := ev.(type) {
		case input.Quit:
			return nil
		case input.Resize:
			buf.Resize(ev.Width, ev.Height)
			renderer.Invalidate()
		case input.Mouse:
			d.mouse, d.hasMouse = ev, true
		case input.Key:
			if ev.Mod == input.Ctrl && ev.Code == input.KeyRune {
				switch ev.Rune {
				case 'q':
					return nil
				case 'l':
					d.level = (d.level + 1) % (screen.TrueColor + 1)
					renderer.SetLevel(d.level)
				case 'r':
					renderer.Invalidate()
				case 'p':
					panic("test panic: the terminal must be restored")
				}
			}
		}
		d.log = append(d.log, describe(ev))
		d.log = d.log[max(len(d.log)-100, 0):]
	}
}

// describe returns one line of the event log.
func describe(ev input.Event) string {
	switch ev := ev.(type) {
	case input.Key:
		return "key     " + ev.String()
	case input.Mouse:
		buttons := []string{"none", "left", "middle", "right", "wheel up", "wheel down", "wheel left", "wheel right"}
		actions := []string{"press", "release", "drag", "move"}
		return fmt.Sprintf("mouse   %s%s %s at %d,%d", ev.Mod, buttons[ev.Button], actions[ev.Action], ev.X, ev.Y)
	case input.Paste:
		return "paste   " + strconv.Quote(ev.Text)
	case input.Focus:
		return fmt.Sprintf("focus   gained: %t", ev.Gained)
	case input.Resize:
		return fmt.Sprintf("resize  %d x %d", ev.Width, ev.Height)
	case input.Unknown:
		return "unknown " + strconv.Quote(ev.Sequence)
	}
	return fmt.Sprintf("%v", ev)
}

func (d *demo) draw(b *screen.Buffer) {
	w, h := b.Size()
	b.Fill(0, 0, w, h, plain)

	b.Fill(0, 0, w, 1, title)
	b.SetString(1, 0, fmt.Sprintf("terminal test   size %d x %d   %v", w, h, d.level), title)

	b.SetString(1, 2, "standard", plain)
	for i := range 16 {
		b.Fill(11+2*i, 2, 2, 1, screen.Style{Bg: screen.Index(uint8(i))})
	}
	b.SetString(1, 3, "palette", plain)
	for i := range 36 {
		b.Fill(11+i, 3, 1, 1, screen.Style{Bg: screen.Index(uint8(16 + i*6))})
	}
	b.SetString(1, 4, "rgb", plain)
	for i := range 36 {
		c := screen.RGB(uint8(i*7), 128, uint8(255-i*7))
		b.Fill(11+i, 4, 1, 1, screen.Style{Bg: c})
	}

	b.SetString(1, 6, "width     |漢字かな한글|éà|ＡＢ|──┼──|", plain)
	b.SetString(1, 7, "aligned   |123456789012|12|1234|12345|", plain)
	x := 11
	for _, s := range []struct {
		text string
		attr screen.Attr
	}{
		{"bold", screen.Bold}, {"dim", screen.Dim}, {"italic", screen.Italic},
		{"underline", screen.Underline}, {"reverse", screen.Reverse},
	} {
		style := plain
		style.Attr = s.attr
		x += b.SetString(x, 8, s.text, style) + 1
	}
	b.SetString(1, 8, "styles", plain)

	b.SetString(1, 10, "events", plain)
	lines := d.log[max(len(d.log)-max(h-12, 0), 0):]
	for i, line := range lines {
		b.SetString(3, 11+i, line, plain)
	}

	b.Fill(0, h-1, w, 1, bar)
	b.SetString(0, h-1, help, bar)

	if d.hasMouse {
		style := screen.Style{Fg: screen.Black, Bg: screen.Yellow}
		b.SetString(d.mouse.X, d.mouse.Y, "+", style)
	}
}
