package app

import (
	"path/filepath"
	"testing"

	"github.com/aptecstudio/apcode/internal/i18n"
)

func TestLanguage(t *testing.T) {
	// The language is shared by the whole program: English comes back after.
	t.Cleanup(func() { i18n.Set(nil) })
	h := start(t)
	h.expect("File", "Edit", "Settings", "Explorer", "Open a file from the explorer.")

	// Settings > Language lists English, and the system language.
	h.press("alt+s", "l")
	h.expect("Language", "System language", "English", "<Install...>")
	h.reject("Italiano")

	// A pack is installed from a file, then it can be chosen.
	pack, err := filepath.Abs(filepath.Join("..", "..", "locales", "it.json"))
	if err != nil {
		t.Fatal(err)
	}
	h.press("i")
	h.expect("Install Language", "Path of the language file")
	h.typeText("/no/such/file.json")
	h.press("enter")
	h.expect("Install Language")
	h.press("ctrl+a")
	h.typeText(pack)
	h.press("enter")
	h.expect("The language Italiano was installed.")
	h.press("enter")
	h.expect("Italiano (it)")
	if got := i18n.Installed(i18n.Dir(h.store.Dir)); len(got) != 1 || got[0].Code != "it" {
		t.Fatalf("installed %+v", got)
	}

	// The new language starts on the pack that was installed, and it applies
	// at once: the menus, the titles of the panes and the labels of the panel.
	h.press("enter")
	h.expect("Modifica", "Impostazioni", "Esplora", "Apri un file dall'esplora.")
	h.reject("Settings", "Explorer")
	h.expect("Questa cartella non è un", "repository git.")
	if label := h.a.current().git.ops.Label; label != "Operazioni" {
		t.Errorf("label = %q", label)
	}
	if config, err := h.store.Config(); err != nil || config.Language != "it" {
		t.Errorf("config %+v, %v", config, err)
	}

	// The shortcuts of the menus follow the translated words.
	h.press("alt+m")
	h.expect("Annulla", "Cerca avanti", "Vai alla riga")
	h.press("esc")

	// Back to English, and to the language of the system.
	h.a.setLanguage("en")
	h.draw()
	h.expect("Edit", "Settings", "Explorer", "This folder is not a git")
	h.reject("Modifica", "Esplora")
	if label := h.a.current().git.ops.Label; label != "Operations" {
		t.Errorf("label = %q", label)
	}
	t.Setenv("LC_ALL", "it_IT.UTF-8")
	h.a.setLanguage("")
	h.draw()
	h.expect("Modifica")
	t.Setenv("LC_ALL", "C")
	h.a.setLanguage("")
	h.draw()
	h.expect("Edit")

	// A language that is not installed is refused, and nothing changes.
	h.a.setLanguage("xx")
	h.draw()
	h.expect("The language \"xx\" is not installed.")
	if h.a.config.Language != "" {
		t.Errorf("language = %q", h.a.config.Language)
	}
}
