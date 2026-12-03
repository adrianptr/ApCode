package app

import (
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/aptecstudio/apcode/internal/i18n"
	"github.com/aptecstudio/apcode/internal/input"
	"github.com/aptecstudio/apcode/internal/pty"
	"github.com/aptecstudio/apcode/internal/settings"
	"github.com/aptecstudio/apcode/internal/ui"
	"github.com/aptecstudio/apcode/internal/vt"
)

// terminalChunk is what the program of a terminal produced: bytes of output,
// or the news that it ended.
type terminalChunk struct {
	data   []byte
	exited bool
	code   int
}

// terminalPanel is a terminal in the bottom row: a program running in a pseudo
// terminal, and the emulator that keeps what its screen shows.
type terminalPanel struct {
	p    *project
	proc pty.Process
	term *vt.Terminal

	out  chan terminalChunk // What the reader got, until the interface takes it.
	done chan struct{}      // Closed when the panel is closed.
	once sync.Once

	cols, rows int // The size that the program was told about.
	back       int // How many lines the view is scrolled up into the history.
	exited     bool
	code       int
}

// shellCommand splits the setting of the shell into the program and its
// arguments. Double quotes keep spaces together, as in a path.
func shellCommand(setting string) (string, []string) {
	var fields []string
	var current strings.Builder
	quoted, started := false, false
	for _, r := range setting {
		switch {
		case r == '"':
			quoted, started = !quoted, true
		case (r == ' ' || r == '\t') && !quoted:
			if started {
				fields = append(fields, current.String())
				current.Reset()
				started = false
			}
		default:
			current.WriteRune(r)
			started = true
		}
	}
	if started {
		fields = append(fields, current.String())
	}
	if len(fields) == 0 {
		return pty.DefaultShell(), nil
	}
	return fields[0], fields[1:]
}

// startTerminal opens a terminal in the bottom row, and gives it the focus.
func (a *App) startTerminal(p *project) {
	options := a.config.Terminal
	command, args := shellCommand(options.Shell)
	dir := p.root
	if options.StartIn == settings.StartHome {
		if home, err := os.UserHomeDir(); err == nil {
			dir = home
		}
	}
	const cols, rows = 80, 24
	proc, err := pty.Start(pty.Options{Command: command, Args: args, Dir: dir, Cols: cols, Rows: rows})
	if err != nil {
		a.report(err)
		return
	}
	g := &terminalPanel{
		p: p, proc: proc, term: vt.New(cols, rows, options.Scrollback),
		out: make(chan terminalChunk, 64), done: make(chan struct{}), cols: cols, rows: rows,
	}
	go g.read()
	p.terminals = append(p.terminals, g)
	p.panels = append(p.panels, g)
	p.lastTerminal = g
	p.hideBottom = false
	p.arrange()
	a.ui.Focus(g)
}

// read takes the output of the program, until it ends.
func (g *terminalPanel) read() {
	send := func(c terminalChunk) bool {
		select {
		case g.out <- c:
			g.notify()
			return true
		case <-g.done:
			return false
		}
	}
	buf := make([]byte, 32<<10)
	for {
		n, err := g.proc.Read(buf)
		if n > 0 && !send(terminalChunk{data: slices.Clone(buf[:n])}) {
			return
		}
		if err != nil {
			break
		}
	}
	code, _ := g.proc.Wait()
	send(terminalChunk{exited: true, code: code})
}

// notify asks the interface to take what arrived. The tests have no loop to
// post to, so there it is taken when the panel is drawn.
func (g *terminalPanel) notify() {
	if a := g.p.app; !a.inline {
		a.ui.Post(g.drain)
	}
}

// drain shows the output that arrived, and answers the questions that the
// program asked.
func (g *terminalPanel) drain() {
	for {
		select {
		case c := <-g.out:
			if c.exited {
				g.exited, g.code = true, c.code
				continue
			}
			lines := g.term.HistoryLines()
			g.term.Write(c.data)
			if reply := g.term.Replies(); len(reply) > 0 && !g.exited {
				g.proc.Write(reply)
			}
			// A view that was scrolled up stays on the same text.
			if g.back > 0 {
				g.back += g.term.HistoryLines() - lines
			}
		default:
			return
		}
	}
}

// stop ends the program.
func (g *terminalPanel) stop() {
	g.once.Do(func() {
		close(g.done)
		g.proc.Close()
	})
}

// panelTitle is the title of the frame: the name, the title that the program
// set, and a note when it ended.
func (g *terminalPanel) panelTitle() string {
	title := i18n.T("terminal.title")
	if t := strings.TrimSpace(g.term.Title()); t != "" {
		title += ": " + t
	}
	if g.exited {
		title += " (" + i18n.T("terminal.status.ended") + ")"
	}
	return title
}

// focusTarget is the terminal itself, which takes the keys.
func (g *terminalPanel) focusTarget() ui.Handler {
	return g
}

