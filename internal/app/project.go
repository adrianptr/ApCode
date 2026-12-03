package app

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/aptecstudio/apcode/internal/activity"
	"github.com/aptecstudio/apcode/internal/history"
	"github.com/aptecstudio/apcode/internal/i18n"
	"github.com/aptecstudio/apcode/internal/input"
	"github.com/aptecstudio/apcode/internal/settings"
	"github.com/aptecstudio/apcode/internal/state"
	"github.com/aptecstudio/apcode/internal/ui"
)

// The sizes of the sections of a new project.
const (
	explorerWidth   = 28
	gitWidth        = 30
	agentsHeight    = 8
	terminalsHeight = 10
)

// project is an open folder with its own view.
type project struct {
	app  *App
	root string
	name string

	tree *tree
	tabs *ui.TabStrip
	docs []*document // One for each tab.
	find *finder

	config  settings.Project // The settings of the project, which change the editor.
	history history.Folder   // The saved conversations of its agents.
	log     *activity.Log    // What its agents did.

	git          *gitPanel
	agentPanel   *placeholder // Stands for the agents when there is none.
	agents       []*agentPanel
	panels       []bottomPanel // Every panel of the bottom row, in the order they were opened.
	terminals    []*terminalPanel
	lastTerminal *terminalPanel // The terminal that had the focus last.
	lastAgent    *agentPanel    // The agent that had the focus last.

	hideBottom bool // Whether the user hid the agents and the terminals.

	explorer, editor, gitPane, agentsPane, terminalsPane *ui.Pane
	columns, rows                                        *ui.Split
}

func newProject(a *App, root string) *project {
	p := &project{
		app:        a,
		root:       root,
		name:       filepath.Base(root),
		tabs:       &ui.TabStrip{},
		agentPanel: &placeholder{},
	}
	p.history = history.Open(a.store.Dir, root)
	p.log = activity.Open(a.store.Dir, root)
	p.tree = newTree(a, root, p.openFile)
	p.find = newFinder(p)
	p.git = newGitPanel(p)

	p.explorer = &ui.Pane{Widget: &ui.Frame{Body: p.tree}, Size: explorerWidth, Min: 14}
	p.editor = &ui.Pane{Widget: &ui.Frame{Body: &editorArea{p}}, Min: 20}
	p.gitPane = &ui.Pane{Widget: &ui.Frame{Body: p.git}, Size: gitWidth, Min: 16}
	p.columns = &ui.Split{Gap: 1, Panes: []*ui.Pane{p.explorer, p.editor, p.gitPane}}
	p.agentsPane = &ui.Pane{Widget: &agentsArea{p}, Size: agentsHeight, Min: 4}
	p.terminalsPane = &ui.Pane{Widget: &terminalsArea{p}, Size: terminalsHeight, Min: 4, Hidden: true}
	p.rows = &ui.Split{Vertical: true, Panes: []*ui.Pane{{Widget: p.columns, Min: 6}, p.agentsPane, p.terminalsPane}}
	p.translate()
	return p
}

// translate writes in the current language the texts that the project keeps:
// the titles of its panes, and the labels of its buttons and options.
func (p *project) translate() {
	frame := func(pane *ui.Pane) *ui.Frame { return pane.Widget.(*ui.Frame) }
	frame(p.explorer).Title = i18n.T("pane.explorer")
	frame(p.editor).Title = i18n.T("pane.editor")
	frame(p.gitPane).Title = i18n.T("pane.git")
	p.git.translate()
	p.find.translate()
}

// document returns the file of the active tab, or nil.
func (p *project) document() *document {
	if p.tabs.Active < 0 || p.tabs.Active >= len(p.docs) {
		return nil
	}
	return p.docs[p.tabs.Active]
}

// openFile shows a file in a tab and gives it the focus.
func (p *project) openFile(rel string) {
	i := slices.IndexFunc(p.docs, func(d *document) bool { return d.rel == rel })
	if i < 0 {
		p.docs = append(p.docs, openDocument(p.app, rel, p.tree.full(rel)))
		i = len(p.docs) - 1
		p.updateTabs()
	}
	p.selectTab(i)
}

