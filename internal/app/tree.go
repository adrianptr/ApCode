package app

import (
	"cmp"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/aptecstudio/apcode/internal/git"
	"github.com/aptecstudio/apcode/internal/i18n"
	"github.com/aptecstudio/apcode/internal/input"
	"github.com/aptecstudio/apcode/internal/ui"
	"github.com/aptecstudio/apcode/internal/width"
)

// node is a file or a folder of the tree. Folders are read only when they are
// expanded.
type node struct {
	name     string
	rel      string // The path from the root, with slashes. Empty for the root.
	dir      bool
	expanded bool
	err      error // Why the folder could not be read.
	children []*node
}

// treeRow is a visible line of the tree.
type treeRow struct {
	node   *node
	parent int    // The row of the parent, or -1.
	guides string // The lines and the marker before the name.
}

// tree is the folder tree of a project.
type tree struct {
	app    *App
	path   string // The folder of the root.
	root   *node
	rows   []treeRow
	status map[string]byte // The git state by path.
	dirs   map[string]byte // The git state of the folders.
	onOpen func(rel string)

	selected int
	offset   int
	height   int
	follow   bool // Whether the selection moved since the last frame.
	bar      ui.ScrollBar
}

func newTree(a *App, root string, onOpen func(string)) *tree {
	t := &tree{
		app:    a,
		path:   root,
		root:   &node{name: filepath.Base(root), dir: true},
		onOpen: onOpen,
	}
	t.expand(t.root)
	return t
}

// full returns the path of a node on the disk.
func (t *tree) full(rel string) string {
	return filepath.Join(t.path, filepath.FromSlash(rel))
}

// read loads the content of a folder, keeping the state of the entries that
// are still there.
func (t *tree) read(n *node) {
	entries, err := os.ReadDir(t.full(n.rel))
	n.err = err

	old := make(map[string]*node, len(n.children))
	for _, child := range n.children {
		old[child.name] = child
	}
	n.children = nil
	for _, e := range entries {
		// The repository itself is not part of the project.
		if e.Name() == ".git" {
			continue
		}
		// A link to a folder is shown as a file and is never followed.
		child := old[e.Name()]
		if child == nil || child.dir != e.IsDir() {
			child = &node{name: e.Name(), rel: path.Join(n.rel, e.Name()), dir: e.IsDir()}
		}
		n.children = append(n.children, child)
	}

	// Folders come first, and names are compared ignoring the case.
	slices.SortStableFunc(n.children, func(a, b *node) int {
		if a.dir != b.dir {
			if a.dir {
				return -1
			}
			return 1
		}
		return cmp.Compare(strings.ToLower(a.name), strings.ToLower(b.name))
	})
}

func (t *tree) expand(n *node) {
	n.expanded = true
	t.read(n)
	for _, child := range n.children {
		if child.expanded {
			t.expand(child)
		}
	}
	if n == t.root {
		t.build()
	}
}

func (t *tree) toggle(n *node) {
	if n.expanded {
		n.expanded = false
	} else {
		t.expand(n)
	}
	t.build()
}

// refresh reads again the folders that are shown.
func (t *tree) refresh() {
	var walk func(n *node)
	walk = func(n *node) {
		if !n.expanded {
			return
		}
		t.read(n)
		for _, child := range n.children {
			walk(child)
		}
	}
	walk(t.root)
	t.build()
}

// build lists the visible rows, keeping the selection on the same path.
func (t *tree) build() {
	selected := t.selection().rel

	t.rows = t.rows[:0]
	var add func(n *node, parent int, indent, connector string)
	add = func(n *node, parent int, indent, connector string) {
		marker := ""
		switch {
		case n.dir && n.expanded:
			marker = "▾ "
		case n.dir:
			marker = "▸ "
		}
		at := len(t.rows)
		t.rows = append(t.rows, treeRow{n, parent, indent + connector + marker})
		if !n.expanded {
			return
		}
		for i, child := range n.children {
			line := "├─"
			if i == len(n.children)-1 {
				line = "└─"
			}
			if !child.dir {
				line += "─ "
			}
			childIndent := indent
			// The children of the root start at the left edge.
			if parent >= 0 {
				if strings.HasPrefix(connector, "└") {
					childIndent += "  "
				} else {
					childIndent += "│ "
				}
			}
			add(child, at, childIndent, line)
		}
	}
	add(t.root, -1, "", "")

	t.selected = max(min(t.selected, len(t.rows)-1), 0)
	for i, r := range t.rows {
		if r.node.rel == selected {
			t.selected = i
			break
		}
	}
}

// selection returns the selected node.
func (t *tree) selection() *node {
	if t.selected >= 0 && t.selected < len(t.rows) {
		return t.rows[t.selected].node
	}
	return t.root
}

// reveal expands the folders that lead to rel and selects it.
func (t *tree) reveal(rel string) {
	n := t.root
	if rel != "" {
		for _, name := range strings.Split(rel, "/") {
			if !n.expanded {
				t.expand(n)
			}
			i := slices.IndexFunc(n.children, func(c *node) bool { return c.name == name })
			if i < 0 {
				break
			}
			n = n.children[i]
		}
	}
	t.build()
	for i, r := range t.rows {
		if r.node == n {
			t.selected, t.follow = i, true
		}
	}
}

// expandedPaths lists the folders that are open, to restore them later.
func (t *tree) expandedPaths() []string {
	var list []string
	var walk func(n *node)
	walk = func(n *node) {
		for _, child := range n.children {
			if child.expanded {
				list = append(list, child.rel)
			}
			walk(child)
		}
	}
	walk(t.root)
	return list
}

