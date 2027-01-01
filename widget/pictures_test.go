//go:build windows

package widget

import (
	"image"
	"image/color"
	"reflect"
	"slices"
	"testing"

	"github.com/phsc84/safekit/win32"

	"golang.org/x/sys/windows"
)

var (
	red  = color.RGBA{200, 0, 0, 255}
	blue = color.RGBA{0, 0, 200, 255}
)

// twoColors is an image whose left half is red and whose right half is blue.
func twoColors(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, red)
			if x >= w/2 {
				img.Set(x, y, blue)
			}
		}
	}
	return img
}

// at packs a mouse position into an lparam.
func at(x, y int32) uintptr { return uintptr(uint16(x)) | uintptr(uint16(y))<<16 }

var procSetKeyboardState = windows.NewLazySystemDLL("user32.dll").NewProc("SetKeyboardState")

// holding calls f while this thread sees key as pressed; the keyboard itself is left alone.
func holding(key byte, f func()) {
	var keys [256]byte
	keys[key] = 0x80
	procSetKeyboardState.Call(pointer(&keys[0]))
	defer func() { keys[key] = 0; procSetKeyboardState.Call(pointer(&keys[0])) }()
	f()
}

func TestBitmapTurnsAndFits(t *testing.T) {
	testTheme(t)
	left, right := RGB(200, 0, 0), RGB(0, 0, 200)
	b := NewBitmap(twoColors(40, 20))
	for deg, want := range map[int][2]Color{0: {left, right}, 180: {right, left}, -180: {right, left}} {
		hdc, px := canvas(t, 40, 20)
		b.Draw(hdc, win32.Rect{Right: 40, Bottom: 20}, deg)
		expect(t, "left half", px(5, 10), want[0])
		expect(t, "right half", px(35, 10), want[1])
	}
	for deg, want := range map[int][2]Color{90: {left, right}, 270: {right, left}} {
		w, h := b.Size(deg)
		if w != 20 || h != 40 {
			t.Fatalf("turned by %d: %d x %d", deg, w, h)
		}
		hdc, px := canvas(t, w, h)
		b.Draw(hdc, win32.Rect{Right: w, Bottom: h}, deg)
		expect(t, "upper half", px(10, 5), want[0])
		expect(t, "lower half", px(10, 35), want[1])
	}
	b.Free()
	if b.Shown() || NewBitmap(nil).Shown() || (*Bitmap)(nil).Shown() {
		t.Error("a picture that is gone or was never there is shown")
	}

	// A picture with its own origin and transparency gets a white ground.
	odd := image.NewNRGBA(image.Rect(5, 5, 15, 15))
	hdc, px := canvas(t, 10, 10)
	NewBitmap(odd).Draw(hdc, win32.Rect{Right: 10, Bottom: 10}, 0)
	expect(t, "transparent", px(5, 5), RGB(255, 255, 255))

	r := win32.Rect{Left: 10, Top: 10, Right: 110, Bottom: 60}
	for _, c := range []struct {
		w, h int32
		want win32.Rect
	}{{200, 100, r}, {100, 100, win32.Rect{Left: 35, Top: 10, Right: 85, Bottom: 60}}, {400, 100, win32.Rect{Left: 10, Top: 22, Right: 110, Bottom: 47}},
		{0, 5, win32.Rect{Left: 10, Top: 10, Right: 10, Bottom: 10}}} {
		if got := Fit(r, c.w, c.h); got != c.want {
			t.Errorf("Fit %d x %d: %+v, want %+v", c.w, c.h, got, c.want)
		}
	}
}

func TestPictureViewShowsThePictureOrAText(t *testing.T) {
	th, host := testTheme(t)
	v, err := NewPictureView(th, host)
	if err != nil {
		t.Fatal(err)
	}
	b := NewBitmap(twoColors(40, 20))
	defer b.Free()
	v.Set(b, 0, "", "Holiday")
	px := render(t, v.HWND(), 108, 58)
	expect(t, "left", px(20, 29), RGB(200, 0, 0))
	expect(t, "right", px(90, 29), RGB(0, 0, 200))
	v.Set(nil, 0, "██████ ██████", "Holiday")
	if px = render(t, v.HWND(), 108, 58); !anyPixel(px, 108, 58, Light.TextSecondary) {
		t.Error("without a picture, the text is missing")
	}
	win32.SendMessage(v.HWND(), win32.WM_MOUSEMOVE, 0, at(5, 5)) // has no meaning here
}

