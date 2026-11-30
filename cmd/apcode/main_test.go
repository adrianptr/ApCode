package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRunVersion(t *testing.T) {
	var stdout, stderr bytes.Buffer

	if code := run([]string{"--version"}, &stdout, &stderr); code != 0 {
		t.Fatalf("run returned %d, want 0", code)
	}
	if !strings.HasPrefix(stdout.String(), "ApCode ") {
		t.Errorf("unexpected output %q", stdout.String())
	}
}

func TestRunHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer

	if code := run([]string{"--help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("run returned %d, want 0", code)
	}
	if !strings.Contains(stderr.String(), "usage: apcode") {
		t.Errorf("help text missing, got %q", stderr.String())
	}
}