// setStatus records the git state of the files. A folder takes the state of
// what it contains.
func (t *tree) setStatus(status map[string]byte) {
	t.status = status
	t.dirs = make(map[string]byte)
	for name, letter := range status {
		letter := letter
		if letter != git.Untracked {
			letter = git.Modified
		}
		for dir := path.Dir(strings.TrimSuffix(name, "/")); dir != "."; dir = path.Dir(dir) {
			if t.dirs[dir] != git.Modified {
				t.dirs[dir] = letter
			}
		}
	}
}

// letter returns the git state shown beside a node, or zero.
func (t *tree) letter(n *node) byte {
	if n.rel == "" {
		return 0
	}
	// Everything inside an untracked folder is untracked.
	for dir := n.rel; dir != "."; dir = path.Dir(dir) {
		if t.status[dir+"/"] == git.Untracked {
			return git.Untracked
		}
	}
	if n.dir {
		return t.dirs[n.rel]
	}
	return t.status[n.rel]
}

// Draw shows the tree.
func (t *tree) Draw(c ui.Canvas) {
	w, h := c.Size()
	t.height = h
	focused := c.Interactive(t)
	th := c.Theme()

	if t.follow {
		t.offset = max(min(t.offset, t.selected), t.selected-h+1)
		t.follow = false
	}
	t.offset = max(min(t.offset, len(t.rows)-h), 0)

	overflow := len(t.rows) > h && w > 1
	if overflow {
		w--
	}
	for y := range h {
		i := t.offset + y
		if i >= len(t.rows) {
			break
		}
		r := t.rows[i]
		n := r.node
		line := c.Sub(ui.Rect{Y: y, W: w, H: 1})

		style, guides := th.Screen, th.Dim
		name := n.name
		if n.dir {
			style = th.Bright
			name += "/"
		}
		letter := t.letter(n)
		letterStyle := th.Modified
		if letter == git.Untracked {
			letterStyle = th.Untracked
		}
		switch {
		case i == t.selected && focused:
			style, guides, letterStyle = th.Selection, th.Selection, th.Selection
			line.Clear(style)
		case i == t.selected:
			style, guides = th.MenuSelected, th.MenuSelected
			letterStyle = th.MenuSelected
			line.Clear(style)
		}

		room := w
		if letter != 0 {
			room -= 2
			line.Text(w-1, 0, string(rune(letter)), letterStyle)
		}
		line = line.Sub(ui.Rect{W: max(room, 0), H: 1})
		x := line.Text(0, 0, r.guides, guides)
		nameRoom := max(room, 0) - x
		if n.err != nil {
			nameRoom -= width.String(" " + i18n.T("tree.unreadable"))
		}
		x += line.Text(x, 0, ui.Ellipsis(name, max(nameRoom, 4)), style)
		if n.err != nil {
			line.Text(x+1, 0, i18n.T("tree.unreadable"), guides)
		}
	}

	if overflow {
		t.bar.Total, t.bar.Visible, t.bar.Offset = len(t.rows), h, t.offset
		t.bar.OnScroll = func(offset int) { t.offset = offset }
		t.bar.Draw(c.Sub(ui.Rect{X: w, W: 1, H: h}))
	}
}

func (t *tree) selectRow(i int) {
	t.selected = max(min(i, len(t.rows)-1), 0)
	t.follow = true
}

// activate opens a file, or expands and collapses a folder.
func (t *tree) activate() {
	switch n := t.selection(); {
	case n.dir:
		t.toggle(n)
	case t.onOpen != nil:
		t.onOpen(n.rel)
	}
}

// Handle moves through the tree and runs its commands.
func (t *tree) Handle(ev input.Event) bool {
	switch ev := ev.(type) {
	case input.Mouse:
		return t.handleMouse(ev)
	case input.Key:
		return t.handleKey(ev)
	}
	return false
}

func (t *tree) handleMouse(m input.Mouse) bool {
	switch m.Button {
	case input.WheelUp:
		t.offset = max(t.offset-3, 0)
	case input.WheelDown:
		t.offset = max(min(t.offset+3, len(t.rows)-t.height), 0)
	case input.ButtonLeft:
		if i := t.offset + m.Y; m.Action == input.Press && i < len(t.rows) {
			t.selected = i
			t.activate()
		}
	default:
		return false
	}
	return true
}

func (t *tree) handleKey(k input.Key) bool {
	if b, ok := t.app.ui.Keys.Lookup(k); ok && t.app.fileCommand(b.Command) {
		return true
	}
	if k.Mod != 0 {
		return false
	}

	n := t.selection()
	page := max(t.height-1, 1)
	switch k.Code {
	case input.KeyUp:
		t.selectRow(t.selected - 1)
	case input.KeyDown:
		t.selectRow(t.selected + 1)
	case input.KeyPageUp:
		t.selectRow(t.selected - page)
	case input.KeyPageDown:
		t.selectRow(t.selected + page)
	case input.KeyHome:
		t.selectRow(0)
	case input.KeyEnd:
		t.selectRow(len(t.rows) - 1)
	case input.KeyEnter:
		t.activate()
	case input.KeyRight:
		switch {
		case n.dir && !n.expanded:
			t.toggle(n)
		case n.dir && len(n.children) > 0:
			t.selectRow(t.selected + 1)
		}
	case input.KeyLeft:
		switch {
		case n.dir && n.expanded && n != t.root:
			t.toggle(n)
		case t.rows[t.selected].parent >= 0:
			t.selectRow(t.rows[t.selected].parent)
		}
	default:
		return false
	}
	return true
}

// Hints describes the keys of the tree.
func (t *tree) Hints() []ui.Hint {
	return []ui.Hint{
		{Key: "enter", Text: "open"},
		{Key: "n", Text: "new file"},
		{Key: "r", Text: "rename"},
		{Key: "delete", Text: "delete"},
	}
}
