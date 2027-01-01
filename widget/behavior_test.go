//go:build windows

package widget

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"syscall"
	"testing"
	"unsafe"

	"github.com/phsc84/safekit/win32"

	"golang.org/x/sys/windows"
)

// spoken is the name that screen readers say for h.
func spoken(t *testing.T, h win32.HWND) string {
	t.Helper()
	const objidClient, getAccName = 0xFFFFFFFC, 10
	var acc *struct{ calls *[32]uintptr }
	if r, _, _ := procAccessibleObject.Call(uintptr(h), objidClient, uintptr(unsafe.Pointer(&iidAccessible)), uintptr(unsafe.Pointer(&acc))); r != 0 || acc == nil {
		t.Fatalf("no accessible object: %#x", r)
	}
	defer syscall.SyscallN(acc.calls[2], uintptr(unsafe.Pointer(acc)))
	self := struct {
		kind  uint64
		value [2]uint64
	}{kind: 3} // VT_I4, CHILDID_SELF
	var name *uint16
	syscall.SyscallN(acc.calls[getAccName], uintptr(unsafe.Pointer(acc)), uintptr(unsafe.Pointer(&self)), uintptr(unsafe.Pointer(&name)))
	defer procSysFreeString.Call(uintptr(unsafe.Pointer(name)))
	return windows.UTF16PtrToString(name)
}

func says(t *testing.T, what string, h win32.HWND, want string) {
	t.Helper()
	if got := spoken(t, h); got != want {
		t.Errorf("%s: a screen reader says %q, want %q", what, got, want)
	}
}

// repaints checks that f makes Windows paint h again.
func repaints(t *testing.T, what string, h win32.HWND, f func()) {
	t.Helper()
	procValidateRect.Call(uintptr(h), 0)
	f()
	if r, _, _ := procGetUpdateRect.Call(uintptr(h), 0, 0); r == 0 {
		t.Errorf("%s: not painted again", what)
	}
	procValidateRect.Call(uintptr(h), 0)
}

// show shows the window of the test: what is hidden is never painted.
func show(host win32.HWND) {
	win32.SetWindowPos(host, win32.Rect{Left: 40, Top: 40, Right: 740, Bottom: 640})
	win32.ShowWindow(host, win32.SW_SHOWNOACTIVATE)
}

