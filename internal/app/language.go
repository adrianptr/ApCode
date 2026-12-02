package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/aptecstudio/apcode/internal/i18n"
	"github.com/aptecstudio/apcode/internal/ui"
)

// languageChoice is an entry of the list of languages. The code is empty for
// the language of the system.
type languageChoice struct {
	code, label string
}

// languageChoices lists the language of the system, English and the packs that
// are installed.
func (a *App) languageChoices() []languageChoice {
	choices := []languageChoice{
		{"", i18n.T("language.system")},
		{i18n.English().Code, i18n.English().Name},
	}
	for _, p := range i18n.Installed(i18n.Dir(a.store.Dir)) {
		choices = append(choices, languageChoice{p.Code, fmt.Sprintf("%s (%s)", p.Name, p.Code)})
	}
	return choices
}

// languageDialog lets the user choose the language of the interface, or
// install a language pack. The list starts on the language with the given
// code, or on the one in use.
func (a *App) languageDialog(code string) {
	choices := a.languageChoices()
	list := &ui.List{}
	for i, c := range choices {
		list.Items = append(list.Items, c.label)
		if c.code == code {
			list.Selected = i
		}
	}
	d := &ui.Dialog{
		Title:  i18n.T("language.title"),
		Width:  dialogWidth,
		Height: min(len(choices), 10) + 6,
		Body:   &ui.Frame{Body: list},
	}
	choose := func() {
		d.Close()
		a.setLanguage(choices[list.Selected].code)
	}
	list.OnActivate = func(int) { choose() }
	d.Buttons = []*ui.Button{
		{Label: i18n.T("button.ok"), OnPress: choose},
		{Label: i18n.T("language.install"), OnPress: func() {
			d.Close()
			a.installLanguageDialog()
		}},
		{Label: i18n.T("button.cancel"), OnPress: d.Close},
	}
	a.ui.Open(d)
}

// setLanguage changes the language of the interface at once, and remembers it.
// An empty code follows the language of the system.
func (a *App) setLanguage(code string) {
	pack, err := i18n.Choose(i18n.Dir(a.store.Dir), "", code)
	if err != nil {
		a.report(err)
		return
	}
	a.config.Language = code
	a.applyLanguage(pack)
	if err := a.store.SaveConfig(a.config); err != nil {
		a.report(err)
	}
}

// applyLanguage makes a pack the current language, and writes again the texts
// that were made before.
func (a *App) applyLanguage(pack *i18n.Pack) {
	i18n.Set(pack)
	a.menu = a.newMenu()
	a.ui.Menu = a.menu
	a.updateMenu()
	for _, p := range a.projects {
		p.translate()
	}
}

// installLanguageDialog asks for a language file and installs it.
func (a *App) installLanguageDialog() {
	a.prompt(i18n.T("language.install_title"), i18n.T("language.install_label"), "", func(path string) error {
		pack, err := i18n.Install(i18n.Dir(a.store.Dir), expandHome(strings.TrimSpace(path)))
		if err != nil {
			return err
		}
		text := i18n.T("language.installed", pack.Name)
		if len(pack.Skipped) > 0 {
			text += "\n\n" + i18n.T("language.skipped", len(pack.Skipped))
		}
		a.ui.Message(i18n.T("language.title"), text,
			&ui.Button{Label: i18n.T("button.ok"), OnPress: func() { a.languageDialog(pack.Code) }})
		return nil
	})
}

// expandHome turns a path that starts with ~ into one in the home folder.
func expandHome(path string) string {
	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, "~"+string(filepath.Separator)) {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, path[1:])
		}
	}
	return path
}
