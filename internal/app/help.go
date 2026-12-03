package app

import (
	"fmt"
	"os"
	"strings"

	"github.com/aptecstudio/apcode/internal/i18n"
	"github.com/aptecstudio/apcode/internal/input"
	"github.com/aptecstudio/apcode/internal/keymap"
	"github.com/aptecstudio/apcode/internal/state"
	"github.com/aptecstudio/apcode/internal/ui"
)

// helpTopic is a page of the help.
type helpTopic struct {
	title string
	text  string
}

// helpTopics returns the pages of the help in the current language. The keys in
// the texts are the ones that are bound now, so a key that was changed shows
// changed.
func (a *App) helpTopics() []helpTopic {
	k := func(cmd keymap.Command) string { return a.ui.Keys.Label(cmd) }
	return []helpTopic{
		{i18n.T("help.start.title"), i18n.T("help.start.text",
			k(cmdMenu), k(cmdOpenProject), k(cmdNextSection), k(cmdQuit), k(cmdExplorer), k(cmdGit), k(cmdAgents), k(cmdProjectBar), k(cmdHelp))},
		{i18n.T("help.projects.title"), i18n.T("help.projects.text", k(cmdOpenProject), k(cmdNextProject), k(cmdPrevProject))},
		{i18n.T("help.editor.title"), i18n.T("help.editor.text", k(cmdNextTab), k(cmdPrevTab), k(cmdCloseTab), k(cmdSave), k(cmdGoTo), k(cmdWrap))},
		{i18n.T("help.find.title"), i18n.T("help.find.text", k(cmdFind), k(cmdReplace), k(cmdFindNext), k(cmdFindPrevious))},
		{i18n.T("help.git.title"), i18n.T("help.git.text", k(cmdGit))},
		{i18n.T("help.agents.title"), i18n.T("help.agents.text", k(cmdNewAgent), k(cmdNextSection), k(cmdAgents))},
		{i18n.T("help.terminals.title"), i18n.T("help.terminals.text", k(cmdNewTerminal), k(cmdNextSection), k(cmdMenu), k(cmdNewAgent))},
		{i18n.T("help.settings.title"), i18n.T("help.settings.text", k(cmdSettings))},
		{i18n.T("help.shortcuts.title"), a.shortcutsText()},
	}
}

// shortcutsText lists the keys of every command.
func (a *App) shortcutsText() string {
	var lines []string
	for _, b := range a.ui.Keys.Bindings() {
		keys := make([]string, len(b.Keys))
		for i, key := range b.Keys {
			keys[i] = key.String()
		}
		lines = append(lines, fmt.Sprintf("%-24s %s", strings.Join(keys, ", "), i18n.Word("hint", b.Title)))
	}
	return strings.Join(lines, "\n")
}

// help opens the window of the help.
func (a *App) help() {
	a.helpAt(0)
}

// helpAt opens the help at a page.
func (a *App) helpAt(page int) {
	v := &helpView{topics: a.helpTopics(), selected: page}
	d := &ui.Dialog{Title: i18n.T("help.title"), Width: 100, Height: 30, Body: v}
	d.Buttons = []*ui.Button{{Label: i18n.T("button.close"), OnPress: d.Close}}
	a.ui.Open(d)
	a.ui.Focus(v)
}

// helpView shows the pages of the help: their titles on the left, and the
// selected one on the right.
type helpView struct {
	topics   []helpTopic
	selected int
	scroll   int
	height   int
	rows     int // The rows of the text of the selected page, as last wrapped.
}

const helpIndexWidth = 22

// Draw shows the titles and the text.
func (v *helpView) Draw(c ui.Canvas) {
	w, h := c.Size()
	v.height = h
	focused := c.Interactive(v)
	th := c.Theme()
	for i, t := range v.topics {
		if i >= h {
			break
		}
		style := c.Base()
		if i == v.selected {
			style = th.Bright
			if focused {
				style = th.Selection
			}
		}
		c.Fill(ui.Rect{Y: i, W: helpIndexWidth - 1, H: 1}, style)
		c.Text(0, i, ui.Ellipsis(t.title, helpIndexWidth-2), style)
	}
	textWidth := max(w-helpIndexWidth-1, 10)
	var lines []string
	if v.selected >= 0 && v.selected < len(v.topics) {
		for _, paragraph := range strings.Split(v.topics[v.selected].text, "\n") {
			lines = append(lines, ui.Wrap(paragraph, textWidth)...)
		}
	}
	v.rows = len(lines)
	v.scroll = max(min(v.scroll, len(lines)-h), 0)
	for y := 0; y < h && v.scroll+y < len(lines); y++ {
		c.Text(helpIndexWidth, y, lines[v.scroll+y], c.Base())
	}
	if len(lines) > h {
		c.Text(w-1, 0, "^", c.Secondary())
		c.Text(w-1, h-1, "v", c.Secondary())
	}
}

// HandleKey moves between the pages, and scrolls the text of one.
func (v *helpView) HandleKey(k input.Key) bool {
	if k.Mod != 0 {
		return false
	}
	switch k.Code {
	case input.KeyUp:
		v.selectPage(v.selected - 1)
	case input.KeyDown:
		v.selectPage(v.selected + 1)
	case input.KeyPageUp:
		v.scroll = max(v.scroll-max(v.height-1, 1), 0)
	case input.KeyPageDown:
		v.scroll += max(v.height-1, 1)
	case input.KeyHome:
		v.scroll = 0
	case input.KeyEnd:
		v.scroll = v.rows
	default:
		return false
	}
	return true
}

func (v *helpView) selectPage(i int) {
	v.selected = max(min(i, len(v.topics)-1), 0)
	v.scroll = 0
}

// Handle selects a page with the mouse, and scrolls with the wheel.
func (v *helpView) Handle(ev input.Event) bool {
	if k, ok := ev.(input.Key); ok {
		return v.HandleKey(k)
	}
	m, ok := ev.(input.Mouse)
	if !ok {
		return false
	}
	switch m.Button {
	case input.WheelUp:
		v.scroll = max(v.scroll-3, 0)
	case input.WheelDown:
		v.scroll += 3
	case input.ButtonLeft:
		if m.Action == input.Press && m.X < helpIndexWidth && m.Y >= 0 && m.Y < len(v.topics) {
			v.selectPage(m.Y)
		}
	default:
		return false
	}
	return true
}

// Hints describes the keys of the help.
func (v *helpView) Hints() []ui.Hint {
	return []ui.Hint{{Key: "up/down", Text: "select"}, {Key: "pgup/pgdn", Text: "scroll"}}
}

// GuideMarkdown writes the help as a document, in English, with the keys that a
// new installation has. It is the user guide of the repository.
func GuideMarkdown() (string, error) {
	dir, err := os.MkdirTemp("", "apcode-guide-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	// The guide is in English, whatever the language of the program is.
	i18n.Set(nil)
	a, err := New(state.Store{Dir: dir}, nil)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("# ApCode user guide\n\n")
	b.WriteString("This guide is the help of the program (the menu Help, or `f1`), written as a document.\n")
	b.WriteString("It is generated by `go run ./cmd/devtool guide`: do not edit it by hand.\n")
	for _, t := range a.helpTopics() {
		b.WriteString("\n## " + t.title + "\n\n")
		if t.title == i18n.T("help.shortcuts.title") {
			b.WriteString("```text\n" + t.text + "\n```\n")
			continue
		}
		b.WriteString(t.text + "\n")
	}
	return b.String(), nil
}
