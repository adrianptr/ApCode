package notes

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNotes(t *testing.T) {
	root := t.TempDir()
	if got, err := Read(root); got != "" || err != nil {
		t.Errorf("no notes: %q, %v", got, err)
	}
	if err := Write(root, "first"); err != nil {
		t.Fatal(err)
	}
	if got, err := Read(root); got != "first" || err != nil {
		t.Errorf("%q, %v", got, err)
	}
	if err := Write(root, strings.Repeat("x", Max+1)); err == nil {
		t.Error("notes that are too long were saved")
	}
}

func TestLinksAreRefused(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "private")
	if err := os.WriteFile(outside, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	file, folder := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(file, ".apcode"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(file, ".apcode", "context.md")); err != nil {
		t.Skip("no links:", err)
	}
	if err := os.Symlink(filepath.Dir(outside), filepath.Join(folder, ".apcode")); err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{file, folder} {
		if got, err := Read(root); got != "" || err == nil {
			t.Errorf("read through a link: %q, %v", got, err)
		}
		if err := Write(root, "changed"); err == nil {
			t.Error("wrote through a link")
		}
	}
	if data, _ := os.ReadFile(outside); string(data) != "secret" {
		t.Errorf("the file outside changed: %q", data)
	}
}
