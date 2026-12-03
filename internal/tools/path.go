package tools

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/aptecstudio/apcode/internal/settings"
)

// resolveRoot gives the folder of a project, with links resolved.
func resolveRoot(root string) (string, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(abs)
}

// real resolves the links of a path that may not exist: the part that exists is
// resolved, and the rest is kept as it is.
func real(path string) (string, error) {
	path = filepath.Clean(path)
	rest := ""
	for {
		resolved, err := filepath.EvalSymlinks(path)
		if err == nil {
			return filepath.Join(resolved, rest), nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(path)
		if parent == path {
			return "", err
		}
		rest = filepath.Join(filepath.Base(path), rest)
		path = parent
	}
}

// inside reports whether a resolved path is the root or is under it.
func (s *Set) inside(abs string) (rel string, ok bool) {
	rel, err := filepath.Rel(s.root, abs)
	if err != nil || !filepath.IsLocal(rel) && rel != "." {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

// protected reports whether a path of the project is one that agents may not
// change: the data of git and of ApCode.
func protected(rel string) bool {
	first, _, _ := strings.Cut(rel, "/")
	return first == ".git" || first == ".apcode"
}

// location is a path that a tool may use.
type location struct {
	abs     string // Resolved.
	rel     string // Relative to the project, with forward slashes; empty outside.
	outside bool
}

// name is how the path is shown: relative inside the project, absolute outside.
func (l location) name() string {
	if l.outside {
		return l.abs
	}
	return l.rel
}

// resolve turns the path of a call into a location. A path outside the project
// is used only when the permissions, or the user, say so. A write never goes
// into the data of git and of ApCode.
func (s *Set) resolve(ctx context.Context, raw string, write bool) (location, error) {
	if strings.TrimSpace(raw) == "" {
		return location{}, errors.New("the path is empty")
	}
	if strings.ContainsRune(raw, 0) {
		return location{}, errors.New("the path is not valid")
	}
	path := filepath.FromSlash(raw)
	if !filepath.IsAbs(path) {
		path = filepath.Join(s.root, path)
	}
	abs, err := real(path)
	if err != nil {
		return location{}, err
	}
	rel, ok := s.inside(abs)
	if ok {
		if write && protected(rel) {
			return location{}, fmt.Errorf("%s is read only for agents", rel)
		}
		return location{abs: abs, rel: rel}, nil
	}

	dir := filepath.Dir(abs)
	err = s.check(ctx, s.cfg.Permissions.Outside, Request{
		Kind: OutsideProject, Detail: abs, Key: "outside:" + dir,
	})
	if err != nil {
		if errors.Is(err, ErrNotAllowed) {
			return location{}, errors.New("the path is outside the project")
		}
		return location{}, err
	}
	return location{abs: abs, outside: true}, nil
}

// readable checks the permission to read files.
func (s *Set) readable(ctx context.Context, l location) error {
	if s.cfg.Permissions.Read == settings.Allow {
		return nil
	}
	return s.check(ctx, s.cfg.Permissions.Read, Request{Kind: ReadFiles, Detail: l.name(), Key: "read"})
}
