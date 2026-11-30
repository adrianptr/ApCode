// Package app is the ApCode workspace: the main screen and its projects.
package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/aptecstudio/apcode/internal/git"
	"github.com/aptecstudio/apcode/internal/keymap"
	"github.com/aptecstudio/apcode/internal/state"
	"github.com/aptecstudio/apcode/internal/term"
	"github.com/aptecstudio/apcode/internal/theme"
	"github.com/aptecstudio/apcode/internal/ui"
	"github.com/aptecstudio/apcode/internal/version"
)

const (
	// refreshInterval is how often the disk is checked for changes made by
	// other programs.
	refreshInterval = 2 * time.Second

	gitTimeout = 10 * time.Second
)

// App is the running program.
type App struct {
	ui       *ui.UI
	store    state.Store
	projects []*project
	active   int
	bar      *projectBar
	hideBar  bool
	menu     *ui.MenuBar

	gitBusy bool
	pending sync.WaitGroup // The background work to finish before exiting.
	// inline makes background work run at once, for the tests.
	inline bool
}

// New returns an application with the given folders open as projects.
func New(store state.Store, paths []string) (*App, error) {
	a := &App{store: store}
	a.bar = &projectBar{app: a}
	a.ui = ui.New(&workspace{app: a})
	a.ui.OnFocus = a.refresh
	a.bind()
	a.menu = a.newMenu()
	a.ui.Menu = a.menu
	a.ui.Status = &ui.StatusBar{
		Commands: []keymap.Command{cmdHelp, cmdMenu, cmdQuit, cmdExplorer, cmdGit, cmdAgents, cmdOpenProject},
		Right:    a.statusRight,
	}

	var problems []error
	for _, path := range paths {
		if err := a.open(path); err != nil {
			var broken *sessionError
			if !errors.As(err, &broken) {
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
		ticker := time.NewTicker(refreshInterval)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				a.ui.Post(a.refresh)
			}
		}
	}()
	a.ui.Post(a.refresh)

	err := a.ui.Run()
	if errors.Is(err, term.ErrNotTerminal) {
		return err
	}
	a.pending.Wait()
	return errors.Join(err, a.saveSessions())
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
	session, err := a.store.Session(root)
	if err != nil {
		err = &sessionError{p.name, err}
	}
	p.restore(session)
	a.projects = append(a.projects, p)
	a.activate(len(a.projects) - 1)
	return err
}

// sessionError reports a session that could not be read.
type sessionError struct {
	project string
	err     error
}

func (e *sessionError) Error() string {
	return fmt.Sprintf("The session of %s was not restored: %v", e.project, e.err)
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
		return "", fmt.Errorf("%s is not a folder", path)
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

// closeProject saves and removes the active project.
func (a *App) closeProject() {
	p := a.current()
	if p == nil {
		return
	}
	if err := a.store.SaveSession(p.root, p.session()); err != nil {
		a.report(err)
		return
	}
	a.projects = slices.Delete(a.projects, a.active, a.active+1)
	a.activate(min(a.active, len(a.projects)-1))
}

func (a *App) saveSessions() error {
	var errs []error
	for _, p := range a.projects {
		errs = append(errs, a.store.SaveSession(p.root, p.session()))
	}
	return errors.Join(errs...)
}

// refresh reads again what other programs may have changed.
func (a *App) refresh() {
	if p := a.current(); p != nil {
		p.refresh()
		a.refreshGit()
	}
}

// refreshGit reads the state of the repository without blocking the screen.
func (a *App) refreshGit() {
	p := a.current()
	if p == nil || a.gitBusy {
		return
	}
	a.gitBusy = true
	root := p.root
	a.background(func() func() {
		ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
		defer cancel()
		// Without git, or outside a repository, there is nothing to show.
		status, _ := git.Status(ctx, root)
		return func() {
			a.gitBusy = false
			p.tree.setStatus(status)
		}
	})
}

// report shows an error to the user.
func (a *App) report(err error) {
	a.ui.Message("Error", err.Error())
}

func (a *App) statusRight() string {
	p := a.current()
	if p == nil {
		return ""
	}
	if d := p.document(); d != nil && a.ui.Focused() == ui.Handler(d) {
		return d.position()
	}
	return ""
}

// themeName returns the name of a theme as shown to the user.
func themeName(name string) string {
	if name == theme.Black {
		return "Black"
	}
	return "Blue"
}

func (a *App) about() {
	a.ui.Message("About", version.String()+"\n\nA multi-agent IDE with a text user interface.")
}
