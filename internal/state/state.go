// Package state stores what ApCode remembers between runs: the settings of a
// project and its session.
package state

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/aptecstudio/apcode/internal/i18n"
	"github.com/aptecstudio/apcode/internal/settings"
)

// projectDir is the folder of ApCode inside a project.
const projectDir = ".apcode"

func (s Store) configPath() string {
	return filepath.Join(s.Dir, "config.json")
}

// Config returns the settings of the user, or the usual ones when there is no
// file. What is not valid is replaced by the usual values, and each problem is
// returned, for the program to report.
func (s Store) Config() (settings.Global, []error, error) {
	data, err := read(s.configPath())
	if err != nil {
		return settings.Defaults(), nil, err
	}
	g, problems := settings.Parse(data)
	return g, problems, nil
}

// SaveConfig writes the settings of the user. Settings that are not valid are
// refused.
func (s Store) SaveConfig(g settings.Global) error {
	if problems := g.Validate(); len(problems) > 0 {
		return errors.Join(problems...)
	}
	return save(s.configPath(), g)
}

// Session is the state of a project to restore when it is opened again. Paths
// are relative to the root of the project, with forward slashes.
type Session struct {
	Expanded []string `json:"expanded,omitempty"`
	Open     []string `json:"open,omitempty"`
	Active   int      `json:"active"`
	Selected string   `json:"selected,omitempty"`

	HideExplorer bool `json:"hide_explorer,omitempty"`
	HideGit      bool `json:"hide_git,omitempty"`
	HideAgents   bool `json:"hide_agents,omitempty"`

	// Agents are the panels of the agents that were open, to open again.
	Agents []AgentRef `json:"agents,omitempty"`

	ExplorerWidth   int `json:"explorer_width,omitempty"`
	GitWidth        int `json:"git_width,omitempty"`
	AgentsHeight    int `json:"agents_height,omitempty"`
	TerminalsHeight int `json:"terminals_height,omitempty"`
}

// AgentRef names an agent panel of a session: its profile, and the
// conversation that it holds, which is empty while it has no message.
type AgentRef struct {
	Profile      string `json:"profile"`
	Conversation string `json:"conversation,omitempty"`
}

// Store reads and writes the state. Dir is the configuration folder of ApCode
// for the user.
type Store struct {
	Dir string
}

// Default returns the store in the configuration folder of the user.
func Default() (Store, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return Store{}, err
	}
	return Store{Dir: filepath.Join(dir, "apcode")}, nil
}

// Trash returns the folder that receives deleted files.
func (s Store) Trash() string {
	return filepath.Join(s.Dir, "trash")
}

// userSession returns the session file of a project in the folder of the
// user. The name comes from the path of the project.
func (s Store) userSession(root string) string {
	sum := sha256.Sum256([]byte(root))
	return filepath.Join(s.Dir, "sessions", fmt.Sprintf("%x.json", sum[:12]))
}

// projectFile returns a file of the project folder of ApCode. It refuses a
// folder that is a link, so that a cloned repository cannot make ApCode write
// somewhere else.
func projectFile(root, name string) (string, error) {
	dir := filepath.Join(root, projectDir)
	info, err := os.Lstat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return "", err
	case !info.IsDir():
		return "", errors.New(i18n.T("app.not_a_folder", dir))
	}
	return filepath.Join(dir, name), nil
}

// ProjectConfig returns the settings of a project. A project with no settings
// has the zero value. What is not valid is dropped, and each problem is
// returned, for the program to report.
func (s Store) ProjectConfig(root string) (settings.Project, []error, error) {
	path, err := projectFile(root, "config.json")
	if err != nil {
		return settings.Project{}, nil, err
	}
	data, err := read(path)
	if err != nil {
		return settings.Project{}, nil, err
	}
	p, problems := settings.ParseProject(data)
	return p, problems, nil
}

// SaveProjectConfig writes the settings of a project. When the session leaves
// the project folder, its file there is removed.
func (s Store) SaveProjectConfig(root string, c settings.Project) error {
	if problems := c.Validate(); len(problems) > 0 {
		return errors.Join(problems...)
	}
	config, err := projectFile(root, "config.json")
	if err != nil {
		return err
	}
	if err := save(config, c); err != nil {
		return err
	}
	if !c.SessionInProject {
		session, err := projectFile(root, "session.json")
		if err != nil {
			return err
		}
		if err := os.Remove(session); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

func (s Store) sessionPath(root string) (string, error) {
	c, _, err := s.ProjectConfig(root)
	if err != nil {
		return "", err
	}
	if c.SessionInProject {
		return projectFile(root, "session.json")
	}
	return s.userSession(root), nil
}

// Session returns the saved session of a project, or the zero value.
func (s Store) Session(root string) (Session, error) {
	var session Session
	path, err := s.sessionPath(root)
	if err != nil {
		return session, err
	}
	return session, load(path, &session)
}

// SaveSession writes the session of a project where its settings say.
func (s Store) SaveSession(root string, session Session) error {
	path, err := s.sessionPath(root)
	if err != nil {
		return err
	}
	return save(path, session)
}

// read returns the content of a file, or nothing when there is none.
func read(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return data, err
}

// load reads a JSON file into v, which is left unchanged when there is none.
func load(path string, v any) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// save writes v as JSON, replacing the file in one step.
func save(path string, v any) (err error) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			os.Remove(f.Name())
		}
	}()
	_, err = f.Write(append(data, '\n'))
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
