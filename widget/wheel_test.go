//go:build windows

package widget

import (
	"strings"
	"testing"
	"time"

	"github.com/phsc84/safekit/guitest"
	"github.com/phsc84/safekit/win32"
)

// A report or a log in a rich edit moves with the notch of the wheel, not after it.
func TestScrollAtOnce(t *testing.T) {
	guitest.Thread(t)
	if err := win32.LoadRichEdit(); err != nil {
		t.Fatal(err)
	}
	per := win32.WheelLines()
	if per <= 0 {
		t.Skip("the wheel scrolls by pages")
	}
	re, err := win32.CreateWindow(0, win32.MSFTEDIT_CLASS, "", win32.WS_POPUP|win32.WS_VSCROLL|win32.ES_MULTILINE|win32.ES_READONLY, 40, 40, 400, 200, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer win32.DestroyWindow(re)
	ScrollAtOnce(re)
	win32.SetRichText(re, `{\rtf1\ansi `+strings.Repeat(`line\par `, 300)+`}`)
	win32.ShowWindow(re, win32.SW_SHOWNOACTIVATE)
	settle()
	first := func() int { return int(win32.SendMessage(re, win32.EM_GETFIRSTVISIBLELINE, 0, 0)) }
	turn := func(delta int16) { win32.SendMessage(re, win32.WM_MOUSEWHEEL, uintptr(uint16(delta))<<16, 0) }
	for range 3 {
		turn(-win32.WHEEL_DELTA)
	}
	if got := first(); got != 3*per {
		t.Errorf("three notches: line %d, want %d", got, 3*per)
	}
	for end := time.Now().Add(400 * time.Millisecond); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		settle()
	}
	if got := first(); got != 3*per {
		t.Errorf("it went on to line %d", got)
	}
	turn(200 * win32.WHEEL_DELTA)
	if got := first(); got != 0 {
		t.Errorf("at the top: line %d", got)
	}
}
