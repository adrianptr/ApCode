// Command uidemo is a development tool that shows the widgets of the user
// interface framework. It is not part of the releases.
package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/aptecstudio/apcode/internal/keymap"
	"github.com/aptecstudio/apcode/internal/theme"
	"github.com/aptecstudio/apcode/internal/ui"
	"github.com/aptecstudio/apcode/internal/version"
)

// The commands of the demo.
const (
	cmdHelp     keymap.Command = "help"
	cmdMenu     keymap.Command = "menu"
	cmdSettings keymap.Command = "settings"
	cmdTheme    keymap.Command = "theme"
	cmdExplorer keymap.Command = "explorer"
	cmdWider    keymap.Command = "wider"
	cmdNarrower keymap.Command = "narrower"
	cmdNextTab  keymap.Command = "next tab"
	cmdPrevTab  keymap.Command = "previous tab"
	cmdQuit     keymap.Command = "quit"
)

func main() {
	if err := newDemo().ui.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "uidemo:", err)
		os.Exit(1)
	}
}

type demo struct {
	ui       *ui.UI
	explorer *ui.Pane
	columns  *ui.Split
	tabs     *ui.TabStrip
	messages *ui.Label
	agent    *ui.Frame
}

func newDemo() *demo {
	d := &demo{
		tabs:     &ui.TabStrip{Tabs: []string{"main.go", "version.go", "notes.md"}},
		messages: &ui.Label{Text: "Press f10 for the menu, f1 for the shortcuts.", Secondary: true},
	}

	files := &ui.List{OnActivate: func(i int) { d.say("Opened item %d", i+1) }}
	for i := range 40 {
		files.Items = append(files.Items, fmt.Sprintf("file-%02d.go", i+1))
	}

	d.agent = &ui.Frame{Title: "Agent"}
	d.ask(false)

	d.explorer = &ui.Pane{Widget: &ui.Frame{Title: "Explorer", Body: files}, Size: 24, Min: 12}
	d.columns = &ui.Split{Gap: 1, Panes: []*ui.Pane{
		d.explorer,
		{Min: 20, Widget: &ui.Split{Vertical: true, Panes: []*ui.Pane{
			{Min: 6, Widget: &ui.Frame{Title: "Controls", Body: d.controls()}},
			{Size: 13, Min: 7, Widget: d.agent},
		}}},
	}}

	d.ui = ui.New(d.columns)
	d.bind()
	d.ui.Menu = d.menu()
	d.ui.Status = &ui.StatusBar{
		Commands: []keymap.Command{cmdHelp, cmdMenu, cmdSettings, cmdTheme, cmdExplorer, cmdQuit},
	}
	return d
}

func (d *demo) bind() {
	u := d.ui
	u.Bind(cmdHelp, "help", false, d.help, "f1")
	u.Bind(cmdMenu, "menu", false, func() { u.Menu.Open(u, 0) }, "f10")
	u.Bind(cmdSettings, "settings", false, d.settings, "f9")
	u.Bind(cmdTheme, "theme", true, func() { u.SetTheme(theme.Next(u.Theme())) }, "ctrl+t")
	u.Bind(cmdExplorer, "explorer", false, func() { d.explorer.Hidden = !d.explorer.Hidden }, "ctrl+b")
	u.Bind(cmdWider, "wider explorer", false, func() { d.columns.Resize(0, 2) }, "alt+shift+right")
	u.Bind(cmdNarrower, "narrower explorer", false, func() { d.columns.Resize(0, -2) }, "alt+shift+left")
	u.Bind(cmdNextTab, "next tab", false, func() { d.tabs.Select(d.tabs.Active + 1) }, "alt+right", "ctrl+pgdn")
	u.Bind(cmdPrevTab, "previous tab", false, func() { d.tabs.Select(d.tabs.Active - 1) }, "alt+left", "ctrl+pgup")
	u.Bind(cmdQuit, "quit", true, u.Quit, "ctrl+q")
}

func (d *demo) menu() *ui.MenuBar {
	u := d.ui
	about := func() {
		u.Message("About", version.String()+"\n\nThis program shows the widgets of the user interface.")
	}
	return &ui.MenuBar{
		Right: func() string {
			return fmt.Sprintf("Theme: %s (%s)  %s", themeLabel(theme.Next(u.Theme())), u.Keys.Label(cmdTheme), version.Name)
		},
		Menus: []ui.Menu{
			{Title: "File", Items: []ui.MenuItem{
				{Label: "Save", Disabled: func() bool { return true }},
				{Separator: true},
				{Label: "Quit", Command: cmdQuit},
			}},
			{Title: "View", Items: []ui.MenuItem{
				{Label: "Explorer", Command: cmdExplorer},
				{Label: "Wider Explorer", Command: cmdWider},
				{Label: "Narrower Explorer", Command: cmdNarrower},
				{Separator: true},
				{Label: "Next Tab", Command: cmdNextTab},
				{Label: "Previous Tab", Command: cmdPrevTab},
				{Separator: true},
				{Label: "Theme", Command: cmdTheme},
			}},
			{Title: "Settings", Items: []ui.MenuItem{
				{Label: "Open Settings", Command: cmdSettings},
			}},
			{Title: "Help", Items: []ui.MenuItem{
				{Label: "Shortcuts", Command: cmdHelp},
				{Label: "About", Run: about},
			}},
		},
	}
}

