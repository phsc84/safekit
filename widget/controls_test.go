//go:build windows

package widget

import (
	"testing"
	"unsafe"

	"github.com/phsc84/safekit/win32"
)

func pointer(p *byte) uintptr { return uintptr(unsafe.Pointer(p)) }

func testPanel(t *testing.T) (*Theme, *Panel) {
	t.Helper()
	th, host := testTheme(t)
	p, err := NewPanel(th, host, 0, PanelStyle{Back: Light.Surface})
	if err != nil {
		t.Fatal(err)
	}
	win32.SetWindowPos(p.HWND(), win32.Rect{Right: 400, Bottom: 300})
	return th, p
}

func TestBarShowsItsSegments(t *testing.T) {
	th, host := testTheme(t)
	bar, err := NewBar(th, host, Light.Surface, Light.SurfaceAlt)
	if err != nil {
		t.Fatal(err)
	}
	bar.Set([]Segment{{0.25, Light.BarBackups}, {0.0001, Light.Error}, {0.25, Light.BarOther}}, "530 of 900 GB used")
	px := render(t, bar.HWND(), 400, 8)
	expect(t, "first segment", px(50, 4), Light.BarBackups)
	expect(t, "end of the first segment", px(99, 4), Light.BarBackups)
	expect(t, "second segment, without a gap", px(100, 4), Light.BarOther)
	expect(t, "end of the second segment", px(199, 4), Light.BarOther)
	expect(t, "the rest", px(200, 4), Light.SurfaceAlt)
	expect(t, "corner", px(0, 0), Light.Surface)
}

func TestSidebarCounts(t *testing.T) {
	th, host := testTheme(t)
	s, err := NewSidebar(th, host, 0, SidebarLayout{Row: 34, Glyph: 8, Text: 4}, []SidebarItem{{Text: "Start"}, {Text: "Waiting"}})
	if err != nil {
		t.Fatal(err)
	}
	drawn := func() (waiting, fresh bool) {
		px := render(t, s.HWND(), 200, 200)
		r := s.rowRect(1, win32.ClientRect(s.HWND()))
		for y := r.Top; y < r.Bottom; y++ {
			for x := r.Right - 45; x < r.Right; x++ {
				waiting, fresh = waiting || px(x, y) == Light.Accent, fresh || px(x, y) == Light.Lines
			}
		}
		return waiting, fresh
	}
	if waiting, fresh := drawn(); waiting || fresh {
		t.Fatalf("without counts, waiting is drawn: %t, new: %t", waiting, fresh)
	}
	s.SetCounts(1, "3", "1", "3 waiting, 1 new")
	s.SetCounts(1, "3", "1", "3 waiting, 1 new") // nothing new
	if waiting, fresh := drawn(); !waiting || !fresh {
		t.Errorf("waiting is drawn: %t, new: %t", waiting, fresh)
	}
}

// Every control a page can have is made, is a tab stop where it takes input, and paints.
func TestPanelMakesItsControls(t *testing.T) {
	_, p := testPanel(t)
	if err := win32.LoadRichEdit(); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, class string
		h           win32.HWND
		tab         bool
	}{
		{"check box", "Button", p.Checkbox("Delete originals", 1), true},
		{"radio button", "Button", p.Radio("One file", true, 2), false},
		{"text field", "Edit", p.Edit(0, TextBody, 3), true},
		{"quote", "Edit", p.Quote("Text", TextBody, Light.Text), false},
		{"list to choose from", "ComboBox", p.Combo(4), true},
		{"suggestions", "ListBox", p.List(5), false},
		{"editor", win32.MSFTEDIT_CLASS, p.TextEdit(1000, 6), true},
		{"label with an access key", "Static", p.AccessLabel("&Name", TextBody, Light.Text), false},
		{"glyph button", "Button", p.GlyphButton(GlyphCalendar, "Choose a day", 7), true},
		{"card", "Button", p.CardButton(GlyphArchive, "Merge", "Several files into one", 8), true},
		{"badge", "Button", p.BadgeButton("Dry run", 9, func() (Color, Color) { return Light.DryRun, Light.DryRunBack }), true},
		{"progress", win32.PROGRESS_CLASS, p.Progress("Merging"), false},
	} {
		if c.h == 0 {
			t.Errorf("%s: not made", c.name)
			continue
		}
		if tab := win32.Style(c.h)&win32.WS_TABSTOP != 0; win32.Class(c.h) != c.class || tab != c.tab {
			t.Errorf("%s: class %s, tab stop %t", c.name, win32.Class(c.h), tab)
		}
	}
}

func TestDrawnButtons(t *testing.T) {
	_, p := testPanel(t)
	badge := p.BadgeButton("Dry run", 1, func() (Color, Color) { return Light.DryRun, Light.DryRunBack })
	expect(t, "badge", render(t, badge, 100, 24)(6, 12), Light.DryRunBack)
	card := p.CardButton(GlyphArchive, "Merge", "Several files into one", 2)
	px := render(t, card, 200, CardHeight)
	expect(t, "card", px(100, CardHeight-6), Light.Surface)
	expect(t, "border of the card", px(100, 0), Light.Lines)
	link := p.LinkButton("Show", 3)
	if px = render(t, link, 60, 20); !anyPixel(px, 60, 20, Light.AccentText) {
		t.Error("the link has no text")
	}
	win32.Enable(link, false)
	if px = render(t, link, 60, 20); anyPixel(px, 60, 20, Light.AccentText) {
		t.Error("a disabled link looks enabled")
	}
	// What is painted for the screen goes through a bitmap; it must reach the same drawing.
	hdc, px := canvas(t, 20, 10)
	buffered(hdc, win32.Rect{Right: 20, Bottom: 10}, func(mem uintptr, r win32.Rect) { fill(mem, r, Light.Accent) })
	expect(t, "through the bitmap", px(10, 5), Light.Accent)
	buffered(hdc, win32.Rect{}, func(uintptr, win32.Rect) { t.Error("nothing to paint") })
}

func TestTipFuncAsksWhenTheTipShows(t *testing.T) {
	_, p := testPanel(t)
	h := p.Label("Table", TextBody, Light.Text)
	win32.SetWindowPos(h, win32.Rect{Right: 300, Bottom: 20})
	tip := "row 1"
	p.TipFunc(h, func() string { return tip })
	if got := p.tipOf(h); got != "row 1" {
		t.Errorf("tip %q", got)
	}
	tip = "row 2"
	p.PopTip()
	if got := p.tipOf(h); got != "row 2" {
		t.Errorf("then %q", got)
	}
	// An access key is no reason for a tip, but a label that is cut off is.
	label := p.AccessLabel("&Name of the file", TextBody, Light.Text)
	win32.SetWindowPos(label, win32.Rect{Right: 30, Bottom: 20})
	if got := p.tipOf(label); got != "Name of the file" {
		t.Errorf("tip of the cut label %q", got)
	}
}

func TestPanelChangesItsBackgroundAndGoes(t *testing.T) {
	_, p := testPanel(t)
	p.SetBack(Light.SurfaceAlt)
	expect(t, "new background", render(t, p.HWND(), 100, 100)(50, 50), Light.SurfaceAlt)
	p.Destroy()
	if win32.IsWindow(p.HWND()) {
		t.Error("the panel is still there")
	}
}
