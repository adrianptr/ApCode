package app

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aptecstudio/apcode/internal/agent"
	"github.com/aptecstudio/apcode/internal/screen"
	"github.com/aptecstudio/apcode/internal/settings"
)

func TestShellCommand(t *testing.T) {
	for _, tt := range []struct {
		in      string
		command string
		args    []string
	}{
		{"bash", "bash", nil},
		{"  zsh   -l  ", "zsh", []string{"-l"}},
		{`"C:\Program Files\PowerShell\pwsh.exe" -NoLogo`, `C:\Program Files\PowerShell\pwsh.exe`, []string{"-NoLogo"}},
		{`sh -c "echo a b"`, "sh", []string{"-c", "echo a b"}},
		{`""`, "", nil},
	} {
		command, args := shellCommand(tt.in)
		if command != tt.command || !slices.Equal(args, tt.args) {
			t.Errorf("shellCommand(%q) = %q, %q; want %q, %q", tt.in, command, args, tt.command, tt.args)
		}
	}
	if command, args := shellCommand(""); command == "" || len(args) != 0 {
		t.Errorf("empty setting = %q, %q", command, args)
	}
}

// shellHarness starts a project with a plain shell as the terminal program.
func shellHarness(t *testing.T) *harness {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("these tests run a Unix shell")
	}
	h := start(t)
	h.set(func(g *settings.Global) { g.Terminal.Shell = "sh" })
	return h
}

// waitFor draws until a text is on the screen, which takes the output of the
// program as it arrives.
func (h *harness) waitFor(text string) {
	h.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		h.draw()
		if strings.Contains(h.text(), text) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	h.t.Fatalf("%q did not come to the screen:\n%s", text, h.text())
}

func TestTerminalTypingAndSize(t *testing.T) {
	h := shellHarness(t)
	h.press("f5")
	p := h.a.current()
	if len(p.terminals) != 1 || len(p.panels) != 1 || h.a.ui.Focused() != any(p.terminals[0]) {
		t.Fatalf("terminals %d, focus %T", len(p.terminals), h.a.ui.Focused())
	}
	h.expect("Terminal")
	g := p.terminals[0]

	// What is typed reaches the shell, and its answer is shown.
	h.typeText("echo hello-$((6*7))")
	h.press("enter")
	h.waitFor("hello-42")

	// The program is told the size of the panel, and a new size follows it.
	h.typeText("stty size")
	h.press("enter")
	h.waitFor(fmt.Sprintf("%d %d", g.rows, g.cols))
	for range 4 {
		h.a.heighten(1)
	}
	h.draw()
	h.typeText("stty size")
	h.press("enter")
	h.waitFor(fmt.Sprintf("%d %d\n", g.rows, g.cols)[:len(fmt.Sprintf("%d %d", g.rows, g.cols))])
	if cols, rows := g.term.Size(); cols != g.cols || rows != g.rows {
		t.Errorf("emulator %dx%d, panel %dx%d", cols, rows, g.cols, g.rows)
	}

	// Colors come as the program writes them.
	h.typeText(`printf '\033[31mREDWORD\033[0m plain\n'`)
	h.press("enter")
	h.waitFor("REDWORD plain")
	found := false
	w, rows := h.buf.Size()
	for y := range rows {
		for x := 0; x+len("REDWORD") < w; x++ {
			if h.buf.Cell(x, y).Text == "R" && h.buf.Cell(x+1, y).Text == "E" && h.buf.Cell(x+6, y).Text == "D" &&
				h.buf.Cell(x, y).Style.Fg == screen.Red && h.buf.Cell(x+8, y).Style.Fg != screen.Red {
				found = true
			}
		}
	}
	if !found {
		t.Errorf("the red word is not red:\n%s", h.text())
	}

	// Only f6, f10 and f4 stay with ApCode.
	h.press("f6")
	if h.a.ui.Focused() == any(g) {
		t.Error("f6 did not leave the terminal")
	}
	h.a.ui.Focus(g)
	h.press("f10")
	h.expect("Edit")
	h.press("esc")
}

func TestTerminalScrollback(t *testing.T) {
	h := shellHarness(t)
	h.press("f5")
	h.a.heighten(2)
	h.draw()
	h.typeText("i=1; while [ $i -le 120 ]; do echo LINE$i; i=$((i+1)); done")
	h.press("enter")
	h.waitFor("LINE120")
	h.reject("LINE5\n")
	g := h.a.current().terminals[0]
	if g.term.HistoryLines() < 100 {
		t.Fatalf("history %d", g.term.HistoryLines())
	}
	// The history is reached with shift and the page keys, and with the wheel.
	for range 20 {
		h.press("shift+pgup")
	}
	h.expect("LINE1")
	h.reject("LINE120")
	for range 20 {
		h.press("shift+pgdn")
	}
	h.expect("LINE120")
	// Typing goes back to the end.
	h.press("shift+pgup")
	h.typeText("x")
	if g.back != 0 {
		t.Errorf("back = %d", g.back)
	}
	h.press("backspace")
}

