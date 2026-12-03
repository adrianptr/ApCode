// Package screen holds a grid of character cells and draws it on a terminal,
// sending only what changed.
package screen

import "strings"

type colorKind uint8

const (
	kindDefault colorKind = iota
	kindIndex
	kindRGB
)

// Color is a foreground or background color. The zero value is the default
// color of the terminal.
type Color struct {
	kind    colorKind
	r, g, b uint8 // For an indexed color, r is the index.
}

// The 16 standard colors.
var (
	Black         = Index(0)
	Red           = Index(1)
	Green         = Index(2)
	Brown         = Index(3)
	Blue          = Index(4)
	Magenta       = Index(5)
	Cyan          = Index(6)
	LightGray     = Index(7)
	DarkGray      = Index(8)
	BrightRed     = Index(9)
	BrightGreen   = Index(10)
	Yellow        = Index(11)
	BrightBlue    = Index(12)
	BrightMagenta = Index(13)
	BrightCyan    = Index(14)
	White         = Index(15)
)

// Index returns a color of the 256 color palette. The first 16 are the
// standard colors.
func Index(i uint8) Color {
	return Color{kind: kindIndex, r: i}
}

// RGB returns a true color.
func RGB(r, g, b uint8) Color {
	return Color{kind: kindRGB, r: r, g: g, b: b}
}

// Level is the number of colors that a terminal can show.
type Level int

// The color levels.
const (
	Colors16 Level = iota
	Colors256
	TrueColor
)

// String returns a short description of the level.
func (l Level) String() string {
	switch l {
	case Colors256:
		return "256 colors"
	case TrueColor:
		return "true color"
	}
	return "16 colors"
}

// DetectLevel guesses the color level of the terminal from the environment.
// The goos argument is the operating system, as in runtime.GOOS.
func DetectLevel(goos string, getenv func(string) string) Level {
	colorTerm := strings.ToLower(getenv("COLORTERM"))
	name := strings.ToLower(getenv("TERM"))

	switch {
	case name == "linux" || name == "dumb":
		return Colors16
	case colorTerm == "truecolor" || colorTerm == "24bit":
		return TrueColor
	case strings.HasSuffix(name, "-direct"):
		return TrueColor
	}

	switch getenv("TERM_PROGRAM") {
	case "iTerm.app", "vscode":
		return TrueColor
	case "Apple_Terminal":
		return Colors256
	}

	switch {
	case getenv("WT_SESSION") != "":
		return TrueColor
	case strings.Contains(name, "256color"):
		return Colors256
	case goos == "windows" && name == "":
		// The console with virtual terminal processing accepts true color.
		return TrueColor
	}
	return Colors16
}

// standard holds the usual values of the 16 standard colors, used to find the
// closest one.
var standard = [16][3]uint8{
	{0, 0, 0}, {170, 0, 0}, {0, 170, 0}, {170, 85, 0},
	{0, 0, 170}, {170, 0, 170}, {0, 170, 170}, {170, 170, 170},
	{85, 85, 85}, {255, 85, 85}, {85, 255, 85}, {255, 255, 85},
	{85, 85, 255}, {255, 85, 255}, {85, 255, 255}, {255, 255, 255},
}

// cube holds the intensities of the 6 x 6 x 6 color cube of the 256 color
// palette.
var cube = [6]uint8{0, 95, 135, 175, 215, 255}

// convert returns the color closest to c that the level can show.
func (c Color) convert(level Level) Color {
	switch {
	case c.kind == kindDefault || level == TrueColor:
		return c
	case c.kind == kindIndex && (level == Colors256 || c.r < 16):
		return c
	}

	r, g, b := c.values()
	if level == Colors256 {
		return Index(nearest256(r, g, b))
	}
	best := 0
	for i, s := range standard {
		if distance(r, g, b, s) < distance(r, g, b, standard[best]) {
			best = i
		}
	}
	return Index(uint8(best))
}

// Components returns the red, green and blue components of a color, and false
// for the default color of the terminal, which has none known.
func (c Color) Components() (r, g, b uint8, ok bool) {
	if c.kind == kindDefault {
		return 0, 0, 0, false
	}
	r, g, b = c.values()
	return r, g, b, true
}

// values returns the red, green and blue components of c.
func (c Color) values() (r, g, b uint8) {
	switch {
	case c.kind == kindRGB:
		return c.r, c.g, c.b
	case c.r < 16:
		s := standard[c.r]
		return s[0], s[1], s[2]
	case c.r < 232:
		i := c.r - 16
		return cube[i/36], cube[i/6%6], cube[i%6]
	}
	v := 8 + 10*(c.r-232)
	return v, v, v
}

// nearest256 finds the closest color of the cube or of the gray ramp. The
// first 16 colors are skipped because users often redefine them.
func nearest256(r, g, b uint8) uint8 {
	best := uint8(16)
	bestDistance := -1
	for i := 16; i < 256; i++ {
		cr, cg, cb := Index(uint8(i)).values()
		d := distance(r, g, b, [3]uint8{cr, cg, cb})
		if bestDistance < 0 || d < bestDistance {
			best, bestDistance = uint8(i), d
		}
	}
	return best
}

func distance(r, g, b uint8, c [3]uint8) int {
	dr, dg, db := int(r)-int(c[0]), int(g)-int(c[1]), int(b)-int(c[2])
	return 2*dr*dr + 4*dg*dg + 3*db*db
}
