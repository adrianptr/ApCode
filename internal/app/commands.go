package app

import (
	"fmt"
	"strings"

	"github.com/aptecstudio/apcode/internal/keymap"
	"github.com/aptecstudio/apcode/internal/theme"
	"github.com/aptecstudio/apcode/internal/ui"
	"github.com/aptecstudio/apcode/internal/version"
)

// The commands of the workspace.
const (
	cmdHelp        keymap.Command = "help"
	cmdMenu        keymap.Command = "menu"
	cmdTheme       keymap.Command = "theme"
	cmdQuit        keymap.Command = "quit"
	cmdExplorer    keymap.Command = "explorer"
	cmdGit         keymap.Command = "git"
	cmdAgents      keymap.Command = "agents"
	cmdProjectBar  keymap.Command = "project bar"
	cmdWider       keymap.Command = "wider"
	cmdNarrower    keymap.Command = "narrower"
	cmdTaller      keymap.Command = "taller"
	cmdShorter     keymap.Command = "shorter"
	cmdNextTab     keymap.Command = "next tab"
	cmdPrevTab     keymap.Command = "previous tab"
	cmdCloseTab    keymap.Command = "close tab"
	cmdOpenProject keymap.Command = "open project"
	cmdNextProject keymap.Command = "next project"
	cmdPrevProject keymap.Command = "previous project"

	// The commands of the folder tree, which work only while it has the
	// focus.
	cmdNewFile   keymap.Command = "new file"
	cmdNewFolder keymap.Command = "new folder"
	cmdRename    keymap.Command = "rename"
	cmdMove      keymap.Command = "move"
	cmdDelete    keymap.Command = "delete"
)

func (a *App) bind() {
	u := a.ui
	u.Bind(cmdHelp, "help", false, a.help, "f1")
	u.Bind(cmdMenu, "menu", false, func() { u.Menu.Open(u, 0) }, "f10")
	u.Bind(cmdQuit, "quit", true, u.Quit, "ctrl+q")
	u.Bind(cmdTheme, "theme", true, func() { u.SetTheme(theme.Next(u.Theme())) }, "ctrl+t")

	u.Bind(cmdExplorer, "explorer", false, a.toggle(func(p *project) *ui.Pane { return p.explorer }), "ctrl+b")
	u.Bind(cmdGit, "git", false, a.toggle(func(p *project) *ui.Pane { return p.gitPane }), "ctrl+g")
	u.Bind(cmdAgents, "agents", false, a.toggle(func(p *project) *ui.Pane { return p.agentsPane }), "f8")
	u.Bind(cmdProjectBar, "project bar", false, func() { a.hideBar = !a.hideBar }, "f7")
	u.Bind(cmdWider, "wider panel", false, func() { a.widen(2) }, "alt+shift+right")
	u.Bind(cmdNarrower, "narrower panel", false, func() { a.widen(-2) }, "alt+shift+left")
	u.Bind(cmdTaller, "taller agents", false, func() { a.heighten(1) }, "alt+shift+up")
	u.Bind(cmdShorter, "shorter agents", false, func() { a.heighten(-1) }, "alt+shift+down")

	inProject := func(run func(p *project)) func() {
		return func() {
			if p := a.current(); p != nil {
				run(p)
			}
		}
	}
	u.Bind(cmdNextTab, "next tab", false, inProject(func(p *project) { p.selectTab(p.tabs.Active + 1) }),
		"alt+right", "ctrl+pgdn")
	u.Bind(cmdPrevTab, "previous tab", false, inProject(func(p *project) { p.selectTab(p.tabs.Active - 1) }),
		"alt+left", "ctrl+pgup")
	u.Bind(cmdCloseTab, "close tab", false, inProject(func(p *project) { p.closeTab(p.tabs.Active) }), "ctrl+w")
	u.Bind(cmdOpenProject, "open project", false, a.openDialog, "ctrl+o")
	u.Bind(cmdNextProject, "next project", false, func() { a.activate(a.active + 1) }, "alt+pgdn")
	u.Bind(cmdPrevProject, "previous project", false, func() { a.activate(a.active - 1) }, "alt+pgup")

	// These are only listed here: the tree reads them while it has the focus.
	u.Keys.Add(cmdNewFile, "new file", false, "n")
	u.Keys.Add(cmdNewFolder, "new folder", false, "f")
	u.Keys.Add(cmdRename, "rename", false, "r")
	u.Keys.Add(cmdMove, "move", false, "m")
	u.Keys.Add(cmdDelete, "delete", false, "delete")
}

