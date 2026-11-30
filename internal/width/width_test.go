package width

import "testing"

func TestRune(t *testing.T) {
	tests := []struct {
		name string
		r    rune
		want int
	}{
		{"ascii", 'a', 1},
		{"space", ' ', 1},
		{"escape", 0x1B, 0},
		{"delete", 0x7F, 0},
		{"c1 control", 0x9B, 0},
		{"accented", 'è', 1},
		{"soft hyphen", 0x00AD, 1},
		{"combining acute", 0x0301, 0},
		{"zero width joiner", 0x200D, 0},
		{"variation selector", 0xFE0F, 0},
		{"box drawing", '─', 1},
		{"cjk", '漢', 2},
		{"hiragana", 'あ', 2},
		{"hangul syllable", '한', 2},
		{"full width latin", 'Ａ', 2},
		{"supplementary ideograph", 0x20000, 2},
		{"wide symbol", 0x1F600, 2},
	}
	for _, tt := range tests {
		if got := Rune(tt.r); got != tt.want {
			t.Errorf("%s: Rune(%U) = %d, want %d", tt.name, tt.r, got, tt.want)
		}
	}
}

func TestString(t *testing.T) {
	if got, want := String("a漢é"), 4; got != want {
		t.Errorf("String() = %d, want %d", got, want)
	}
}

func TestTableOrder(t *testing.T) {
	for i, s := range wide {
		if s.lo > s.hi || i > 0 && s.lo <= wide[i-1].hi {
			t.Fatalf("entry %d is out of order: %U to %U", i, s.lo, s.hi)
		}
	}
}