// selectTab activates a tab. The index wraps around.
func (p *project) selectTab(i int) {
	if len(p.docs) == 0 {
		return
	}
	focused := p.app.ui.Focused()
	p.tabs.Select(i)
	// The focus follows the file, unless it is elsewhere.
	onDocument := slices.ContainsFunc(p.docs, func(d *document) bool { return focused == d.handler() })
	if onDocument || focused == ui.Handler(p.tree) {
		p.app.ui.Focus(p.document().handler())
	}
}

func (p *project) closeTab(i int) {
	if i < 0 || i >= len(p.docs) {
		return
	}
	active := p.tabs.Active
	closed := p.docs[i]
	// A closed file keeps no draft, unless it still waits for an answer.
	if d := p.docs[i]; !d.draft.held && !d.modified() {
		d.dropDraft()
	}
	p.docs = slices.Delete(p.docs, i, i+1)
	if i < active || active >= len(p.docs) {
		active--
	}
	p.tabs.Active = max(active, 0)
	p.updateTabs()
	if d := p.document(); d != nil {
		p.app.ui.Focus(d.handler())
	} else {
		p.app.ui.Focus(p.tree)
	}
	if closed.commit {
		p.app.commitClosed(p, closed)
	}
}

// updateTabs names the tabs after the files. Two files with the same name are
// shown with their path.
func (p *project) updateTabs() {
	count := make(map[string]int)
	for _, d := range p.docs {
		if d.diff == nil && !d.commit {
			count[path.Base(d.rel)]++
		}
	}
	p.tabs.Tabs = p.tabs.Tabs[:0]
	for _, d := range p.docs {
		name := path.Base(d.rel)
		if count[name] > 1 {
			name = d.rel
		}
		if d.diff != nil {
			name = d.diff.title
		}
		if d.commit {
			name = i18n.T("tab.commit_message")
		}
		// An asterisk marks the changes that are not saved.
		if d.modified() {
			name += "*"
		}
		if d.deleted {
			name += " (" + i18n.T("tab.deleted") + ")"
		}
		p.tabs.Tabs = append(p.tabs.Tabs, name)
	}
}

// refresh reads again the tree and the open files.
func (p *project) refresh() {
	p.tree.refresh()
	for _, d := range p.docs {
		d.refresh()
	}
	p.updateTabs()
}

// removed closes the tabs of what was deleted at rel. Tabs with unsaved
// changes stay open, so that nothing typed is lost.
func (p *project) removed(rel string) {
	for i := len(p.docs) - 1; i >= 0; i-- {
		if p.docs[i].diff == nil && within(rel, p.docs[i].rel) && !p.docs[i].modified() {
			p.closeTab(i)
		}
	}
	p.app.ui.Focus(p.tree)
}

// renamed moves the tabs of what was at from to its new place.
func (p *project) renamed(from, to string) {
	for _, d := range p.docs {
		if d.diff == nil && within(from, d.rel) {
			d.rel = to + strings.TrimPrefix(d.rel, from)
			d.path = p.tree.full(d.rel)
			// The text, with its unsaved changes, is kept.
			if d.edit == nil {
				d.load()
			}
			d.note()
		}
	}
	p.updateTabs()
}

// within reports whether rel is base or is inside it.
func within(base, rel string) bool {
	return rel == base || strings.HasPrefix(rel, base+"/")
}

// session returns the state to restore next time.
func (p *project) session() state.Session {
	s := state.Session{
		Expanded:        p.tree.expandedPaths(),
		Selected:        p.tree.selection().rel,
		HideExplorer:    p.explorer.Hidden,
		HideGit:         p.gitPane.Hidden,
		HideAgents:      p.hideBottom,
		ExplorerWidth:   p.explorer.Size,
		GitWidth:        p.gitPane.Size,
		AgentsHeight:    p.agentsPane.Size,
		TerminalsHeight: p.terminalsPane.Size,
	}
	for _, g := range p.agents {
		ref := state.AgentRef{Profile: g.profile.Name}
		if len(g.conv.Messages()) > 0 {
			ref.Conversation = g.log.ID()
		}
		s.Agents = append(s.Agents, ref)
	}
	for i, d := range p.docs {
		// Differences are not restored.
		if d.diff != nil {
			continue
		}
		if i <= p.tabs.Active {
			s.Active = len(s.Open)
		}
		s.Open = append(s.Open, d.rel)
	}
	return s
}

