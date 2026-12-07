// Package app is the ApCode workspace: the main screen and its projects.
package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/adrianptr/apcode/internal/bridge"
	"github.com/adrianptr/apcode/internal/git"
	"github.com/adrianptr/apcode/internal/i18n"
	"github.com/adrianptr/apcode/internal/keymap"
	"github.com/adrianptr/apcode/internal/settings"
	"github.com/adrianptr/apcode/internal/state"
	"github.com/adrianptr/apcode/internal/term"
	"github.com/adrianptr/apcode/internal/theme"
	"github.com/adrianptr/apcode/internal/ui"
)

// gitTimeout limits the commands that read the repository.
const gitTimeout = 10 * time.Second

// App is the running program.
type App struct {
	ui       *ui.UI
	store    state.Store
	projects []*project
	active   int
	bar      *projectBar
	hideBar  bool
	menu     *ui.MenuBar

	config settings.Global
	// settings is the window of the settings, while it is open.
	settings *settingsDialog
	// tickSeconds is how often the disk and the repository are read again, and
	// retick tells the timer that it changed.
	tickSeconds atomic.Int64
	retick      chan struct{}
	clipboard   clipboard
	asking      bool // Whether the question about unsaved changes is open.

	draftFailed bool // Whether writing a draft has failed.

	gitBusy    bool           // Whether the state is being read.
	gitAgain   bool           // Whether it must be read once more.
	gitWorking bool           // Whether a change is running.
	output     io.Writer      // Where git writes while it has the terminal.
	pending    sync.WaitGroup // The background work to finish before exiting.
	// inline makes background work run at once, for the tests.
	inline bool
	// server is what the programs of the agents talk to, once one started.
	server *bridge.Server
	// lookPath finds a program on the system. The tests replace it.
	lookPath func(string) (string, error)
	// quiet is how long the user must not have typed before a window opens by
	// itself.
	quiet time.Duration
	// queue holds what was posted to the interface in a test, with the lock.
	queue   []func()
	queueMu sync.Mutex
}

// New returns an application with the given folders open as projects.
func New(store state.Store, paths []string) (*App, error) {
	a := &App{store: store, output: os.Stdout, lookPath: exec.LookPath, quiet: quietTime}
	a.bar = &projectBar{app: a}
	a.ui = ui.New(&workspace{app: a})
	a.ui.OnFocus = a.refresh
	a.ui.OnBlur = func() {
		a.autoSave(0)
		a.syncDrafts(true)
	}
	a.clipboard.ui = a.ui
	config, configProblems, configErr := store.Config()
	a.config = config
	a.retick = make(chan struct{}, 1)
	a.tickSeconds.Store(int64(config.Git.RefreshSeconds))
	a.ui.SetTheme(config.Appearance.Theme)
	a.hideBar = !config.Appearance.ProjectBar
	a.bind()
	keyProblems := a.applyKeys()
	a.menu = a.newMenu()
	a.ui.Menu = a.menu
	a.ui.Status = &ui.StatusBar{
		Commands: []keymap.Command{cmdHelp, cmdMenu, cmdQuit, cmdExplorer, cmdGit, cmdAgents, cmdOpenProject},
		Right:    a.statusRight,
		Detail:   a.statusDetail,
	}

	var problems []error
	if configErr != nil {
		problems = append(problems, fmt.Errorf("%s: %w", i18n.T("app.settings_not_read"), configErr))
	}
	if len(configProblems) > 0 {
		problems = append(problems, &problemsError{problems: configProblems})
	}
	if len(keyProblems) > 0 {
		problems = append(problems, &problemsError{problems: keyProblems})
	}
	for _, path := range paths {
		if err := a.open(path); err != nil {
			var broken *sessionError
			var soft *problemsError
			if !errors.As(err, &broken) && !errors.As(err, &soft) {
				return nil, err
			}
			problems = append(problems, err)
		}
	}
	if len(a.projects) > 0 {
		a.activate(0)
	}
	if err := errors.Join(problems...); err != nil {
		a.report(err)
	}
	return a, nil
}

