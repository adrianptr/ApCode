package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/aptecstudio/apcode/internal/editor"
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

	cmdSave           keymap.Command = "save"
	cmdSaveAll        keymap.Command = "save all"
	cmdFind           keymap.Command = "find"
	cmdReplace        keymap.Command = "replace"
	cmdFindNext       keymap.Command = "find next"
	cmdFindPrevious   keymap.Command = "find previous"
	cmdGoTo           keymap.Command = "go to line"
	cmdWrap           keymap.Command = "soft wrap"
	cmdNextSection    keymap.Command = "next section"
	cmdEditorSettings keymap.Command = "editor settings"

	cmdCommit  keymap.Command = "commit"
	cmdPush    keymap.Command = "push"
	cmdPull    keymap.Command = "pull"
	cmdFetch   keymap.Command = "fetch"
	cmdRefresh keymap.Command = "refresh"

	// The commands of the lists of the git panel.
	cmdStage       keymap.Command = "stage"
	cmdUnstage     keymap.Command = "unstage"
	cmdToggleStage keymap.Command = "stage or unstage"
	cmdStageAll    keymap.Command = "stage all"
	cmdDiff        keymap.Command = "diff"
	cmdDiscard     keymap.Command = "discard"
	cmdNewBranch   keymap.Command = "new branch"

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
	u.Bind(cmdQuit, "quit", true, a.quit, "ctrl+q")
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
	u.Bind(cmdCloseTab, "close tab", false, inProject(a.closeActiveTab), "ctrl+w")

	inDocument := func(run func(p *project, d *document)) func() {
		return inProject(func(p *project) {
			if d := p.document(); d != nil && d.edit != nil {
				run(p, d)
			}
		})
	}
	u.Bind(cmdSave, "save", false, inDocument(func(_ *project, d *document) { a.save(d, nil) }), "ctrl+s")
	u.Bind(cmdSaveAll, "save all", false, func() { a.saveAll(a.documents(), nil) })
	u.Bind(cmdFind, "find", false, inDocument(func(p *project, _ *document) { p.find.show(false) }), "ctrl+f")
	u.Bind(cmdReplace, "replace", false, inDocument(func(p *project, _ *document) { p.find.show(true) }), "ctrl+r")
	u.Bind(cmdFindNext, "find next", false, inDocument(func(p *project, _ *document) { p.find.find(false) }), "f3")
	u.Bind(cmdFindPrevious, "find previous", false,
		inDocument(func(p *project, _ *document) { p.find.find(true) }), "shift+f3")
	u.Bind(cmdGoTo, "go to line", false, a.goToDialog, "ctrl+l")
	u.Bind(cmdWrap, "soft wrap", false, func() { a.setWrap(!a.config.SoftWrap) }, "alt+z")
	u.Bind(cmdNextSection, "next section", false, inProject(a.nextSection), "f6")
	u.Bind(cmdEditorSettings, "editor settings", false, a.editorSettingsDialog, "f9")

	// These are listed here, and read by the editor while it has the focus.
	u.Keys.Add(editor.Undo, "undo", false, "ctrl+z")
	u.Keys.Add(editor.Redo, "redo", false, "ctrl+y")
	u.Keys.Add(editor.Cut, "cut", false, "ctrl+x")
	u.Keys.Add(editor.Copy, "copy", false, "ctrl+c")
	u.Keys.Add(editor.Paste, "paste", false, "ctrl+v")
	u.Keys.Add(editor.SelectAll, "select all", false, "ctrl+a")
	u.Bind(cmdOpenProject, "open project", false, a.openDialog, "ctrl+o")
	u.Bind(cmdNextProject, "next project", false, func() { a.activate(a.active + 1) }, "alt+pgdn")
	u.Bind(cmdPrevProject, "previous project", false, func() { a.activate(a.active - 1) }, "alt+pgup")

	u.Keys.Add(cmdStage, "stage", false, "s")
	u.Keys.Add(cmdUnstage, "unstage", false, "u")
	u.Keys.Add(cmdToggleStage, "stage or unstage", false, "space")
	u.Keys.Add(cmdStageAll, "stage all", false, "a")
	u.Keys.Add(cmdDiff, "diff", false, "d")
	u.Keys.Add(cmdDiscard, "discard", false, "x")
	u.Keys.Add(cmdNewBranch, "new branch", false, "b")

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