// restore applies a saved session. The file may come with a cloned project, so
// paths that leave the project are ignored.
func (p *project) restore(s state.Session) {
	local := func(rel string) bool { return filepath.IsLocal(filepath.FromSlash(rel)) }

	for _, rel := range s.Expanded {
		if !local(rel) {
			continue
		}
		if info, err := os.Lstat(p.tree.full(rel)); err == nil && info.IsDir() {
			p.tree.reveal(rel)
			if n := p.tree.selection(); n.rel == rel {
				p.tree.expand(n)
			}
		}
	}
	for _, rel := range s.Open {
		if !local(rel) {
			continue
		}
		if info, err := os.Stat(p.tree.full(rel)); err == nil && info.Mode().IsRegular() {
			p.docs = append(p.docs, openDocument(p.app, rel, p.tree.full(rel)))
		}
	}
	p.tabs.Active = max(min(s.Active, len(p.docs)-1), 0)
	p.updateTabs()

	p.tree.build()
	p.tree.selected = 0
	if local(s.Selected) {
		p.tree.reveal(s.Selected)
	}
	p.tree.follow = true

	p.explorer.Hidden = s.HideExplorer
	p.gitPane.Hidden = s.HideGit
	p.hideBottom = s.HideAgents
	p.reopenAgents(s.Agents)
	p.arrange()
	for _, size := range []struct {
		pane  *ui.Pane
		saved int
	}{{p.explorer, s.ExplorerWidth}, {p.gitPane, s.GitWidth}, {p.agentsPane, s.AgentsHeight}, {p.terminalsPane, s.TerminalsHeight}} {
		if size.saved > 0 {
			size.pane.Size = max(size.saved, size.pane.Min)
		}
	}
}

// record adds an event to the activity log of the project. A log that cannot be
// written does not stop the work.
func (p *project) record(agentName, kind, detail string) {
	p.log.Add(activity.Event{Agent: agentName, Kind: kind, Detail: detail})
}

// agentFor finds the panel of the agent that has a name, other than one: an
// agent that is free is preferred.
func (p *project) agentFor(name string, except *agentPanel) *agentPanel {
	var found *agentPanel
	for _, g := range p.agents {
		if g == except || g.profile.Name != name {
			continue
		}
		if g.status != agentWorking {
			return g
		}
		if found == nil {
			found = g
		}
	}
	return found
}

// historyKept is how many conversations of a project are kept, besides those
// that are open.
const historyKept = 50

// reopenAgents opens again the panels of a session. They show their
// conversation, and the agent starts with the first message.
func (p *project) reopenAgents(refs []state.AgentRef) {
	for _, ref := range refs {
		profile, ok := p.app.config.Agents.Profile(ref.Profile)
		if !ok {
			continue
		}
		g := p.app.newAgentPanel(p, profile)
		if ref.Conversation != "" && history.ValidID(ref.Conversation) {
			// A conversation that cannot be read leaves an empty panel.
			if log, msgs, err := p.history.Resume(ref.Conversation); err == nil {
				g.log, g.saved = log, len(msgs)
				g.conv.Load(msgs)
			}
		}
		g.lazy, g.status = true, agentIdle
		p.agents = append(p.agents, g)
		p.panels = append(p.panels, g)
		p.lastAgent = g
	}
	inUse := map[string]bool{}
	for _, g := range p.agents {
		inUse[g.log.ID()] = true
	}
	p.history.Prune(historyKept, inUse)
}

// editorArea shows the tabs and the active file.
type editorArea struct {
	p *project
}

// Draw shows the tab strip above the file.
func (e *editorArea) Draw(c ui.Canvas) {
	w, h := c.Size()
	d := e.p.document()
	if d == nil {
		(&ui.Label{Text: i18n.T("project.open_a_file"), Secondary: true}).Draw(c)
		return
	}
	e.p.updateTabs()
	e.p.tabs.Draw(c.Sub(ui.Rect{W: w, H: 1}))
	c.Text(0, 1, strings.Repeat("─", w), c.Theme().Dim)

	d.widget().Draw(c.Sub(ui.Rect{Y: 2, W: w, H: max(h-2, 0)}))
}

// placeholder stands for a section that is not implemented yet. It can take
// the focus, so that it can be resized.
type placeholder struct {
	text string
}

// Draw shows the text.
func (p *placeholder) Draw(c ui.Canvas) {
	c.Interactive(p)
	(&ui.Label{Text: p.text, Secondary: true}).Draw(c)
}

// Handle uses no event.
func (p *placeholder) Handle(input.Event) bool {
	return false
}
