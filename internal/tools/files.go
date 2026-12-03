package tools

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/aptecstudio/apcode/internal/settings"
	"github.com/aptecstudio/apcode/internal/textfile"
)

// The limits of what a tool returns, so that a call cannot fill the context of
// a model.
const (
	maxReadBytes   = 256 << 10
	defaultLines   = 2000
	maxListed      = 500
	maxMatches     = 100
	maxSearchFile  = 2 << 20
	maxMatchLength = 300
)

var readFileTool = tool{
	spec: Spec{
		Name:        "read_file",
		Description: "Read a text file of the project. Returns its lines, numbered. Use offset and limit to read a part of a long file.",
		Schema: schema(`{
			"path": {"type": "string", "description": "The path of the file, relative to the project."},
			"offset": {"type": "integer", "description": "The first line to read, starting at 1."},
			"limit": {"type": "integer", "description": "The most lines to read."}
		}`, "path"),
	},
	run: func(s *Set, c *call) (string, error) {
		var a struct {
			Path          string
			Offset, Limit int
		}
		if err := c.decode(&a); err != nil {
			return "", err
		}
		loc, err := s.resolve(c.ctx, a.Path, false)
		if err != nil {
			return "", err
		}
		c.title = "read " + loc.name()
		if err := s.readable(c.ctx, loc); err != nil {
			return "", err
		}
		text, _, stamp, err := textfile.Read(loc.abs)
		if err != nil {
			return "", err
		}
		s.note(loc.abs, stamp)
		lines := splitLines(text)
		first := max(a.Offset, 1) - 1
		if first > len(lines) {
			return "", fmt.Errorf("the file has %d lines", len(lines))
		}
		limit := defaultLines
		if a.Limit > 0 {
			limit = min(a.Limit, defaultLines)
		}
		last := min(first+limit, len(lines))

		var b strings.Builder
		shown := first
		for ; shown < last && b.Len() < maxReadBytes; shown++ {
			fmt.Fprintf(&b, "%d\t%s\n", shown+1, lines[shown])
		}
		if shown < len(lines) {
			fmt.Fprintf(&b, "[%d more lines, from line %d]\n", len(lines)-shown, shown+1)
		}
		c.text = fmt.Sprintf("%d lines", shown-first)
		return b.String(), nil
	},
}

var listDirTool = tool{
	spec: Spec{
		Name:        "list_dir",
		Description: "List the files and folders of a folder of the project. The names of folders end with a slash.",
		Schema:      schema(`{"path": {"type": "string", "description": "The folder, relative to the project. Use . for the project."}}`),
	},
	run: func(s *Set, c *call) (string, error) {
		var a struct{ Path string }
		if err := c.decode(&a); err != nil {
			return "", err
		}
		if a.Path == "" {
			a.Path = "."
		}
		loc, err := s.resolve(c.ctx, a.Path, false)
		if err != nil {
			return "", err
		}
		c.title = "list " + loc.name()
		if err := s.readable(c.ctx, loc); err != nil {
			return "", err
		}
		entries, err := os.ReadDir(loc.abs)
		if err != nil {
			return "", err
		}
		var names []string
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() {
				name += "/"
			}
			names = append(names, name)
		}
		sort.Strings(names)
		more := len(names) - maxListed
		names = names[:min(len(names), maxListed)]
		out := strings.Join(names, "\n")
		if more > 0 {
			out += fmt.Sprintf("\n[%d more entries]", more)
		}
		c.text = fmt.Sprintf("%d entries", len(names))
		return out, nil
	},
}

// skipped are the folders that a search does not enter.
var skipped = []string{".git", "node_modules"}

