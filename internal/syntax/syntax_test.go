package syntax

import (
	"reflect"
	"strings"
	"testing"
)

// mark shows the spans of a text: each line becomes the same line with every
// span between braces, preceded by the letter of its kind.
func mark(t *testing.T, file, text string) string {
	t.Helper()
	l := ForFile(file, "")
	if l == nil {
		t.Fatalf("no language for %s", file)
	}
	var out []string
	var state State
	for _, line := range strings.Split(text, "\n") {
		var spans []Span
		spans, state = l.Line(line, state)
		var b strings.Builder
		at := 0
		for _, s := range spans {
			b.WriteString(line[at:s.Start])
			b.WriteByte(" kscnar"[s.Kind])
			b.WriteString("{" + line[s.Start:s.End] + "}")
			at = s.End
		}
		b.WriteString(line[at:])
		out = append(out, b.String())
	}
	return strings.Join(out, "\n")
}

func TestLanguages(t *testing.T) {
	tests := []struct{ file, in, want string }{
		{"a.go", "func f() int { return 0x1F } // x", "k{func} f() k{int} { k{return} n{0x1F} } c{// x}"},
		{"a.go", "s := \"a\\\"b\" + 'c' /* d\ne */ x := `f\ng`", "s := s{\"a\\\"b\"} + s{'c'} c{/* d}\nc{e */} x := s{`f}\ns{g`}"},
		{"a.rs", "fn f<'a>(x: &'a str) { 'y' }", "k{fn} f<'a>(x: &'a k{str}) { s{'y'} }"},
		{"a.py", "def f(): '''doc\nmore''' # c", "k{def} f(): s{'''doc}\ns{more'''} c{# c}"},
		{"a.sh", "echo ${#x} $# # c\necho \"a\nb\" fi", "k{echo} ${#x} $# c{# c}\nk{echo} s{\"a}\ns{b\"} k{fi}"},
		{"a.sql", "SELECT 'a' -- b", "k{SELECT} s{'a'} c{-- b}"},
		{"a.js", "const $x = `a${1}`; // b", "k{const} $x = s{`a${1}`}; c{// b}"},
		{"a.ts", "interface A { b: number }", "k{interface} A { b: k{number} }"},
		{"a.c", "#include <a.h> /* b */", "k{#include} <a.h> c{/* b */}"},
		{"a.cpp", "class A { virtual void f(); };", "k{class} A { k{virtual} k{void} f(); };"},
		{"a.java", "public class A {}", "k{public} k{class} A {}"},
		{"a.php", "$a = NULL; # b", "$a = k{NULL}; c{# b}"},
		{"a.json", `{"a": 12.5, "b": true}`, `{s{"a"}: n{12.5}, s{"b"}: k{true}}`},
		{"a.css", ".a { color: red; margin-top: 2px } /* c */", ".a { k{color}: red; k{margin-top}: n{2px} } c{/* c */}"},
		{"a.scss", "@mixin a { $b: 1; } // c", "k{@mixin} a { $b: n{1}; } c{// c}"},
		{"a.yml", "- name: \"x\" # c\n  on: true\nurl: http://a#b", "- k{name}: s{\"x\"} c{# c}\n  k{on}: k{true}\nk{url}: http://a#b"},
		{"a.diff", "@@ -1 +1 @@\n-a\n+b\n c", "n{@@ -1 +1 @@}\nr{-a}\na{+b}\n c"},
		{"a.toml", "[a.b]\nkey = 1 # c", "k{[a.b]}\nk{key }= n{1} c{# c}"},
		{"a.ini", "; c\n[s]\nk=v", "c{; c}\nk{[s]}\nk{k}=v"},
		{"a.md", "# T\n- `a` **b**\n```\ncode\n```\ntext", "k{# T}\nn{-} s{`a`} k{**b**}\ns{```}\ns{code}\ns{```}\ntext"},
		{"b.html", "<script>var a = 1; /*\n*/ \"x\"</SCRIPT><p>var</p>", "k{<script}k{>}k{var} a = n{1}; c{/*}\nc{*/} s{\"x\"}k{</SCRIPT}k{>}k{<p}k{>}vark{</p}k{>}"},
		{"c.html", "<style type='a'>\n.a { color: red }\n</style><script/>if", "k{<style} type=s{'}s{a'}k{>}\n.a { k{color}: red }\nk{</style}k{>}k{<script}k{/}k{>}if"},
		{"d.html", "<script type=\"application/json\">{\"a\": 1}</script>", "k{<script} type=s{\"}s{application/json\"}k{>}{s{\"a\"}: n{1}}k{</script}k{>}"},
		{"e.html", "<script lang=ts>let a: number</script>", "k{<script} lang=s{ts}k{>}k{let} a: k{number}k{</script}k{>}"},
		{"f.html", "<script type=\"module\">if</script><script type=\"text/template\">if</script>", "k{<script} type=s{\"}s{module\"}k{>}k{if}k{</script}k{>}k{<script} type=s{\"}s{text/template\"}k{>}ifk{</script}k{>}"},
		{"g.html", "<p style=\"color: red;\n margin-top: 2px\" id='a'>", "k{<p} style=s{\"}k{color}: red;\n k{margin-top}: n{2px}s{\"} id=s{'}s{a'}k{>}"},
		{"a.html", "<p class=\"a\nb\">x &amp; <!-- c\n--></p>", "k{<p} class=s{\"}s{a}\ns{b\"}k{>}x n{&amp;} c{<!--}c{ c}\nc{-->}k{</p}k{>}"},
	}
	for _, tt := range tests {
		if got := mark(t, tt.file, tt.in); got != tt.want {
			t.Errorf("%s:\n got %q\nwant %q", tt.file, got, tt.want)
		}
	}
}

