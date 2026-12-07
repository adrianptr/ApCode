package ui

import (
	"encoding/base64"
	"errors"
	"io"
	"os"
	"os/signal"
	"runtime"
	"slices"
	"syscall"
	"time"

	"github.com/adrianptr/apcode/internal/input"
	"github.com/adrianptr/apcode/internal/keymap"
	"github.com/adrianptr/apcode/internal/screen"
	"github.com/adrianptr/apcode/internal/term"
	"github.com/adrianptr/apcode/internal/theme"
)

// Overlay is a window drawn above the screen, such as a dialog or a menu. Only
// the topmost one receives input.
type Overlay interface {
	Widget
	// Bounds returns the position of the window on a screen of the given
	// size.
	Bounds(w, h int) Rect
}

// outsider is an overlay that reacts to clicks outside its widgets.
type outsider interface {
	Outside(m input.Mouse)
}

// layer is the root widget or an overlay, with its own focus.
type layer struct {
	widget  Widget
	focus   Handler
	regions []region
}

// UI is a whole screen: a menu bar, a root widget, a status bar and the
// windows above them. Its methods must be called from a single goroutine,
// except Post.
type UI struct {
	Keys   keymap.Map
	Menu   *MenuBar   // Optional.
	Status *StatusBar // Optional.
	// OnFocus and OnBlur are called when the terminal window gains and loses
	// the focus.
	OnFocus func()
	OnBlur  func()

	base     layer
	overlays []*layer
	commands map[keymap.Command]func()

	theme *theme.Theme
	level screen.Level

	width, height int
	cursor        screen.Cursor
	capture       *region // The widget that receives the drag of the mouse.
	posted        chan func()
	clipboard     string    // Text to send to the clipboard of the terminal.
	suspended     func()    // Work waiting for the terminal.
	typed         time.Time // When the user last pressed a key or pasted.
	quit          bool
}

// New returns a UI whose main area shows root.
func New(root Widget) *UI {
	return &UI{
		base:     layer{widget: root},
		commands: make(map[keymap.Command]func()),
		theme:    theme.Get(theme.Black, screen.Colors16),
		posted:   make(chan func(), 64),
	}
}

// Theme returns the name of the current theme.
func (u *UI) Theme() string {
	return u.theme.Name
}

// SetTheme changes the theme, by name.
func (u *UI) SetTheme(name string) {
	u.theme = theme.Get(name, u.level)
}

// Bind registers a command with its keys, as in keymap.Map.Add, and the
// function that runs it.
func (u *UI) Bind(cmd keymap.Command, title string, everywhere bool, run func(), keys ...string) {
	u.Keys.Add(cmd, title, everywhere, keys...)
	u.commands[cmd] = run
}

// Exec executes a command.
func (u *UI) Exec(cmd keymap.Command) {
	if run := u.commands[cmd]; run != nil {
		run()
	}
}

// Open shows a window above the others.
func (u *UI) Open(o Overlay) {
	if a, ok := o.(attacher); ok {
		a.attach(u)
	}
	u.overlays = append(u.overlays, &layer{widget: o})
	u.capture = nil
}

// Close removes a window.
func (u *UI) Close(o Overlay) {
	u.overlays = slices.DeleteFunc(u.overlays, func(l *layer) bool { return l.widget == o })
	u.capture = nil
}

// Modal reports whether a window or a menu is open above the main screen.
func (u *UI) Modal() bool {
	return len(u.overlays) > 0
}

// Idle returns how long it has been since the user pressed a key or pasted.
func (u *UI) Idle() time.Duration {
	return time.Since(u.typed)
}

// Focus gives the focus to a widget of the topmost layer.
func (u *UI) Focus(h Handler) {
	u.top().focus = h
}

// Focused returns the widget that has the focus in the topmost layer.
func (u *UI) Focused() Handler {
	return u.top().focus
}

// maxClipboard is the largest text sent to the clipboard of the terminal.
const maxClipboard = 100000

// SetClipboard asks the terminal to put text on the system clipboard, with the
// OSC 52 sequence. Terminals that do not support it ignore the request.
func (u *UI) SetClipboard(text string) {
	if len(text) <= maxClipboard {
		u.clipboard = text
	}
}

// Suspend gives the terminal back to the shell, runs work, then takes it
// again. It is used for programs that talk to the user, and it happens after
// the current event. The work runs in the goroutine of the UI.
func (u *UI) Suspend(work func()) {
	u.suspended = work
}

// resume runs the suspended work and reopens the terminal.
func (u *UI) resume(t *term.Terminal) (*term.Terminal, error) {
	work := u.suspended
	u.suspended = nil
	if err := t.Close(); err != nil {
		return nil, err
	}

	// An interrupt typed meanwhile is meant for the program being run.
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt, syscall.SIGQUIT)
	work()
	signal.Stop(interrupts)

	return term.Open()
}

