//go:build windows

package widget

import (
	"bytes"
	"strings"
	"testing"

	"github.com/phsc84/safekit/guitest"
	"github.com/phsc84/safekit/win32"

	"golang.org/x/sys/windows"
)

var procGetWindow = windows.NewLazySystemDLL("user32.dll").NewProc("GetWindow")

// behind is the next visible window behind h.
func behind(h win32.HWND) win32.HWND {
	const next = 2
	for range 20 {
		r, _, _ := procGetWindow.Call(uintptr(h), next)
		if h = win32.HWND(r); h == 0 || win32.IsWindowVisible(h) {
			break
		}
	}
	return h
}

// coverPage is a visible window with a panel in one color.
func coverPage(t *testing.T) (host win32.HWND, p *Panel) {
	t.Helper()
	th, host := testTheme(t)
	show(host)
	win32.SetWindowPos(host, win32.Rect{Left: 40, Top: 40, Right: 340, Bottom: 240})
	p = must[*Panel](t)(NewPanel(th, host, 0, PanelStyle{Back: Light.Accent}))
	win32.SetWindowPos(p.HWND(), win32.Rect{Right: 300, Bottom: 200})
	win32.RedrawAll(host)
	return host, p
}

// While the cover is there, it shows the page as it was; afterwards the window shows what was painted below it.
func TestCoverShowsTheOldPage(t *testing.T) {
	host, p := coverPage(t)
	before, _ := guitest.Screen(host)
	c := NewCover(host)
	if c == nil {
		t.Fatal("no cover")
	}
	if at := win32.WindowRect(c.hwnd); at != win32.WindowRect(host) {
		t.Errorf("the cover is at %v, the page at %v", at, win32.WindowRect(host))
	}
	if !win32.IsWindowVisible(c.hwnd) || behind(c.hwnd) != host {
		t.Error("the cover is not seen right in front of the page")
	}
	p.SetBack(Light.Error)
	win32.RedrawAll(host)
	c.Lift()
	if win32.IsWindow(c.hwnd) {
		t.Error("the cover stays")
	}
	after, _ := guitest.Screen(host)
	win32.RedrawAll(host)
	if fresh, _ := guitest.Screen(host); !bytes.Equal(after, fresh) || bytes.Equal(after, before) {
		t.Error("the window does not show the new page")
	}
}

// The picture is that of the page, but open where Windows rounds the corners of a window.
func TestCoverPicture(t *testing.T) {
	host, _ := coverPage(t)
	r := win32.ClientRect(host)
	from := win32.GetDC(host)
	defer win32.ReleaseDC(host, from)
	mem := win32.CreateCompatibleDC(from)
	defer win32.DeleteDC(mem)
	bmp := win32.CreateCompatibleBitmap(from, r.Width(), r.Height())
	defer win32.DeleteObject(bmp)
	defer win32.SelectObject(mem, win32.SelectObject(mem, bmp))
	(&Cover{over: host}).draw(mem, from, r, 0)
	round := Scale(win32.DpiForWindow(host)).Px(8)
	for _, c := range []struct {
		x, y int32
		want Color
	}{{0, 0, Light.Accent}, {299, 0, Light.Accent}, {150, 100, Light.Accent}, {150, 199, Light.Accent},
		{0, 199 - round, Light.Accent}, {0, 200 - round, seeThrough}, {round - 1, 199, seeThrough}, {round, 199, Light.Accent},
		{299, 199 - round, Light.Accent}, {299, 200 - round, seeThrough}, {300 - round, 199, seeThrough}, {299 - round, 199, Light.Accent}} {
		if got, _, _ := procGetPixel.Call(mem, uintptr(c.x), uintptr(c.y)); Color(got) != c.want {
			t.Errorf("%06x at (%d, %d), want %06x", got, c.x, c.y, c.want)
		}
	}
}

