package main

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/aptecstudio/apcode/internal/keymap"
	"github.com/aptecstudio/apcode/internal/screen"
)

// TestDemo opens every window of the demo.
func TestDemo(t *testing.T) {
	d := newDemo()
	buf := screen.NewBuffer(90, 28)
	text := func() string {
		var b strings.Builder
		w, h := buf.Size()
		for y := range h {
			for x := range w {
				b.WriteString(buf.Cell(x, y).Text)
			}
			b.WriteByte('\n')
		}
		return b.String()
	}
	press := func(keys ...string) {
		for _, name := range keys {
			k, err := keymap.Parse(name)
			if err != nil {
				t.Fatal(err)
			}
			d.ui.Draw(buf)
			d.ui.Handle(k)
		}
		d.ui.Draw(buf)
	}
	expect := func(want string) {
		t.Helper()
		if os.Getenv("UIDEMO_DUMP") != "" {
			fmt.Println(text())
		}
		if !strings.Contains(text(), want) {
			t.Errorf("%q is not on the screen:\n%s", want, text())
		}
	}

	press()
	expect("Poll From Coder")
	press("f9")
	expect("Sections")
	press("down")
	expect("Line Numbers")
	press("esc", "f1")
	expect("alt+right, ctrl+pgdn")
	press("esc", "f10", "right")
	expect("Narrower Explorer")
	press("esc", "alt+right")
	if d.tabs.Active != 1 {
		t.Errorf("active tab = %d, want 1", d.tabs.Active)
	}
	press("ctrl+b")
	if strings.Contains(text(), "file-01.go") {
		t.Error("the explorer is still visible")
	}
}
