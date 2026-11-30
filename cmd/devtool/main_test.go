package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"io"
	"testing"
)

var testFiles = []file{{name: "apcode", mode: 0o755, data: []byte("binary")}}

func TestWriteTarGz(t *testing.T) {
	var b bytes.Buffer
	if err := writeTarGz(&b, "dir", testFiles); err != nil {
		t.Fatal(err)
	}

	gz, err := gzip.NewReader(&b)
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	header, err := tr.Next()
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(tr)
	if err != nil {
		t.Fatal(err)
	}
	if header.Name != "dir/apcode" || header.Mode != 0o755 || string(data) != "binary" {
		t.Errorf("entry = %q %o %q", header.Name, header.Mode, data)
	}
}

func TestWriteZip(t *testing.T) {
	var b bytes.Buffer
	if err := writeZip(&b, "dir", testFiles); err != nil {
		t.Fatal(err)
	}

	zr, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if len(zr.File) != 1 || zr.File[0].Name != "dir/apcode" || zr.File[0].Mode().Perm() != 0o755 {
		t.Errorf("unexpected entries %v", zr.File)
	}
}

func TestVersionFormat(t *testing.T) {
	for version, want := range map[string]bool{
		"0.1.0": true, "1.0.0-rc.1": true,
		"v0.1.0": false, "0.1": false, "0.1.0 -x": false, "": false,
	} {
		if got := versionFormat.MatchString(version); got != want {
			t.Errorf("match %q = %t, want %t", version, got, want)
		}
	}
}
