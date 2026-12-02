package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/aptecstudio/apcode/internal/i18n"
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

// chooseLanguage returns the pack for a language code of the settings: nil for
// English, and the language of the system when the code is empty.
func chooseLanguage(a *App, code string) (*i18n.Pack, error) {
	return i18n.Choose(i18n.Dir(a.store.Dir), "", code)
}

// codeOf returns the code of a pack, which is that of English for nil.
func codeOf(p *i18n.Pack) string {
	if p == nil {
		return i18n.English().Code
	}
	return p.Code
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

// installLanguageDialog asks for a language file and installs it. After it,
// done runs, to show the new language.
func (a *App) installLanguageDialog(done func()) {
	a.prompt(i18n.T("language.install_title"), i18n.T("language.install_label"), "", func(path string) error {
		pack, err := i18n.Install(i18n.Dir(a.store.Dir), expandHome(strings.TrimSpace(path)))
		if err != nil {
			return err
		}
		text := i18n.T("language.installed", pack.Name)
		if len(pack.Skipped) > 0 {
			text += "\n\n" + i18n.T("language.skipped", len(pack.Skipped))
		}
		a.ui.Message(i18n.T("language.title"), text)
		done()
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
