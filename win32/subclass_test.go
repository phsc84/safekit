//go:build windows

package win32

import (
	"runtime"
	"slices"
	"testing"
)

// A second function doesn't replace the first: it comes before it.
func TestSubclassTwice(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h, err := CreateWindow(0, "STATIC", "text", WS_POPUP, 0, 0, 10, 10, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer DestroyWindow(h)
	var seen []string
	for _, name := range []string{"first", "second"} {
		Subclass(h, func(_ HWND, msg uint32, _, _ uintptr, def func() uintptr) uintptr {
			if msg == WM_GETFONT {
				seen = append(seen, name)
				return def() + 1
			}
			return def()
		})
	}
	if got := SendMessage(h, WM_GETFONT, 0, 0); got != 2 || !slices.Equal(seen, []string{"second", "first"}) {
		t.Errorf("result %d, seen %v", got, seen)
	}
}
