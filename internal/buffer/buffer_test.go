package buffer

import (
	"bytes"
	"math/rand"
	"strings"
	"testing"
)

func check(t *testing.T, b *Buffer, want string) {
	t.Helper()
	if got := b.String(); got != want {
		t.Fatalf("text = %q, want %q", got, want)
	}
	lines := strings.Split(want, "\n")
	if b.Lines() != len(lines) || b.Len() != len(want) {
		t.Fatalf("lines %d len %d for %q", b.Lines(), b.Len(), want)
	}
	start := 0
	for i, line := range lines {
		if b.LineStart(i) != start || b.Line(i) != line || b.LineOf(start) != i ||
			b.LineOf(start+len(line)) != i {
			t.Fatalf("line %d of %q: start %d (want %d), text %q", i, want, b.LineStart(i), start, b.Line(i))
		}
		start += len(line) + 1
	}
}

func TestEmpty(t *testing.T) {
	var zero Buffer
	zero.index()
	check(t, &zero, "")
	check(t, New(""), "")
	check(t, New("a\n"), "a\n")
}

// TestRandomEdits compares the buffer with a plain string.
func TestRandomEdits(t *testing.T) {
	random := rand.New(rand.NewSource(1))
	text := "first line\nsecond è\n\nfourth\n"
	b := New(text)

	for range 3000 {
		at := random.Intn(len(text) + 1)
		if random.Intn(2) == 0 {
			insert := []string{"x", "\n", "ab\ncd", "漢", "\n\n"}[random.Intn(5)]
			b.Insert(at, insert)
			text = text[:at] + insert + text[at:]
		} else {
			n := min(random.Intn(6), len(text)-at)
			b.Delete(at, n)
			text = text[:at] + text[at+n:]
		}
		check(t, b, text)

		i, j := random.Intn(len(text)+1), random.Intn(len(text)+1)
		if i > j {
			i, j = j, i
		}
		if got := b.Slice(i, j); got != text[i:j] {
			t.Fatalf("Slice(%d, %d) = %q, want %q", i, j, got, text[i:j])
		}
	}

	var out bytes.Buffer
	if _, err := b.WriteTo(&out); err != nil || out.String() != text {
		t.Errorf("WriteTo wrote %d bytes, %v", out.Len(), err)
	}
}

func TestTypingGrowsOnePiece(t *testing.T) {
	b := New("ab")
	for i, r := range "hello" {
		b.Insert(1+i, string(r))
	}
	if len(b.pieces) != 3 {
		t.Errorf("pieces = %d, want 3", len(b.pieces))
	}
	check(t, b, "ahellob")
}

func BenchmarkTyping(b *testing.B) {
	buf := New(strings.Repeat("a line of text\n", 100000))
	at := buf.Len() / 2
	for b.Loop() {
		buf.Insert(at, "x")
		at++
		buf.Line(buf.LineOf(at))
	}
}