func TestForFile(t *testing.T) {
	for _, tt := range []struct{ file, first, want string }{
		{"/a/Main.GO", "", "go"},
		{".bashrc", "", "shell"},
		{"run", "#!/usr/bin/env python3", "python"},
		{"run", "#!/bin/sh", "shell"},
		{"notes.txt", "", ""},
	} {
		got := ""
		if l := ForFile(tt.file, tt.first); l != nil {
			got = l.Name
		}
		if got != tt.want {
			t.Errorf("ForFile(%q, %q) = %q, want %q", tt.file, tt.first, got, tt.want)
		}
	}
}

// FuzzLanguages checks that spans are always ordered and inside the line.
func FuzzLanguages(f *testing.F) {
	f.Add("a \"b\\", 1)
	f.Add("<a b='<!--&x;", 2)
	f.Add("<script>/*</style></script><style>", 45)
	f.Add("```'''\"\"\"/*[a]=\\é", 3)
	languages := []*Language{}
	seen := map[*Language]bool{}
	for _, l := range byExtension {
		if !seen[l] {
			seen[l] = true
			languages = append(languages, l)
		}
	}
	f.Fuzz(func(t *testing.T, line string, state int) {
		for _, l := range languages {
			first, next := l.Line(line, State(state%200))
			second, _ := l.Line(line, next)
			for _, spans := range [][]Span{first, second} {
				at := 0
				for _, s := range spans {
					if s.Start < at || s.End <= s.Start || s.End > len(line) {
						t.Fatalf("%s: bad spans %v for %q", l.Name, spans, line)
					}
					at = s.End
				}
			}
		}
	})
}

func TestStateIsStable(t *testing.T) {
	l := ForFile("a.go", "")
	_, state := l.Line("/*", 0)
	spans, next := l.Line("", state)
	if next != state || !reflect.DeepEqual(spans, []Span(nil)) {
		t.Errorf("an empty line inside a comment gives %v, %d", spans, next)
	}
}