func newPages(t *testing.T, n int) (*PageView, *Pictures, *[]int) {
	t.Helper()
	th, host := testTheme(t)
	pics := NewPictures(n)
	v, err := NewPageView(th, host, 7, pics)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pics.Free)
	var asked []int
	v.Need = func(i int) { asked = append(asked, i) }
	win32.SetWindowPos(v.HWND(), win32.Rect{Right: 220, Bottom: 300})
	return v, pics, &asked
}

func TestPageViewAsksForWhatIsInSight(t *testing.T) {
	v, pics, asked := newPages(t, 6)
	key := func(k uintptr) { win32.SendMessage(v.HWND(), win32.WM_KEYDOWN, k, 0) }
	if !slices.Equal(*asked, []int{0, 1}) || v.name() != "Page 1 of 6" {
		t.Fatalf("asked for %v at %s", *asked, v.name())
	}
	key(win32.VK_END)
	if v.name() != "Page 6 of 6" || !slices.Contains(*asked, 5) || slices.Contains(*asked, 2) {
		t.Fatalf("at the end: %s, asked for %v", v.name(), *asked)
	}
	_, end := v.offset()
	key(win32.VK_DOWN)
	if _, y := v.offset(); y != end {
		t.Errorf("scrolled beyond the end: %d, then %d", end, y)
	}
	key(win32.VK_HOME)

	// A page that can't be shown says so; Retry asks for it again.
	pics.Set(0, twoColors(100, 50))
	pics.Set(1, nil)
	pics.Set(99, nil)
	if pics.Loaded() != 1 {
		t.Errorf("%d pages loaded", pics.Loaded())
	}
	v.Refresh()
	*asked = nil
	pics.Retry()
	v.Refresh()
	if !slices.Contains(*asked, 1) || slices.Contains(*asked, 0) {
		t.Errorf("after Retry asked for %v", *asked)
	}
	px := render(t, v.HWND(), 220, 300)
	expect(t, "left half of the page", px(30, 30), RGB(200, 0, 0))
	expect(t, "right half of the page", px(150, 30), RGB(0, 0, 200))
	expect(t, "beside the page", px(2, 30), Light.SurfaceAlt)
}

func TestPageViewFramesMarks(t *testing.T) {
	v, pics, _ := newPages(t, 2)
	orange, blue := Light.Mark1, Light.Mark2
	line := v.theme.Scale.Px(2)
	// place is a point of the first page in ten-thousandths, where it stands in the control now.
	place := func(x, y int32) (int32, int32) {
		rs, _ := v.rects()
		dx, dy := v.offset()
		return rs[0].Left + rs[0].Width()*x/markFull - dx, rs[0].Top + rs[0].Height()*y/markFull - dy
	}
	// framed checks the lines around a part, and that they leave the part itself free.
	framed := func(what string, m Mark) {
		t.Helper()
		px := render(t, v.HWND(), 220, 300)
		l, top := place(m.Left, m.Top)
		r, b := place(m.Right, m.Bottom)
		x, y, out := (l+r)/2, (top+b)/2, line+line/2
		expect(t, what+", left", px(l-out, y), m.Color)
		expect(t, what+", right", px(r+out, y), m.Color)
		expect(t, what+", top", px(x, top-out), m.Color)
		expect(t, what+", bottom", px(x, b+out), m.Color)
		expect(t, what+", corner", px(l-out, top-out), m.Color)
		for _, p := range [][2]int32{{x, y}, {l + 1, y}, {x, top + 1}, {l - 3*line, y}} {
			if px(p[0], p[1]) == m.Color {
				t.Errorf("%s: the frame covers %v", what, p)
			}
		}
	}

	part := Mark{Left: 2500, Top: 2000, Right: 7500, Bottom: 6000, Color: orange}
	pics.SetMarks(0, []Mark{part}) // before the image
	pics.SetMarks(7, []Mark{part}) // no such page
	if px := render(t, v.HWND(), 220, 300); anyPixel(px, 220, 300, orange) {
		t.Error("a frame on a page that is not loaded yet")
	}
	pics.Set(0, twoColors(200, 200))
	v.Refresh()
	framed("loaded", part)

	// Other marks replace them; one without a size draws nothing, one beyond the page ends at its edge.
	pics.SetMarks(0, []Mark{{Left: 5000, Top: 5000, Right: 5000, Bottom: 5000, Color: orange}, {Left: 8000, Top: 8000, Right: 1 << 30, Bottom: 1 << 30, Color: blue}})
	v.Refresh()
	px := render(t, v.HWND(), 220, 300)
	if anyPixel(px, 220, 300, orange) {
		t.Error("the old frame is still there, or one of a part without a size")
	}
	right, y := place(markFull, 9000)
	expect(t, "right edge of the page", px(right+line+line/2, y), blue)
	expect(t, "beyond it", px(right+3*line, y), Light.SurfaceAlt)

	// Scrolled and zoomed, the frame stays at its place on the page.
	v.Zoom(2)
	part = Mark{Left: 1000, Top: 2000, Right: 4000, Bottom: 5000, Color: orange}
	pics.SetMarks(0, []Mark{part})
	v.scrollTo(0, 0)
	framed("zoomed", part)
	v.scrollPx(0, 20)
	if _, y := v.offset(); y == 0 {
		t.Fatal("not scrolled")
	}
	framed("scrolled", part)
}

