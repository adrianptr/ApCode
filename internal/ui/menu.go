package ui

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/aptecstudio/apcode/internal/input"
	"github.com/aptecstudio/apcode/internal/keymap"
	"github.com/aptecstudio/apcode/internal/width"
)

// MenuItem is an entry of a drop-down menu. It runs a command of the keymap,
// whose key is shown beside the label, or its own function.
type MenuItem struct {
	Label     string
	Command   keymap.Command
	Run       func()
	Disabled  func() bool
	Separator bool
}

func (i MenuItem) enabled() bool {
	return !i.Separator && (i.Disabled == nil || !i.Disabled())
}

// Menu is a drop-down menu.
type Menu struct {
	Title string
	Items []MenuItem
}

// MenuBar is the first row of the screen. A menu is opened with alt and the
// highlighted letter of its title.
type MenuBar struct {
	Menus []Menu
	Right func() string // Optional text on the right.

	starts []int // The column of each title.
}

// accelerators returns, for each label, the byte index of its highlighted
// letter: the first one not already taken, or -1.
func accelerators(labels []string) []int {
	taken := make(map[rune]bool)
	list := make([]int, len(labels))
	for i, label := range labels {
		list[i] = -1
		for at, r := range label {
			if r = unicode.ToLower(r); unicode.IsLetter(r) && !taken[r] {
				list[i], taken[r] = at, true
				break
			}
		}
	}
	return list
}

func accelerates(label string, at int, r rune) bool {
	if at < 0 {
		return false
	}
	letter, _ := utf8.DecodeRuneInString(label[at:])
	return unicode.ToLower(letter) == unicode.ToLower(r)
}

// drawLabel writes a label with its letter highlighted.
func drawLabel(c Canvas, x, y int, label string, at int, selected bool, enabled bool) {
	style, accel := c.Theme().Menu, c.Theme().MenuAccel
	switch {
	case !enabled:
		style, accel = c.Theme().MenuDisabled, c.Theme().MenuDisabled
	case selected:
		style = c.Theme().MenuSelected
		accel = style
		accel.Fg = c.Theme().MenuAccel.Fg
	}
	c.Text(x, y, label, style)
	if at >= 0 {
		_, n := utf8.DecodeRuneInString(label[at:])
		c.Text(x+width.String(label[:at]), y, label[at:at+n], accel)
	}
}

func (m *MenuBar) titles() []string {
	titles := make([]string, len(m.Menus))
	for i, menu := range m.Menus {
		titles[i] = menu.Title
	}
	return titles
}

func (m *MenuBar) draw(c Canvas, u *UI) {
	style := c.Theme().Menu
	c.Clear(style)
	w, _ := c.Size()

	open := -1
	if p, ok := u.top().widget.(*popup); ok {
		open = p.index
	}

	titles := m.titles()
	accels := accelerators(titles)
	m.starts = m.starts[:0]
	x := 0
	for i, title := range titles {
		m.starts = append(m.starts, x)
		n := width.String(title) + 2
		if i == open {
			c.Fill(Rect{X: x, W: n, H: 1}, c.Theme().MenuSelected)
		}
		drawLabel(c, x+1, 0, title, accels[i], i == open, true)
		x += n + 1
	}

	if m.Right != nil {
		if text := m.Right(); x+width.String(text)+1 < w {
			c.Text(w-width.String(text)-1, 0, text, style)
		}
	}
}

// Open shows the menu at index i.
func (m *MenuBar) Open(u *UI, i int) {
	if i < 0 || i >= len(m.Menus) {
		return
	}
	if p, ok := u.top().widget.(*popup); ok {
		u.Close(p)
	}
	p := &popup{ui: u, bar: m, index: i, selected: -1}
	p.move(1)
	u.Open(p)
}

// shortcut opens the menu whose letter is pressed with alt.
func (m *MenuBar) shortcut(k input.Key, u *UI) bool {
	if k.Code != input.KeyRune || k.Mod&^input.Shift != input.Alt {
		return false
	}
	titles := m.titles()
	for i, at := range accelerators(titles) {
		if accelerates(titles[i], at, k.Rune) {
			m.Open(u, i)
			return true
		}
	}
	return false
}

// click opens the menu whose title is at column x.
func (m *MenuBar) click(x int, u *UI) {
	for i, start := range m.starts {
		if x >= start && x < start+width.String(m.Menus[i].Title)+2 {
			m.Open(u, i)
		}
	}
}

// popup is an open menu: a drop-down menu of the bar, or a context menu with
// items of its own, which has no bar.
type popup struct {
	ui       *UI
	bar      *MenuBar
	index    int
	own      []MenuItem // The items of a context menu.
	at       Rect       // Where a context menu was asked, on the screen.
	selected int        // The selected item, or -1.
}

// ContextMenu opens a menu with the given items at a position of the screen.
func (u *UI) ContextMenu(x, y int, items []MenuItem) {
	if p, ok := u.top().widget.(*popup); ok {
		u.Close(p)
	}
	p := &popup{ui: u, own: items, at: Rect{X: x, Y: y}, selected: -1}
	p.move(1)
	u.Open(p)
}

func (p *popup) items() []MenuItem {
	if p.bar == nil {
		return p.own
	}
	return p.bar.Menus[p.index].Items
}