var searchTool = tool{
	spec: Spec{
		Name:        "search",
		Description: "Search the text files of the project for a text or a regular expression. Returns the matching lines as path:line:text.",
		Schema: schema(`{
			"pattern": {"type": "string", "description": "The text to find."},
			"regex": {"type": "boolean", "description": "Read the pattern as a regular expression."},
			"ignore_case": {"type": "boolean"},
			"path": {"type": "string", "description": "A file or folder to search in. The default is the project."},
			"glob": {"type": "string", "description": "Only the files whose name matches, such as *.go."}
		}`, "pattern"),
	},
	run: func(s *Set, c *call) (string, error) {
		var a struct {
			Pattern    string
			Regex      bool
			IgnoreCase bool `json:"ignore_case"`
			Path, Glob string
		}
		if err := c.decode(&a); err != nil {
			return "", err
		}
		if a.Pattern == "" {
			return "", errors.New("the pattern is empty")
		}
		expr := a.Pattern
		if !a.Regex {
			expr = regexp.QuoteMeta(expr)
		}
		if a.IgnoreCase {
			expr = "(?i)" + expr
		}
		re, err := regexp.Compile(expr)
		if err != nil {
			return "", fmt.Errorf("the pattern is not valid: %v", err)
		}
		if a.Glob != "" {
			if _, err := filepath.Match(a.Glob, "x"); err != nil {
				return "", fmt.Errorf("the glob is not valid: %v", err)
			}
		}
		if a.Path == "" {
			a.Path = "."
		}
		loc, err := s.resolve(c.ctx, a.Path, false)
		if err != nil {
			return "", err
		}
		c.title = "search " + a.Pattern
		if err := s.readable(c.ctx, loc); err != nil {
			return "", err
		}

		var out []string
		full := false
		visit := func(path string, d fs.DirEntry, err error) error {
			if err := c.ctx.Err(); err != nil {
				return err
			}
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if path != loc.abs && slices.Contains(skipped, d.Name()) {
					return filepath.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() {
				return nil
			}
			if a.Glob != "" {
				if ok, _ := filepath.Match(a.Glob, d.Name()); !ok {
					return nil
				}
			}
			shown := path
			if rel, err := filepath.Rel(loc.abs, path); err == nil && loc.abs != path {
				shown = filepath.Join(loc.name(), rel)
			} else if loc.abs == path {
				shown = loc.name()
			}
			if searchFile(path, filepath.ToSlash(shown), re, &out) {
				full = true
				return filepath.SkipAll
			}
			return nil
		}
		if err := filepath.WalkDir(loc.abs, visit); err != nil {
			return "", err
		}
		c.text = fmt.Sprintf("%d matches", len(out))
		if len(out) == 0 {
			return "no matches", nil
		}
		result := strings.Join(out, "\n")
		if full {
			result += fmt.Sprintf("\n[stopped at %d matches]", maxMatches)
		}
		return result, nil
	},
}

// searchFile adds the matching lines of a file to out. It reports whether the
// limit of matches was reached. Files that are large or not text are skipped.
func searchFile(path, shown string, re *regexp.Regexp, out *[]string) bool {
	info, err := os.Stat(path)
	if err != nil || info.Size() > maxSearchFile {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), maxSearchFile)
	for n := 1; sc.Scan(); n++ {
		line := sc.Bytes()
		if n == 1 && (bytesContain0(line) || !utf8.Valid(line)) {
			return false
		}
		if !re.Match(line) {
			continue
		}
		text := string(line)
		if len(text) > maxMatchLength {
			text = text[:maxMatchLength] + "..."
		}
		*out = append(*out, fmt.Sprintf("%s:%d:%s", shown, n, strings.TrimRight(text, "\r")))
		if len(*out) >= maxMatches {
			return true
		}
	}
	return false
}

func bytesContain0(b []byte) bool {
	for _, c := range b {
		if c == 0 {
			return true
		}
	}
	return false
}

var editFileTool = tool{
	spec: Spec{
		Name:        "edit_file",
		Description: "Change a text file by replacing a text with another. The text to replace must appear once, unless replace_all is set. The user may review the change before it is written.",
		Schema: schema(`{
			"path": {"type": "string"},
			"old_text": {"type": "string", "description": "The exact text to replace, with its indentation."},
			"new_text": {"type": "string"},
			"replace_all": {"type": "boolean", "description": "Replace every occurrence."}
		}`, "path", "old_text", "new_text"),
	},
	run: func(s *Set, c *call) (string, error) {
		var a struct {
			Path       string `json:"path"`
			OldText    string `json:"old_text"`
			NewText    string `json:"new_text"`
			ReplaceAll bool   `json:"replace_all"`
		}
		if err := c.decode(&a); err != nil {
			return "", err
		}
		if a.OldText == "" {
			return "", errors.New("old_text is empty: use write_file to create a file")
		}
		loc, err := s.resolve(c.ctx, a.Path, true)
		if err != nil {
			return "", err
		}
		c.title = "edit " + loc.name()
		text, format, stamp, err := textfile.Read(loc.abs)
		if err != nil {
			return "", err
		}
		// The edit is made on the text just read, whatever the agent saw before.
		if err := s.fresh(loc.abs, stamp, false); err != nil {
			return "", err
		}
		// Texts come with "\n", as the file is read.
		old, replacement := normalize(a.OldText), normalize(a.NewText)
		switch n := strings.Count(text, old); {
		case n == 0:
			return "", errors.New("old_text was not found in the file")
		case n > 1 && !a.ReplaceAll:
			return "", fmt.Errorf("old_text appears %d times: add context to make it unique, or set replace_all", n)
		}
		count := 1
		if a.ReplaceAll {
			count = -1
		}
		updated := strings.Replace(text, old, replacement, count)
		if err := s.apply(c, loc, text, updated, format, false, false); err != nil {
			return "", err
		}
		return "edited " + loc.name(), nil
	},
}

