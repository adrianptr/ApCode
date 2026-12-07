package settings

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/adrianptr/apcode/internal/cli"
	"github.com/adrianptr/apcode/internal/i18n"
	"github.com/adrianptr/apcode/internal/theme"
)

// The limits of the values.
const (
	MaxName    = 40
	MaxCommand = 500
)

// A check goes over the settings. With fix, it replaces what is not valid by
// the usual value. Each problem is described by its path in the file.
type check struct {
	fix      bool
	problems []error
}

func (c *check) add(message string) {
	c.problems = append(c.problems, errors.New(message))
}

// number checks that a number is in a range.
func (c *check) number(path string, v *int, min, max, usual int) {
	if *v >= min && *v <= max {
		return
	}
	c.add(i18n.T("settings.error.range", path, min, max))
	if c.fix {
		*v = usual
	}
}

// choice checks that a text is one of the allowed ones.
func (c *check) choice(path string, v *string, allowed []string, usual string) {
	for _, a := range allowed {
		if *v == a {
			return
		}
	}
	c.add(i18n.T("settings.error.choice", path, strings.Join(allowed, ", ")))
	if c.fix {
		*v = usual
	}
}

// length checks that a text is not too long.
func (c *check) length(path, v string, max int) bool {
	if len([]rune(v)) <= max {
		return true
	}
	c.add(i18n.T("settings.error.long", path, max))
	return false
}

func (c *check) editor(e *Editor, path string) {
	c.choice(path+".indent", &e.Indent, []string{IndentAuto, IndentTabs, IndentSpaces}, IndentAuto)
	c.number(path+".indent_width", &e.IndentWidth, 1, 16, 4)
	c.number(path+".tab_width", &e.TabWidth, 1, 16, 4)
}

// command checks a command of the user. It reports whether it can be used.
func (c *check) command(a Command, path string) bool {
	switch {
	case strings.TrimSpace(a.Name) == "":
		c.add(i18n.T("settings.error.required", path+".name"))
		return false
	case !c.length(path+".name", a.Name, MaxName):
		return false
	case strings.TrimSpace(a.Command) == "":
		c.add(i18n.T("settings.error.required", path+".command"))
		return false
	case !c.length(path+".command", a.Command, MaxCommand):
		return false
	case strings.ContainsAny(a.Name+a.Command, "\x00\r\n"):
		c.add(i18n.T("settings.error.shell", path))
		return false
	}
	return true
}

// Validate reports what is not valid, without changing anything.
func (g Global) Validate() []error {
	c := check{}
	c.global(&g)
	return c.problems
}

// Normalize replaces what is not valid by the usual values, and drops the
// profiles that cannot be used, and returns a description of each problem.
func (g *Global) Normalize() []error {
	c := check{fix: true}
	c.global(g)
	return c.problems
}

func (c *check) global(g *Global) {
	if g.Language != "" && !regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$`).MatchString(g.Language) {
		c.add(i18n.T("settings.error.language", "language"))
		if c.fix {
			g.Language = ""
		}
	}
	c.choice("appearance.theme", &g.Appearance.Theme, []string{theme.Blue, theme.Black}, theme.Black)
	c.editor(&g.Editor, "editor")
	c.number("git.refresh_seconds", &g.Git.RefreshSeconds, 1, 3600, 2)
	c.number("git.history", &g.Git.History, 1, 1000, 50)
	c.choice("git.diverged", &g.Git.Diverged, []string{PullAsk, PullMerge, PullRebase}, PullAsk)

	c.number("terminal.scrollback", &g.Terminal.Scrollback, 0, 100000, 5000)
	c.choice("terminal.start_in", &g.Terminal.StartIn, []string{StartProject, StartHome}, StartProject)
	tooLong := !c.length("terminal.shell", g.Terminal.Shell, MaxCommand)
	broken := strings.ContainsAny(g.Terminal.Shell, "\x00\r\n")
	if broken {
		c.add(i18n.T("settings.error.shell", "terminal.shell"))
	}
	if (tooLong || broken) && c.fix {
		g.Terminal.Shell = ""
	}

	// The known agents keep their names.
	names := make(map[string]bool)
	for _, t := range cli.Known {
		names[t.Name] = true
	}
	var kept []Command
	for i, a := range g.Agents.Commands {
		path := fmt.Sprintf("agents.commands[%d]", i)
		ok := c.command(a, path)
		if ok && names[a.Name] {
			c.add(i18n.T("settings.error.duplicate", path+".name", a.Name))
			ok = false
		}
		if ok {
			names[a.Name] = true
			kept = append(kept, a)
		}
	}
	if c.fix {
		g.Agents.Commands = kept
	}
}

// Validate reports what is not valid in the settings of a project.
func (p Project) Validate() []error {
	c := check{}
	c.project(&p)
	return c.problems
}

// Normalize drops the options of a project that are not valid.
func (p *Project) Normalize() []error {
	c := check{fix: true}
	c.project(p)
	return c.problems
}

func (c *check) project(p *Project) {
	e := p.Editor
	if e.Indent != nil {
		c.choice("editor.indent", e.Indent, []string{IndentAuto, IndentTabs, IndentSpaces}, IndentAuto)
	}
	if e.IndentWidth != nil {
		c.number("editor.indent_width", e.IndentWidth, 1, 16, 4)
	}
	if e.TabWidth != nil {
		c.number("editor.tab_width", e.TabWidth, 1, 16, 4)
	}
}
