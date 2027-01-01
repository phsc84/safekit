//go:build windows

package widget

import (
	"bytes"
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
	(&Cover{over: host}).draw(mem, from, r)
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
