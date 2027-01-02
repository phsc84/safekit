//go:build windows

package widget

import (
	"github.com/phsc84/safekit/win32"

	"golang.org/x/sys/windows"
)

// Cover is a picture of a window in front of it. While a program makes a page anew, the user sees the old one on
// it, and when it goes, the new one is complete: without it, every step in between is seen as flicker. Below it
// everything is painted as always, so a page cannot look other than without it.
//
// A program makes one before the first control goes or moves, and calls Lift when all is in place, also when it
// leaves early. It takes no clicks and no focus. Each costs the time of a painting and two pictures of the
// monitor, so a page that only changes some texts needs none.
type Cover struct {
	hwnd, over win32.HWND
	// The picture stays while the cover does: when a window changes its size, there is no time to copy all of it.
	mem         uintptr
	bitmap, old windows.Handle
	room        win32.Rect // the size of bitmap
}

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
	if !c.picture(r, 0) {
		c.close()
		return nil
	}
	win32.ShowInFrontOf(h, over)
	win32.WaitForScreen()
	return c
}

// picture gives the cover its place and what the window shows now; above top it keeps what it has.
func (c *Cover) picture(r win32.Rect, top int32) bool {
	from := win32.GetDC(c.over)
	defer win32.ReleaseDC(c.over, from)
	if r.Width() > c.room.Width() || r.Height() > c.room.Height() {
		c.drop()
		// As high as the screen: a window that grows needs no new one.
		c.room = win32.Rect{Right: r.Width(), Bottom: max(r.Height(), win32.SystemMetric(win32.SM_CYFULLSCREEN, win32.DpiForWindow(c.over)))}
		c.mem = win32.CreateCompatibleDC(from)
		c.bitmap = win32.CreateCompatibleBitmap(from, c.room.Width(), c.room.Height())
		c.old = win32.SelectObject(c.mem, c.bitmap)
		top = 0
	}
	c.draw(c.mem, from, r, top)
	at := win32.ClientToScreen(c.over, win32.Point{})
	return win32.SetLayeredPicture(c.hwnd, win32.Rect{Left: at.X, Top: at.Y, Right: at.X + r.Width(), Bottom: at.Y + r.Height()}, c.mem, uint32(seeThrough))
}

// drop frees the picture.
func (c *Cover) drop() {
	if c.mem != 0 {
		win32.SelectObject(c.mem, c.old)
		win32.DeleteObject(c.bitmap)
		win32.DeleteDC(c.mem)
		c.mem = 0
	}
}

// close takes the cover away.
func (c *Cover) close() {
	win32.DestroyWindow(c.hwnd)
	c.drop()
}

// seeThrough is a color that no page has: where the picture has it, one sees the window behind.
const seeThrough = Color(0x03FE01)

// draw copies the page in from, except what is above top, and leaves the lower corners open: Windows rounds those
// of a window, and a closed cover would square them.
func (c *Cover) draw(to, from uintptr, r win32.Rect, top int32) {
	win32.BitBlt(to, 0, top, r.Width(), r.Height()-top, from, 0, top)
	round := c.round()
	for _, x := range []int32{0, r.Width() - round} {
		FillRect(to, win32.Rect{Left: x, Top: r.Height() - round, Right: x + round, Bottom: r.Height()}, seeThrough)
	}
}

// round is the size of the corners that stay open.
func (c *Cover) round() int32 { return Scale(win32.DpiForWindow(c.over)).Px(8) }

// Update shows the window on the cover as it is now, painted completely, and in one go: for something that changes
// step by step, such as what a bar moves that the user drags. It does nothing for nil.
func (c *Cover) Update() {
	if c == nil {
		return
	}
	win32.UpdateAll(c.over)
	if r := win32.ClientRect(c.over); r.Width() > 0 && r.Height() > 0 {
		c.picture(r, 0)
	}
}

// resize calls size, which may give the window another size, and shows the edge and the page at their new places
// in the same picture of the monitor; for nil it only calls size. The window and its cover are two windows, and
// only what changes right after a picture is sure to be seen together in the next one. So what takes time comes
// before: the page is painted and copied, and afterwards only the strip at the edge is.
func (c *Cover) resize(size func()) {
	if c == nil {
		size()
		return
	}
	win32.UpdateAll(c.over)
	was := win32.ClientRect(c.over)
	c.copyAll(was)
	win32.WaitForScreen()
	size()
	win32.UpdateAll(c.over)
	r := win32.ClientRect(c.over)
	if r.Width() <= 0 || r.Height() <= 0 {
		return
	}
	top := max(min(was.Height(), r.Height())-c.round(), 0)
	if r.Width() != was.Width() {
		top = 0
	}
	c.picture(r, top)
}

// copyAll copies the page without showing it.
func (c *Cover) copyAll(r win32.Rect) {
	from := win32.GetDC(c.over)
	win32.BitBlt(c.mem, 0, 0, r.Width(), r.Height(), from, 0, 0)
	win32.ReleaseDC(c.over, from)
}

// Lift paints what waits in the window and takes the cover away. It does nothing for nil.
func (c *Cover) Lift() {
	if c == nil {
		return
	}
	win32.UpdateAll(c.over)
	win32.WaitForScreen()
	c.close()
}