// move selects the next enabled item in the given direction.
func (p *popup) move(delta int) {
	items := p.items()
	i := p.selected
	if i < 0 && delta < 0 {
		i = 0
	}
	for range items {
		i = (i + delta + len(items)) % len(items)
		if items[i].enabled() {
			p.selected = i
			return
		}
	}
}

func (p *popup) key(item MenuItem) string {
	if item.Command == "" {
		return ""
	}
	return p.ui.Keys.Label(item.Command)
}

// Bounds places the menu under its title.
func (p *popup) Bounds(w, h int) Rect {
	inner := 0
	for _, item := range p.items() {
		n := width.String(item.Label)
		if key := p.key(item); key != "" {
			n += width.String(key) + 3
		}
		inner = max(inner, n)
	}
	r := Rect{Y: 1, W: min(inner+4, w), H: min(len(p.items())+2, max(h-1, 0))}
	if p.bar == nil {
		// A context menu starts where it was asked, and moves to fit.
		r.X = max(min(p.at.X, w-r.W), 0)
		r.Y = max(min(p.at.Y, h-r.H), 0)
		return r
	}
	if p.index < len(p.bar.starts) {
		r.X = max(min(p.bar.starts[p.index], w-r.W), 0)
	}
	return r
}

// Draw shows the items.
func (p *popup) Draw(c Canvas) {
	c.Interactive(p)
	style := c.Theme().Menu
	c.Clear(style)
	c.Box(c.Bounds(), style)
	w, h := c.Size()

	items := p.items()
	labels := make([]string, len(items))
	for i, item := range items {
		labels[i] = item.Label
	}
	accels := accelerators(labels)

	// Scroll when the screen is too short for all the items.
	rows := max(h-2, 0)
	first := max(min(p.selected-rows+1, len(items)-rows), 0)
	for y := range rows {
		i := first + y
		if i >= len(items) {
			break
		}
		item := items[i]
		if item.Separator {
			c.Text(0, y+1, "╟"+strings.Repeat("─", max(w-2, 0))+"╢", style)
			continue
		}
		selected := i == p.selected
		row := c.Sub(Rect{X: 1, Y: y + 1, W: max(w-2, 0), H: 1})
		if selected {
			row.Clear(c.Theme().MenuSelected)
		}
		drawLabel(row, 1, 0, item.Label, accels[i], selected, item.enabled())
		if key := p.key(item); key != "" {
			keyStyle := c.Theme().MenuDisabled
			if selected {
				keyStyle = c.Theme().MenuSelected
			}
			row.Text(w-3-width.String(key), 0, key, keyStyle)
		}
	}
}

// Handle moves through the items and runs them.
func (p *popup) Handle(ev input.Event) bool {
	if m, click := isClick(ev); click {
		h := p.ui.height
		if p.ui.Status != nil {
			h--
		}
		rows := max(p.Bounds(p.ui.width, h).H-2, 0)
		first := max(min(p.selected-rows+1, len(p.items())-rows), 0)
		if i := first + m.Y - 1; m.Y >= 1 && m.Y <= rows && i < len(p.items()) {
			p.run(i)
		}
		return true
	}

	k, ok := ev.(input.Key)
	if !ok {
		return false
	}
	n := 0
	if p.bar != nil {
		n = len(p.bar.Menus)
	}
	switch {
	case isKey(k, input.KeyUp):
		p.move(-1)
	case isKey(k, input.KeyDown):
		p.move(1)
	case isKey(k, input.KeyLeft) && n > 0:
		p.bar.Open(p.ui, (p.index+n-1)%n)
	case isKey(k, input.KeyRight) && n > 0:
		p.bar.Open(p.ui, (p.index+1)%n)
	case isKey(k, input.KeyEnter):
		p.run(p.selected)
	case isKey(k, input.KeyEscape), isKey(k, input.KeyF10):
		p.ui.Close(p)
	case k.Code == input.KeyRune && k.Mod == input.Alt:
		return p.bar != nil && p.bar.shortcut(k, p.ui)
	case k.Code == input.KeyRune && k.Mod&^input.Shift == 0:
		labels := make([]string, len(p.items()))
		for i, item := range p.items() {
			labels[i] = item.Label
		}
		for i, at := range accelerators(labels) {
			if accelerates(labels[i], at, k.Rune) {
				p.run(i)
				break
			}
		}
	default:
		return false
	}
	return true
}

// run closes the menu and runs the item at index i.
func (p *popup) run(i int) {
	items := p.items()
	if i < 0 || i >= len(items) || !items[i].enabled() {
		return
	}
	p.ui.Close(p)
	if items[i].Run != nil {
		items[i].Run()
		return
	}
	p.ui.Exec(items[i].Command)
}

// Outside closes the menu, or opens the one whose title was clicked.
func (p *popup) Outside(m input.Mouse) {
	p.ui.Close(p)
	if p.bar != nil && m.Y == 0 {
		starts := p.bar.starts
		// A click on the title of this menu only closes it.
		if p.index < len(starts) && m.X >= starts[p.index] &&
			m.X < starts[p.index]+width.String(p.bar.Menus[p.index].Title)+2 {
			return
		}
		p.bar.click(m.X, p.ui)
	}
}

// Hints describes the keys of an open menu.
func (p *popup) Hints() []Hint {
	if p.bar == nil {
		return []Hint{{"up/down", "select"}, {"enter", "run"}, {"esc", "close"}}
	}
	return []Hint{{"up/down", "select"}, {"left/right", "menu"}, {"enter", "run"}, {"esc", "close"}}
}
