//go:build windows

package widget

import (
	"math"
	"testing"

	"github.com/phsc84/safekit/win32"
)

// contrast is the WCAG 2 contrast ratio of two colors.
func contrast(a, b Color) float64 {
	lum := func(c Color) float64 {
		channel := func(v uint8) float64 {
			s := float64(v) / 255
			if s <= 0.03928 {
				return s / 12.92
			}
			return math.Pow((s+0.055)/1.055, 2.4)
		}
		r, g, bl := uint8(c), uint8(c>>8), uint8(c>>16)
		return 0.2126*channel(r) + 0.7152*channel(g) + 0.0722*channel(bl)
	}
	l1, l2 := lum(a), lum(b)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}

// TestPaletteTextContrast checks that text has a contrast of at least
// 4.5:1 on every background it is drawn on.
func TestPaletteTextContrast(t *testing.T) {
	t.Parallel()
	p := Light
	white := RGB(0xFF, 0xFF, 0xFF)
	for name, pair := range map[string][2]Color{
		"text on surface":           {p.Text, p.Surface},
		"text on alternate surface": {p.Text, p.SurfaceAlt},
		"text on selection":         {p.Text, p.Selection},
		"secondary on surface":      {p.TextSecondary, p.Surface},
		"secondary on alt surface":  {p.TextSecondary, p.SurfaceAlt},
		"accent text on surface":    {p.AccentText, p.Surface},
		"button text on accent":     {white, p.Accent},
		"success on its background": {p.Success, p.SuccessBack},
		"warning on its background": {p.Warning, p.WarningBack},
		"error on its background":   {p.Error, p.ErrorBack},
		"success on surface":        {p.Success, p.Surface},
		"warning on surface":        {p.Warning, p.Surface},
		"error on surface":          {p.Error, p.Surface},
		"key on surface":            {p.Key, p.Surface},
		"string on surface":         {p.String, p.Surface},
		"literal on surface":        {p.Literal, p.Surface},
		"comment on surface":        {p.Comment, p.Surface},
		"found text":                {p.FoundText, p.Found},
		"dry run badge":             {p.DryRun, p.DryRunBack},
		"full badge":                {p.Full, p.FullBack},
		"diff badge":                {p.Diff, p.DiffBack},
		"neutral on its background": {p.Neutral, p.NeutralBack},
	} {
		if c := contrast(pair[0], pair[1]); c < 4.5 {
			t.Errorf("%s: contrast %.2f, want at least 4.5", name, c)
		}
	}
}

// Marks are no text: 3:1 is enough (WCAG 1.4.11).
func TestMarksContrast(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]Color{"unsaved": Light.Unsaved, "saved": Light.Saved} {
		if got := contrast(c, Light.SurfaceAlt); got < 3 {
			t.Errorf("mark %s: contrast %.2f, want at least 3", name, got)
		}
	}
}

// The colors of the four themes of Windows 11, as in their files.
func TestHighContrastCanBeRead(t *testing.T) {
	for name, theme := range map[string]map[int32]Color{
		"Aquatic": {win32.COLOR_BTNFACE: RGB(32, 32, 32), win32.COLOR_BTNTEXT: RGB(255, 255, 255), win32.COLOR_HIGHLIGHT: RGB(142, 227, 240),
			win32.COLOR_HIGHLIGHTTEXT: RGB(38, 59, 80), win32.COLOR_HOTLIGHT: RGB(117, 233, 252), win32.COLOR_WINDOW: RGB(32, 32, 32), win32.COLOR_WINDOWTEXT: RGB(255, 255, 255)},
		"Desert": {win32.COLOR_BTNFACE: RGB(255, 250, 239), win32.COLOR_BTNTEXT: RGB(32, 32, 32), win32.COLOR_HIGHLIGHT: RGB(144, 57, 9),
			win32.COLOR_HIGHLIGHTTEXT: RGB(255, 245, 227), win32.COLOR_HOTLIGHT: RGB(28, 94, 117), win32.COLOR_WINDOW: RGB(255, 250, 239), win32.COLOR_WINDOWTEXT: RGB(61, 61, 61)},
		"Dusk": {win32.COLOR_BTNFACE: RGB(45, 50, 54), win32.COLOR_BTNTEXT: RGB(182, 246, 240), win32.COLOR_HIGHLIGHT: RGB(161, 191, 222),
			win32.COLOR_HIGHLIGHTTEXT: RGB(33, 45, 59), win32.COLOR_HOTLIGHT: RGB(112, 235, 222), win32.COLOR_WINDOW: RGB(45, 50, 54), win32.COLOR_WINDOWTEXT: RGB(255, 255, 255)},
		"Night sky": {win32.COLOR_BTNFACE: RGB(0, 0, 0), win32.COLOR_BTNTEXT: RGB(255, 238, 50), win32.COLOR_HIGHLIGHT: RGB(214, 180, 253),
			win32.COLOR_HIGHLIGHTTEXT: RGB(43, 43, 43), win32.COLOR_HOTLIGHT: RGB(128, 128, 255), win32.COLOR_WINDOW: RGB(0, 0, 0), win32.COLOR_WINDOWTEXT: RGB(255, 255, 255)},
	} {
		p := highContrast(func(i int32) Color { return theme[i] })
		for what, c := range map[string][2]Color{
			"text": {p.Text, p.Surface}, "text of the sidebar": {p.Text, p.SurfaceAlt}, "link": {p.AccentText, p.Surface},
			"primary button": {p.OnAccent, p.Accent},
			"checked button": {p.onSelection(p.Text), p.Selection}, "current step": {p.onSelection(p.AccentText), p.Selection},
			"badge": {p.Full, p.FullBack}, "found": {p.FoundText, p.Found},
		} {
			if r := contrast(c[0], c[1]); r < 4.5 {
				t.Errorf("%s: %s has a contrast of %.2f", name, what, r)
			}
		}
	}
	if Light.onSelection(Light.Text) != Light.Text {
		t.Error("the light palette has a color of its own for selected text")
	}
}

func TestHighContrastUsesTheSystemColors(t *testing.T) {
	p := HighContrast()
	if p.Text != Color(win32.SysColor(win32.COLOR_WINDOWTEXT)) || p.Surface != Color(win32.SysColor(win32.COLOR_WINDOW)) || p.OnAccent != Color(win32.SysColor(win32.COLOR_HIGHLIGHTTEXT)) {
		t.Fatalf("palette %+v", p)
	}
	if p.Success != p.Text || p.Error != p.Text {
		t.Fatal("in high contrast, status is carried by glyphs and words, not by color")
	}
}