func TestChangesArePainted(t *testing.T) {
	th, host := testTheme(t)
	show(host)
	place := func(h win32.HWND) win32.HWND {
		win32.SetWindowPos(h, win32.Rect{Right: 400, Bottom: 300})
		return h
	}
	message := func(h win32.HWND, msg uint32, wparam, lparam uintptr) func() {
		return func() { win32.SendMessage(h, msg, wparam, lparam) }
	}
	focus := func(name string, h win32.HWND) {
		t.Helper()
		repaints(t, name+": focus", h, message(h, win32.WM_SETFOCUS, 0, 0))
		repaints(t, name+": focus gone", h, message(h, win32.WM_KILLFOCUS, 0, 0))
	}

	i := must[*Icon](t)(NewIcon(th, host, Light.Surface, TextIcon))
	repaints(t, "icon", place(i.HWND()), func() { i.Set(GlyphCheck, Light.Text, NoCircle, "Done") })
	says(t, "icon", i.HWND(), "Done")
	b := must[*Bar](t)(NewBar(th, host, Light.Surface, Light.SurfaceAlt))
	repaints(t, "bar", place(b.HWND()), func() { b.Set(nil, "5 of 9 GB") })
	says(t, "bar", b.HWND(), "5 of 9 GB")
	v := must[*PictureView](t)(NewPictureView(th, host))
	repaints(t, "picture", place(v.HWND()), func() { v.Set(nil, 0, "No preview", "Holiday") })
	says(t, "picture", v.HWND(), "Holiday: No preview")
	tr := must[*Trail](t)(NewTrail(th, host, Light.Surface))
	repaints(t, "trail", place(tr.HWND()), func() { tr.Set([]TrailStep{{"Unlock", StepDone}, {"Back up", StepCurrent}}) })
	says(t, "trail", tr.HWND(), "Step 2 of 2, Back up")

	e := must[*Expander](t)(NewExpander(th, host, Light.Surface, 0))
	repaints(t, "expander", place(e.HWND()), func() { e.Set("Details", true) })
	says(t, "expander", e.HWND(), "Details, expanded")
	repaints(t, "expander: mouse", e.HWND(), message(e.HWND(), win32.WM_MOUSEMOVE, 0, 0))
	repaints(t, "expander: mouse gone", e.HWND(), message(e.HWND(), win32.WM_MOUSELEAVE, 0, 0))
	focus("expander", e.HWND())
	e.toggle()
	says(t, "closed expander", e.HWND(), "Details, collapsed")

	s := must[*Sidebar](t)(NewSidebar(th, host, 0, SidebarLayout{Row: 34, Glyph: 8, Text: 4}, []SidebarItem{{Text: "Start"}, {Text: "Waiting"}, {Text: "Log"}}))
	place(s.HWND())
	says(t, "sidebar", s.HWND(), "Navigation: Start")
	repaints(t, "sidebar: selection", s.HWND(), func() { s.Select(1) })
	says(t, "sidebar", s.HWND(), "Navigation: Waiting")
	repaints(t, "sidebar: counts", s.HWND(), func() { s.SetCounts(1, "3", "", "3 waiting") })
	says(t, "sidebar", s.HWND(), "Navigation: Waiting, 3 waiting")
	repaints(t, "sidebar: hidden item", s.HWND(), func() { s.SetHidden(2, true) })
	if s.SetHidden(7, true); !s.Hidden(2) || s.Hidden(1) {
		t.Error("sidebar: another item is hidden")
	}
	var hovered []int
	s.OnHover = func(i int) { hovered = append(hovered, i) }
	repaints(t, "sidebar: mouse", s.HWND(), message(s.HWND(), win32.WM_MOUSEMOVE, 0, at(20, 20)))
	message(s.HWND(), win32.WM_MOUSEMOVE, 0, at(20, 21))()
	repaints(t, "sidebar: mouse gone", s.HWND(), message(s.HWND(), win32.WM_MOUSELEAVE, 0, 0))
	if !slices.Equal(hovered, []int{0, -1}) {
		t.Errorf("sidebar: hovered %v", hovered)
	}
	repaints(t, "sidebar: first key", s.HWND(), message(s.HWND(), win32.WM_KEYDOWN, 'X', 0))
	repaints(t, "sidebar: click", s.HWND(), message(s.HWND(), win32.WM_LBUTTONDOWN, 0, at(20, 290)))
	focus("sidebar", s.HWND())

	pics := NewPictures(5)
	t.Cleanup(pics.Free)
	pv := must[*PageView](t)(NewPageView(th, host, 0, pics))
	place(pv.HWND())
	repaints(t, "pages", pv.HWND(), pv.Refresh)
	repaints(t, "pages: key", pv.HWND(), message(pv.HWND(), win32.WM_KEYDOWN, win32.VK_END, 0))
	says(t, "pages", pv.HWND(), "Page 5 of 5")
	focus("pages", pv.HWND())

	p := must[*Panel](t)(NewPanel(th, host, 0, PanelStyle{Back: Light.Surface, Card: true}))
	place(p.HWND())
	repaints(t, "panel: background", p.HWND(), func() { p.SetBack(Light.SurfaceAlt) })
	repaints(t, "panel: fonts", p.HWND(), p.Restyle)
	repaints(t, "card: size", p.HWND(), message(p.HWND(), win32.WM_SIZE, 0, 0))
	label := place(p.Label("Text", TextBody, Light.Text))
	repaints(t, "label: color", label, func() { p.SetColor(label, Light.Error) })
}

