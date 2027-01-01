//go:build windows

package widget

import "github.com/phsc84/safekit/win32"

// Cover is a picture of a window in front of it. While a program makes a page anew, the user sees the old one on
// it, and when it goes, the new one is complete: without it, every step in between is seen as flicker. Below it
// everything is painted as always, so a page cannot look other than without it.
//
// A program makes one before the first control goes or moves, and calls Lift when all is in place, also when it
// leaves early. It takes no clicks and no focus. Each costs the time of a painting and two pictures of the
// monitor, so a page that only changes some texts needs none.
type Cover struct{ hwnd, over win32.HWND }

// NewCover covers the client area of a top-level window. It returns nil if nobody can see the window or Windows
// gives no picture: then the page changes in front of the user. Lift may be called all the same.
func NewCover(over win32.HWND) *Cover {
	r := win32.ClientRect(over)
	if !win32.IsWindowVisible(over) || r.Width() <= 0 || r.Height() <= 0 {
		return nil
	}
	h, err := win32.CreateWindow(win32.WS_EX_LAYERED|win32.WS_EX_TRANSPARENT|win32.WS_EX_TOOLWINDOW|win32.WS_EX_NOACTIVATE,
		"STATIC", "", win32.WS_POPUP, 0, 0, 0, 0, over, 0)
	if err != nil {
		return nil
	}
	c := &Cover{hwnd: h, over: over}
	win32.UpdateAll(over)
	if !c.picture(r) {
		win32.DestroyWindow(h)
		return nil
	}
	win32.ShowInFrontOf(h, over)
	win32.WaitForScreen()
	return c
}

// picture gives the cover its place and what the window shows now.
func (c *Cover) picture(r win32.Rect) bool {
	from := win32.GetDC(c.over)
	defer win32.ReleaseDC(c.over, from)
	mem := win32.CreateCompatibleDC(from)
	defer win32.DeleteDC(mem)
	bmp := win32.CreateCompatibleBitmap(from, r.Width(), r.Height())
	defer win32.DeleteObject(bmp)
	old := win32.SelectObject(mem, bmp)
	defer win32.SelectObject(mem, old)
	c.draw(mem, from, r)
	at := win32.ClientToScreen(c.over, win32.Point{})
	return win32.SetLayeredPicture(c.hwnd, win32.Rect{Left: at.X, Top: at.Y, Right: at.X + r.Width(), Bottom: at.Y + r.Height()}, mem, uint32(seeThrough))
}

// seeThrough is a color that no page has: where the picture has it, one sees the window behind.
const seeThrough = Color(0x03FE01)

// draw copies the page in from, and leaves the lower corners open: Windows rounds those of a window, and a closed
// cover would square them.
func (c *Cover) draw(to, from uintptr, r win32.Rect) {
	win32.BitBlt(to, 0, 0, r.Width(), r.Height(), from, 0, 0)
	round := Scale(win32.DpiForWindow(c.over)).Px(8)
	for _, x := range []int32{0, r.Width() - round} {
		FillRect(to, win32.Rect{Left: x, Top: r.Height() - round, Right: x + round, Bottom: r.Height()}, seeThrough)
	}
}

// Update shows the window on the cover as it is now, painted completely, and in one go: for something that changes
// step by step, such as what a bar moves that the user drags. It does nothing for nil.
func (c *Cover) Update() {
	if c == nil {
		return
	}
	win32.UpdateAll(c.over)
	if r := win32.ClientRect(c.over); r.Width() > 0 && r.Height() > 0 {
		c.picture(r)
	}
}

// Lift paints what waits in the window and takes the cover away. It does nothing for nil.
func (c *Cover) Lift() {
	if c == nil {
		return
	}
	win32.UpdateAll(c.over)
	win32.WaitForScreen()
	win32.DestroyWindow(c.hwnd)
}