// Quit makes Run return.
func (u *UI) Quit() {
	u.quit = true
}

// Post runs f in the goroutine of the UI, and draws the screen again. It is
// the way for other goroutines to change what is shown.
func (u *UI) Post(f func()) {
	u.posted <- f
}

func (u *UI) top() *layer {
	if n := len(u.overlays); n > 0 {
		return u.overlays[n-1]
	}
	return &u.base
}

// Draw fills the buffer and returns the position of the text cursor.
func (u *UI) Draw(buf *screen.Buffer) screen.Cursor {
	if u.draw(buf) {
		// A layer got its first focus, so draw it as focused.
		u.draw(buf)
	}
	return u.cursor
}

func (u *UI) draw(buf *screen.Buffer) (focusChanged bool) {
	w, h := buf.Size()
	u.width, u.height = w, h
	all := Rect{W: w, H: h}
	u.cursor = screen.Cursor{}

	main := all
	if u.Menu != nil {
		main.Y, main.H = 1, main.H-1
	}
	if u.Status != nil {
		main.H--
	}
	main.H = max(main.H, 0)

	paint := func(l *layer, area Rect, background bool) {
		f := &frame{buf: buf, theme: u.theme, focus: l.focus}
		c := Canvas{f: f, area: area, clip: area.Intersect(all)}
		if background {
			c.Clear(u.theme.Screen)
		}
		if s, ok := l.widget.(KeyScope); ok {
			c = c.WithScope(s)
		}
		l.widget.Draw(c)
		l.regions = f.regions

		if !l.has(l.focus) {
			if next := l.step(nil, 1); next != l.focus {
				l.focus = next
				focusChanged = true
			}
		}
		if l == u.top() {
			u.cursor = f.cursor
		}
	}

	buf.Fill(0, 0, w, h, u.theme.Screen)
	paint(&u.base, main, true)

	bar := &frame{buf: buf, theme: u.theme}
	screenCanvas := Canvas{f: bar, area: all, clip: all}
	if u.Menu != nil {
		u.Menu.draw(screenCanvas.Sub(Rect{W: w, H: 1}), u)
	}

	// Windows must not cover the status bar.
	room := h
	if u.Status != nil {
		room--
	}
	for _, l := range u.overlays {
		area := l.widget.(Overlay).Bounds(w, room)
		screenCanvas.Sub(Rect{W: w, H: room}).Shadow(area)
		paint(l, area, false)
	}

	if u.Status != nil && h > 0 {
		u.Status.draw(screenCanvas.Sub(Rect{Y: h - 1, W: w, H: 1}), u.hints())
	}
	return focusChanged
}

// has reports whether h is a focusable widget of the layer. A layer with no
// focusable widgets has the nil focus.
func (l *layer) has(h Handler) bool {
	return slices.ContainsFunc(l.regions, func(r region) bool {
		return r.focusable && r.handler == h
	})
}

// step returns the focusable widget that is delta positions away from h,
// wrapping around.
func (l *layer) step(h Handler, delta int) Handler {
	var list []Handler
	for _, r := range l.regions {
		if r.focusable {
			list = append(list, r.handler)
		}
	}
	if len(list) == 0 {
		return nil
	}
	i := slices.Index(list, h)
	if i < 0 {
		if delta > 0 {
			return list[0]
		}
		return list[len(list)-1]
	}
	return list[(i+delta+len(list))%len(list)]
}

// Handle processes an input event.
func (u *UI) Handle(ev input.Event) {
	switch ev.(type) {
	case input.Key, input.Paste:
		u.typed = time.Now()
	}
	switch ev := ev.(type) {
	case input.Key:
		u.handleKey(ev)
	case input.Mouse:
		u.handleMouse(ev)
	case input.Paste:
		if h := u.top().focus; h != nil {
			h.Handle(ev)
		}
	case input.Focus:
		if ev.Gained && u.OnFocus != nil {
			u.OnFocus()
		}
		if !ev.Gained && u.OnBlur != nil {
			u.OnBlur()
		}
	case input.Quit:
		u.Quit()
	}
}