func TestPageViewMoves(t *testing.T) {
	v, _, _ := newPages(t, 4)
	send := func(msg uint32, wparam, lparam uintptr) { win32.SendMessage(v.HWND(), msg, wparam, lparam) }
	y := func() int32 { _, y := v.offset(); return y }
	forth := func(what string, f, back func()) {
		t.Helper()
		before := y()
		f()
		if y() <= before {
			t.Errorf("%s: from %d to %d", what, before, y())
		}
		back()
		if d := y() - before; d < -2 || d > 2 { // whole thousandths of the width
			t.Errorf("%s and back: from %d to %d", what, before, y())
		}
	}
	key := func(k uintptr) func() { return func() { send(win32.WM_KEYDOWN, k, 0) } }
	forth("arrow", key(win32.VK_DOWN), key(win32.VK_UP))
	forth("page", key(win32.VK_NEXT), key(win32.VK_PRIOR))
	bar := func(code uintptr) func() { return func() { send(win32.WM_VSCROLL, code, 0) } }
	forth("line of the scroll bar", bar(win32.SB_LINEDOWN), bar(win32.SB_LINEUP))
	forth("page of the scroll bar", bar(win32.SB_PAGEDOWN), bar(win32.SB_PAGEUP))
	wheel := func(n int16) func() { return func() { send(win32.WM_MOUSEWHEEL, uintptr(uint16(n))<<16, 0) } }
	forth("wheel", wheel(-win32.WHEEL_DELTA), wheel(win32.WHEEL_DELTA))
	drag := func(from, to int32) func() {
		return func() {
			send(win32.WM_LBUTTONDOWN, 0, at(50, from))
			send(win32.WM_MOUSEMOVE, 0, at(50, to))
			send(win32.WM_LBUTTONUP, 0, at(50, to))
			send(win32.WM_MOUSEMOVE, 0, at(50, 250)) // released
		}
	}
	forth("drag", drag(100, 40), drag(40, 100))

	wide := v.width()
	holding(win32.VK_CONTROL, func() { wheel(win32.WHEEL_DELTA)() })
	if v.width() <= wide {
		t.Errorf("Ctrl and wheel: width %d, then %d", wide, v.width())
	}
	key(win32.VK_RIGHT)()
	x, _ := v.offset()
	key(win32.VK_LEFT)()
	if back, _ := v.offset(); x <= 0 || back >= x {
		t.Errorf("sideways: %d, then %d", x, back)
	}
	holding(win32.VK_CONTROL, func() { wheel(-win32.WHEEL_DELTA)() })
	for range 20 {
		v.Zoom(-1)
	}
	if v.pics.zoom != zoomMin {
		t.Errorf("smallest zoom %d", v.pics.zoom)
	}
	render(t, v.HWND(), 220, 300) // pages narrower than the control
	if v.Zoom(0); v.width() != wide {
		t.Errorf("Zoom 0: width %d, want %d", v.width(), wide)
	}
	if v.key('X', 1, 1) {
		t.Error("X has no meaning here")
	}
	send(win32.WM_SETFOCUS, 0, 0)
	expect(t, "outline of the focus", render(t, v.HWND(), 220, 300)(100, 0), Light.Text)
	send(win32.WM_KILLFOCUS, 0, 0)
	if render(t, v.HWND(), 220, 300)(100, 0) == Light.Text {
		t.Error("the outline stays without the focus")
	}
}

type tilesTest struct {
	*TileView
	selected [][]int
	opened   []int
	moved    []int
	hovered  []int
}

