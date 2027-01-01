//go:build windows

package widget

import "github.com/phsc84/safekit/win32"

// HighContrast is the palette of the Windows high-contrast theme in use:
// the system colors. Status keeps its meaning through glyphs and words,
// so the semantic colors are the text color.
func HighContrast() Palette {
	return highContrast(func(index int32) Color { return Color(win32.SysColor(index)) })
}

func highContrast(c func(index int32) Color) Palette {
	text, back, face := c(win32.COLOR_WINDOWTEXT), c(win32.COLOR_WINDOW), c(win32.COLOR_BTNFACE)
	highlight, link := c(win32.COLOR_HIGHLIGHT), c(win32.COLOR_HOTLIGHT)
	return Palette{
		Text: text, TextSecondary: text,
		Surface: back, SurfaceAlt: face,
		Lines:  text,
		Accent: highlight, AccentText: link, OnAccent: c(win32.COLOR_HIGHLIGHTTEXT),
		Selection: highlight,
		Success:   text, SuccessBack: back,
		Warning: text, WarningBack: back,
		Error: text, ErrorBack: back,
		DryRun: text, DryRunBack: back,
		Full: c(win32.COLOR_BTNTEXT), FullBack: face,
		Diff: c(win32.COLOR_BTNTEXT), DiffBack: face,
		Neutral: text, NeutralBack: back,
		BarBackups: highlight, BarOther: c(win32.COLOR_GRAYTEXT),
		SelectionBar: highlight, Control: face,
		Key: text, String: text, Literal: text, Comment: text,
		Unsaved: text, Saved: text,
		Found: highlight, FoundText: c(win32.COLOR_HIGHLIGHTTEXT),
		Mark1: Light.Mark1, Mark2: Light.Mark2, Mark3: Light.Mark3, // they lie on a page image, which keeps its colors too
	}
}

// onSelection is the color of text on Selection: c, but in high contrast that of
// Windows for selected text, as c is made for the background of the window.
func (p Palette) onSelection(c Color) Color {
	if p.highContrast() {
		return p.OnAccent
	}
	return c
}

// highContrast reports whether p is a palette of HighContrast.
func (p Palette) highContrast() bool { return p.Selection == p.Accent }

// CurrentPalette is the palette for the system settings: high contrast
// when Windows uses it, Light otherwise.
func CurrentPalette() Palette {
	if win32.HighContrastOn() {
		return HighContrast()
	}
	return Light
}
