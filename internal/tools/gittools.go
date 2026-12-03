package tools

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/aptecstudio/apcode/internal/git"
)

// maxGitText is the most that the git tools return.
const maxGitText = 64 << 10

var gitStatusTool = tool{
	spec: Spec{
		Name:        "git_status",
		Description: "Show the branch and the changed files of the git repository of the project.",
		Schema:      schema(`{}`),
	},
	run: func(s *Set, c *call) (string, error) {
		c.title = "git status"
		info, err := git.Read(c.ctx, s.root)
		if err != nil {
			return "", err
		}
		var b strings.Builder
		fmt.Fprintf(&b, "branch: %s", orDash(info.Branch))
		if info.Upstream != "" {
			fmt.Fprintf(&b, " (upstream %s, ahead %d, behind %d)", info.Upstream, info.Ahead, info.Behind)
		}
		b.WriteByte('\n')
		if info.Operation != "" {
			fmt.Fprintf(&b, "operation in progress: %s\n", info.Operation)
		}
		if len(info.Entries) == 0 {
			b.WriteString("no changes")
		}
		for _, e := range info.Entries {
			code := fmt.Sprintf("%c%c", orSpace(e.Staged), orSpace(e.Worktree))
			if e.Worktree == git.Untracked {
				code = "??"
			}
			fmt.Fprintf(&b, "%s %s\n", code, e.Path)
		}
		c.text = fmt.Sprintf("%d changed", len(info.Entries))
		return strings.TrimRight(b.String(), "\n"), nil
	},
}

func orDash(s string) string {
	if s == "" {
		return "(none)"
	}
	return s
}

func orSpace(b byte) byte {
	if b == 0 {
		return ' '
	}
	return b
}

var gitDiffTool = tool{
	spec: Spec{
		Name:        "git_diff",
		Description: "Show the differences of the changed files of the project, or of one file. Staged shows what is ready to commit.",
		Schema: schema(`{
			"path": {"type": "string", "description": "One file. The default is every changed file."},
			"staged": {"type": "boolean"}
		}`),
	},
	run: func(s *Set, c *call) (string, error) {
		var a struct {
			Path   string `json:"path"`
			Staged bool   `json:"staged"`
		}
		if err := c.decode(&a); err != nil {
			return "", err
		}
		c.title = "git diff"
		info, err := git.Read(c.ctx, s.root)
		if err != nil {
			return "", err
		}
		entries := info.Entries
		if a.Path != "" {
			loc, err := s.resolve(c.ctx, a.Path, false)
			if err != nil {
				return "", err
			}
			if loc.outside {
				return "", errors.New("the path is outside the project")
			}
			rel, err := filepath.Rel(info.Root, loc.abs)
			if err != nil {
				return "", err
			}
			rel = filepath.ToSlash(rel)
			c.title = "git diff " + loc.rel
			entries = nil
			for _, e := range info.Entries {
				if e.Path == rel {
					entries = append(entries, e)
				}
			}
		}
		var b strings.Builder
		for _, e := range entries {
			if a.Staged && e.Staged == 0 || !a.Staged && e.Worktree == 0 {
				continue
			}
			text, err := git.Diff(c.ctx, info.Root, e, a.Staged)
			if err != nil {
				return "", err
			}
			b.WriteString(text)
			if b.Len() > maxGitText {
				b.Reset()
				return "", errors.New("the differences are too large: ask for one file")
			}
		}
		if b.Len() == 0 {
			return "no differences", nil
		}
		c.text = fmt.Sprintf("%d lines", strings.Count(b.String(), "\n"))
		return b.String(), nil
	},
}

var gitLogTool = tool{
	spec: Spec{
		Name:        "git_log",
		Description: "Show the latest commits of the repository, or the commits that changed one file.",
		Schema:      schema(`{"path": {"type": "string", "description": "One file. The default is the whole repository."}}`),
	},
	run: func(s *Set, c *call) (string, error) {
		var a struct{ Path string }
		if err := c.decode(&a); err != nil {
			return "", err
		}
		c.title = "git log"
		info, err := git.Read(c.ctx, s.root)
		if err != nil {
			return "", err
		}
		if a.Path == "" {
			var b strings.Builder
			for _, commit := range info.Log {
				fmt.Fprintf(&b, "%s  %s\n", commit.Hash, commit.Summary)
			}
			if b.Len() == 0 {
				return "no commits", nil
			}
			return strings.TrimRight(b.String(), "\n"), nil
		}
		loc, err := s.resolve(c.ctx, a.Path, false)
		if err != nil {
			return "", err
		}
		if loc.outside {
			return "", errors.New("the path is outside the project")
		}
		rel, err := filepath.Rel(info.Root, loc.abs)
		if err != nil {
			return "", err
		}
		text, err := git.History(c.ctx, info.Root, filepath.ToSlash(rel))
		if err != nil {
			return "", err
		}
		if len(text) > maxGitText {
			text = text[:maxGitText]
		}
		return strings.TrimRight(text, "\n"), nil
	},
}