// Run shows the workspace until the user quits, then saves the sessions.
func (a *App) Run() error {
	done := make(chan struct{})
	defer close(done)
	go func() {
		every := func() time.Duration { return time.Duration(max(a.tickSeconds.Load(), 1)) * time.Second }
		ticker := time.NewTicker(every())
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-a.retick:
				ticker.Reset(every())
			case <-ticker.C:
				a.ui.Post(a.tick)
			}
		}
	}()
	a.ui.Post(a.refresh)

	err := a.ui.Run()
	if errors.Is(err, term.ErrNotTerminal) {
		return err
	}
	a.pending.Wait()
	// The agents and the terminals end with the program, after their names are
	// kept for the sessions.
	defer a.shutdown()
	// When the program is asked to terminate there is no time to ask, but
	// automatic saving still applies.
	a.autoSave(0)
	// What is still unsaved is offered again next time.
	a.syncDrafts(true)
	return errors.Join(err, a.saveSessions())
}

// shutdown stops the programs of every panel, and the server of the agents.
func (a *App) shutdown() {
	for _, p := range a.projects {
		p.stopPanels()
	}
	if a.server != nil {
		a.server.Close()
		a.server = nil
	}
}

// background runs work in another goroutine, then runs the function that it
// returns in the goroutine of the interface.
func (a *App) background(work func() func()) {
	if a.inline {
		work()()
		return
	}
	a.pending.Add(1)
	go func() {
		then := work()
		a.pending.Done()
		a.ui.Post(then)
	}()
}

// current returns the active project, or nil when none is open.
func (a *App) current() *project {
	if a.active < 0 || a.active >= len(a.projects) {
		return nil
	}
	return a.projects[a.active]
}

// open adds the folder at path to the projects and makes it active. A
// *sessionError means that the project is open without its saved session.
func (a *App) open(path string) error {
	root, err := resolve(path)
	if err != nil {
		return err
	}
	if i := slices.IndexFunc(a.projects, func(p *project) bool { return p.root == root }); i >= 0 {
		a.activate(i)
		return nil
	}

	p := newProject(a, root)
	var soft []error
	var configErr error
	p.config, soft, configErr = a.store.ProjectConfig(root)
	if configErr != nil {
		soft = append(soft, fmt.Errorf("%s: %w", p.name, configErr))
	}
	session, err := a.store.Session(root)
	if err != nil {
		err = &sessionError{p.name, err}
	}
	if len(soft) > 0 {
		err = errors.Join(err, &problemsError{p.name, soft})
	}
	p.restore(session)
	a.projects = append(a.projects, p)
	a.activate(len(a.projects) - 1)
	a.offerDrafts(p)
	return err
}

// problemsError reports settings of a project that are not valid, which are
// replaced by the usual ones.
type problemsError struct {
	project  string
	problems []error
}

func (e *problemsError) Error() string {
	lines := make([]string, len(e.problems))
	for i, p := range e.problems {
		lines[i] = p.Error()
	}
	header := i18n.T("app.settings_problems")
	if e.project != "" {
		header = i18n.T("app.project_settings_problems", e.project)
	}
	return header + "\n" + strings.Join(lines, "\n")
}

// sessionError reports a session that could not be read.
type sessionError struct {
	project string
	err     error
}

func (e *sessionError) Error() string {
	return i18n.T("app.session_not_restored", e.project, e.err)
}

// resolve turns what the user wrote into the absolute path of a folder.
func resolve(path string) (string, error) {
	if path == "~" || strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		path = home + path[1:]
	}
	root, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(root)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", errors.New(i18n.T("app.not_a_folder", path))
	}
	return root, nil
}

// activate shows the project at index i.
func (a *App) activate(i int) {
	if len(a.projects) == 0 {
		a.active = 0
		a.updateMenu()
		return
	}
	n := len(a.projects)
	a.active = (i%n + n) % n
	p := a.current()
	a.ui.Focus(p.tree)
	a.updateMenu()
	p.refresh()
	a.refreshGit()
}

// closeProject saves the session of the active project and removes it, after
// asking about unsaved changes.
func (a *App) closeProject() {
	if p := a.current(); p != nil {
		a.confirmClose(p.docs, func() { a.removeProject(p) })
	}
}