// fileCommand runs a command of the folder tree.
func (a *App) fileCommand(cmd keymap.Command) bool {
	switch cmd {
	case cmdNewFile:
		a.newFileDialog()
	case cmdNewFolder:
		a.newFolderDialog()
	case cmdRename:
		a.renameDialog()
	case cmdMove:
		a.moveDialog()
	case cmdDelete:
		a.deleteDialog()
	default:
		return false
	}
	return true
}

// toggle shows or hides a section of the active project.
func (a *App) toggle(pane func(*project) *ui.Pane) func() {
	return func() {
		if p := a.current(); p != nil {
			section := pane(p)
			section.Hidden = !section.Hidden
		}
	}
}

// widen changes the width of the git panel when it has the focus, and of the
// folder tree otherwise.
func (a *App) widen(delta int) {
	p := a.current()
	switch {
	case p == nil:
	case a.ui.Focused() == ui.Handler(p.gitPanel):
		// The boundary on the left of the git panel is the one of the editor.
		p.columns.Resize(1, -delta)
	default:
		p.columns.Resize(0, delta)
	}
}

func (a *App) heighten(delta int) {
	if p := a.current(); p != nil {
		p.rows.Resize(0, -delta)
	}
}

func (a *App) newMenu() *ui.MenuBar {
	noProject := func() bool { return a.current() == nil }
	file := func(label string, cmd keymap.Command) ui.MenuItem {
		return ui.MenuItem{Label: label, Command: cmd, Disabled: noProject,
			Run: func() { a.fileCommand(cmd) }}
	}
	item := func(label string, cmd keymap.Command) ui.MenuItem {
		return ui.MenuItem{Label: label, Command: cmd, Disabled: noProject}
	}
	return &ui.MenuBar{
		Right: func() string {
			return fmt.Sprintf("Theme: %s (%s)  %s",
				themeName(theme.Next(a.ui.Theme())), a.ui.Keys.Label(cmdTheme), version.Name)
		},
		Menus: []ui.Menu{
			{Title: "File", Items: []ui.MenuItem{
				file("New File", cmdNewFile),
				file("New Folder", cmdNewFolder),
				file("Rename", cmdRename),
				file("Move", cmdMove),
				file("Delete", cmdDelete),
				{Separator: true},
				item("Close Tab", cmdCloseTab),
				{Label: "Quit", Command: cmdQuit},
			}},
			{Title: "View", Items: []ui.MenuItem{
				item("Explorer", cmdExplorer),
				item("Git", cmdGit),
				item("Agents", cmdAgents),
				{Label: "Project Bar", Command: cmdProjectBar},
				{Separator: true},
				item("Wider Panel", cmdWider),
				item("Narrower Panel", cmdNarrower),
				item("Taller Agents", cmdTaller),
				item("Shorter Agents", cmdShorter),
				{Separator: true},
				{Label: "Theme", Command: cmdTheme},
			}},
			{Title: "Project"}, // Filled by updateMenu.
			{Title: "Help", Items: []ui.MenuItem{
				{Label: "Shortcuts", Command: cmdHelp},
				{Label: "About", Run: a.about},
			}},
		},
	}
}

// updateMenu lists the open projects in the project menu.
func (a *App) updateMenu() {
	if a.menu == nil {
		return
	}
	noProject := func() bool { return a.current() == nil }
	items := []ui.MenuItem{
		{Label: "Open", Command: cmdOpenProject},
		{Label: "Close", Run: a.closeProject, Disabled: noProject},
		{Label: "Next", Command: cmdNextProject, Disabled: noProject},
		{Label: "Previous", Command: cmdPrevProject, Disabled: noProject},
		{Label: "Settings", Run: a.settingsDialog, Disabled: noProject},
	}
	if len(a.projects) > 0 {
		items = append(items, ui.MenuItem{Separator: true})
	}
	for i, p := range a.projects {
		mark := "( ) "
		if i == a.active {
			mark = "(*) "
		}
		items = append(items, ui.MenuItem{Label: mark + p.name, Run: func() { a.activate(i) }})
	}
	a.menu.Menus[2].Items = items
}

// help lists the shortcuts.
func (a *App) help() {
	list := &ui.List{}
	for _, b := range a.ui.Keys.Bindings() {
		keys := make([]string, len(b.Keys))
		for i, k := range b.Keys {
			keys[i] = k.String()
		}
		list.Items = append(list.Items, fmt.Sprintf("%-24s %s", strings.Join(keys, ", "), b.Title))
	}
	d := &ui.Dialog{Title: "Shortcuts", Width: 58, Height: len(list.Items) + 6, Body: &ui.Frame{Body: list}}
	d.Buttons = []*ui.Button{{Label: "Close", OnPress: d.Close}}
	list.OnActivate = func(int) { d.Close() }
	a.ui.Open(d)
}