// themeLabel returns the name of a theme as shown to the user.
func themeLabel(name string) string {
	if name == theme.Black {
		return "Black"
	}
	return "Blue"
}

func (d *demo) say(format string, args ...any) {
	d.messages.Text = fmt.Sprintf(format, args...)
}

// ask puts a new poll in the agent panel.
func (d *demo) ask(multiple bool) {
	poll := &ui.Poll{
		Title:    "Poll From Coder",
		Question: "Which console mode should be used?",
		Options:  []string{"Virtual terminal sequences", "Legacy console", "Both, detect at start"},
		Multiple: multiple,
	}
	if multiple {
		poll.Question = "Which systems should be tested?"
		poll.Options = []string{"Linux", "Windows", "macOS"}
	}
	poll.OnSubmit = func(a ui.PollAnswer) {
		var parts []string
		for _, i := range a.Selected {
			parts = append(parts, poll.Options[i])
		}
		if a.Other != "" {
			parts = append(parts, a.Other)
		}
		if a.Skipped {
			parts = []string{"Skipped"}
		}
		d.say("Poll answer: %s", strings.Join(parts, ", "))
		d.ask(!multiple)
	}
	d.agent.Body = poll
}

// form places widgets in rows, each with an optional label on the left. Text
// fields are three rows tall, to hold their box.
type form struct {
	rows []formRow
}

type formRow struct {
	label  string
	widget ui.Widget
}

const labelWidth = 14

// Draw shows the rows, leaving out those that do not fit.
func (f *form) Draw(c ui.Canvas) {
	w, h := c.Size()
	y := 0
	for _, row := range f.rows {
		height := 1
		if _, ok := row.widget.(*ui.TextField); ok {
			height = 3
		}
		if y+height > h {
			break
		}
		x := 0
		if row.label != "" {
			c.Text(0, y+height/2, row.label, c.Base())
			x = labelWidth
		}
		if row.widget != nil {
			row.widget.Draw(c.Sub(ui.Rect{X: x, Y: y, W: max(w-x, 0), H: height}))
		}
		y += height
	}
}

func (d *demo) controls() ui.Widget {
	name := ui.NewTextField("coder")
	name.Placeholder = "Agent name"
	return &form{rows: []formRow{
		{"Tabs", d.tabs},
		{},
		{"Name", name},
		{"Options", &ui.Checkbox{Label: "Soft Wrap", Checked: true}},
		{"Backend", &ui.RadioGroup{Options: []string{"HTTP", "Process"}, Horizontal: true}},
		{},
		{"", &ui.Button{Label: "Show Message", OnPress: func() {
			d.ui.Message("Message", fmt.Sprintf("The name is %q.", name.Text()),
				&ui.Button{Label: "Ok"}, &ui.Button{Label: "Cancel"})
		}}},
		{},
		{"", d.messages},
	}}
}

func (d *demo) settings() {
	dialog := &ui.Dialog{Title: "Settings", Width: 70, Height: 18}
	general := &form{rows: []formRow{
		{"Theme", &ui.RadioGroup{
			Options:    []string{"Blue", "Black"},
			Selected:   map[string]int{theme.Black: 1}[d.ui.Theme()],
			Horizontal: true,
			OnChange:   func(i int) { d.ui.SetTheme([]string{theme.Blue, theme.Black}[i]) },
		}},
		{"Font Note", &ui.Label{Text: "Set by the terminal", Secondary: true}},
	}}
	editor := &form{rows: []formRow{
		{"Tab Width", ui.NewTextField("4")},
		{"Options", &ui.Checkbox{Label: "Line Numbers", Checked: true}},
	}}
	pages := []ui.Widget{general, editor}
	body := &ui.Split{Gap: 1}
	page := &ui.Frame{Title: "General", Body: pages[0]}
	sections := &ui.List{Items: []string{"General", "Editor"}}
	sections.OnSelect = func(i int) { page.Title, page.Body = sections.Items[i], pages[i] }
	body.Panes = []*ui.Pane{
		{Widget: &ui.Frame{Title: "Sections", Body: sections}, Size: 18},
		{Widget: page},
	}
	dialog.Body = body
	dialog.Buttons = []*ui.Button{
		{Label: "Save", OnPress: func() { dialog.Close(); d.say("Settings saved") }},
		{Label: "Cancel", OnPress: dialog.Close},
	}
	d.ui.Open(dialog)
}

// help lists the shortcuts of the keymap.
func (d *demo) help() {
	list := &ui.List{}
	for _, b := range d.ui.Keys.Bindings() {
		keys := make([]string, len(b.Keys))
		for i, k := range b.Keys {
			keys[i] = k.String()
		}
		list.Items = append(list.Items, fmt.Sprintf("%-26s %s", strings.Join(keys, ", "), b.Title))
	}
	dialog := &ui.Dialog{Title: "Shortcuts", Width: 60, Height: len(list.Items) + 6, Body: &ui.Frame{Body: list}}
	dialog.Buttons = []*ui.Button{{Label: "Close", OnPress: dialog.Close}}
	// Enter on the list also closes the window.
	list.OnActivate = func(int) { dialog.Close() }
	d.ui.Open(dialog)
}
