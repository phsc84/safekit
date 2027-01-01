//go:build windows

package widget

import (
	"strings"
	"testing"
)

func TestFontsAtEveryDPI(t *testing.T) {
	for _, dpi := range []Scale{96, 120, 144, 192} {
		f, err := NewFonts(dpi)
		if err != nil {
			t.Fatal(err)
		}
		_, small := f.Measure("Backup", TextBody)
		_, large := f.Measure("Backup", TextHero)
		if small <= 0 || large <= small {
			t.Fatalf("%d dpi: body %d px, hero %d px: the hero must be larger", dpi, small, large)
		}
		if f.GlyphText(GlyphCheck) == "" {
			t.Fatal("every glyph must draw something")
		}
		f.Close()
	}
	f, err := NewFonts(96)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if !f.Glyphs {
		t.Log("Segoe Fluent Icons is missing on this system: icons fall back to text markers")
	}
	f.Glyphs = false
	if got := f.GlyphText(GlyphCheck); got != GlyphCheck.Fallback {
		t.Fatalf("without the icon font: %q", got)
	}
}

// A tab goes to the next place for one, as in a Paragraph: it needs more than a space.
func TestMeasureWrappedWithTabs(t *testing.T) {
	th, _ := testTheme(t)
	line := th.Fonts.MeasureWrapped("a", TextBody, 150)
	if got := th.Fonts.MeasureWrapped("a\tb\tc\td\te\tf\tg", TextBody, 150); got != 3*line {
		t.Errorf("the height is %d, want 3 lines of %d", got, line)
	}
}

func TestMeasureWrappedGrowsWithTheText(t *testing.T) {
	th, _ := testTheme(t)
	one := th.Fonts.MeasureWrapped("Short.", TextBody, 300)
	long := th.Fonts.MeasureWrapped(strings.Repeat("A sentence that wraps. ", 20), TextBody, 300)
	if one <= 0 || long < 3*one {
		t.Fatalf("one line %d px, long text %d px", one, long)
	}
}

// A remembered size is the one Windows gives: for every style, width and scale, whatever was measured before.
func TestRememberedSizesAreRight(t *testing.T) {
	testTheme(t)
	texts := []string{"", "a", "Backup", "A sentence that wraps in a narrow column.", "one\ttwo\r\nthree", "Backup ", "&File", strings.Repeat("long ", 20)}
	for _, dpi := range []Scale{96, 144} {
		used, fresh := must[*Fonts](t)(NewFonts(dpi)), must[*Fonts](t)(NewFonts(dpi)) // fresh forgets before each
		for range 2 {
			for _, text := range texts {
				for style := TextStyle(0); style < textStyles; style++ {
					clear(fresh.sizes)
					gw, gh := used.Measure(text, style)
					if w, h := fresh.Measure(text, style); gw != w || gh != h {
						t.Errorf("%d dpi, style %d, %.20q: %d×%d, want %d×%d", dpi, style, text, gw, gh, w, h)
					}
					for _, width := range []int32{0, 1, 60, 300} {
						clear(fresh.sizes)
						got := used.MeasureWrapped(text, style, width)
						if want := fresh.MeasureWrapped(text, style, width); got != want {
							t.Errorf("%d dpi, style %d, %.20q at %d: %d, want %d", dpi, style, text, width, got, want)
						}
					}
				}
			}
		}
		used.Close()
		fresh.Close()
	}
}

// What is remembered has a limit, goes with the fonts, and is never a failure.
func TestRememberedSizesEnd(t *testing.T) {
	th, _ := testTheme(t)
	f := th.Fonts
	f.Measure("", TextBody)
	if len(f.sizes) != 0 {
		t.Errorf("%d sizes for no text", len(f.sizes))
	}
	f.Measure("a", TextBody)
	for key := range f.sizes {
		f.sizes[key] = size{7, 9}
	}
	if w, h := f.Measure("a", TextBody); w != 7 || h != 9 {
		t.Errorf("measured again: %d×%d", w, h)
	}
	for i := range int32(maxSizes) {
		f.sizes[sizeKey{width: i}] = size{1, 1}
	}
	if f.Measure("b", TextBody); len(f.sizes) != 1 {
		t.Errorf("%d sizes, want a new start after %d", len(f.sizes), maxSizes)
	}
	f.Close()
	if f.sizes != nil {
		t.Error("sizes of closed fonts")
	}
}
