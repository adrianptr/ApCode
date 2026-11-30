// Package width reports how many terminal cells a character takes.
package width

import (
	"slices"
	"unicode"
)

//go:generate go run gen.go

// Rune returns the number of cells taken by r: 0 for control characters,
// combining marks and other invisible characters, 2 for wide and full width
// characters, and 1 for everything else. Characters of ambiguous East Asian
// width take one cell.
func Rune(r rune) int {
	switch {
	case r >= 0x20 && r < 0x7F:
		return 1
	case unicode.IsControl(r):
		return 0
	case r == 0x00AD: // The soft hyphen is a format character, but visible.
		return 1
	case unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf):
		return 0
	case r >= 0x1160 && r <= 0x11FF: // Hangul medial vowels and final consonants.
		return 0
	case isWide(r):
		return 2
	}
	return 1
}

// String returns the number of cells taken by s.
func String(s string) int {
	n := 0
	for _, r := range s {
		n += Rune(r)
	}
	return n
}

func isWide(r rune) bool {
	_, found := slices.BinarySearchFunc(wide[:], r, func(s struct{ lo, hi rune }, r rune) int {
		switch {
		case s.hi < r:
			return -1
		case s.lo > r:
			return 1
		}
		return 0
	})
	return found
}
