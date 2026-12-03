package app

import (
	"os"

	"github.com/aptecstudio/apcode/internal/i18n"
	"github.com/aptecstudio/apcode/internal/settings"
	"github.com/aptecstudio/apcode/internal/ui"
)

// keyAccount names where the key of a profile is kept: the variable it comes
// from, so that profiles of one service share a key.
func keyAccount(p settings.Profile) string {
	return "env:" + p.CredentialsEnv
}

// keyFor finds the key of a profile: the environment variable, then the key
// store of the system, then the memory of the session. A profile that names no
// variable needs no key. It reports false when the key is needed and missing.
func (a *App) keyFor(p settings.Profile) (string, bool) {
	if p.CredentialsEnv == "" {
		return "", true
	}
	if v := os.Getenv(p.CredentialsEnv); v != "" {
		return v, true
	}
	return a.keys.Lookup(keyAccount(p))
}

// otherKeyVariables lists the variables of the keys of the other profiles, which
// a program started for a profile does not get.
func (a *App) otherKeyVariables(p settings.Profile) []string {
	var names []string
	for _, other := range a.config.Agents.Profiles {
		if other.CredentialsEnv != "" && other.CredentialsEnv != p.CredentialsEnv {
			names = append(names, other.CredentialsEnv)
		}
	}
	return names
}

// askKey asks the user for the key of a profile, and keeps it. Then is called
// with the key, or with false when the user gives none.
func (a *App) askKey(p settings.Profile, then func(key string, ok bool)) {
	field := a.newField("")
	field.Mask = '*'
	problem := &ui.Label{}
	remember := &ui.Checkbox{Label: i18n.T("key.remember"), Checked: true}
	var last ui.Widget = remember
	if !a.keys.Persistent() {
		last = &ui.Label{Text: i18n.T("key.session_only"), Secondary: true}
	}
	d := &ui.Dialog{
		Title:  i18n.T("key.title", p.Name),
		Width:  dialogWidth,
		Height: 14,
		Body: stack{
			{&ui.Label{Text: i18n.T("key.text", p.Name, p.CredentialsEnv)}, 3},
			{field, 3},
			{last, 2},
			{problem, 2},
		},
	}
	answered := false
	finish := func(key string, ok bool) {
		if answered {
			return
		}
		answered = true
		then(key, ok)
	}
	d.Buttons = []*ui.Button{
		{Label: i18n.T("button.ok"), OnPress: func() {
			key := field.Text()
			if key == "" {
				problem.Text = i18n.T("key.empty")
				return
			}
			d.Close()
			if _, err := a.keys.Save(keyAccount(p), key, a.keys.Persistent() && remember.Checked); err != nil {
				a.ui.Message(i18n.T("key.title", p.Name), i18n.T("key.store_failed", err.Error()))
			}
			finish(key, true)
		}},
		{Label: i18n.T("button.cancel"), OnPress: func() {
			d.Close()
			finish("", false)
		}},
	}
	d.OnCancel = func() { finish("", false) }
	a.ui.Open(d)
	a.ui.Focus(field)
}

// forgetKey removes the key of a profile from the key store and from the
// memory, and tells the user.
func (a *App) forgetKey(p settings.Profile) {
	title := i18n.T("key.title", p.Name)
	if p.CredentialsEnv == "" {
		a.ui.Message(title, i18n.T("key.no_variable", p.Name))
		return
	}
	if err := a.keys.Forget(keyAccount(p)); err != nil {
		a.ui.Message(title, i18n.T("key.store_failed", err.Error()))
		return
	}
	a.ui.Message(title, i18n.T("key.forgotten", p.Name))
}