func TestTilesArePaintedAndSaid(t *testing.T) {
	w := newTiles(t, 30)
	h := w.HWND()
	show(win32.TopWindow(h))
	w.Tile = func(i int) Tile { return Tile{Name: fmt.Sprint("Page ", i+1)} }
	says(t, "nothing chosen", h, "Pages")
	repaints(t, "refresh", h, w.Refresh)
	repaints(t, "focus", h, func() { w.send(win32.WM_SETFOCUS, 0, 0) })
	says(t, "focus", h, "Pages: Page 1")
	repaints(t, "focus gone", h, func() { w.send(win32.WM_KILLFOCUS, 0, 0) })
	repaints(t, "all", h, func() { holding(win32.VK_CONTROL, func() { w.send(win32.WM_KEYDOWN, 'A', 0) }) })
	says(t, "all", h, "Pages: Page 1, selected")
	w.click(2)
	says(t, "click", h, "Pages: Page 3, selected")
	repaints(t, "mouse", h, func() { w.send(win32.WM_MOUSEMOVE, 0, w.middle(1)) })
	repaints(t, "mouse gone", h, func() { w.send(win32.WM_MOUSELEAVE, 0, 0) })
	repaints(t, "scrolled", h, func() { w.scrollTo(100) })
	if pos := win32.VScrollTrack(h); w.y != 100 && pos != 100 {
		t.Errorf("at %d, the scroll bar at %d", w.y, pos)
	}
	const wsVScroll = 0x00200000
	if win32.Style(h)&wsVScroll == 0 {
		t.Error("30 tiles need a scroll bar")
	}
	w.Set(0, 100, nil, "No page yet")
	says(t, "empty", h, "Pages. No page yet")
	if win32.Style(h)&wsVScroll != 0 {
		t.Error("no tile needs no scroll bar")
	}
}

// A drag begins when the mouse has moved more than five pixels, in either direction, and can go before the first tile.
func TestTilesDragBegins(t *testing.T) {
	w := newTiles(t, 5)
	r := w.rect(1)
	x, y := r.Left+50, r.Top+50
	for _, c := range []struct {
		dx, dy int32
		want   bool
	}{{5, 5, false}, {-5, -5, false}, {6, 0, true}, {-6, 0, true}, {0, 6, true}, {0, -6, true}} {
		w.send(win32.WM_LBUTTONDOWN, 0, at(x, y))
		w.send(win32.WM_MOUSEMOVE, 0, at(x+c.dx, y+c.dy))
		if w.drag != c.want {
			t.Errorf("moved by %d, %d: drag %t", c.dx, c.dy, w.drag)
		}
		win32.ReleaseCapture()
	}
	w.send(win32.WM_LBUTTONDOWN, 0, at(x, y))
	w.send(win32.WM_MOUSEMOVE, 0, at(1, 1))
	w.send(win32.WM_LBUTTONUP, 0, at(1, 1))
	if !slices.Equal(w.moved, []int{0}) {
		t.Errorf("moved to %v, want before the first", w.moved)
	}
	// Tiles go while one is dragged: it can only get behind the last one that is left.
	w.moved = nil
	w.send(win32.WM_LBUTTONDOWN, 0, at(x, y))
	w.send(win32.WM_MOUSEMOVE, 0, at(419, 319))
	all, far := w.st.n, w.target
	w.Set(1, 100, nil, "")
	w.send(win32.WM_LBUTTONUP, 0, at(419, 319))
	if far <= 1 || !slices.Equal(w.moved, []int{1}) {
		t.Errorf("the target was %d, moved to %v", far, w.moved)
	}
	w.Set(all, 100, nil, "")
	w.OnMove = nil
	w.send(win32.WM_LBUTTONDOWN, 0, at(x, y))
	w.send(win32.WM_MOUSEMOVE, 0, at(1, 1))
	if w.drag {
		t.Error("dragged although tiles stay where they are")
	}
	w.send(win32.WM_LBUTTONUP, 0, at(1, 1))
	if w.pressed {
		t.Error("the button is still pressed")
	}
}

