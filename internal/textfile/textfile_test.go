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