// closeActiveTab closes a file, after asking about unsaved changes.
func (a *App) closeActiveTab(p *project) {
	d := p.document()
	if d == nil {
		return
	}
	a.confirmClose([]*document{d}, func() {
		p.closeTab(slices.Index(p.docs, d))
	})
}

// nextSection moves the focus to the next visible section.
func (a *App) nextSection(p *project) {
	var sections []ui.Handler
	add := func(pane *ui.Pane, h ui.Handler) {
		if !pane.Hidden {
			sections = append(sections, h)
		}
	}
	add(p.explorer, p.tree)
	if d := p.document(); d != nil {
		sections = append(sections, d.handler())
	}
	add(p.gitPane, p.git.files)
	add(p.agentsPane, p.agentPanel)
	if len(sections) > 0 {
		focused := a.ui.Focused()
		// Every widget of the git panel counts as the section.
		if p.git.has(focused) {
			focused = p.git.files
		}
		i := slices.Index(sections, focused)
		a.ui.Focus(sections[(i+1)%len(sections)])
	}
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
	case p.git.has(a.ui.Focused()):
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
	noEditor := func() bool {
		p := a.current()
		return p == nil || p.document() == nil || p.document().edit == nil
	}
	text := func(label string, cmd keymap.Command) ui.MenuItem {
		return ui.MenuItem{Label: label, Command: cmd, Disabled: noEditor}
	}
	edit := func(label string, cmd keymap.Command) ui.MenuItem {
		return ui.MenuItem{Label: label, Command: cmd, Disabled: noEditor,
			Run: func() { a.current().document().edit.Run(cmd) }}
	}
	onChange := func(label string, cmd keymap.Command) ui.MenuItem {
		return ui.MenuItem{Label: label, Command: cmd,
			Disabled: func() bool {
				r, ok := a.selectedChange()
				return !ok || cmd == cmdStage && r.kind != changeRow ||
					cmd == cmdUnstage && r.kind != stagedRow || cmd == cmdDiscard && r.kind != changeRow
			},
			Run: func() {
				if r, ok := a.selectedChange(); ok {
					a.gitCommand(cmd, r)
				}
			}}
	}
	noRepository := func() bool {
		p := a.current()
		return p == nil || p.git.info == nil
	}
	action := func(label string, cmd keymap.Command, run func()) ui.MenuItem {
		return ui.MenuItem{Label: label, Command: cmd, Disabled: noRepository, Run: run}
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
				text("Save", cmdSave),
				item("Save All", cmdSaveAll),
				item("Close Tab", cmdCloseTab),
				{Label: "Quit", Command: cmdQuit},
			}},
			{Title: "Edit", Items: []ui.MenuItem{
				edit("Undo", editor.Undo),
				edit("Redo", editor.Redo),
				{Separator: true},
				edit("Cut", editor.Cut),
				edit("Copy", editor.Copy),
				edit("Paste", editor.Paste),
				edit("Select All", editor.SelectAll),
				{Separator: true},
				text("Find", cmdFind),
				text("Replace", cmdReplace),
				text("Find Next", cmdFindNext),
				text("Find Previous", cmdFindPrevious),
				text("Go to Line", cmdGoTo),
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
				item("Next Section", cmdNextSection),
				{Label: "Soft Wrap", Command: cmdWrap},
				{Label: "Theme", Command: cmdTheme},
			}},
			{Title: "Project"}, // Filled by updateMenu.
			{Title: "Git", Items: []ui.MenuItem{
				onChange("Stage", cmdStage),
				onChange("Unstage", cmdUnstage),
				action("Stage All", cmdStageAll, a.gitStageAll),
				onChange("Diff", cmdDiff),
				onChange("Discard", cmdDiscard),
				{Separator: true},
				action("Commit", cmdCommit, a.gitCommit),
				action("Push", cmdPush, a.gitPush),
				action("Pull", cmdPull, a.gitPull),
				action("Fetch", cmdFetch, a.gitFetch),
				{Separator: true},
				action("New Branch", cmdNewBranch, a.newBranchDialog),
				{Label: "Refresh", Command: cmdRefresh, Disabled: noProject, Run: a.refresh},
			}},
			{Title: "Settings", Items: []ui.MenuItem{
				{Label: "Editor", Command: cmdEditorSettings},
			}},
			{Title: "Help", Items: []ui.MenuItem{
				{Label: "Shortcuts", Command: cmdHelp},
				{Label: "About", Run: a.about},
			}},
		},
	}
}

// projectMenu is the index of the project menu in the menu bar.
const projectMenu = 3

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
	a.menu.Menus[projectMenu].Items = items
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
