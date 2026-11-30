// Package theme defines the colors of ApCode by role. Widgets never name a
// color: they take the style of a role from a theme.
package theme

import "github.com/aptecstudio/apcode/internal/screen"

// The names of the built-in themes.
const (
	Blue  = "blue"
	Black = "black"
)

// Theme maps every role to a style.
type Theme struct {
	Name string

	// The screen and the panels on it.
	Screen            screen.Style
	Bright            screen.Style // Emphasized text.
	Dim               screen.Style // Secondary text and tree guides.
	Frame             screen.Style
	FrameFocused      screen.Style
	FrameTitle        screen.Style
	FrameTitleFocused screen.Style
	Input             screen.Style
	CurrentLine       screen.Style

	// Menus and dialogs.
	Menu           screen.Style
	MenuAccel      screen.Style
	MenuSelected   screen.Style
	MenuDisabled   screen.Style
	Dialog         screen.Style
	DialogDim      screen.Style
	DialogInput    screen.Style
	DialogDisabled screen.Style
	Shadow         screen.Style

	// Highlights.
	Selection screen.Style
	Status    screen.Style

	// Syntax highlighting.
	Keyword    screen.Style
	String     screen.Style
	Comment    screen.Style
	Number     screen.Style
	LineNumber screen.Style

	// Version control and differences.
	Modified  screen.Style
	Untracked screen.Style
	Added     screen.Style
	Removed   screen.Style
}

// Next returns the name of the theme that follows name.
func Next(name string) string {
	if name == Blue {
		return Black
	}
	return Blue
}

func style(fg, bg screen.Color) screen.Style {
	return screen.Style{Fg: fg, Bg: bg}
}

// Get returns a built-in theme for a terminal with the given color level. An
// unknown name gives the blue theme.
func Get(name string, level screen.Level) *Theme {
	// Only the backgrounds differ between the two themes.
	back, field, dialogField := screen.Blue, screen.Black, screen.Blue
	// The 16 color palette has no dark blue, so black stands in for it.
	line := screen.Black
	if level >= screen.Colors256 {
		line = screen.Index(18)
	}
	if name == Black {
		back, field, dialogField = screen.Black, screen.DarkGray, screen.Black
		line = screen.DarkGray
		if level >= screen.Colors256 {
			line = screen.Index(236)
		}
	} else {
		name = Blue
	}

	on := func(fg screen.Color) screen.Style { return style(fg, back) }
	return &Theme{
		Name: name,

		Screen:            on(screen.LightGray),
		Bright:            on(screen.White),
		Dim:               on(screen.DarkGray),
		Frame:             on(screen.LightGray),
		FrameFocused:      on(screen.White),
		FrameTitle:        on(screen.LightGray),
		FrameTitleFocused: style(screen.Black, screen.LightGray),
		Input:             style(screen.White, field),
		CurrentLine:       style(screen.LightGray, line),

		Menu:           style(screen.Black, screen.LightGray),
		MenuAccel:      style(screen.Red, screen.LightGray),
		MenuSelected:   style(screen.White, screen.Black),
		MenuDisabled:   style(screen.DarkGray, screen.LightGray),
		Dialog:         style(screen.Black, screen.LightGray),
		DialogDim:      style(screen.DarkGray, screen.LightGray),
		DialogInput:    style(screen.White, dialogField),
		DialogDisabled: style(screen.DarkGray, screen.LightGray),
		Shadow:         style(screen.DarkGray, screen.Black),

		Selection: style(screen.Black, screen.Cyan),
		Status:    style(screen.Black, screen.Cyan),

		Keyword:    on(screen.White),
		String:     on(screen.BrightCyan),
		Comment:    on(screen.BrightGreen),
		Number:     on(screen.Yellow),
		LineNumber: on(screen.BrightBlue),

		Modified:  on(screen.Yellow),
		Untracked: on(screen.BrightCyan),
		Added:     on(screen.BrightGreen),
		Removed:   on(screen.BrightRed),
	}
}