func TestTerminalEndAndClose(t *testing.T) {
	h := shellHarness(t)
	h.press("f5")
	p := h.a.current()
	g := p.terminals[0]
	h.typeText("exit 3")
	h.press("enter")
	h.waitFor("The program ended with code 3.")
	h.expect("Terminal (ended)")
	// Keys are not sent to a program that ended, and enter closes the panel.
	h.typeText("zzz")
	h.press("enter")
	if len(p.terminals) != 0 || len(p.panels) != 0 {
		t.Fatalf("terminals %d, panels %d", len(p.terminals), len(p.panels))
	}
	h.expect("Nothing here.")
	select {
	case <-g.done:
	default:
		t.Error("the panel was not stopped")
	}

	// A program that still runs is stopped after asking, from the menu.
	h.press("f5")
	h.waitFor("$")
	g = p.terminals[0]
	h.press("f6")
	h.press("alt+v")
	h.expect("New Terminal", "Close Terminal")
	h.press("c")
	h.expect("Close Terminal", "is still running.")
	h.press("enter")
	if len(p.terminals) != 1 {
		t.Fatal("enter closed the terminal")
	}
	h.press("alt+v", "c")
	h.press("c")
	if len(p.terminals) != 0 {
		t.Fatalf("terminals %d", len(p.terminals))
	}
	select {
	case <-g.done:
	default:
		t.Error("the panel was not stopped")
	}

	// Closing the project stops the terminals.
	h.press("f5")
	g = p.terminals[0]
	h.a.closeProject()
	h.draw()
	select {
	case <-g.done:
	default:
		t.Error("closing the project left the terminal running")
	}
}

func TestTerminalBelowAgents(t *testing.T) {
	started := fakeBackend(t)
	h := shellHarness(t)
	h.profiles("web")
	p := h.a.current()

	// Agents share a row, and the terminals take the row below it.
	h.press("f4", "f5", "f4")
	if len(p.panels) != 3 || len(*started) != 2 || len(p.terminals) != 1 {
		t.Fatalf("panels %d, agents %d, terminals %d", len(p.panels), len(*started), len(p.terminals))
	}
	if _, ok := p.panels[1].(*terminalPanel); !ok {
		t.Errorf("the second panel is %T", p.panels[1])
	}
	h.expect("web (ready)", "Terminal")
	agentsRow, terminalRow := -1, -1
	for i, row := range strings.Split(h.text(), "\n") {
		if strings.Contains(row, "web (ready)") && agentsRow < 0 {
			agentsRow = i
		}
		if strings.Contains(row, "Terminal") && terminalRow < 0 {
			terminalRow = i
			// The frame of the terminal spans the whole window.
			if strings.Count(row, "\u2554") != 1 || !strings.HasSuffix(strings.TrimSpace(row), "\u2557") {
				t.Errorf("the terminal is not alone in its row: %q", row)
			}
		}
	}
	if agentsRow < 0 || terminalRow <= agentsRow {
		t.Errorf("agents at row %d, terminal at row %d", agentsRow, terminalRow)
	}
	// f6 visits all of them, and the menu closes only a terminal.
	seen := map[any]bool{}
	for range 8 {
		h.press("f6")
		seen[h.a.ui.Focused()] = true
	}
	for _, panel := range p.panels {
		if !seen[panel.focusTarget()] {
			t.Errorf("f6 did not reach %T", panel)
		}
	}
	h.a.ui.Focus(p.terminals[0])
	h.a.closeTerminal(p, p.terminals[0])
	h.draw()
	h.press("c")
	if len(p.panels) != 2 || len(p.agents) != 2 {
		t.Errorf("panels %d, agents %d", len(p.panels), len(p.agents))
	}

	// The agent that was closed leaves the panels that remain.
	h.a.closeAgent(p, p.agents[0])
	if len(p.panels) != 1 || p.panels[0] != bottomPanel(p.agents[0]) {
		t.Errorf("panels %d", len(p.panels))
	}
	_ = agent.Text
}

func TestTerminalSettings(t *testing.T) {
	h := shellHarness(t)
	h.press("f9", "down", "down", "down", "down", "down")
	h.expect("Terminal", "Program of the shell", "Lines of scrollback", "The project folder", "The home folder")
	h.press("tab", "ctrl+a")
	h.typeText("sh -i")
	h.press("tab", "ctrl+a")
	h.typeText("300")
	h.press("tab", "down")
	h.press("alt+o")
	if o := h.a.config.Terminal; o.Shell != "sh -i" || o.Scrollback != 300 || o.StartIn != settings.StartHome {
		t.Fatalf("terminal %+v", o)
	}

	// A terminal starts in the home folder, with the history that was asked.
	h.press("f5")
	h.typeText("pwd")
	h.press("enter")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home folder")
	}
	h.waitFor(filepath.Base(home))
	if g := h.a.current().terminals[0]; g.term.HistoryLines() > 300 {
		t.Errorf("history %d", g.term.HistoryLines())
	}

	// A value that is not a number is refused.
	h.press("f6")
	h.press("f9", "down", "down", "down", "down", "down", "tab", "tab", "ctrl+a")
	h.typeText("many")
	h.press("alt+o")
	h.expect("terminal.scrollback must be a whole number.")
	h.press("alt+c")
}

func TestTerminalNeedsAProgram(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a Unix path")
	}
	h := start(t)
	h.set(func(g *settings.Global) { g.Terminal.Shell = "/no/such/shell" })
	h.press("f5")
	h.expect("Error", "no such file or")
	if p := h.a.current(); len(p.terminals) != 0 || len(p.panels) != 0 {
		t.Errorf("a panel was opened: %d", len(p.panels))
	}
}
