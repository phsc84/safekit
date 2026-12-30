//go:build windows

package widget

import (
	"image"
	"testing"

	"github.com/phsc84/safekit/win32"
)

// must fails the test if a control could not be created.
func must[T any](t *testing.T) func(T, error) T {
	return func(c T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
}

func (d *drawings) panel(t *testing.T, s PanelStyle) *Panel {
	t.Helper()
	return must[*Panel](t)(NewPanel(d.Theme, d.host, 0, s))
}

const (
	uisSet   = 1
	uisClear = 2
	cues     = win32.UISF_HIDEFOCUS | win32.UISF_HIDEACCEL
)

// states draws a button in each of its states.
func (d *drawings) states(what string, h win32.HWND, width, height int32) {
	send := func(msg uint32, wparam uintptr) { win32.SendMessage(h, msg, wparam, 0) }
	send(win32.WM_UPDATEUISTATE, uisSet|cues<<16)
	d.add(what, h, width, height)
	send(win32.WM_MOUSEMOVE, 0)
	d.add(what+", under the mouse", h, width, height)
	send(win32.WM_MOUSELEAVE, 0)
	send(win32.BM_SETSTATE, 1)
	d.add(what+", pressed", h, width, height)
	send(win32.BM_SETSTATE, 0)
	send(win32.WM_SETFOCUS, 0)
	d.add(what+", with the focus after a click", h, width, height)
	send(win32.WM_UPDATEUISTATE, uisClear|cues<<16)
	d.add(what+", with the focus after a key", h, width, height)
	send(win32.WM_KILLFOCUS, 0)
	win32.Enable(h, false)
	d.add(what+", disabled", h, width, height)
	send(win32.WM_MOUSEMOVE, 0)
	d.add(what+", disabled, under the mouse", h, width, height)
	send(win32.WM_MOUSELEAVE, 0)
	win32.Enable(h, true)
}

func TestLookOfButtons(t *testing.T) {
	d := newDrawings(t)
	p := d.panel(t, PanelStyle{Back: d.Palette.WarningBack})
	d.states("button", p.Button("&Refresh", 1), 150, 42)
	d.states("primary button", p.PrimaryButton("&Back up", 2), 150, 42)
	d.states("link", p.LinkButton("A && B", 3), 150, 30)
	d.states("link with an access key", p.AccessLinkButton("&Open", 4), 150, 30)
	d.states("badge", p.BadgeButton("Dry run", 5, func() (Color, Color) { return d.Palette.DryRun, d.Palette.DryRunBack }), 150, 30)
	d.states("card", p.CardButton(GlyphArchive, "Merge", "Several files into one", 6), 300, 111)
	d.states("glyph", p.GlyphButton(GlyphCalendar, "Choose a day", 7), 42, 42)
	radio := must[win32.HWND](t)(win32.CreateWindow(0, "BUTTON", "Day", win32.WS_CHILD|win32.BS_AUTORADIOBUTTON|win32.BS_PUSHLIKE, 0, 0, 0, 0, p.HWND(), 8))
	StyleButton(d.Theme, radio, d.Palette.Surface, false)
	win32.SetFont(radio, d.Fonts.Get(TextBody))
	win32.SendMessage(radio, win32.BM_SETCHECK, 1, 0)
	d.states("chosen radio button", radio, 90, 42)
	golden(t, "buttons.txt", d.out.String())
}

func TestLookOfPanelsAndIcons(t *testing.T) {
	d := newDrawings(t)
	pal := d.Palette
	d.add("panel", d.panel(t, PanelStyle{Back: pal.SurfaceAlt, Outer: pal.Error}).HWND(), 200, 100)
	d.add("card", d.panel(t, PanelStyle{Back: pal.SurfaceAlt, Outer: pal.Error, Card: true}).HWND(), 200, 100)
	for _, style := range []TextStyle{TextIcon, TextIconSmall} {
		i := must[*Icon](t)(NewIcon(d.Theme, d.host, pal.WarningBack, style))
		for _, glyphs := range []bool{true, false} {
			d.Fonts.Glyphs = glyphs
			i.Set(Glyph{'A', "B"}, pal.Success, NoCircle, "Protected")
			d.add("icon", i.HWND(), 80, 60)
			i.Set(Glyph{'A', "B"}, pal.Success, pal.SuccessBack, "Protected")
			d.add("icon on a circle", i.HWND(), 80, 60)
		}
	}
	d.Fonts.Glyphs = true
	bar := must[*Bar](t)(NewBar(d.Theme, d.host, pal.Surface, pal.SurfaceAlt))
	bar.Set([]Segment{{0.25, pal.BarBackups}, {0.001, pal.Error}, {0.005, pal.Warning}, {0.5, pal.BarOther}}, "used")
	d.add("bar", bar.HWND(), 200, 12)
	split := must[*Splitter](t)(NewSplitter(d.Theme, d.host, pal.Surface))
	d.add("splitter", split.HWND(), 201, 12)
	view := must[*PictureView](t)(NewPictureView(d.Theme, d.host))
	view.Set(nil, 0, "There is no preview of this file", "Holiday")
	d.add("text instead of a picture", view.HWND(), 150, 120)
	b := NewBitmap(twoColors(40, 20))
	t.Cleanup(b.Free)
	view.Set(b, 0, "", "Holiday")
	d.add("picture", view.HWND(), 150, 120)
	view.Set(b, 90, "", "Holiday")
	d.add("turned picture", view.HWND(), 150, 120)
	cell := win32.Rect{Left: 10, Top: 20, Right: 210, Bottom: 62}
	d.addTo("badge in a cell", func(hdc uintptr) { DrawBadge(hdc, d.Theme, cell, "FULL", pal.Full, pal.FullBack) })
	d.addTo("path in a cell", func(hdc uintptr) { DrawPath(hdc, d.Theme, cell, `C:\a\`, "b", pal.TextSecondary, pal.Text) })
	d.addTo("name in a cell", func(hdc uintptr) { DrawPath(hdc, d.Theme, cell, "", "b", pal.TextSecondary, pal.Text) })
	golden(t, "panels.txt", d.out.String())
}

func TestLookOfExpanderAndTrail(t *testing.T) {
	d := newDrawings(t)
	e := must[*Expander](t)(NewExpander(d.Theme, d.host, d.Palette.Surface, 0))
	send := func(msg uint32, wparam uintptr) { win32.SendMessage(e.HWND(), msg, wparam, 0) }
	e.Set("Details", false)
	d.add("closed", e.HWND(), e.Width(), 36)
	e.Set("Details", true)
	d.add("open", e.HWND(), 300, 36)
	d.add("too narrow", e.HWND(), 60, 36)
	send(win32.WM_MOUSEMOVE, 0)
	d.add("under the mouse", e.HWND(), 300, 36)
	send(win32.WM_MOUSELEAVE, 0)
	send(win32.WM_SETFOCUS, 0)
	d.add("focus after a click", e.HWND(), 300, 36)
	send(win32.WM_KEYDOWN, win32.VK_SPACE)
	d.add("focus after a key", e.HWND(), 300, 36)
	send(win32.WM_KILLFOCUS, 0)
	d.add("focus gone", e.HWND(), 300, 36)
	holding(win32.VK_TAB, func() { send(win32.WM_LBUTTONDOWN, 0); send(win32.WM_KILLFOCUS, 0); send(win32.WM_SETFOCUS, 0) })
	d.add("focus after Tab", e.HWND(), 300, 36)
	d.Fonts.Glyphs = false
	GlyphChevronUp.Fallback, GlyphChevronDown.Fallback = "^", "v"
	defer func() { GlyphChevronUp.Fallback, GlyphChevronDown.Fallback = "▴", "▾" }()
	d.add("without the icon font", e.HWND(), 300, 36)

	tr := must[*Trail](t)(NewTrail(d.Theme, d.host, d.Palette.Surface))
	defer func(g Glyph) { GlyphCheck = g }(GlyphCheck)
	GlyphCheck = Glyph{'C', "ok"}
	for _, glyphs := range []bool{true, false} {
		d.Fonts.Glyphs = glyphs
		tr.Set([]TrailStep{{"Unlock", StepDone}, {"Back up", StepCurrent}, {"Clean up", StepWaiting}, {"End", StepWaiting}})
		d.add("trail", tr.HWND(), 600, 36)
	}
	tr.OnClick = func(int) {}
	for x, want := range map[int32]int{tr.spans[0][0]: 0, tr.spans[0][1] - 1: 0, tr.spans[0][1]: -1, tr.spans[1][0]: -1, 599: -1} {
		if got := tr.stepAt(x); got != want {
			t.Errorf("step at %d: %d, want %d", x, got, want)
		}
	}
	golden(t, "expander.txt", d.out.String())
}

func TestLookOfSidebar(t *testing.T) {
	d := newDrawings(t)
	s := must[*Sidebar](t)(NewSidebar(d.Theme, d.host, 0, SidebarLayout{Row: 34, Glyph: 8, Text: 4}, []SidebarItem{
		{Glyph: Glyph{'a', "1"}, Text: "Dashboard"}, {Text: "Pictures", Heading: true}, {Glyph: Glyph{'b', "2"}, Text: "A name that is too long"},
		{Glyph: Glyph{'c', "3"}, Text: "Hidden"}, {Glyph: Glyph{'d', "4"}, Text: "Log", Bottom: true}, {Glyph: Glyph{'e', "5"}, Text: "About", Bottom: true}}))
	send := func(msg uint32, wparam, lparam uintptr) { win32.SendMessage(s.HWND(), msg, wparam, lparam) }
	draw := func(what string) { d.add(what, s.HWND(), 240, 400) }
	draw("all items")
	s.SetHidden(3, true)
	s.SetCounts(0, "3", "", "3 waiting")
	s.SetCounts(2, "12345", "1", "many waiting, 1 new")
	draw("one hidden, two with counts")
	row := s.rowRect(2, win32.ClientRect(s.HWND()))
	for _, c := range []struct {
		y    int32
		want int
	}{{row.Top - 1, -1}, {row.Top, 2}, {row.Bottom - 1, 2}, {row.Bottom, -1}} {
		if got := s.rowAt(c.y); got != c.want {
			t.Errorf("row at %d: %d, want %d", c.y, got, c.want)
		}
	}
	send(win32.WM_MOUSEMOVE, 0, at(row.Left+2, row.Top))
	draw("the mouse on a row")
	send(win32.WM_MOUSEMOVE, 0, at(row.Left+2, 14))
	draw("the mouse on the selected row")
	send(win32.WM_MOUSELEAVE, 0, 0)
	send(win32.WM_SETFOCUS, 0, 0)
	draw("the focus after a click")
	send(win32.WM_KEYDOWN, win32.VK_DOWN, 0)
	draw("the focus after a key")
	send(win32.WM_LBUTTONDOWN, 0, at(row.Left+2, row.Top))
	send(win32.WM_SETFOCUS, 0, 0)
	draw("a click takes the outline away")
	holding(win32.VK_TAB, func() { send(win32.WM_SETFOCUS, 0, 0) })
	d.Fonts.Glyphs = false
	draw("the focus after Tab, without the icon font")
	send(win32.WM_KILLFOCUS, 0, 0)
	s.SetHidden(4, true)
	s.SetHidden(5, true)
	draw("no item at the bottom")
	golden(t, "sidebar.txt", d.out.String())
}

func TestLookOfPages(t *testing.T) {
	d := newDrawings(t)
	pics := NewPictures(3)
	t.Cleanup(pics.Free)
	v := must[*PageView](t)(NewPageView(d.Theme, d.host, 0, pics))
	draw := func(what string) { d.add(what, v.HWND(), 220, 300) }
	pics.Set(0, image.NewRGBA(image.Rect(0, 0, 37, 53)))
	pics.Set(1, nil)
	draw("first page")
	v.scrollTo(0, 0)
	v.scrollBy(0, 150)
	draw("part of the first page, and one that failed")
	v.Zoom(+3)
	v.scrollBy(35, 0)
	draw("larger")
	v.Zoom(-9)
	win32.SendMessage(v.HWND(), win32.WM_SETFOCUS, 0, 0)
	draw("smaller, with the focus")
	win32.SendMessage(v.HWND(), win32.WM_KEYDOWN, win32.VK_END, 0)
	draw("the end")
	one := NewPictures(1)
	t.Cleanup(one.Free)
	d.add("one page has no number", must[*PageView](t)(NewPageView(d.Theme, d.host, 0, one)).HWND(), 220, 100)
	golden(t, "pages.txt", d.out.String())
}

func TestLookOfTiles(t *testing.T) {
	d := newDrawings(t)
	defer func(c, e Glyph) { GlyphCheck, GlyphError = c, e }(GlyphCheck, GlyphError)
	GlyphCheck, GlyphError = Glyph{'C', "ok"}, Glyph{'E', "no"}
	v := must[*TileView](t)(NewTileView(d.Theme, d.host, 0, "Pages", "No page yet"))
	b := NewBitmap(twoColors(40, 20))
	t.Cleanup(b.Free)
	tiles := []Tile{
		{W: 40, H: 20, Caption: "One", Sub: "A4"},
		{W: 40, H: 20, Caption: "A caption that is much too long", Sub: "A description that is too long", Badge: "new", Good: true},
		{Caption: "Three", Error: "broken", Bad: true},
		{W: 30, H: 40, Rotate: 90, Caption: "Four", Badge: "x"},
		{W: 40, H: 20, Rotate: 90, Caption: "Five"},
		{W: 20, H: 20, Caption: "Six"},
	}
	v.Tile = func(i int) Tile { return tiles[i] }
	v.Picture = func(i int) *Bitmap { return map[int]*Bitmap{0: b, 2: b, 4: b, 5: NewBitmap(nil)}[i] }
	send := func(msg uint32, wparam, lparam uintptr) { win32.SendMessage(v.HWND(), msg, wparam, lparam) }
	draw := func(what string) { d.add(what, v.HWND(), 620, 520) }
	draw("no tile")
	send(win32.WM_SETFOCUS, 0, 0)
	draw("no tile, with the focus")
	send(win32.WM_KILLFOCUS, 0, 0)
	v.Set(len(tiles), 100, []int{1}, "")
	draw("tiles")
	send(win32.WM_SETFOCUS, 0, 0)
	r := v.rect(3)
	send(win32.WM_MOUSEMOVE, 0, at(r.Left+20, r.Top+20))
	draw("the focus, and the mouse on the fourth")
	v.drag = true
	v.target = 2
	draw("dragged before the third")
	v.target = len(tiles)
	draw("dragged to the end")
	v.stopDrag()
	v.scrollTo(60)
	draw("scrolled")
	d.Palette.Accent = d.Palette.Selection // high contrast
	d.Fonts.Glyphs = false
	v.scrollTo(0)
	draw("high contrast, without the icon font")
	golden(t, "tiles.txt", d.out.String())
}

func TestLookOfListHeader(t *testing.T) {
	d := newDrawings(t)
	lv := must[win32.HWND](t)(win32.CreateWindow(0, win32.WC_LISTVIEW, "", win32.WS_CHILD|win32.WS_VISIBLE|win32.LVS_REPORT, 0, 0, 400, 200, d.host, 0))
	win32.ListSetup(lv)
	win32.ListInsertColumn(lv, 0, "Folder", 150, false)
	win32.ListInsertColumn(lv, 1, "Size", 100, true)
	header := win32.ListHeader(lv)
	win32.HeaderChecks(header)
	r := win32.Rect{Left: 10, Top: 2, Right: 160, Bottom: 38}
	d.addTo("column", func(hdc uintptr) { drawHeaderItem(d.Theme, header, hdc, r, 0) })
	d.addTo("column of numbers", func(hdc uintptr) { drawHeaderItem(d.Theme, header, hdc, r, 1) })
	defer func(g Glyph) { GlyphCheck = g }(GlyphCheck)
	GlyphCheck = Glyph{'C', "ok"}
	win32.HeaderSetCheck(header, true, false)
	d.addTo("check box", func(hdc uintptr) { drawHeaderItem(d.Theme, header, hdc, r, 0) })
	win32.HeaderSetCheck(header, true, true)
	d.addTo("checked", func(hdc uintptr) { drawHeaderItem(d.Theme, header, hdc, r, 0) })
	d.Fonts.Glyphs = false
	d.addTo("checked, without the icon font", func(hdc uintptr) { drawHeaderItem(d.Theme, header, hdc, r, 0) })
	golden(t, "header.txt", d.out.String())
}