// Lift paints what still waits before the cover goes, or the old page would be seen once more.
func TestCoverLiftsOverAFinishedPage(t *testing.T) {
	host, p := coverPage(t)
	c := NewCover(host)
	p.SetBack(Light.Error)
	win32.InvalidateAll(host)
	painted, open := 0, 0
	win32.Subclass(p.HWND(), func(_ win32.HWND, msg uint32, _, _ uintptr, def func() uintptr) uintptr {
		if msg == win32.WM_PAINT {
			if painted++; !win32.IsWindow(c.hwnd) {
				open++
			}
		}
		return def()
	})
	c.Lift()
	if painted == 0 || open > 0 {
		t.Errorf("painted %d times, %d of them without the cover", painted, open)
	}
}

// The cover stands right in front of its window, not in front of another program's, and takes no focus.
func TestCoverStaysWithItsWindow(t *testing.T) {
	host, _ := coverPage(t)
	other, err := win32.CreateWindow(0, "STATIC", "", win32.WS_POPUP, 60, 60, 100, 100, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { win32.DestroyWindow(other) })
	show(other)
	focus := win32.Focus()
	c := NewCover(host)
	if c == nil {
		t.Fatal("no cover")
	}
	defer c.Lift()
	if b := behind(c.hwnd); b != host {
		t.Errorf("behind the cover is %x, not its window %x", b, host)
	}
	in := false
	for h := behind(other); h != 0; h = behind(h) {
		if in = h == c.hwnd; in {
			break
		}
	}
	if !in {
		t.Error("the cover hides a window that stood in front")
	}
	if win32.Focus() != focus {
		t.Error("the cover took the focus")
	}
}

func TestCoverOfNothing(t *testing.T) {
	host, _ := coverPage(t)
	win32.SetWindowPos(host, win32.Rect{Left: 40, Top: 40, Right: 40, Bottom: 240})
	if c := NewCover(host); c != nil {
		c.Lift()
		t.Error("a cover for a window without a width")
	}
	win32.SetWindowPos(host, win32.Rect{Left: 40, Top: 40, Right: 340, Bottom: 240})
	win32.ShowWindow(host, 0)
	if c := NewCover(host); c != nil {
		c.Lift()
		t.Error("a cover for a hidden window")
	}
	(*Cover)(nil).Lift()
}

// A page that changes step by step shows each step complete: Update paints what waits under the cover, which
// follows its window when that gets another size.
func TestCoverUpdate(t *testing.T) {
	host, p := coverPage(t)
	c := NewCover(host)
	if c == nil {
		t.Fatal("no cover")
	}
	defer c.Lift()
	painted := 0
	win32.Subclass(p.HWND(), func(_ win32.HWND, msg uint32, _, _ uintptr, def func() uintptr) uintptr {
		if msg == win32.WM_PAINT {
			painted++
		}
		return def()
	})
	win32.SetWindowPos(host, win32.Rect{Left: 50, Top: 40, Right: 350, Bottom: 290})
	p.SetBack(Light.Error)
	win32.InvalidateAll(host)
	painted = 0
	if c.Update(); painted == 0 {
		t.Error("what waited was not painted")
	}
	if at := win32.WindowRect(c.hwnd); at != win32.WindowRect(host) {
		t.Errorf("the cover is at %v, the window at %v", at, win32.WindowRect(host))
	}
	win32.SetWindowPos(host, win32.Rect{Left: 50, Top: 40, Right: 50, Bottom: 290})
	c.Update() // nothing to show
	(*Cover)(nil).Update()
}

