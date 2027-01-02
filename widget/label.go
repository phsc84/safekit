//go:build windows

package widget

import "github.com/phsc84/safekit/win32"

// bufferLabel lets the native label hwnd draw in memory. By itself it clears its background in the window and then
// writes the text, also when it gets the text it has: a label that changes several times per second is seen empty
// now and then.
func (p *Panel) bufferLabel(hwnd win32.HWND) {
	win32.Subclass(hwnd, func(h win32.HWND, msg uint32, wparam, lparam uintptr, def func() uintptr) uintptr {
		switch msg {
		case win32.WM_ERASEBKGND:
			return 1
		case win32.WM_PAINT:
			var ps win32.PaintStruct
			hdc := win32.BeginPaint(h, &ps)
			buffered(hdc, win32.ClientRect(h), func(mem uintptr, r win32.Rect) {
				fill(mem, r, p.style.Back)
				win32.SendMessage(h, win32.WM_PRINTCLIENT, mem, win32.PRF_CLIENT)
			})
			win32.EndPaint(h, &ps)
			return 0
		case win32.WM_SETTEXT:
			return setTextOnly(h, wparam, lparam)
		}
		return def()
	})
}

// setTextOnly answers WM_SETTEXT for a control that is drawn here. The control itself would keep the text the same
// way, but then draw its own look in the window.
func setTextOnly(h win32.HWND, wparam, lparam uintptr) uintptr {
	r := win32.DefWindowProc(h, win32.WM_SETTEXT, wparam, lparam)
	win32.RedrawNow(h)
	return r
}