// Draw shows the screen of the terminal, and moves the cursor to the place
// that the program put it.
func (g *terminalPanel) Draw(c ui.Canvas) {
	focused := c.Interactive(g)
	g.drain()
	w, h := c.Size()
	if w < 1 || h < 1 {
		return
	}
	if w != g.cols || h != g.rows {
		g.cols, g.rows = w, h
		g.term.Resize(w, h)
		if !g.exited {
			g.proc.Resize(w, h)
		}
	}
	g.back = min(g.back, g.term.HistoryLines())
	for y := range h {
		for x := 0; x < w; x++ {
			cell := g.term.Cell(x, y, g.back)
			if cell.Text == "" {
				continue
			}
			c.Text(x, y, cell.Text, cell.Style)
		}
	}
	if g.exited {
		message := ui.Ellipsis(i18n.T("terminal.ended", g.code), w)
		c.Text(0, h-1, message+strings.Repeat(" ", max(w-len([]rune(message)), 0)), c.Theme().Dim)
	}
	if focused {
		g.p.lastTerminal = g
		if x, y, visible := g.term.Cursor(); visible && g.back == 0 && !g.exited {
			c.SetCursor(x, y)
		}
	}
}

// keptByApp reports whether ApCode keeps a key while a terminal has the
// focus: the ones that go to the next section, to the menu and to a new
// agent. Everything else is for the program.
func keptByApp(k input.Key) bool {
	if k.Mod != 0 {
		return false
	}
	return k.Code == input.KeyF6 || k.Code == input.KeyF10 || k.Code == input.KeyF4
}

// Handle gives the keys, the paste and the wheel to the program.
func (g *terminalPanel) Handle(ev input.Event) bool {
	switch ev := ev.(type) {
	case input.Key:
		if keptByApp(ev) {
			return false
		}
		if g.exited {
			// The program is gone: enter closes the panel.
			if ev == (input.Key{Code: input.KeyEnter}) {
				g.p.app.closeTerminal(g.p, g)
			}
			return true
		}
		switch ev {
		case input.Key{Code: input.KeyPageUp, Mod: input.Shift}:
			g.scrollBy(max(g.rows-1, 1))
			return true
		case input.Key{Code: input.KeyPageDown, Mod: input.Shift}:
			g.scrollBy(-max(g.rows-1, 1))
			return true
		}
		g.back = 0
		g.proc.Write(vt.EncodeKey(ev, g.term.ApplicationCursor()))
		return true
	case input.Paste:
		if !g.exited {
			g.back = 0
			g.proc.Write(vt.EncodePaste(ev.Text, g.term.BracketedPaste()))
		}
		return true
	case input.Mouse:
		switch ev.Button {
		case input.WheelUp:
			g.scrollBy(3)
		case input.WheelDown:
			g.scrollBy(-3)
		default:
			return false
		}
		return true
	}
	return false
}

// scrollBy moves the view up into the history by a number of lines, or down
// when it is negative.
func (g *terminalPanel) scrollBy(lines int) {
	if g.term.Alternate() {
		return
	}
	g.back = max(min(g.back+lines, g.term.HistoryLines()), 0)
}

// Hints describes the keys of the terminal that are not the program's.
func (g *terminalPanel) Hints() []ui.Hint {
	return []ui.Hint{{Key: "f6", Text: "next section"}, {Key: "shift+pgup", Text: "scroll"}}
}

// closeTerminal closes a terminal, after asking when its program still runs.
func (a *App) closeTerminal(p *project, g *terminalPanel) {
	remove := func() {
		g.stop()
		if i := slices.Index(p.terminals, g); i >= 0 {
			p.terminals = slices.Delete(p.terminals, i, i+1)
		}
		if p.lastTerminal == g {
			p.lastTerminal = nil
		}
		p.removePanel(g)
	}
	if g.exited {
		remove()
		return
	}
	a.confirm(i18n.T("terminal.close_title"), i18n.T("terminal.close_text", g.panelTitle()), i18n.T("button.close"), true, remove)
}

// activeTerminal returns the terminal that has the focus, or else the last one
// that had it.
func (p *project) activeTerminal() *terminalPanel {
	focused := p.app.ui.Focused()
	for _, g := range p.terminals {
		if focused == ui.Handler(g) {
			return g
		}
	}
	if slices.Contains(p.terminals, p.lastTerminal) {
		return p.lastTerminal
	}
	if len(p.terminals) > 0 {
		return p.terminals[len(p.terminals)-1]
	}
	return nil
}

// newTerminal opens a terminal in the active project.
func (a *App) newTerminal() {
	if p := a.current(); p != nil {
		a.startTerminal(p)
	}
}

// closeActiveTerminal closes the terminal that has the focus.
func (a *App) closeActiveTerminal() {
	if p := a.current(); p != nil {
		if g := p.activeTerminal(); g != nil {
			a.closeTerminal(p, g)
		}
	}
}
