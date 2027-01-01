//go:build windows

package win32

//lint:file-ignore ST1003 names follow the Windows SDK headers, so they match the Win32 documentation

import "unsafe"

// Extended styles of a window that shows a picture and takes no clicks.
const (
	WS_EX_LAYERED     = 0x00080000
	WS_EX_TRANSPARENT = 0x00000020
)

var (
	procUpdateLayeredWindow = user32.NewProc("UpdateLayeredWindow")
	procGdiFlush            = gdi32.NewProc("GdiFlush")
	procDwmFlush            = dwmapi.NewProc("DwmFlush")
)

// SetLayeredPicture gives a WS_EX_LAYERED window its place on the screen and the picture in hdc, whose top left
// corner is at (0, 0). Where the picture has the COLORREF color open, one sees through the window.
func SetLayeredPicture(hwnd HWND, r Rect, hdc uintptr, open uint32) bool {
	const colorKey = 1
	at, zero, size := Point{X: r.Left, Y: r.Top}, Point{}, Point{X: r.Width(), Y: r.Height()}
	ok, _, _ := procUpdateLayeredWindow.Call(uintptr(hwnd), 0, uintptr(unsafe.Pointer(&at)), uintptr(unsafe.Pointer(&size)),
		hdc, uintptr(unsafe.Pointer(&zero)), uintptr(open), 0, colorKey)
	return ok != 0
}

// ShowInFrontOf shows hwnd right in front of the window over, behind whatever stands before that, and does not
// activate it.
func ShowInFrontOf(hwnd, over HWND) {
	const previous, noSize, noMove, noZOrder, show = 3, 0x01, 0x02, 0x04, 0x40
	flags := uintptr(noSize | noMove | show | SWP_NOACTIVATE)
	front, _, _ := procGetWindow.Call(uintptr(over), previous)
	if HWND(front) == hwnd { // there already; behind itself, Windows would not show it, and report no error
		flags |= noZOrder
	}
	procSetWindowPos.Call(uintptr(hwnd), front, 0, 0, 0, 0, flags)
}

// WaitForScreen waits until everything painted so far is on the screen, at most for one picture of the monitor.
func WaitForScreen() {
	procGdiFlush.Call()
	procDwmFlush.Call()
}
