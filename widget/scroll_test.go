//go:build windows

package widget

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/phsc84/safekit/guitest"
	"github.com/phsc84/safekit/win32"
)

// scrollPage is a panel of 300×200 with 20 rows of a text and a button, on the screen.
func scrollPage(t *testing.T) (p *Panel, rows []win32.HWND) {
	t.Helper()
	th, host := testTheme(t)
	win32.ShowWindow(host, win32.SW_SHOWNOACTIVATE)
	win32.BringToTop(host)
	p, err := NewPanel(th, host, 0, PanelStyle{Back: Light.Surface})
	if err != nil {
		t.Fatal(err)
	}
	win32.SetWindowPos(p.HWND(), win32.Rect{Right: 300, Bottom: 200})
	for i := range 20 {
		rows = append(rows, p.Label(fmt.Sprintf("Text number %d", i), TextBody, Light.Text), p.Button(fmt.Sprintf("Button %d", i), uintptr(i+1)))
	}
	p.OnScroll = func() {
		for i, h := range rows {
			x, y := int32(i%2)*140, int32(i/2)*40-p.ScrollOffset()
			win32.SetWindowPos(h, win32.Rect{Left: x, Top: y, Right: x + 130, Bottom: y + 32})
		}
	}
	p.SetScroll(20 * 40)
	p.OnScroll()
	win32.RedrawAll(p.HWND())
	return p, rows
}

// After every step the screen shows what a complete new painting shows, also after small steps, for which
// controls that move one by one leave parts of each other behind.
func TestScrollingLeavesNoTraces(t *testing.T) {
	p, _ := scrollPage(t)
	for _, to := range []int32{1, 4, 34, 33, 21, 81, 141, 340, 600, 597, 300, 0} {
		p.ScrollTo(to)
		got, _ := guitest.Screen(p.HWND())
		win32.RedrawAll(p.HWND())
		if want, _ := guitest.Screen(p.HWND()); !bytes.Equal(got, want) {
			t.Errorf("scrolled to %d: the screen differs from a new painting", to)
		}
	}
}

// A control that stays in view moves with the page and is not painted again: that was the flicker.
func TestScrollingPaintsOnlyWhatComesIntoView(t *testing.T) {
	p, rows := scrollPage(t)
	painted := map[win32.HWND]int{}
	for _, h := range rows {
		win32.Subclass(h, func(_ win32.HWND, msg uint32, _, _ uintptr, def func() uintptr) uintptr {
			if msg == win32.WM_PAINT {
				painted[h]++
			}
			return def()
		})
	}
	p.ScrollTo(60)
	for i, h := range rows {
		top := int32(i/2)*40 - 60
		switch inView := top >= 0 && top+32 <= 200-60; {
		case inView && painted[h] > 0:
			t.Errorf("%q stayed in view and was painted %d times", win32.Text(h), painted[h])
		case top >= 200-60 && top < 200 && painted[h] == 0:
			t.Errorf("%q came into view and was not painted", win32.Text(h))
		}
	}
	// Text that changed right before is painted, not moved with the old one.
	win32.SetText(rows[6], "Changed")
	p.ScrollTo(70)
	got, _ := guitest.Screen(p.HWND())
	win32.RedrawAll(p.HWND())
	if want, _ := guitest.Screen(p.HWND()); !bytes.Equal(got, want) {
		t.Error("a change right before scrolling is not on the screen")
	}
}
