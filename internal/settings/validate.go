package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/aptecstudio/apcode/internal/i18n"
	"github.com/aptecstudio/apcode/internal/theme"
)

// The limits of the values.
const (
	MaxName         = 40
	MaxModel        = 100
	MaxEndpoint     = 500
	MaxCommand      = 500
	MaxEnvName      = 64
	MaxSystemPrompt = 20000
)

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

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

func (c *check) profile(p *Profile, path string) (ok bool) {
	ok = true
	fail := func() { ok = false }
	switch {
	case strings.TrimSpace(p.Name) == "":
		c.add(i18n.T("settings.error.required", path+".name"))
		fail()
	case !c.length(path+".name", p.Name, MaxName):
		fail()
	}
	switch p.Backend {
	case BackendHTTP:
		c.choice(path+".protocol", &p.Protocol, []string{ProtocolAnthropic, ProtocolOpenAI}, ProtocolOpenAI)
		if strings.TrimSpace(p.Model) == "" {
			c.add(i18n.T("settings.error.required", path+".model"))
			fail()
		}
		u, err := url.Parse(p.Endpoint)
		switch {
		case p.Endpoint == "":
			// The official address of the protocol.
		case err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "":
			c.add(i18n.T("settings.error.url", path+".endpoint"))
			fail()
		case !c.length(path+".endpoint", p.Endpoint, MaxEndpoint):
			fail()
		}
		// A key in the address would be kept in the settings.
		if u != nil && (u.User != nil || strings.Contains(strings.ToLower(u.RawQuery), "key=")) {
			c.add(i18n.T("settings.error.secret", path+".endpoint"))
			fail()
		}
	case BackendProcess:
		if strings.TrimSpace(p.Command) == "" {
			c.add(i18n.T("settings.error.required", path+".command"))
			fail()
		} else if !c.length(path+".command", p.Command, MaxCommand) {
			fail()
		}
	default:
		c.add(i18n.T("settings.error.choice", path+".backend", BackendHTTP+", "+BackendProcess))
		fail()
	}
	if !c.length(path+".model", p.Model, MaxModel) {
		fail()
	}
	if p.CredentialsEnv != "" && (!envName.MatchString(p.CredentialsEnv) || len(p.CredentialsEnv) > MaxEnvName) {
		c.add(i18n.T("settings.error.env", path+".credentials_env"))
		fail()
	}
	if !c.length(path+".system_prompt", p.SystemPrompt, MaxSystemPrompt) {
		fail()
	}
	for _, f := range []struct {
		name string
		v    *string
	}{
		{"read", &p.Permissions.Read}, {"write", &p.Permissions.Write},
		{"run", &p.Permissions.Run}, {"network", &p.Permissions.Network},
		{"outside", &p.Permissions.Outside},
	} {
		c.choice(path+".permissions."+f.name, f.v, []string{Deny, Ask, Allow}, Ask)
	}
	c.choice(path+".on_limit", &p.OnLimit, []string{LimitStop, LimitWait}, LimitStop)
	c.number(path+".limits.max_tokens", &p.Limits.MaxTokens, 0, 10_000_000, 0)
	c.number(path+".limits.timeout_seconds", &p.Limits.TimeoutSeconds, 0, 86400, 0)
	c.number(path+".limits.max_steps", &p.Limits.MaxSteps, 0, 10000, 0)
	return ok
}

// ValidateProfile reports what is not valid in one profile. It does not look
// for another profile of the same name.
func ValidateProfile(p Profile) []error {
	c := check{}
	c.profile(&p, "profile")
	return c.problems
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
	c.choice("appearance.theme", &g.Appearance.Theme, []string{theme.Blue, theme.Black}, theme.Blue)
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

	names := make(map[string]bool)
	var kept []Profile
	for i, p := range g.Agents.Profiles {
		path := fmt.Sprintf("agents.profiles[%d]", i)
		ok := c.profile(&p, path)
		if ok && names[p.Name] {
			c.add(i18n.T("settings.error.duplicate", path+".name", p.Name))
			ok = false
		}
		if ok {
			names[p.Name] = true
		}
		if ok || !c.fix {
			kept = append(kept, p)
		}
	}
	if c.fix {
		g.Agents.Profiles = kept
	}
	if g.Agents.Default != "" && !names[g.Agents.Default] {
		c.add(i18n.T("settings.error.default_profile", "agents.default", g.Agents.Default))
		if c.fix {
			g.Agents.Default = ""
		}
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

// secretKeys are names that a setting of a profile must not have, because
// they would hold a key or a password.
var secretKeys = []string{"api_key", "apikey", "key", "token", "secret", "password", "authorization", "credentials"}

// secretProblems looks in the raw agents of a file for names that suggest that
// a secret was written there. They are not read, and they are not written back.
func secretProblems(raw json.RawMessage) []error {
	var agents struct {
		Profiles []map[string]json.RawMessage `json:"profiles"`
	}
	if json.Unmarshal(raw, &agents) != nil {
		return nil
	}
	var problems []error
	for i, p := range agents.Profiles {
		for name := range p {
			for _, secret := range secretKeys {
				if strings.EqualFold(name, secret) {
					path := fmt.Sprintf("agents.profiles[%d].%s", i, name)
					problems = append(problems, errors.New(i18n.T("settings.error.secret", path)))
				}
			}
		}
	}
	return problems
}
