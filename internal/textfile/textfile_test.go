package textfile

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	tests := []struct {
		name   string
		data   string
		text   string
		format Format
	}{
		{"empty", "", "", Format{}},
		{"unix", "a è\nb\n", "a è\nb\n", Format{}},
		{"no final newline", "a\nb", "a\nb", Format{}},
		{"windows", "a\r\nb\r\n", "a\nb\n", Format{CRLF: true}},
		{"mixed", "a\r\nb\nc\r\n", "a\r\nb\nc\r\n", Format{}},
		{"bom", "\xEF\xBB\xBFa\n", "a\n", Format{Encoding: UTF8BOM}},
		{"utf-16le", "\xFF\xFEa\x00\n\x00", "a\n", Format{Encoding: UTF16LE}},
		{"utf-16be", "\xFE\xFF\x00a\xD8\x3D\xDE\x00", "a\U0001F600", Format{Encoding: UTF16BE}},
		{"latin-1", "caf\xE9\n", "café\n", Format{Encoding: Latin1}},
	}
	for _, tt := range tests {
		text, format, err := Decode([]byte(tt.data))
		if err != nil || text != tt.text || format != tt.format {
			t.Errorf("%s: Decode = %q, %+v, %v", tt.name, text, format, err)
			continue
		}
		data, err := Encode(text, format)
		if err != nil || string(data) != tt.data {
			t.Errorf("%s: Encode = %q, %v", tt.name, data, err)
		}
	}
}

func TestRefused(t *testing.T) {
	for _, data := range []string{"a\x00b", "\xFF\xFEa", "\xFF\xFE\x00\xD8"} {
		if _, _, err := Decode([]byte(data)); !errors.Is(err, ErrBinary) {
			t.Errorf("Decode(%q) = %v", data, err)
		}
	}
	if _, err := Encode("漢", Format{Encoding: Latin1}); err == nil {
		t.Error("latin-1 accepted a character it cannot store")
	}
	if _, _, _, err := Read(t.TempDir()); !errors.Is(err, ErrNotRegular) {
		t.Errorf("Read of a folder = %v", err)
	}
}

func TestWrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "f")

	stamp, err := Write(path, "a\n", Format{CRLF: true})
	if err != nil {
		t.Fatal(err)
	}
	if current, err := Current(path); err != nil || current != stamp {
		t.Errorf("stamp changed: %v", err)
	}
	text, format, _, err := Read(path)
	if err != nil || text != "a\n" || !format.CRLF {
		t.Errorf("Read = %q, %+v, %v", text, format, err)
	}

	link := filepath.Join(dir, "link")
	if os.Symlink("f", link) == nil {
		if _, err := Write(link, "b", Format{}); err != nil {
			t.Fatal(err)
		}
		info, err := os.Lstat(link)
		if err != nil || info.Mode().IsRegular() {
			t.Error("the link was replaced by a file")
		}
		if text, _, _, _ := Read(path); text != "b" {
			t.Errorf("target = %q", text)
		}
	}

	if entries, _ := os.ReadDir(dir); len(entries) > 2 {
		t.Errorf("temporary files were left: %v", entries)
	}
}

func TestWriteReadOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permissions differ")
	}
	path := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(path, []byte("keep"), 0o444); err != nil {
		t.Fatal(err)
	}
	if _, err := Write(path, "no", Format{}); err == nil {
		t.Error("a read only file was replaced")
	}
}

func TestNamesAndWriteEdges(t *testing.T) {
	for e, want := range map[Encoding]string{UTF8: "utf-8", UTF8BOM: "utf-8 bom", UTF16LE: "utf-16le", UTF16BE: "utf-16be", Latin1: "latin-1"} {
		if e.String() != want {
			t.Errorf("%d: %q", e, e.String())
		}
	}
	if (Format{}).EOL() != "lf" || (Format{CRLF: true}).EOL() != "crlf" {
		t.Error("EOL")
	}

	dir := t.TempDir()
	// A folder is not a file, for reading, for the stamp and for writing.
	if _, _, _, err := Read(dir); err != ErrNotRegular {
		t.Errorf("Read(dir) = %v", err)
	}
	if _, err := Current(dir); err != ErrNotRegular {
		t.Errorf("Current(dir) = %v", err)
	}
	if _, err := Write(dir, "x", Format{}); err == nil {
		t.Error("a folder was written")
	}
	if _, err := Current(filepath.Join(dir, "missing")); err == nil {
		t.Error("the stamp of a missing file")
	}

	// A file without the permission to write is not replaced.
	path := filepath.Join(dir, "ro.txt")
	if err := os.WriteFile(path, []byte("old"), 0o444); err != nil {
		t.Fatal(err)
	}
	if os.Getuid() != 0 {
		if _, err := Write(path, "new", Format{}); err == nil {
			t.Error("a read only file was replaced")
		}
	}
	// A link is followed, and the target keeps its permissions.
	target := filepath.Join(dir, "target.txt")
	os.WriteFile(target, []byte("old"), 0o600)
	link := filepath.Join(dir, "link.txt")
	if err := os.Symlink(target, link); err == nil {
		if _, err := Write(link, "through the link", Format{}); err != nil {
			t.Fatal(err)
		}
		if data, _ := os.ReadFile(target); string(data) != "through the link" {
			t.Errorf("target %q", data)
		}
		if info, _ := os.Stat(target); info.Mode().Perm() != 0o600 {
			t.Errorf("mode %v", info.Mode())
		}
		if info, _ := os.Lstat(link); info.Mode()&os.ModeSymlink == 0 {
			t.Error("the link was replaced")
		}
	}
	// The stamp changes with the content.
	a, _ := Write(filepath.Join(dir, "s.txt"), "one", Format{})
	b, _ := Write(filepath.Join(dir, "s.txt"), "two", Format{})
	if a == b {
		t.Error("the stamps are equal")
	}
	if cur, _ := Current(filepath.Join(dir, "s.txt")); cur != b {
		t.Error("Current differs from Write")
	}
}
