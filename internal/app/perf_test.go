package app

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aptecstudio/apcode/internal/screen"
	"github.com/aptecstudio/apcode/internal/state"
)

// These benchmarks measure the program on big inputs: a project of 50000
// files and a file of 500000 lines. They run with
//
//	go test -run '^$' -bench Large -benchtime 3x ./internal/app
//
// and with -cpuprofile to find what is slow.

// largeProject makes a project of dirs folders with perDir files each.
func largeProject(b *testing.B, dirs, perDir int) string {
	b.Helper()
	root := filepath.Join(b.TempDir(), "big")
	for d := range dirs {
		dir := filepath.Join(root, fmt.Sprintf("pkg%04d", d))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			b.Fatal(err)
		}
		for f := range perDir {
			name := filepath.Join(dir, fmt.Sprintf("file%03d.go", f))
			if err := os.WriteFile(name, []byte("package x\n"), 0o644); err != nil {
				b.Fatal(err)
			}
		}
	}
	return root
}

func benchApp(b *testing.B, root string) *App {
	b.Helper()
	a, err := New(state.Store{Dir: b.TempDir()}, nil)
	if err != nil {
		b.Fatal(err)
	}
	a.inline = true
	if err := a.open(root); err != nil {
		b.Fatal(err)
	}
	return a
}

func BenchmarkLargeProjectOpen(b *testing.B) {
	root := largeProject(b, 500, 100)
	buf := screen.NewBuffer(120, 40)
	b.ResetTimer()
	for b.Loop() {
		a := benchApp(b, root)
		a.ui.Draw(buf)
	}
}

func BenchmarkLargeProjectExpandAll(b *testing.B) {
	root := largeProject(b, 500, 100)
	a := benchApp(b, root)
	buf := screen.NewBuffer(120, 40)
	a.ui.Draw(buf)
	b.ResetTimer()
	for b.Loop() {
		p := a.current()
		for _, n := range p.tree.root.children {
			p.tree.expand(n)
		}
		p.tree.build()
		a.ui.Draw(buf)
		for _, n := range p.tree.root.children {
			n.expanded = false
		}
		p.tree.build()
	}
}

func BenchmarkLargeProjectRefresh(b *testing.B) {
	root := largeProject(b, 500, 100)
	a := benchApp(b, root)
	p := a.current()
	for _, n := range p.tree.root.children[:100] {
		p.tree.expand(n)
	}
	p.tree.build()
	buf := screen.NewBuffer(120, 40)
	a.ui.Draw(buf)
	b.ResetTimer()
	for b.Loop() {
		p.tree.refresh()
		a.ui.Draw(buf)
	}
}

func BenchmarkLargeProjectGit(b *testing.B) {
	if _, err := exec.LookPath("git"); err != nil {
		b.Skip("no git")
	}
	root := largeProject(b, 500, 100)
	cmd := exec.Command("git", "init", "-q")
	cmd.Dir = root
	if err := cmd.Run(); err != nil {
		b.Fatal(err)
	}
	a := benchApp(b, root)
	buf := screen.NewBuffer(120, 40)
	b.ResetTimer()
	for b.Loop() {
		a.refreshGit()
		a.ui.Draw(buf)
	}
}

func BenchmarkLargeFileOpenAndEdit(b *testing.B) {
	var text strings.Builder
	for i := range 500000 {
		fmt.Fprintf(&text, "func f%d() int { return %d } // comment\n", i, i)
	}
	root := filepath.Join(b.TempDir(), "p")
	os.MkdirAll(root, 0o755)
	os.WriteFile(filepath.Join(root, "big.go"), []byte(text.String()), 0o644)
	a := benchApp(b, root)
	buf := screen.NewBuffer(120, 40)

	b.Run("open", func(b *testing.B) {
		for b.Loop() {
			p := a.current()
			p.docs = nil
			p.openFile("big.go")
			a.ui.Draw(buf)
		}
	})
	b.Run("edit", func(b *testing.B) {
		p := a.current()
		p.docs = nil
		p.openFile("big.go")
		a.ui.Draw(buf)
		d := p.document()
		d.edit.GoTo(250000, 1)
		a.ui.Draw(buf)
		b.ResetTimer()
		for b.Loop() {
			d.edit.Insert("x")
			a.ui.Draw(buf)
		}
	})
	b.Run("scroll", func(b *testing.B) {
		p := a.current()
		d := p.document()
		d.edit.GoTo(1, 1)
		a.ui.Draw(buf)
		b.ResetTimer()
		line := 1
		for b.Loop() {
			line = (line + 3000) % 500000
			d.edit.GoTo(line+1, 1)
			a.ui.Draw(buf)
		}
	})

}