func newTiles(t *testing.T, n int) *tilesTest {
	t.Helper()
	th, host := testTheme(t)
	v, err := NewTileView(th, host, 8, "Pages", "No page yet")
	if err != nil {
		t.Fatal(err)
	}
	b := NewBitmap(twoColors(40, 20))
	t.Cleanup(b.Free)
	w := &tilesTest{TileView: v}
	v.Tile = func(i int) Tile {
		return Tile{W: 40, H: 20, Caption: "Page", Sub: "A4", Badge: "new", Good: i == 1, Bad: i == 2, Name: "Page", Error: map[int]string{2: "broken"}[i]}
	}
	v.Picture = func(i int) *Bitmap {
		switch i {
		case 2:
			return NewBitmap(nil)
		case 3:
			return nil
		}
		return b
	}
	v.OnSelect = func(sel []int) { w.selected = append(w.selected, sel) }
	v.OnOpen = func(i int) { w.opened = append(w.opened, i) }
	v.OnMove = func(to int) { w.moved = append(w.moved, to) }
	v.OnHover = func(i int) { w.hovered = append(w.hovered, i) }
	win32.SetWindowPos(v.HWND(), win32.Rect{Right: 420, Bottom: 320})
	v.Set(n, 100, nil, "No page yet")
	if n > 0 && v.st.cols != 3 {
		t.Fatalf("%d columns", v.st.cols)
	}
	return w
}

// middle is the middle of tile i.
func (w *tilesTest) middle(i int) uintptr {
	r := w.rect(i)
	return at((r.Left+r.Right)/2, (r.Top+r.Bottom)/2)
}

func (w *tilesTest) send(msg uint32, wparam, lparam uintptr) {
	win32.SendMessage(w.HWND(), msg, wparam, lparam)
}

func (w *tilesTest) click(i int) {
	w.send(win32.WM_LBUTTONDOWN, 0, w.middle(i))
	w.send(win32.WM_LBUTTONUP, 0, w.middle(i))
}

func (w *tilesTest) expectSelected(t *testing.T, what string, want ...int) {
	t.Helper()
	if got := w.st.selected(); !slices.Equal(got, want) {
		t.Errorf("%s: %v selected, want %v", what, got, want)
	}
}

func TestTilesSelectWithMouseAndKeyboard(t *testing.T) {
	w := newTiles(t, 30)
	w.click(1)
	w.expectSelected(t, "click", 1)
	holding(win32.VK_CONTROL, func() { w.click(4) })
	w.expectSelected(t, "Ctrl and click", 1, 4)
	holding(win32.VK_SHIFT, func() { w.click(2) })
	w.expectSelected(t, "Shift and click", 2, 3, 4)
	w.click(3) // on a selected tile: only when the button is released
	w.expectSelected(t, "click in the selection", 3)
	w.send(win32.WM_KEYDOWN, win32.VK_RIGHT, 0)
	w.expectSelected(t, "Right", 4)
	w.send(win32.WM_KEYDOWN, win32.VK_END, 0)
	w.expectSelected(t, "End", 29)
	if from, to := w.Visible(); w.y == 0 || from > 29 || to != 30 {
		t.Errorf("the last tile must come into sight: %d to %d", from, to)
	}
	holding(win32.VK_CONTROL, func() { w.send(win32.WM_KEYDOWN, win32.VK_SPACE, 0) })
	w.expectSelected(t, "Ctrl and Space")
	holding(win32.VK_CONTROL, func() { w.send(win32.WM_KEYDOWN, 'A', 0) })
	if len(w.st.selected()) != 30 {
		t.Errorf("Ctrl+A selects %d", len(w.st.selected()))
	}
	w.send(win32.WM_KEYDOWN, win32.VK_HOME, 0)
	w.expectSelected(t, "Home", 0)
	w.send(win32.WM_KEYDOWN, win32.VK_RETURN, 0)
	w.send(win32.WM_LBUTTONDBLCLK, 0, w.middle(1))
	if !slices.Equal(w.opened, []int{0, 1}) {
		t.Errorf("opened %v", w.opened)
	}
	calls := len(w.selected)
	w.send(win32.WM_LBUTTONDOWN, 0, at(1, 1)) // between the tiles
	w.send(win32.WM_LBUTTONUP, 0, at(1, 1))
	w.Set(30, 100, []int{0}, "")
	if len(w.selected) != calls {
		t.Error("the selection didn't change, but OnSelect was called")
	}
	w.Set(30, 100, []int{20}, "") // set by the program: into sight
	if from, to := w.Visible(); from > 20 || to <= 20 {
		t.Errorf("tile 20 is not in sight: %d to %d", from, to)
	}
}

