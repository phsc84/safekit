//go:build windows

package win32

import (
	"runtime"
	"strings"
	"testing"
	"unsafe"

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

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := LoadRichEdit(); err != nil {
		t.Fatal(err)
	}
	h, err := CreateWindow(0, MSFTEDIT_CLASS, "", ES_MULTILINE|ES_READONLY, 0, 0, 100, 100, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer DestroyWindow(h)
	SetRichText(h, "{\\rtf1 e\x00f}")
	AppendRichText(h, "{\\rtf1 g\x00h}")
	if got := strings.TrimSpace(Text(h)); got != "e␀fg␀h" {
		t.Errorf("rich edit: %q", got)
	}
}

// Windows creates no window with a text of 65,536 characters or more, and empties one that gets it later. Only edit
// fields can have it.
func TestWindowWithALongText(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	a := func(n int) string { return strings.Repeat("a", n) }
	for _, n := range []int{0, 1<<16 - 2, 1<<16 - 1, 1 << 16, 100_000} {
		for _, class := range []string{"STATIC", "EDIT"} {
			want := a(n)
			if n > 1<<16-1 && class == "STATIC" {
				want = a(1<<16-2) + "…"
			}
			h, err := CreateWindow(0, class, a(n), 0, 0, 0, 10, 10, 0, 0)
			if err != nil {
				t.Errorf("%s, %d characters: %v", class, n, err)
				continue
			}
			if got := Text(h); got != want {
				t.Errorf("%s, %d characters: the window has %d", class, n, len(got))
			}
			SetText(h, "b")
			if SetText(h, a(n)); Text(h) != want {
				t.Errorf("%s, %d characters set: the window has %d", class, n, len(Text(h)))
			}
			DestroyWindow(h)
		}
	}
}

// Most controls show nothing for some line ends: "one\ntwo" would read "onetwo".
func TestLineEndsAreShown(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const text, lines, one = "a\nb\r\nc\rd\n\ne\tf", "a\r\nb\r\nc\r\nd\r\n\r\ne\tf", "a↵b↵c↵d↵↵e f"
	for _, c := range []struct {
		class string
		style uint32
		want  string
		count uintptr
	}{
		{"EDIT", ES_MULTILINE | ES_READONLY, lines, 6}, {"Edit", 0, text, 1},
		{"STATIC", SS_NOPREFIX, text, 0}, {"STATIC", SS_NOPREFIX | SS_ENDELLIPSIS, one, 0}, {"STATIC", SS_PATHELLIPSIS, one, 0},
		{"BUTTON", BS_AUTOCHECKBOX, one, 0}, {"BUTTON", BS_AUTOCHECKBOX | BS_MULTILINE, text, 0},
	} {
		h, err := CreateWindow(0, c.class, text, c.style, 0, 0, 100, 100, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		created := Text(h)
		SetText(h, "")
		SetText(h, text)
		if got := Text(h); created != c.want || got != c.want {
			t.Errorf("%s, style %x: %q created, %q set, want %q", c.class, c.style, created, got, c.want)
		}
		if n := SendMessage(h, 0x00BA, 0, 0); c.count != 0 && n != c.count { // EM_GETLINECOUNT
			t.Errorf("%s, style %x: %d lines, want %d", c.class, c.style, n, c.count)
		}
		DestroyWindow(h)
	}
}

// Unicode has more line ends, for which Windows shows nothing at all.
func TestOtherLineEndsAreShown(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const text = "a\x1cb\x1dc\x1ed\u0085e\u2028f\u2029g\x1fh"
	const lines, one = "a\nb\nc\nd\ne\nf\ng\th", "a↵b↵c↵d↵e↵f↵g h"
	for _, c := range []struct {
		class string
		style uint32
		want  string
	}{
		{"EDIT", ES_MULTILINE | ES_READONLY, strings.ReplaceAll(lines, "\n", "\r\n")}, {"EDIT", ES_MULTILINE, text}, {"EDIT", 0, text}, {"EDIT", ES_READONLY, text},
		{"STATIC", 0, lines}, {"STATIC", SS_ENDELLIPSIS, one}, {"BUTTON", 0, one}, {"BUTTON", BS_MULTILINE, lines},
	} {
		h, err := CreateWindow(0, c.class, "", c.style, 0, 0, 100, 100, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range text { // each alone, too
			if SetText(h, string(r)); Text(h) == string(r) && (r < 'a' || r > 'h') && c.class != "EDIT" {
				t.Errorf("%s, style %x: %q is not shown", c.class, c.style, r)
			}
		}
		if SetText(h, text); Text(h) != c.want {
			t.Errorf("%s, style %x: %q, want %q", c.class, c.style, Text(h), c.want)
		}
		DestroyWindow(h)
	}
	hdc := GetDC(0)
	defer ReleaseDC(0, hdc)
	if got, want := DrawText(hdc, text, Rect{}, DT_CALCRECT), DrawText(hdc, lines, Rect{}, DT_CALCRECT); got != want || got.Height() < 7*DrawText(hdc, "a", Rect{}, DT_CALCRECT).Height() {
		t.Errorf("drawn, it needs %v, want %v", got, want)
	}
	buf := make([]uint16, 100)
	(&NMLVGetInfoTip{Text: &buf[0], TextMax: 100}).SetText(text)
	if got := windows.UTF16ToString(buf); got != lines {
		t.Errorf("tip: %q", got)
	}
}

// The program sets a text again when it differs from Text: that keeps what the user has selected.
func TestTheSameTextKeepsTheSelection(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h, err := CreateWindow(0, "EDIT", "one\ntwo", ES_MULTILINE|ES_READONLY, 0, 0, 100, 100, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer DestroyWindow(h)
	SetSelection(h, 1, 3)
	SetText(h, "one\ntwo")
	if from, to := Selection(h); from != 1 || to != 3 {
		t.Errorf("the selection is %d to %d", from, to)
	}
	if SetText(h, "one\nthree"); Text(h) != "one\r\nthree" {
		t.Errorf("another text: %q", Text(h))
	}
}

// A text drawn or measured in one line has its line ends, too.
func TestDrawTextInOneLine(t *testing.T) {
	hdc := GetDC(0)
	defer ReleaseDC(0, hdc)
	width := func(text string) int32 {
		return DrawText(hdc, text, Rect{}, DT_CALCRECT|DT_SINGLELINE|DT_NOPREFIX).Width()
	}
	for text, same := range map[string]string{"one\ntwo": "one↵two", "one\r\ntwo": "one↵two", "one\ttwo": "one two", "one\u2028two": "one↵two", "one\x1ftwo": "one two"} {
		if got, want := width(text), width(same); got != want || got <= width("onetwo") {
			t.Errorf("%q is %d pixels wide, want %d", text, got, want)
		}
	}
}

func TestSelectionInALongText(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h, err := CreateWindow(0, "EDIT", strings.Repeat("a", 100_000), ES_AUTOHSCROLL, 0, 0, 100, 20, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer DestroyWindow(h)
	for _, want := range [][2]int{{1, 3}, {7, 80_000}, {70_000, 100_000}} {
		SetSelection(h, want[0], want[1])
		if from, to := Selection(h); from != want[0] || to != want[1] {
			t.Errorf("got %d to %d, want %v", from, to, want)
		}
	}
}

// A list shows 259 characters of a text and stops there without a sign, so a longer text gets one.
func TestLongTextOfAListIsMarked(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	lv, err := CreateWindow(0, WC_LISTVIEW, "", LVS_REPORT, 0, 0, 100, 100, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer DestroyWindow(lv)
	ListInsertColumn(lv, 0, "A", 50, false)
	ListInsertColumn(lv, 1, "B", 50, false)
	text := func(i, sub int) string {
		buf := make([]uint16, 1000)
		it := lvItem{SubItem: int32(sub), Text: &buf[0], TextMax: int32(len(buf))}
		SendMessage(lv, lvmFirst+115, uintptr(i), uintptr(unsafe.Pointer(&it))) // LVM_GETITEMTEXTW
		return windows.UTF16ToString(buf)
	}
	a := func(n int) string { return strings.Repeat("a", n) }
	for long, want := range map[string]string{a(259): a(259), a(260): a(258) + "…", a(257) + "😀b": a(257) + "…", a(256) + "😀bb": a(256) + "😀…", "one\r\ntwo\tthree": "one↵two three"} {
		i := ListAddItem(lv, long, 0)
		ListSetText(lv, i, 1, long)
		buf := make([]uint16, 1000)
		(&NMLVDispInfo{Item: lvItem{Text: &buf[0], TextMax: 1000}}).SetText(long)
		for what, got := range map[string]string{"added": text(i, 0), "set": text(i, 1), "inserted": text(ListInsertItem(lv, long, 0, 0), 0), "asked for": windows.UTF16ToString(buf)} {
			if got != want {
				t.Errorf("%s: %d characters %q, want %d", what, len(got), got[max(0, len(got)-8):], len(want))
			}
		}
	}
	buf := make([]uint16, 5)
	(&NMLVGetInfoTip{Text: &buf[0], TextMax: 4}).SetText("abcd")
	if got := windows.UTF16ToString(buf); got != "ab…" {
		t.Errorf("tip: %q", got)
	}
	(&NMLVGetInfoTip{Text: &buf[0], TextMax: 2}).SetText("abcd")
	if got := windows.UTF16ToString(buf); got != "…" {
		t.Errorf("tip in little room: %q", got)
	}
}
