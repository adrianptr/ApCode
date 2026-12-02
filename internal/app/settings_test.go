package app

import (
	"github.com/aptecstudio/apcode/internal/settings"
)

// setErr changes the settings of the user as the settings window does, and
// returns the error.
func (h *harness) setErr(change func(*settings.Global)) error {
	h.t.Helper()
	g := cloneGlobal(h.a.config)
	change(&g)
	p := h.a.current()
	var proj settings.Project
	if p != nil {
		proj = p.config
	}
	err := h.a.applySettings(p, g, proj)
	h.draw()
	return err
}

// set changes the settings of the user, and fails if they are refused.
func (h *harness) set(change func(*settings.Global)) {
	h.t.Helper()
	if err := h.setErr(change); err != nil {
		h.t.Fatal(err)
	}
}

// section returns a section of the open window of the settings.
func (h *harness) section(i int) formSection {
	h.t.Helper()
	if h.a.settings == nil {
		h.t.Fatal("the settings are not open")
	}
	return h.a.settings.sections[i]
}