func TestTilesScroll(t *testing.T) {
	w := newTiles(t, 30)
	seen := 0
	w.OnSeen = func() { seen++ }
	for _, c := range []struct{ down, up uintptr }{{win32.SB_LINEDOWN, win32.SB_LINEUP}, {win32.SB_PAGEDOWN, win32.SB_PAGEUP}} {
		w.send(win32.WM_VSCROLL, c.down, 0)
		if w.y <= 0 {
			t.Errorf("scroll bar %d: at %d", c.down, w.y)
		}
		w.send(win32.WM_VSCROLL, c.up, 0)
		if w.y != 0 {
			t.Errorf("scroll bar %d and back: at %d", c.down, w.y)
		}
	}
	wheel := int16(-win32.WHEEL_DELTA)
	w.send(win32.WM_MOUSEWHEEL, uintptr(uint16(wheel))<<16, 0)
	if w.y <= 0 || seen != 5 {
		t.Errorf("wheel: at %d, %d times told", w.y, seen)
	}
}

func TestTilesAreDraggedToAnotherPlace(t *testing.T) {
	w := newTiles(t, 5)
	drag := func(to uintptr) {
		w.send(win32.WM_LBUTTONDOWN, 0, w.middle(0))
		w.send(win32.WM_MOUSEMOVE, 0, w.middle(0)+1) // too short for a drag
		if w.drag {
			t.Fatal("one pixel is no drag")
		}
		w.send(win32.WM_MOUSEMOVE, 0, to)
	}
	r := w.rect(2)
	drag(at(r.Right-2, r.Top+20))
	render(t, w.HWND(), 420, 320) // with the mark of the place
	w.send(win32.WM_LBUTTONUP, 0, at(r.Right-2, r.Top+20))
	if !slices.Equal(w.moved, []int{3}) || w.drag {
		t.Errorf("moved to %v, still dragging: %t", w.moved, w.drag)
	}
	drag(w.middle(4))
	w.send(win32.WM_KEYDOWN, win32.VK_ESCAPE, 0)
	w.send(win32.WM_LBUTTONUP, 0, w.middle(4))
	drag(w.middle(4))
	w.send(win32.WM_CAPTURECHANGED, 0, 0) // another window took the mouse
	if len(w.moved) != 1 || w.drag {
		t.Errorf("a drag that was given up moved: %v", w.moved)
	}
}

func TestTilesPaintAndHover(t *testing.T) {
	w := newTiles(t, 5)
	w.click(0)
	px := render(t, w.HWND(), 420, 320)
	r := w.rect(0)
	expect(t, "left half of the picture", px(r.Left+20, r.Top+6+50), RGB(200, 0, 0))
	expect(t, "right half of the picture", px(r.Right-20, r.Top+6+50), RGB(0, 0, 200))
	w.send(win32.WM_MOUSEMOVE, 0, w.middle(1))
	w.send(win32.WM_MOUSEMOVE, 0, w.middle(1))
	w.send(win32.WM_MOUSELEAVE, 0, 0)
	if !slices.Equal(w.hovered, []int{1, -1}) {
		t.Errorf("hovered %v", w.hovered)
	}
	w.send(win32.WM_SETFOCUS, 0, 0)
	render(t, w.HWND(), 420, 320)
	w.send(win32.WM_KILLFOCUS, 0, 0)
	w.Refresh()

	empty := newTiles(t, 0)
	empty.send(win32.WM_KEYDOWN, win32.VK_RETURN, 0)
	if px = render(t, empty.HWND(), 420, 320); len(empty.opened) != 0 || !anyPixel(px, 420, 320, Light.TextSecondary) {
		t.Errorf("without tiles: opened %v, or the text is missing", empty.opened)
	}
}

// A page much wider than high has less than a pixel of height; it is drawn all the same.
func TestFlatPage(t *testing.T) {
	v, pics, _ := newPages(t, 1)
	pics.Set(0, twoColors(1000, 1))
	v.Refresh()
	expect(t, "the page", render(t, v.HWND(), 220, 300)(30, v.gap()), RGB(200, 0, 0))
}

// A mark has a color that nothing else in the window has, and that can be seen on a white page.
func TestMarkColors(t *testing.T) {
	used := map[Color][]string{}
	p := reflect.ValueOf(Light)
	for i := range p.NumField() {
		c := p.Field(i).Interface().(Color)
		used[c] = append(used[c], p.Type().Field(i).Name)
	}
	for i, c := range []Color{Light.Mark1, Light.Mark2, Light.Mark3} {
		if len(used[c]) != 1 {
			t.Errorf("mark %d has the color of %v", i+1, used[c])
		}
		if r := contrast(c, RGB(255, 255, 255)); r < 4.5 {
			t.Errorf("mark %d: contrast %.1f to white", i+1, r)
		}
	}
}