// While the bar moves, its window is covered, so nobody sees the panes get their places one by one. The cover goes
// when the bar rests, is let go, or the page goes with it.
func TestSplitterCoversTheSteps(t *testing.T) {
	host, p := coverPage(t)
	split := must[*Splitter](t)(NewSplitter(p.theme, p.HWND(), Light.Surface))
	p.Adopt(split.HWND())
	win32.SetWindowPos(split.HWND(), win32.Rect{Top: 100, Right: 300, Bottom: 108})
	send := func(msg uint32, y int32) {
		win32.SendMessage(split.HWND(), msg, 0, uintptr(uint16(10))|uintptr(uint16(y))<<16)
	}
	covered := 0
	split.OnMove = func(top int32) {
		if split.cover != nil && win32.IsWindowVisible(split.cover.hwnd) && split.cover.over == host {
			covered++
		}
		win32.SetWindowPos(split.HWND(), win32.Rect{Top: top, Right: 300, Bottom: top + 8})
	}
	send(win32.WM_LBUTTONDOWN, 4)
	if split.cover != nil {
		t.Error("covered before the bar moved")
	}
	send(win32.WM_MOUSEMOVE, 14)
	first := split.cover
	send(win32.WM_MOUSEMOVE, 14)
	if covered != 2 || first == nil || split.cover != first {
		t.Fatalf("%d of 2 steps under the same cover", covered)
	}
	gone := func(when string) {
		t.Helper()
		if split.cover != nil || win32.IsWindow(first.hwnd) {
			t.Errorf("%s: the cover is still there", when)
		}
	}
	win32.SendMessage(split.HWND(), win32.WM_TIMER, splitterTimer, 0)
	gone("the bar rests")
	send(win32.WM_LBUTTONUP, 4)
	for when, end := range map[string]func(){
		"let go":                       func() { send(win32.WM_LBUTTONUP, 4) },
		"another window has the mouse": func() { win32.ReleaseCapture() },
	} {
		send(win32.WM_LBUTTONDOWN, 4)
		send(win32.WM_MOUSEMOVE, 6)
		if first = split.cover; first == nil {
			t.Fatalf("%s: no cover", when)
		}
		end()
		gone(when)
	}
	send(win32.WM_LBUTTONDOWN, 4)
	split.OnMove = func(int32) { first = split.cover; p.Clear() }
	send(win32.WM_MOUSEMOVE, 6)
	gone("the page goes while the bar moves")
}

// A window that changes its size with the bar gets it from Fit, after the panes have their places. In both
// directions the cover is as large as the window then and shows what stands in it.
func TestSplitterFitsItsWindow(t *testing.T) {
	host, p := coverPage(t)
	split := must[*Splitter](t)(NewSplitter(p.theme, p.HWND(), Light.Surface))
	text := p.Label("Space needed", TextBody, Light.Text)
	top, calls := int32(100), ""
	split.OnMove = func(to int32) {
		calls += "move "
		top = to
		win32.SetWindowPos(split.HWND(), win32.Rect{Top: top, Right: 300, Bottom: top + 8})
		win32.SetWindowPos(text, win32.Rect{Left: 20, Top: top + 10, Right: 280, Bottom: top + 30})
	}
	split.Fit = func() {
		calls += "fit "
		if split.cover == nil {
			t.Error("not covered while the window gets its size")
		}
		win32.SetWindowPos(host, win32.Rect{Left: 40, Top: 40, Right: 340, Bottom: 140 + top})
		win32.SetWindowPos(p.HWND(), win32.Rect{Right: 300, Bottom: 100 + top})
	}
	split.OnMove(top)
	split.cover = NewCover(host)
	split.Fit()
	calls = ""
	win32.SendMessage(split.HWND(), win32.WM_LBUTTONDOWN, 0, 4<<16)
	first := split.cover
	for _, by := range []int32{-10, 20, 10, -10, -30, 0} {
		win32.SendMessage(split.HWND(), win32.WM_MOUSEMOVE, 0, uintptr(uint16(4+by))<<16)
		if split.cover == nil || split.cover != first {
			t.Fatalf("after %d: another cover", by)
		}
		if at := win32.WindowRect(first.hwnd); at != win32.WindowRect(host) || at.Height() != 100+top {
			t.Errorf("after %d the cover is at %v, the window at %v", by, at, win32.WindowRect(host))
		}
		if n := wrongPixels(first); n > 0 {
			t.Errorf("after %d the cover differs from its window in %d pixels", by, n)
		}
	}
	if want := strings.Repeat("move fit ", 6); calls != want {
		t.Errorf("called %q, want %q", calls, want)
	}
	win32.SendMessage(split.HWND(), win32.WM_LBUTTONUP, 0, 4<<16)
}

