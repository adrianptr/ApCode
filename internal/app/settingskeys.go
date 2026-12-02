package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/aptecstudio/apcode/internal/i18n"
	"github.com/aptecstudio/apcode/internal/input"
	"github.com/aptecstudio/apcode/internal/keymap"
	"github.com/aptecstudio/apcode/internal/ui"
)

// keysSection lists the commands with their keys, and changes them.
type keysSection struct {
	list     *ui.List
	commands []keymap.Binding
	change   *ui.Button
	reset    *ui.Button
	resetAll *ui.Button
}

func newKeysSection(s *settingsDialog) *keysSection {
	k := &keysSection{list: &ui.List{}}
	k.change = &ui.Button{OnPress: func() { k.changeKey(s) }}
	k.reset = &ui.Button{OnPress: func() {
		if b, ok := k.current(); ok {
			delete(s.g.Keys, string(b.Command))
			k.refresh(s)
		}
	}}
	k.resetAll = &ui.Button{OnPress: func() {
		s.g.Keys = nil
		k.refresh(s)
	}}
	k.list.OnActivate = func(int) { k.changeKey(s) }
	return k
}

func (k *keysSection) title() string { return i18n.T("settings.section.keys") }

// current returns the command that is selected.
func (k *keysSection) current() (keymap.Binding, bool) {
	if k.list.Selected < 0 || k.list.Selected >= len(k.commands) {
		return keymap.Binding{}, false
	}
	return k.commands[k.list.Selected], true
}

// keysOf returns the keys that a command has in the settings being edited, as
// text.
func keysOf(s *settingsDialog, b keymap.Binding) []string {
	if keys, ok := s.g.Keys[string(b.Command)]; ok {
		return keys
	}
	names := make([]string, len(b.Default))
	for i, k := range b.Default {
		names[i] = k.String()
	}
	return names
}

// refresh writes the list again.
func (k *keysSection) refresh(s *settingsDialog) {
	selected := k.list.Selected
	k.commands = s.a.ui.Keys.Bindings()
	k.list.Items = k.list.Items[:0]
	for _, b := range k.commands {
		keys := strings.Join(keysOf(s, b), ", ")
		mark := " "
		if _, changed := s.g.Keys[string(b.Command)]; changed {
			mark = "*"
		}
		k.list.Items = append(k.list.Items, fmt.Sprintf("%s %-22s %s", mark, commandTitle(b.Title), keys))
	}
	k.list.Select(selected)
}

func (k *keysSection) load(s *settingsDialog) {
	k.change.Label = i18n.T("settings.keys.change")
	k.reset.Label = i18n.T("settings.keys.reset")
	k.resetAll.Label = i18n.T("settings.keys.reset_all")
	k.refresh(s)
}

func (k *keysSection) apply(*settingsDialog) error { return nil }

func (k *keysSection) draw(_ *settingsDialog, c ui.Canvas) {
	w, h := c.Size()
	frame := &ui.Frame{Body: k.list}
	frame.Draw(c.Sub(ui.Rect{W: w, H: max(h-2, 0)}))
	x := 0
	for _, b := range []*ui.Button{k.change, k.reset, k.resetAll} {
		b.Draw(c.Sub(ui.Rect{X: x, Y: max(h-1, 0), W: b.Width(), H: 1}))
		x += b.Width() + 1
	}
}

// reservedKeys are keys that a command cannot take, because the widgets use
// them to move and to write.
func reservedKey(k input.Key) bool {
	switch k.Code {
	case input.KeyEscape, input.KeyEnter, input.KeyTab, input.KeyBackspace,
		input.KeyUp, input.KeyDown, input.KeyLeft, input.KeyRight:
		return k.Mod&^input.Shift == 0
	case input.KeyRune:
		// A letter, a digit or a sign alone is typed.
		return k.Mod&^input.Shift == 0
	}
	return false
}

// holder returns the command that has a key in the settings being edited.
func (k *keysSection) holder(s *settingsDialog, key input.Key, except keymap.Command) (keymap.Binding, bool) {
	for _, b := range k.commands {
		if b.Command == except {
			continue
		}
		if slices.Contains(keysOf(s, b), key.String()) {
			return b, true
		}
	}
	return keymap.Binding{}, false
}

// keyCapture is a widget that takes the next key that is pressed.
type keyCapture struct {
	take func(input.Key)
}

func (c *keyCapture) Draw(canvas ui.Canvas) {
	canvas.Interactive(c)
}

func (c *keyCapture) Handle(ev input.Event) bool {
	if k, ok := ev.(input.Key); ok {
		c.take(k)
		return true
	}
	return false
}

// changeKey asks for a new key for the selected command.
func (k *keysSection) changeKey(s *settingsDialog) {
	b, ok := k.current()
	if !ok {
		return
	}
	problem := &ui.Label{}
	capture := &keyCapture{}
	d := &ui.Dialog{
		Title:  i18n.T("keys.capture_title"),
		Width:  54,
		Height: 10,
		Body: stack{
			{&ui.Label{Text: i18n.T("keys.capture_text", commandTitle(b.Title))}, 3},
			{problem, 2},
			{capture, 0},
		},
	}
	d.Buttons = []*ui.Button{{Label: i18n.T("button.cancel"), OnPress: d.Close}}
	capture.take = func(key input.Key) {
		switch {
		case key.Code == input.KeyEscape && key.Mod == 0:
			d.Close()
		case reservedKey(key):
			problem.Text = i18n.T("keys.reserved")
		default:
			if other, taken := k.holder(s, key, b.Command); taken {
				problem.Text = i18n.T("keys.taken", key.String(), commandTitle(other.Title))
				return
			}
			d.Close()
			if s.g.Keys == nil {
				s.g.Keys = make(map[string][]string)
			}
			if names := []string{key.String()}; keysEqual(names, b.Default) {
				delete(s.g.Keys, string(b.Command))
			} else {
				s.g.Keys[string(b.Command)] = names
			}
			k.refresh(s)
		}
	}
	s.a.ui.Open(d)
	s.a.ui.Focus(capture)
}

// keysEqual reports whether a list of key names is the list of some keys.
func keysEqual(names []string, keys []input.Key) bool {
	if len(names) != len(keys) {
		return false
	}
	for i, k := range keys {
		if names[i] != k.String() {
			return false
		}
	}
	return true
}