// handleKey offers the key to the focused widget, then to the containers
// around it, then uses it to move the focus, and finally as a shortcut.
func (u *UI) handleKey(k input.Key) {
	l := u.top()
	var scopes []KeyScope
	for _, r := range l.regions {
		if r.focusable && r.handler == l.focus {
			if l.focus.Handle(k) {
				return
			}
			scopes = r.scopes
			break
		}
	}
	if scopes == nil {
		if s, ok := l.widget.(KeyScope); ok {
			scopes = []KeyScope{s}
		}
	}
	for i := len(scopes) - 1; i >= 0; i-- {
		if scopes[i].HandleKey(k) {
			return
		}
	}

	delta := 0
	switch {
	case k == input.Key{Code: input.KeyTab}, k == input.Key{Code: input.KeyDown}:
		delta = 1
	case k == input.Key{Code: input.KeyTab, Mod: input.Shift}, k == input.Key{Code: input.KeyUp}:
		delta = -1
	}
	if next := l.step(l.focus, delta); delta != 0 && next != nil && next != l.focus {
		l.focus = next
		return
	}

	onBase := len(u.overlays) == 0
	if onBase && u.Menu != nil && u.Menu.shortcut(k, u) {
		return
	}
	if b, ok := u.Keys.Lookup(k); ok && (onBase || b.Everywhere) {
		u.Exec(b.Command)
	}
}

func (u *UI) handleMouse(m input.Mouse) {
	send := func(r *region) bool {
		local := m
		local.X -= r.origin.X
		local.Y -= r.origin.Y
		return r.handler.Handle(local)
	}

	switch {
	case m.Action == input.Drag || m.Action == input.Release:
		if u.capture != nil {
			send(u.capture)
		}
		if m.Action == input.Release {
			u.capture = nil
		}
		return
	case m.Action != input.Press:
		return
	}

	wheel := m.Button >= input.WheelUp
	l := u.top()
	for i := len(l.regions) - 1; i >= 0; i-- {
		r := l.regions[i]
		if !r.visible.Contains(m.X, m.Y) {
			continue
		}
		if r.focusable && !wheel {
			l.focus = r.handler
		}
		if send(&r) {
			if !wheel {
				u.capture = &r
			}
			return
		}
	}

	if wheel {
		return
	}
	if o, ok := l.widget.(outsider); ok {
		o.Outside(m)
		return
	}
	if len(u.overlays) == 0 && u.Menu != nil && m.Y == 0 {
		u.Menu.click(m.X, u)
	}
}

// hints returns the shortcuts that apply to the current context.
func (u *UI) hints() []Hint {
	l := u.top()
	var hints []Hint
	add := func(v any) {
		if h, ok := v.(Hinter); ok {
			hints = append(hints, h.Hints()...)
		}
	}
	add(l.focus)
	for _, r := range l.regions {
		if r.focusable && r.handler == l.focus {
			for i := len(r.scopes) - 1; i >= 0; i-- {
				add(r.scopes[i])
			}
			break
		}
	}
	if l.focus == nil {
		add(l.widget)
	}
	if len(u.overlays) == 0 && u.Status != nil {
		for _, cmd := range u.Status.Commands {
			if b, ok := u.Keys.Binding(cmd); ok && len(b.Keys) > 0 {
				hints = append(hints, Hint{b.Keys[0].String(), b.Title})
			}
		}
	}
	return hints
}

// Run opens the terminal and shows the UI until Quit is called or the program
// is asked to terminate.
func (u *UI) Run() (err error) {
	t, err := term.Open()
	if err != nil {
		return err
	}
	defer func() {
		if t != nil {
			err = errors.Join(err, t.Close())
		}
	}()

	w, h, err := t.Size()
	if err != nil {
		return err
	}
	u.level = screen.DetectLevel(runtime.GOOS, os.Getenv)
	u.SetTheme(u.theme.Name)
	buf := screen.NewBuffer(w, h)
	renderer := screen.NewRenderer(t, u.level)

	for !u.quit {
		if u.suspended != nil {
			if t, err = u.resume(t); err != nil {
				return err
			}
			w, h, err := t.Size()
			if err != nil {
				return err
			}
			buf.Resize(w, h)
			renderer = screen.NewRenderer(t, u.level)
			u.capture = nil
		}
		cursor := u.Draw(buf)
		// Skip the frames that would be replaced at once.
		if len(t.Events()) == 0 {
			if err := renderer.Render(buf, cursor); err != nil {
				return err
			}
		}
		if u.clipboard != "" {
			// The Linux console does not understand the sequence.
			if os.Getenv("TERM") != "linux" {
				data := base64.StdEncoding.EncodeToString([]byte(u.clipboard))
				if _, err := io.WriteString(t, "\x1b]52;c;"+data+"\x07"); err != nil {
					return err
				}
			}
			u.clipboard = ""
		}

		select {
		case f := <-u.posted:
			f()
		case ev := <-t.Events():
			if size, ok := ev.(input.Resize); ok {
				buf.Resize(size.Width, size.Height)
				renderer.Invalidate()
				u.capture = nil
				continue
			}
			u.Handle(ev)
		}
	}
	return nil
}