// wrongPixels counts where the picture of c is not what its window shows.
func wrongPixels(c *Cover) (n int) {
	r, round := win32.ClientRect(c.over), c.round()
	px, width := guitest.Screen(c.over) // blue, green, red
	for y := int32(0); y < r.Height(); y += 2 {
		for x := int32(0); x < r.Width(); x += 3 {
			at := (int(y)*width + int(x)) * 4
			want := Color(px[at+2]) | Color(px[at+1])<<8 | Color(px[at])<<16
			if y >= r.Height()-round && (x < round || x >= r.Width()-round) {
				want = seeThrough
			}
			if got, _, _ := procGetPixel.Call(c.mem, uintptr(x), uintptr(y)); Color(got) != want {
				n++
			}
		}
	}
	return n
}

// A window that changes its width too, gets higher than the screen or has nothing left to show.
func TestCoverResize(t *testing.T) {
	host, p := coverPage(t)
	c := NewCover(host)
	if c == nil {
		t.Fatal("no cover")
	}
	defer c.Lift()
	to := func(w, h int32) {
		c.resize(func() {
			win32.SetWindowPos(host, win32.Rect{Left: 40, Top: 40, Right: 40 + w, Bottom: 40 + h})
			win32.SetWindowPos(p.HWND(), win32.Rect{Right: w, Bottom: h})
		})
	}
	for _, s := range [][2]int32{{250, 180}, {360, 220}, {360, 5}, {360, c.room.Height() + 50}, {200, 0}, {200, 150}} {
		to(s[0], s[1])
		if s[1] == 0 {
			continue
		}
		if got := win32.WindowRect(c.hwnd); got != win32.WindowRect(host) || c.room.Width() < s[0] || c.room.Height() < s[1] {
			t.Errorf("%v: the cover is at %v, its picture %v", s, got, c.room)
		}
		if s[1] < 300 {
			if n := wrongPixels(c); n > 0 {
				t.Errorf("%v: %d pixels differ", s, n)
			}
		}
	}
	sized := false
	if (*Cover)(nil).resize(func() { sized = true }); !sized {
		t.Error("without a cover the window keeps its size")
	}
}

// A pane that was covered for a moment while the panes got their places is painted anew: Windows moves what stands
// on the screen, so a strip of the other one would stay in it.
func TestSplitterLeavesNothingBehind(t *testing.T) {
	host, p := coverPage(t)
	split := must[*Splitter](t)(NewSplitter(p.theme, p.HWND(), Light.Surface))
	text := p.Label("Space needed", TextBody, Light.Text)
	place := func(top int32) {
		win32.SetWindowPos(split.HWND(), win32.Rect{Top: top, Right: 300, Bottom: top + 8})
		win32.UpdateAll(split.HWND()) // over the text, which has its old place yet
		win32.SetWindowPos(text, win32.Rect{Top: top + 8, Right: 300, Bottom: top + 28})
	}
	place(60)
	win32.RedrawAll(host)
	split.OnMove = place
	win32.SendMessage(split.HWND(), win32.WM_LBUTTONDOWN, 0, 4<<16)
	win32.SendMessage(split.HWND(), win32.WM_MOUSEMOVE, 0, 16<<16)
	win32.SendMessage(split.HWND(), win32.WM_LBUTTONUP, 0, 4<<16)
	win32.UpdateAll(host)
	got, _ := guitest.Screen(host)
	win32.RedrawAll(host)
	if fresh, _ := guitest.Screen(host); !bytes.Equal(got, fresh) {
		t.Error("something of the old places is left")
	}
}
