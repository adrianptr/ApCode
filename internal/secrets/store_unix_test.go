//go:build !darwin && !windows

package secrets

import (
	"os"
	"path/filepath"
	"testing"
)

// TestSecretTool runs the store against a script that behaves as secret-tool.
func TestSecretTool(t *testing.T) {
	dir := t.TempDir()
	data := filepath.Join(dir, "data")
	if err := os.MkdirAll(data, 0o755); err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
# service and account are the last four arguments.
cmd="$1"
for last; do :; done
account="$last"
case "$cmd" in
store) cat > "` + data + `/$account" ;;
lookup) [ -f "` + data + `/$account" ] && cat "` + data + `/$account" || exit 1 ;;
clear) rm -f "` + data + `/$account" ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "secret-tool"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	s := System()
	if !s.Available() {
		t.Fatal("the store is not available")
	}
	if _, err := s.Get("web"); err != ErrNotFound {
		t.Errorf("a missing key: %v", err)
	}
	if err := s.Set("web", "sk-test-123"); err != nil {
		t.Fatal(err)
	}
	if v, err := s.Get("web"); err != nil || v != "sk-test-123" {
		t.Errorf("get: %q %v", v, err)
	}
	if err := s.Delete("web"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get("web"); err != ErrNotFound {
		t.Errorf("after delete: %v", err)
	}
	// Without the command the store is not available.
	t.Setenv("PATH", t.TempDir())
	if System().Available() {
		t.Error("available without secret-tool")
	}
}
