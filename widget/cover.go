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
	// The picture stays while the cover does: a step changes only a part of it.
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
	if !c.picture(r) {
		c.close()
		return nil
	}
	win32.ShowInFrontOf(h, over)
	win32.WaitForScreen()
	return c
}

// picture copies what the window shows now and shows it on the cover.
func (c *Cover) picture(r win32.Rect) bool {
	from := win32.GetDC(c.over)
	defer win32.ReleaseDC(c.over, from)
	if !c.holds(r) {
		c.drop()
		// As high as the screen: a window that grows needs no new one.
		c.room = win32.Rect{Right: r.Width(), Bottom: max(r.Height(), win32.SystemMetric(win32.SM_CYFULLSCREEN, win32.DpiForWindow(c.over)))}
		c.mem = win32.CreateCompatibleDC(from)
		c.bitmap = win32.CreateCompatibleBitmap(from, c.room.Width(), c.room.Height())
		c.old = win32.SelectObject(c.mem, c.bitmap)
	}
	win32.BitBlt(c.mem, 0, 0, r.Width(), r.Height(), from, 0, 0)
	return c.show(r)
}

// holds reports whether the picture has room for r.
func (c *Cover) holds(r win32.Rect) bool {
	return r.Width() <= c.room.Width() && r.Height() <= c.room.Height()
}

// show shows the picture over the client area r of the window.
func (c *Cover) show(r win32.Rect) bool {
	c.openCorners(c.mem, r)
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

// openCorners leaves the lower corners of the picture open: Windows rounds those of a window, and a closed cover
// would square them.
func (c *Cover) openCorners(mem uintptr, r win32.Rect) {
	round := Scale(win32.DpiForWindow(c.over)).Px(8)
	for _, x := range []int32{0, r.Width() - round} {
		FillRect(mem, win32.Rect{Left: x, Top: r.Height() - round, Right: x + round, Bottom: r.Height()}, seeThrough)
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

// step shows the page, a part of the window whose panes have new places, and then calls size, if there is one, which
// gives the window the size that fits them.
//
// It has to be fast, or the page stays behind the mouse. So the page draws itself into the picture, and not in the
// window: each copy between the two takes almost a millisecond, and every control needs one. The window gets painted
// again when the cover goes (Splitter.rest).
//
// The edge and the page change in the same picture of the monitor. The window and its cover are two windows, and
// only what changes right after a picture is sure to be seen together in the next one. So the page comes before.
func (c *Cover) step(page win32.HWND, size func()) {
	r, at := win32.ClientRect(c.over), c.place(page)
	c.print(page, at)
	if size != nil {
		win32.WaitForScreen()
		size()
	}
	if now := win32.ClientRect(c.over); c.place(page) != at || now != r && (now != at || !c.holds(now)) {
		// The page had another place when it was drawn, or the window has another size and more in it than the page.
		win32.InvalidateAll(c.over)
		c.Update()
	} else {
		c.show(now)
	}
	win32.ValidateAll(c.over)
}

// place is where page is in the client area of the window.
func (c *Cover) place(page win32.HWND) win32.Rect {
	r := win32.WindowRect(page)
	at := win32.ScreenToClient(c.over, win32.Point{X: r.Left, Y: r.Top})
	return win32.Rect{Left: at.X, Top: at.Y, Right: at.X + r.Width(), Bottom: at.Y + r.Height()}
}

// print lets page draw itself into the picture at its place, as far as the windows around it show it.
func (c *Cover) print(page win32.HWND, at win32.Rect) {
	seen := at
	for h := win32.Parent(page); h != c.over && h != 0; h = win32.Parent(h) {
		o := c.place(h)
		seen = win32.Rect{Left: max(seen.Left, o.Left), Top: max(seen.Top, o.Top), Right: min(seen.Right, o.Right), Bottom: min(seen.Bottom, o.Bottom)}
	}
	win32.Print(page, c.mem, win32.Point{X: at.Left, Y: at.Top}, seen)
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
