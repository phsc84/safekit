//go:build windows

package widget

import "github.com/phsc84/safekit/win32"

// ScrollAtOnce makes the rich edit field scroll with the mouse wheel and stop with it, as that of a TextEditor does.
func ScrollAtOnce(field win32.HWND) {
	var w wheel
	win32.Subclass(field, func(_ win32.HWND, msg uint32, wparam, _ uintptr, def func() uintptr) uintptr {
		if msg == win32.WM_MOUSEWHEEL && w.turn(field, wparam) {
			return 0
		}
		return def()
	})
}

// wheel adds up the parts of a notch that touchpads and fine wheels send.
type wheel struct{ rest int }

// turn scrolls the rich edit field for a WM_MOUSEWHEEL, at once. The field itself would show an animation for
// every notch, one after the other, and go on after the wheel has stopped. As it paints with every movement, the
// turns that are waiting become one. It reports false with Ctrl, which zooms: that is for the field.
func (w *wheel) turn(field win32.HWND, wparam uintptr) bool {
	if win32.KeyDown(win32.VK_CONTROL) {
		return false
	}
	delta := int(int16(win32.HiWord(wparam))) + win32.WaitingWheel(field)
	per := win32.WheelLines()
	if per < 0 {
		lines, _ := win32.VisibleLines(field)
		per = max(len(lines)-1, 1)
	}
	win32.ScrollLines(field, -w.lines(delta, per))
	return true
}

// lines returns how many lines to scroll (positive: up) for a turn by delta, when a notch is per lines.
func (w *wheel) lines(delta, per int) int {
	if delta > 0 != (w.rest > 0) { // the other direction counts at once
		w.rest = 0
	}
	w.rest += delta * per
	n := w.rest / win32.WHEEL_DELTA
	w.rest -= n * win32.WHEEL_DELTA
	return n
}