func (a *App) removeProject(p *project) {
	i := slices.Index(a.projects, p)
	if i < 0 {
		return
	}
	if err := a.store.SaveSession(p.root, p.session()); err != nil {
		a.report(err)
		return
	}
	p.stopPanels()
	a.projects = slices.Delete(a.projects, i, i+1)
	a.activate(min(i, len(a.projects)-1))
}

func (a *App) saveSessions() error {
	var errs []error
	for _, p := range a.projects {
		errs = append(errs, a.store.SaveSession(p.root, p.session()))
	}
	return errors.Join(errs...)
}

// tick runs the periodic work.
func (a *App) tick() {
	a.refresh()
	a.autoSave(autoSaveDelay)
	a.syncDrafts(false)
}

// updateTabs marks the modified files in the tabs.
func (a *App) updateTabs() {
	if p := a.current(); p != nil {
		p.updateTabs()
	}
}

// clipboard keeps the copied text, and offers it to the system through the
// terminal.
type clipboard struct {
	ui   *ui.UI
	text string
}

// Get returns the text copied inside ApCode.
func (c *clipboard) Get() string {
	return c.text
}

// Set stores a copied text.
func (c *clipboard) Set(text string) {
	c.text = text
	c.ui.SetClipboard(text)
}

// refresh reads again what other programs may have changed.
func (a *App) refresh() {
	if p := a.current(); p != nil {
		p.refresh()
		a.refreshGit()
	}
}

// refreshGit reads the state of the repository, and the differences shown,
// without blocking the screen.
func (a *App) refreshGit() {
	p := a.current()
	switch {
	case p == nil:
		return
	case a.gitBusy:
		a.gitAgain = true
		return
	}
	a.gitBusy = true
	root, history := p.root, a.config.Git.History
	var diffs []*diffSpec
	for _, d := range p.docs {
		// A commit never changes.
		if d.diff != nil && d.diff.commit == "" {
			diffs = append(diffs, d.diff)
		}
	}

	a.background(func() func() {
		ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
		defer cancel()
		// Without git, or outside a repository, the panel says why.
		info, err := git.ReadHistory(ctx, root, history)
		texts := make(map[string]string, len(diffs))
		if info != nil {
			for _, spec := range diffs {
				texts[spec.key()] = spec.read(ctx, info.Root)
			}
		}
		return func() {
			a.gitBusy = false
			p.git.set(info, err)
			var status map[string]byte
			if info != nil {
				status = info.Status()
			}
			p.tree.setStatus(status)
			for _, d := range p.docs {
				if text, ok := texts[d.rel]; ok {
					d.showDiff(text)
				}
			}
			if a.gitAgain {
				a.gitAgain = false
				a.refreshGit()
			}
		}
	})
}

// report shows an error to the user. A long one can be scrolled.
func (a *App) report(err error) {
	const textWidth, rows = 60, 12
	lines := ui.Wrap(err.Error(), textWidth)
	if len(lines) <= rows {
		a.ui.Message(i18n.T("error.title"), err.Error())
		return
	}
	d := &ui.Dialog{Title: i18n.T("error.title"), Width: textWidth + 12, Height: rows + 6,
		Body: &ui.Frame{Body: &ui.List{Items: lines}}}
	d.Buttons = []*ui.Button{{Label: i18n.T("button.ok"), OnPress: d.Close}}
	a.ui.Open(d)
}

// statusDetail shows in full what the git panel may cut.
func (a *App) statusDetail() string {
	if p := a.current(); p != nil {
		return p.git.detail(a.ui.Focused())
	}
	return ""
}

func (a *App) statusRight() string {
	p := a.current()
	if p == nil {
		return ""
	}
	if d := p.document(); d != nil && (a.ui.Focused() == d.handler() || d.conflict) {
		return d.status()
	}
	return ""
}

// themeName returns the name of a theme as shown to the user.
func themeName(name string) string {
	if name == theme.Black {
		return i18n.T("theme.black")
	}
	return i18n.T("theme.blue")
}