// Which tile is at a place, and which are in sight, to the pixel.
func TestTilesPlaces(t *testing.T) {
	w := newTiles(t, 30)
	for _, i := range []int{0, 1, 4} {
		r := w.rect(i)
		for _, c := range []struct {
			x, y int32
			want int
		}{{r.Left, r.Top, i}, {r.Right - 1, r.Bottom - 1, i}, {r.Left - 1, r.Top, -1}, {r.Right, r.Top, -1}, {r.Left, r.Top - 1, -1}, {r.Left, r.Bottom, -1}} {
			if got := w.At(win32.Point{X: c.x, Y: c.y}); got != c.want {
				t.Errorf("tile %d: at %d, %d is %d, want %d", i, c.x, c.y, got, c.want)
			}
		}
	}
	view, gap := win32.ClientRect(w.HWND()).Height(), w.gap()
	last := w.rect(29)
	if w.reveal(29); w.rect(29).Bottom != view-gap {
		t.Errorf("the last tile ends at %d in %d", w.rect(29).Bottom, view)
	}
	if w.scrollTo(1 << 20); w.y != last.Bottom+gap-view {
		t.Errorf("the end is at %d, want %d", w.y, last.Bottom+gap-view)
	}
	if w.reveal(0); w.y != 0 {
		t.Errorf("the first tile is at %d", w.rect(0).Top)
	}
	w.reveal(-1)
	w.reveal(30)
	if w.y != 0 {
		t.Errorf("a tile that isn't there: at %d", w.y)
	}
	if from, to := w.Visible(); from != 0 || to != 6 {
		t.Errorf("in sight %d to %d", from, to)
	}
	_, h := w.tileSize()
	for _, c := range []struct{ y, from int32 }{{h + gap - 1 + gap, 0}, {h + 2*gap, 3}} {
		if from, _ := func() (int, int) { w.y = c.y; return w.Visible() }(); int32(from) != c.from {
			t.Errorf("scrolled to %d: from %d, want %d", c.y, from, c.from)
		}
	}
}

// Keys go to the control that knows them, not to the next one.
func TestControlsTakeTheirKeys(t *testing.T) {
	th, host := testTheme(t)
	s := must[*Sidebar](t)(NewSidebar(th, host, 0, SidebarLayout{Row: 34}, []SidebarItem{{Text: "Start"}}))
	pics := NewPictures(1)
	pv := must[*PageView](t)(NewPageView(th, host, 0, pics))
	tv := must[*TileView](t)(NewTileView(th, host, 0, "Pages", ""))
	e := must[*Expander](t)(NewExpander(th, host, Light.Surface, 0))
	ask := func(h win32.HWND, key uintptr) uintptr {
		m := win32.Msg{Message: win32.WM_KEYDOWN, WParam: key}
		return win32.SendMessage(h, win32.WM_GETDLGCODE, 0, uintptr(unsafe.Pointer(&m)))
	}
	for _, c := range []struct {
		name string
		h    win32.HWND
		key  uintptr
		want uintptr
	}{
		{"sidebar", s.HWND(), win32.VK_DOWN, win32.DLGC_WANTARROWS}, {"pages", pv.HWND(), win32.VK_DOWN, win32.DLGC_WANTARROWS},
		{"tiles", tv.HWND(), win32.VK_DOWN, win32.DLGC_WANTARROWS}, {"tiles: Enter", tv.HWND(), win32.VK_RETURN, win32.DLGC_WANTMESSAGE},
		{"expander: Space", e.HWND(), win32.VK_SPACE, win32.DLGC_WANTMESSAGE}, {"expander: Tab", e.HWND(), win32.VK_TAB, 0},
	} {
		if got := ask(c.h, c.key); got != c.want {
			t.Errorf("%s: %#x, want %#x", c.name, got, c.want)
		}
	}
	// A click takes the focus.
	show(host)
	for name, h := range map[string]win32.HWND{"sidebar": s.HWND(), "pages": pv.HWND(), "tiles": tv.HWND(), "expander": e.HWND()} {
		win32.SetFocus(0)
		win32.SendMessage(h, win32.WM_LBUTTONDOWN, 0, at(1, 1))
		win32.SendMessage(h, win32.WM_LBUTTONUP, 0, at(1, 1))
		if win32.Focus() != h {
			t.Errorf("%s: a click does not take the focus", name)
		}
	}
}

