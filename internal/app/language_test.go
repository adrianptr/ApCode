package app

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/aptecstudio/apcode/internal/i18n"
	"github.com/aptecstudio/apcode/internal/settings"
)

func TestLanguage(t *testing.T) {
	// The language is shared by the whole program: English comes back after.
	t.Cleanup(func() { i18n.Set(nil) })
	h := start(t)
	h.expect("File", "Edit", "Settings", "Explorer", "Open a file from the explorer.")

	// The first section of the settings lists English and the system language.
	h.press("f9")
	h.expect("Settings", "General", "System language", "English", "<Install...>")
	h.reject("Italiano")

	// A pack is installed from a file, then it can be chosen.
	pack, err := filepath.Abs(filepath.Join("..", "..", "locales", "it.json"))
	if err != nil {
		t.Fatal(err)
	}
	h.press("tab", "tab", "enter")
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

	// The language applies at once: the menus, the titles of the panes and the
	// labels of the panel. The settings were not kept before that.
	if h.a.config.Language != "" {
		t.Fatalf("language = %q", h.a.config.Language)
	}
	h.press("shift+tab", "down", "down", "o")
	h.expect("Modifica", "Impostazioni", "Esplora", "Apri un file dall'esplora.")
	h.reject("Settings", "Explorer")
	h.expect("Questa cartella non è un", "repository git.")
	if label := h.a.current().git.ops.Label; label != "Operazioni" {
		t.Errorf("label = %q", label)
	}
	if config, _, err := h.store.Config(); err != nil || config.Language != "it" {
		t.Errorf("config %+v, %v", config, err)
	}

	// The shortcuts of the menus follow the translated words.
	h.press("alt+m")
	h.expect("Annulla", "Cerca avanti", "Vai alla riga")
	h.press("esc")

	// Back to English, and to the language of the system.
	h.set(func(g *settings.Global) { g.Language = "en" })
	h.draw()
	h.expect("Edit", "Settings", "Explorer", "This folder is not a git")
	h.reject("Modifica", "Esplora")
	if label := h.a.current().git.ops.Label; label != "Operations" {
		t.Errorf("label = %q", label)
	}
	t.Setenv("LC_ALL", "it_IT.UTF-8")
	h.set(func(g *settings.Global) { g.Language = "" })
	h.draw()
	h.expect("Modifica")
	t.Setenv("LC_ALL", "C")
	h.set(func(g *settings.Global) { g.Language = "" })
	h.draw()
	h.expect("Edit")

	// A language that is not installed is refused, and nothing changes.
	if err := h.setErr(func(g *settings.Global) { g.Language = "xx" }); err == nil ||
		!strings.Contains(err.Error(), `The language "xx" is not installed.`) {
		t.Errorf("error = %v", err)
	}
	if h.a.config.Language != "" {
		t.Errorf("language = %q", h.a.config.Language)
	}
}
