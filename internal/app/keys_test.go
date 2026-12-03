package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aptecstudio/apcode/internal/secrets"
	"github.com/aptecstudio/apcode/internal/settings"
)

// memoryKeys is a key store of the tests.
type memoryKeys struct {
	keys map[string]string
	fail bool
}

func (m *memoryKeys) Available() bool { return true }
func (m *memoryKeys) Get(a string) (string, error) {
	if v, ok := m.keys[a]; ok {
		return v, nil
	}
	return "", secrets.ErrNotFound
}
func (m *memoryKeys) Set(a, v string) error {
	if m.fail {
		return errors.New("the store is locked")
	}
	m.keys[a] = v
	return nil
}
func (m *memoryKeys) Delete(a string) error { delete(m.keys, a); return nil }

// keyHarness makes a profile that needs a key from a variable.
func keyHarness(t *testing.T) (*harness, *[]*fakeAgent, *memoryKeys) {
	t.Helper()
	started := fakeBackend(t)
	t.Setenv("APCODE_TEST_AGENT_KEY", "")
	h := start(t)
	store := &memoryKeys{keys: map[string]string{}}
	h.a.keys = secrets.New(store)
	h.profiles("web")
	h.set(func(g *settings.Global) { g.Agents.Profiles[0].CredentialsEnv = "APCODE_TEST_AGENT_KEY" })
	return h, started, store
}

func TestAgentAsksForTheKey(t *testing.T) {
	h, started, store := keyHarness(t)

	// Without the variable or a stored key, a window asks, and hides the text.
	h.press("f4")
	h.expect("Key for web", "web needs a key", "Remember it in the key store", "web (stopped)")
	if len(*started) != 0 {
		t.Fatal("the agent started without a key")
	}
	h.press("enter")
	h.expect("The key is empty.")
	h.typeText("sk-secret-123")
	h.expect("*************")
	h.reject("sk-secret-123")
	h.press("tab", "tab")
	h.press("enter")
	if len(*started) != 1 || (*started)[0].key != "sk-secret-123" {
		t.Fatalf("started %d", len(*started))
	}
	h.expect("web (ready)")
	if store.keys["env:APCODE_TEST_AGENT_KEY"] != "sk-secret-123" {
		t.Errorf("store %v", store.keys)
	}
	if data := string(mustRead(t, h.root)); strings.Contains(data, "sk-secret-123") {
		t.Error("the key reached a file of the project")
	}

	// A second agent finds the key, and does not ask.
	h.press("f4")
	h.reject("Key for web")
	if len(*started) != 2 || (*started)[1].key != "sk-secret-123" {
		t.Errorf("started %d", len(*started))
	}
}

func TestAgentKeyChoices(t *testing.T) {
	h, started, store := keyHarness(t)

	// A key that is not remembered stays in the memory of the session.
	h.press("f4")
	h.typeText("temp-key")
	h.press("tab", "space")
	h.press("enter")
	if len(*started) != 1 || len(store.keys) != 0 {
		t.Fatalf("started %d, store %v", len(*started), store.keys)
	}
	h.press("f4")
	if len(*started) != 2 || (*started)[1].key != "temp-key" {
		t.Errorf("the key of the session was not used: %d", len(*started))
	}

	// The variable wins over what is kept.
	t.Setenv("APCODE_TEST_AGENT_KEY", "from-env")
	h.press("f4")
	if len(*started) != 3 || (*started)[2].key != "from-env" {
		t.Errorf("the variable was not used: %d", len(*started))
	}
}

func TestAgentKeyCancelledAndStoreFails(t *testing.T) {
	h, started, store := keyHarness(t)
	p := h.a.current()

	// Cancelling leaves the agent stopped, and Restart asks again.
	h.press("f4")
	h.press("esc")
	h.expect("web (stopped)")
	if len(*started) != 0 || len(p.agents) != 1 {
		t.Fatalf("started %d, panels %d", len(*started), len(p.agents))
	}
	h.press("alt+a", "r")
	h.expect("Key for web")
	store.fail = true
	h.typeText("k")
	h.press("tab", "tab", "enter")
	h.expect("The key store failed: the store is locked", "kept only while ApCode is open")
	h.press("enter")
	if len(*started) != 1 || (*started)[0].key != "k" {
		t.Errorf("started %d", len(*started))
	}
}

func TestSettingsSetAndForgetKey(t *testing.T) {
	h, _, store := keyHarness(t)
	store.keys["env:APCODE_TEST_AGENT_KEY"] = "kept"
	h.a.keys.Save("env:APCODE_TEST_AGENT_KEY", "kept", true)

	h.press("f9", "down", "down", "down", "down", "down", "down")
	h.expect("Agents", "Set Key...", "Forget Key")
	// Forget Key is the sixth control of the section: the list, four buttons,
	// Set Key, then it.
	h.press("tab", "tab", "tab", "tab", "tab", "tab", "tab", "enter")
	h.expect("The key of web was forgotten.")
	if len(store.keys) != 0 {
		t.Errorf("store %v", store.keys)
	}
	if _, ok := h.a.keys.Lookup("env:APCODE_TEST_AGENT_KEY"); ok {
		t.Error("the key is still found")
	}
}

// mustRead gives the content of the settings of the project, to check that no
// key was written there.
func mustRead(t *testing.T, root string) []byte {
	t.Helper()
	data, _ := os.ReadFile(filepath.Join(root, ".apcode", "config.json"))
	return data
}
