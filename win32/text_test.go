//go:build windows

package win32

import (
	"testing"

	"golang.org/x/sys/windows"
)

// A NUL ends a text for Windows. It is shown as the sign for it, so that
// nothing behind it is missing, and no text ends the program.
func TestNulIsShown(t *testing.T) {
	if got := windows.UTF16PtrToString(UTF16("a\x00b")); got != "a␀b" {
		t.Errorf("UTF16: %q", got)
	}
	if got := windows.UTF16ToString(utf16Of("😀\x00")); got != "😀␀" {
		t.Errorf("utf16Of: %q", got)
	}
	buf := make([]uint16, 8)
	(&NMLVDispInfo{Item: lvItem{Text: &buf[0], TextMax: 8}}).SetText("a\x00b")
	if got := windows.UTF16ToString(buf); got != "a␀b" {
		t.Errorf("cell of a list: %q", got)
	}
	(&NMLVGetInfoTip{Text: &buf[0], TextMax: 8}).SetText("c\x00d")
	if got := windows.UTF16ToString(buf); got != "c␀d" {
		t.Errorf("tip of a list: %q", got)
	}
}