// normalize gives a text from a model the line endings that files are read
// with.
func normalize(text string) string {
	return strings.ReplaceAll(text, "\r\n", "\n")
}

var writeFileTool = tool{
	spec: Spec{
		Name:        "write_file",
		Description: "Create a text file, or replace the whole content of one. Prefer edit_file for a change to an existing file. The user may review the change before it is written.",
		Schema: schema(`{
			"path": {"type": "string"},
			"content": {"type": "string"}
		}`, "path", "content"),
	},
	run: func(s *Set, c *call) (string, error) {
		var a struct{ Path, Content string }
		if err := c.decode(&a); err != nil {
			return "", err
		}
		loc, err := s.resolve(c.ctx, a.Path, true)
		if err != nil {
			return "", err
		}
		c.title = "write " + loc.name()
		var old string
		format := textfile.Format{}
		created := false
		switch text, f, stamp, err := textfile.Read(loc.abs); {
		case err == nil:
			if err := s.fresh(loc.abs, stamp, true); err != nil {
				return "", err
			}
			old, format = text, f
		case errors.Is(err, fs.ErrNotExist):
			created = true
			if err := os.MkdirAll(filepath.Dir(loc.abs), 0o755); err != nil {
				return "", err
			}
			// A folder that this call made is not undone when the user rejects it
			// but an empty one is harmless.
		default:
			return "", err
		}
		if err := s.apply(c, loc, old, normalize(a.Content), format, created, false); err != nil {
			return "", err
		}
		return "wrote " + loc.name(), nil
	},
}

var deleteFileTool = tool{
	spec: Spec{
		Name:        "delete_file",
		Description: "Delete a file of the project. The user may review the change before it is done.",
		Schema:      schema(`{"path": {"type": "string"}}`, "path"),
	},
	run: func(s *Set, c *call) (string, error) {
		var a struct{ Path string }
		if err := c.decode(&a); err != nil {
			return "", err
		}
		loc, err := s.resolve(c.ctx, a.Path, true)
		if err != nil {
			return "", err
		}
		c.title = "delete " + loc.name()
		text, format, stamp, err := textfile.Read(loc.abs)
		if err != nil {
			return "", err
		}
		if err := s.fresh(loc.abs, stamp, true); err != nil {
			return "", err
		}
		if err := s.apply(c, loc, text, "", format, false, true); err != nil {
			return "", err
		}
		return "deleted " + loc.name(), nil
	},
}

// apply writes a change after the permission of the profile and the review of
// the user. Writing is allowed, asked about with the difference, or forbidden.
func (s *Set) apply(c *call, loc location, old, updated string, format textfile.Format, created, deleted bool) error {
	lines := Diff(old, updated)
	if !created && !deleted && !Changed(lines) {
		return errors.New("the change leaves the file as it is")
	}
	c.text = Unified(lines, 3)
	if created && c.text == "" {
		c.text = "(empty file)"
	}

	switch s.cfg.Permissions.Write {
	case settings.Allow:
	case settings.Ask:
		if s.cfg.Host == nil {
			return ErrDenied
		}
		ok, err := s.cfg.Host.Review(c.ctx, Change{Path: loc.name(), Created: created, Deleted: deleted, Lines: lines})
		if err != nil {
			return err
		}
		if !ok {
			c.text = "rejected\n" + c.text
			return ErrDenied
		}
	default:
		return ErrNotAllowed
	}

	// The review may have taken a while: the file must still be as it was.
	if err := s.stillFresh(loc.abs); err != nil {
		return err
	}
	var err error
	var stamp textfile.Stamp
	if deleted {
		err = os.Remove(loc.abs)
	} else {
		stamp, err = textfile.Write(loc.abs, updated, format)
	}
	if err != nil {
		return err
	}
	s.mu.Lock()
	if deleted {
		delete(s.seen, loc.abs)
	} else {
		s.seen[loc.abs] = stamp
	}
	s.mu.Unlock()
	if s.cfg.Host != nil {
		s.cfg.Host.Changed(loc.abs)
	}
	return nil
}