// A control that Windows does not create is an error, and leaves nothing behind.
func TestControlsThatCannotBeMade(t *testing.T) {
	th, _ := testTheme(t)
	const gone = win32.HWND(0x7FFFFFF0)
	before := len(controls)
	for name, err := range map[string]error{
		"panel":    second(NewPanel(th, gone, 0, PanelStyle{})),
		"icon":     second(NewIcon(th, gone, 0, TextIcon)),
		"sidebar":  second(NewSidebar(th, gone, 0, SidebarLayout{}, nil)),
		"expander": second(NewExpander(th, gone, 0, 0)),
		"pages":    second(NewPageView(th, gone, 0, NewPictures(1))),
		"bar":      second(NewBar(th, gone, 0, 0)),
		"trail":    second(NewTrail(th, gone, 0)),
		"splitter": second(NewSplitter(th, gone, 0)),
		"tiles":    second(NewTileView(th, gone, 0, "", "")),
		"picture":  second(NewPictureView(th, gone)),
		"progress": second(NewProgressBar(gone)),
		"editor":   second(NewTextEditor(th, gone, EditorOptions{})),
	} {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if creating != nil || len(controls) != before {
		t.Errorf("left behind: %v, %d controls", creating, len(controls)-before)
	}
}

func second[T any](_ T, err error) error { return err }

// gdiObjects is how many brushes, fonts, bitmaps and so on the program has. Windows gives it 10,000.
func gdiObjects() int {
	n, _, _ := procGetGuiResources.Call(uintptr(windows.CurrentProcess()), 0)
	return int(n)
}

func TestPaintingLeavesNothingBehind(t *testing.T) {
	th, host := testTheme(t)
	show(host)
	const times = 60
	leaves := func(name string, f func()) {
		t.Helper()
		f() // the first time, Windows makes objects of its own
		before := gdiObjects()
		for range times {
			f()
		}
		if n := gdiObjects() - before; n > times/4 {
			t.Errorf("%s: %d objects after %d times", name, n, times)
		}
	}
	painted := func(name string, h win32.HWND) {
		t.Helper()
		win32.SetWindowPos(h, win32.Rect{Right: 200, Bottom: 150})
		leaves(name, func() { win32.RedrawNow(h) })
	}
	p := must[*Panel](t)(NewPanel(th, host, 0, PanelStyle{Back: Light.Surface, Outer: Light.SurfaceAlt, Card: true}))
	painted("panel", p.HWND())
	painted("button", p.Button("Refresh", 1))
	painted("link", p.LinkButton("Show", 2))
	painted("card", p.CardButton(GlyphArchive, "Merge", "Files", 3))
	painted("label", p.Label("Text", TextBody, Light.Text))
	bar := must[*Bar](t)(NewBar(th, host, 0, 0))
	bar.Set([]Segment{{0.5, Light.Text}}, "")
	painted("bar", bar.HWND())
	s := must[*Sidebar](t)(NewSidebar(th, host, 0, SidebarLayout{Row: 34}, []SidebarItem{{Text: "Start"}}))
	painted("sidebar", s.HWND())
	leaves("fonts", func() { must[*Fonts](t)(NewFonts(96)).Close() })
	leaves("measuring", func() {
		th.Fonts.sizes = nil
		th.Fonts.Measure("Text", TextBody)
		th.Fonts.MeasureWrapped("Text", TextBody, 9)
	})
	leaves("cover", func() { NewCover(host).Lift() })
	leaves("bitmap", func() {
		b := NewBitmap(twoColors(8, 4))
		hdc := win32.GetDC(host)
		b.Draw(hdc, win32.Rect{Right: 8, Bottom: 4}, 90)
		win32.ReleaseDC(host, hdc)
		if b.Free(); b.Shown() {
			t.Error("shown after Free")
		}
	})
	leaves("pages", func() {
		pics := NewPictures(1)
		pics.Set(0, image.NewRGBA(image.Rect(0, 0, 4, 4)))
		pics.Set(0, image.NewRGBA(image.Rect(0, 0, 4, 4))) // it is there already
		pics.Free()
	})
	brush := func(end func(p *Panel)) func() {
		return func() {
			p := must[*Panel](t)(NewPanel(th, host, 0, PanelStyle{Back: Light.Surface}))
			label := p.Label("Text", TextBody, Light.Text)
			win32.SetWindowPos(label, win32.Rect{Right: 50, Bottom: 20})
			win32.RedrawNow(label)
			end(p)
			p.Destroy()
		}
	}
	leaves("panel that goes", brush(func(*Panel) {}))
	leaves("panel with another background", brush(func(p *Panel) {
		p.SetBack(Light.Error)
		win32.RedrawNow(p.children[0].hwnd)
	}))
	kept := p.backBrush()
	if p.backBrush() != kept {
		t.Error("a new brush each time")
	}
}

// What is drawn into the bitmap reaches the window, for each way to paint.
func TestPaintingReachesTheWindow(t *testing.T) {
	th, host := testTheme(t)
	show(host)
	win32.SetWindowPos(host, win32.Rect{Left: 40, Top: 40, Right: 240, Bottom: 140})
	p := must[*Panel](t)(NewPanel(th, host, 0, PanelStyle{Back: Light.Accent}))
	split := must[*Splitter](t)(NewSplitter(th, host, Light.Accent))
	for name, c := range map[string]struct {
		h    win32.HWND
		want Color
	}{"panel": {p.HWND(), Light.Accent}, "primary button": {p.PrimaryButton("", 1), Light.Accent}, "link": {p.LinkButton("", 2), Light.Accent}, "splitter": {split.HWND(), Light.Accent}} {
		win32.SetWindowPos(c.h, win32.Rect{Right: 100, Bottom: 60})
		win32.SendMessage(c.h, win32.WM_ERASEBKGND, 0, 0)
		win32.RedrawNow(c.h)
		if r, _, _ := procGetUpdateRect.Call(uintptr(c.h), 0, 0); r != 0 {
			t.Errorf("%s: still has to be painted", name)
		}
		if r := win32.SendMessage(c.h, win32.WM_ERASEBKGND, 0, 0); r != 1 {
			t.Errorf("%s: Windows erases it before, so it flickers", name)
		}
	}
}

// The program is told what happens to the header of a list, once the list knows it.
func TestListHeaderTellsWhatHappens(t *testing.T) {
	th, host := testTheme(t)
	lv := must[win32.HWND](t)(win32.CreateWindow(0, win32.WC_LISTVIEW, "", win32.WS_CHILD|win32.WS_VISIBLE|win32.LVS_REPORT, 0, 0, 300, 200, host, 0))
	win32.ListInsertColumn(lv, 0, "Folder", 120, false)
	var codes []uint32
	StyleListHeader(th, lv, func(code uint32) { codes = append(codes, code) })
	header := win32.ListHeader(lv)
	notify := func(from win32.HWND, code uint32) {
		h := struct {
			win32.NMHdr
			rest [32]uint64
		}{NMHdr: win32.NMHdr{HwndFrom: from, Code: code}}
		win32.SendMessage(lv, win32.WM_NOTIFY, 0, uintptr(unsafe.Pointer(&h)))
	}
	codes = nil
	const released = ^uint32(15) // NM_RELEASEDCAPTURE, -16
	notify(header, released)
	notify(host, released)
	win32.SendMessage(lv, win32.WM_CONTEXTMENU, uintptr(header), 0)
	if !slices.Equal(codes, []uint32{released, 0}) {
		t.Errorf("told %v", codes)
	}
	StyleListHeader(th, host, nil) // no list: nothing to do
}

// The keys of the editor that go to another control.
func TestTextEditorKeysMoveTheFocus(t *testing.T) {
	e := testEditor(t)
	show(win32.TopWindow(e.HWND()))
	e.SetText("one two\n")
	win32.SetText(e.Find(), "one")
	win32.SetFocus(e.Field())
	holding(win32.VK_CONTROL, func() {
		if !e.Key('F') || win32.Focus() != e.Find() {
			t.Error("Ctrl+F does not go to the field Find")
		}
		if e.Key('G') {
			t.Error("Ctrl+G has no meaning")
		}
	})
	const getSel = 0x00B0 // EM_GETSEL
	if r := win32.SendMessage(e.Find(), getSel, 0, 0); r != 3<<16 {
		t.Errorf("Ctrl+F selects %#x", r)
	}
	if e.Key('F') {
		t.Error("F without Ctrl is text")
	}
	win32.SetFocus(e.Field())
	holding(win32.VK_MENU, func() {
		if e.Key(win32.VK_TAB) {
			t.Error("Alt+Tab belongs to Windows")
		}
	})
	holding(win32.VK_SHIFT, func() {
		if !e.Key(win32.VK_TAB) || win32.Focus() == e.Field() || e.Text() != "one two\n" {
			t.Error("Shift+Tab does not leave the text")
		}
	})
	win32.SelectRange(e.Field(), 7, 7)
	if !e.Key(win32.VK_F3) {
		t.Error("F3 does not find")
	}
	if from, to := win32.TextRange(e.Field()); from != 0 || to != 3 {
		t.Errorf("F3 found %d–%d", from, to)
	}
	win32.SetFocus(0)
	win32.SendMessage(e.view.hwnd, win32.WM_LBUTTONDOWN, 0, 0)
	if win32.Focus() != e.Field() {
		t.Error("a click on the numbers does not go to the text")
	}
	says(t, "field", e.Field(), "Settings")
	says(t, "Find", e.Find(), "Find")
	says(t, "button", e.next, "Next place")
}

// No key with Ctrl puts a character into the text that nobody sees there.
func TestTextEditorInsertsNothingUnseen(t *testing.T) {
	e := testEditor(t)
	press := func(key uintptr, mods ...byte) string {
		e.SetText("ab\n")
		win32.SetFocus(e.Field())
		win32.SelectRange(e.Field(), 1, 1)
		var keys [256]byte
		for _, m := range mods {
			keys[m] = 0x80
		}
		procSetKeyboardState.Call(pointer(&keys[0]))
		defer func() { keys = [256]byte{}; procSetKeyboardState.Call(pointer(&keys[0])) }()
		win32.PostMessage(e.Field(), win32.WM_KEYDOWN, key, 1)
		settle()
		return e.Text()
	}
	for _, key := range []uintptr{win32.VK_OEM_MINUS, win32.VK_SPACE, 'I'} {
		for _, mods := range [][]byte{{win32.VK_CONTROL}, {win32.VK_CONTROL, win32.VK_SHIFT}} {
			want := "ab\n"
			if key == win32.VK_SPACE && len(mods) == 1 {
				want = "a b\n"
			}
			if got := press(key, mods...); got != want {
				t.Errorf("key %#x with %#x: %+q, want %q", key, mods, got, want)
			}
		}
	}
	if got := press(win32.VK_SPACE, win32.VK_SHIFT); got != "a b\n" {
		t.Errorf("Shift+Space: %+q", got)
	}
}

// The places of all parts of the editor, in a wide, a narrow and a very narrow window.
func TestTextEditorLayout(t *testing.T) {
	d := newDrawings(t)
	if err := win32.LoadRichEdit(); err != nil {
		t.Fatal(err)
	}
	e := must[*TextEditor](t)(NewTextEditor(d.Theme, d.host, EditorOptions{Name: "Settings", Above: "Lines that begin with # are comments.", Limit: 1000, Back: d.Palette.Surface}))
	var out strings.Builder
	places := func(what string) {
		fmt.Fprintf(&out, "# %s\n", what)
		area := win32.WindowRect(e.HWND())
		for _, c := range []struct {
			name string
			h    win32.HWND
		}{{"above", e.above}, {"count", e.count}, {"find", e.find}, {"clear", e.clear}, {"back", e.back}, {"next", e.next}, {"numbers", e.view.hwnd}, {"text", e.field}, {"position", e.pos}, {"state", e.state}} {
			r := win32.WindowRect(c.h)
			fmt.Fprintf(&out, "%s %d,%d–%d,%d\n", c.name, r.Left-area.Left, r.Top-area.Top, r.Right-area.Left, r.Bottom-area.Top)
		}
	}
	for _, width := range []int32{1400, 900, 500} {
		e.Place(win32.Rect{Right: width, Bottom: 600}, 20)
		places(fmt.Sprint("width ", width))
	}
	e.SetText(strings.Repeat("a\n", 10000))
	places("five digits")
	e.Place(win32.Rect{Right: 1400, Bottom: 100}, 20)
	places("very low")
	e.SetAbove("")
	places("without an explanation")
	golden(t, "editor.txt", out.String())
}
