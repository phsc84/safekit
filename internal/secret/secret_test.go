//go:build windows

package secret

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"slices"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	emCanUndo     = 0x00C6
	emReplaceSel  = 0x00C2
	esAutoHScroll = 0x80
	esPassword    = 0x20
	allAccess     = 0x10000000 // GENERIC_ALL
)

var (
	procCreateWindowStation = user32.NewProc("CreateWindowStationW")
	procSetProcessStation   = user32.NewProc("SetProcessWindowStation")
	procCreateDesktop       = user32.NewProc("CreateDesktopW")
	procSetThreadDesktop    = user32.NewProc("SetThreadDesktop")
	procCreateWindowEx      = user32.NewProc("CreateWindowExW")
	procDestroyWindow       = user32.NewProc("DestroyWindow")
	procGetClipboardData    = user32.NewProc("GetClipboardData")

	desktop uintptr // of the private window station
)

// TestMain gives the tests a window station of their own. Each has its own
// clipboard, so they never touch that of the user.
func TestMain(m *testing.M) {
	runtime.LockOSThread()
	if err := ownStation(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1) // else the tests would empty the clipboard of the user
	}
	os.Exit(m.Run())
}

// ownStation: only an administrator may name a station. Without a name, all
// tests that run at the same time get the same one, and so one clipboard; that
// matters only for mutation testing, which runs as administrator.
func ownStation() error {
	name := utf16Ptr(fmt.Sprintf("secret-%d", os.Getpid()))
	station, _, _ := procCreateWindowStation.Call(uintptr(unsafe.Pointer(name)), 0, allAccess, 0)
	var err error
	if station == 0 {
		station, _, err = procCreateWindowStation.Call(0, 0, allAccess, 0)
	}
	if station == 0 {
		return lastErr("CreateWindowStation", err)
	}
	if r, _, err := procSetProcessStation.Call(station); r == 0 {
		return lastErr("SetProcessWindowStation", err)
	}
	desktop, _, err = procCreateDesktop.Call(uintptr(unsafe.Pointer(utf16Ptr("secret"))), 0, 0, 0, allAccess, 0)
	if desktop == 0 {
		return lastErr("CreateDesktop", err)
	}
	return nil
}

func utf16Ptr(s string) *uint16 {
	p, err := windows.UTF16PtrFromString(s)
	if err != nil {
		panic(err)
	}
	return p
}

// window creates a control on the private desktop. The test keeps its thread,
// which ends with it: a thread that had a window can't change its desktop. So a
// test has only one.
func window(t *testing.T, class string, style uintptr) windows.HWND {
	t.Helper()
	runtime.LockOSThread()
	if r, _, err := procSetThreadDesktop.Call(desktop); r == 0 {
		t.Fatal(lastErr("SetThreadDesktop", err))
	}
	h, _, err := procCreateWindowEx.Call(0, uintptr(unsafe.Pointer(utf16Ptr(class))), 0, style, 0, 0, 200, 24, 0, 0, 0, 0)
	if h == 0 {
		t.Fatal(lastErr("CreateWindowEx", err))
	}
	t.Cleanup(func() { procDestroyWindow.Call(h) })
	return windows.HWND(h)
}

// enter types units, so that there is something to undo.
func enter(t *testing.T, edit windows.HWND, units []uint16) {
	t.Helper()
	units = append(slices.Clone(units), 0)
	procSendMessageW.Call(uintptr(edit), emReplaceSel, 1, uintptr(unsafe.Pointer(&units[0])))
	if !canUndo(edit) {
		t.Fatal("test setup: the typed text should be undoable")
	}
}

func canUndo(edit windows.HWND) bool {
	r, _, _ := procSendMessageW.Call(uintptr(edit), emCanUndo, 0, 0)
	return r != 0
}

func units(s string) []uint16 { u := toUTF16([]byte(s)); return u[:len(u)-1] }

// The typed recovery code is a secret in a field without dots; it is read and
// cleared like a password.
func TestReadReturnsUTF8AndClearsTheControl(t *testing.T) {
	for style, secret := range map[uintptr]string{
		esPassword | esAutoHScroll: "pässwörd 😀 €",
		esAutoHScroll:              "K7Q2-M9XD-4TPR-8WZN-C3HF-6JBV",
	} {
		t.Run(secret, func(t *testing.T) {
			edit := window(t, "EDIT", style)
			enter(t, edit, units(secret))
			got, err := Read(edit)
			if err != nil || string(got) != secret {
				t.Fatalf("Read = %q, %v; want %q", got, err, secret)
			}
			if n := len(Buffer(edit)); n != 0 {
				t.Errorf("the control must be empty afterwards, holds %d units", n)
			}
			if canUndo(edit) {
				t.Error("undo must not bring the secret back")
			}
		})
	}
}

// A lone surrogate, which a paste can put into a field, is refused rather
// than converted: "\uD800a" and "\uD800b" must not give the same password.
// The control is cleared all the same.
func TestReadRefusesALoneSurrogate(t *testing.T) {
	for name, units := range map[string][]uint16{
		"high surrogate before a letter": {'p', 0xD800, 'a'},
		"high surrogate at the end":      {'p', 'w', 0xD83D},
		"low surrogate alone":            {'p', 0xDE00, 'w'},
		"two high surrogates":            {0xD83D, 0xD83D, 0xDE00},
	} {
		t.Run(name, func(t *testing.T) {
			edit := window(t, "EDIT", esPassword|esAutoHScroll)
			enter(t, edit, units)
			got, err := Read(edit)
			if !errors.Is(err, ErrLoneSurrogate) || got != nil {
				t.Errorf("Read = %q, %v; want ErrLoneSurrogate", got, err)
			}
			if n := len(Buffer(edit)); n != 0 {
				t.Errorf("the control must be empty afterwards, holds %d units", n)
			}
		})
	}
}

// Windows ends a text at its first NUL. A secret with one must not look complete without its rest.
func TestSetTextShowsANul(t *testing.T) {
	edit := window(t, "EDIT", esAutoHScroll)
	SetText(edit, []byte("ab\x00cd"))
	if got := windows.UTF16ToString(Buffer(edit)); got != "ab␀cd" {
		t.Errorf("got %q", got)
	}
}

// A character outside printable ASCII is found, and the field keeps its text.
func TestHasNonASCII(t *testing.T) {
	edit := window(t, "EDIT", esPassword|esAutoHScroll)
	for text, want := range map[string]bool{"": false, " plain ASCII ~!": false, "café": true, "tab\there": true, "\x7f": true, "😀": true} {
		SetText(edit, []byte(text))
		if got := HasNonASCII(edit); got != want {
			t.Errorf("HasNonASCII(%q) = %v, want %v", text, got, want)
		}
		if got := windows.UTF16ToString(Buffer(edit)); got != text {
			t.Errorf("the field must keep %q, has %q", text, got)
		}
	}
}

// What held the secret is zeroed, also when it is refused.
func TestBuffersAreZeroed(t *testing.T) {
	for _, text := range [][]uint16{units("pässwörd 😀"), {'p', 0xD800, 'a'}} {
		buf := slices.Clone(text)
		decode(buf) //nolint:errcheck // the second is refused
		if slices.ContainsFunc(buf, func(u uint16) bool { return u != 0 }) {
			t.Errorf("decode left %v", buf)
		}
		copy(buf, text)
		if !nonASCII(buf) || slices.ContainsFunc(buf, func(u uint16) bool { return u != 0 }) {
			t.Errorf("nonASCII left %v", buf)
		}
	}
}

// The control gets a filler as long as the secret before it is emptied, so
// that its own buffer does not keep it.
func TestOverwriteFillsBeforeItEmpties(t *testing.T) {
	edit := window(t, "EDIT", esPassword|esAutoHScroll)
	enter(t, edit, units("secret"))
	var got []string
	var old uintptr
	proc := windows.NewCallback(func(hwnd, msg, wparam uintptr, lparam *uint16) uintptr {
		if msg == wmSetText {
			got = append(got, windows.UTF16PtrToString(lparam))
		}
		r, _, _ := user32.NewProc("CallWindowProcW").Call(old, hwnd, msg, wparam, uintptr(unsafe.Pointer(lparam)))
		return r
	})
	const gwlpWndProc = ^uintptr(3) // -4
	setProc := user32.NewProc("SetWindowLongPtrW")
	if old, _, _ = setProc.Call(uintptr(edit), gwlpWndProc, proc); old == 0 {
		t.Fatal("test setup: the messages can't be seen")
	}
	Overwrite(edit)
	setProc.Call(uintptr(edit), gwlpWndProc, old)
	if !slices.Equal(got, []string{"******", ""}) {
		t.Errorf("the control got %q", got)
	}
}

func TestToUTF16MatchesStringConversion(t *testing.T) {
	for _, s := range []string{"", "K7QF2-9M2DX", "Grüße €", "key 😀"} {
		want, err := windows.UTF16FromString(s)
		if err != nil {
			t.Fatal(err)
		}
		got := toUTF16([]byte(s))
		if !slices.Equal(got, want) {
			t.Errorf("%q: got %v, want %v", s, got, want)
		}
		if cap(got) != len(s)+1 {
			t.Errorf("%q: capacity %d, want %d: the buffer grew and left a copy", s, cap(got), len(s)+1)
		}
	}
}

func TestEncodeRuneMatchesUTF8(t *testing.T) {
	for _, r := range []rune{'a', 'ä', '€', '😀', 0x7F, 0x80, 0x7FF, 0x800, 0xFFFF, 0x10000, 0x10FFFF} {
		var p [4]byte
		n := encodeRune(p[:], r)
		if want := string(r); string(p[:n]) != want {
			t.Errorf("encodeRune(%U) = % x, want % x", r, p[:n], []byte(want))
		}
	}
}

// clipboard returns the text on the clipboard and how many of the formats
// that mark a secret are there.
func clipboard(t *testing.T, owner windows.HWND) (string, int) {
	t.Helper()
	if r, _, err := procOpenClipboard.Call(uintptr(owner)); r == 0 {
		t.Fatal(lastErr("OpenClipboard", err))
	}
	defer procCloseClipboard.Call()
	marks := 0
	for _, name := range markFormats {
		format, _, _ := procRegisterClipFmt.Call(uintptr(unsafe.Pointer(utf16Ptr(name))))
		if r, _, _ := procIsFormatAvailable.Call(format); r != 0 {
			marks++
		}
	}
	h, _, _ := procGetClipboardData.Call(cfUnicodeText)
	if h == 0 {
		return "", marks
	}
	p, _, _ := procGlobalLock.Call(h)
	defer procGlobalUnlock.Call(h)
	var buf [100]uint16
	procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&buf[0])), p, 2*uintptr(len("SECRET-CODE")+1))
	return windows.UTF16ToString(buf[:]), marks
}

// Something the user copied after the secret is left alone.
func TestClearCopyLeavesWhatWasCopiedSince(t *testing.T) {
	owner := window(t, "STATIC", 0)
	seq, err := Copy(owner, []byte("SECRET-CODE"))
	if err != nil || seq == 0 {
		t.Fatalf("Copy: %d, %v", seq, err)
	}
	if text, marks := clipboard(t, owner); text != "SECRET-CODE" || marks != len(markFormats) {
		t.Errorf("the clipboard has %q with %d marks", text, marks)
	}
	if err := ClearCopy(owner, seq); err != nil || Sequence() == seq {
		t.Errorf("the secret must be taken off the clipboard: %v", err)
	}
	if text, _ := clipboard(t, owner); text != "" {
		t.Errorf("the clipboard still has %q", text)
	}

	if seq, err = Copy(owner, []byte("SECRET-CODE")); err != nil {
		t.Fatal(err)
	}
	if err := CopyText(owner, "user's text"); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(ClearCopy(owner, seq), ClearCopy(owner, 0)); err != nil {
		t.Error(err)
	}
	if text, marks := clipboard(t, owner); text != "user's text" || marks != 0 {
		t.Errorf("the clipboard has %q with %d marks", text, marks)
	}
	if err := CopyText(owner, "a\x00b"); err == nil {
		t.Error("text with a NUL would be cut off without an error")
	}
}

// Another program can add a format without emptying the clipboard. The number
// is then another one, but the secret is still there.
func TestClearCopyAfterAnAddedFormat(t *testing.T) {
	owner := window(t, "STATIC", 0)
	add := func() {
		t.Helper()
		format, err := registerFormat("SafekitTestFormat")
		if err != nil {
			t.Fatal(err)
		}
		if err := open(0); err != nil {
			t.Fatal(err)
		}
		defer procCloseClipboard.Call()
		var data uint32
		if err := setClipboardData(format, unsafe.Pointer(&data), unsafe.Sizeof(data)); err != nil {
			t.Fatal(err)
		}
	}
	first, err := Copy(owner, []byte("FIRST-CODE"))
	if err != nil {
		t.Fatal(err)
	}
	seq, err := Copy(owner, []byte("SECRET-CODE"))
	if err != nil {
		t.Fatal(err)
	}
	add()
	if Sequence() == seq {
		t.Fatal("test setup: the added format did not raise the number")
	}
	if err := ClearCopy(owner, first); err != nil {
		t.Error(err)
	}
	if text, _ := clipboard(t, owner); text != "SECRET-CODE" {
		t.Errorf("clearing the first secret took away the second: %q", text)
	}
	if err := ClearCopy(owner, seq); err != nil {
		t.Error(err)
	}
	if text, _ := clipboard(t, owner); text != "" {
		t.Errorf("the clipboard still has %q", text)
	}

	if seq, err = Copy(owner, []byte("SECRET-CODE")); err != nil {
		t.Fatal(err)
	}
	if err := CopyText(owner, "user's text"); err != nil {
		t.Fatal(err)
	}
	add()
	if err := ClearCopy(owner, seq); err != nil {
		t.Error(err)
	}
	if text, _ := clipboard(t, owner); text != "user's text" {
		t.Errorf("the clipboard has %q", text)
	}
}

// While another window has the clipboard open, nothing is copied or cleared,
// and the caller hears of it.
func TestClipboardInUse(t *testing.T) {
	owner := window(t, "STATIC", 0)
	seq, err := Copy(owner, []byte("SECRET-CODE"))
	if err != nil {
		t.Fatal(err)
	}
	const gone = windows.HWND(1) // no window: Windows refuses to open for it
	if _, err := Copy(gone, []byte("x")); err == nil {
		t.Error("Copy reports nothing")
	}
	if err := ClearCopy(gone, seq); err == nil {
		t.Error("the secret is still there, and ClearCopy reports nothing")
	}
	// Closed again, so that setClipboardData has no clipboard to write to.
	if err := setClipboardData(cfUnicodeText, unsafe.Pointer(&[]uint16{0}[0]), 2); err == nil {
		t.Error("writing to a closed clipboard reports nothing")
	}
}

// A program that has the clipboard open only for a moment, such as a
// clipboard monitor, keeps nothing from being cleared.
func TestClearCopyWaitsForTheClipboard(t *testing.T) {
	owner := window(t, "STATIC", 0)
	seq, err := Copy(owner, []byte("SECRET-CODE"))
	if err != nil {
		t.Fatal(err)
	}
	opened := make(chan bool)
	go func() {
		runtime.LockOSThread() // never unlocked: the thread had a window
		procSetThreadDesktop.Call(desktop)
		other, _, _ := procCreateWindowEx.Call(0, uintptr(unsafe.Pointer(utf16Ptr("STATIC"))), 0, 0, 0, 0, 10, 10, 0, 0, 0, 0)
		r, _, _ := procOpenClipboard.Call(other)
		opened <- r != 0
		time.Sleep(3 * openPause)
		procCloseClipboard.Call()
		opened <- false
	}()
	if !<-opened {
		t.Fatal("test setup: the other window can't open the clipboard")
	}
	if err := ClearCopy(owner, seq); err != nil {
		t.Error(err)
	}
	<-opened
	if text, _ := clipboard(t, owner); text != "" {
		t.Errorf("the clipboard still has %q", text)
	}
}

// Bytes that would be pasted as something else are refused, and what is on the clipboard stays.
func TestCopyRefusesWhatIsNoText(t *testing.T) {
	before := Sequence()
	for _, secret := range []string{"a\xffb", "a\x00b", "\x00"} {
		if seq, err := Copy(0, []byte(secret)); err == nil || seq != 0 || Sequence() != before {
			t.Errorf("%q was copied", secret)
		}
	}
}

func TestLastErr(t *testing.T) {
	if got := lastErr("F", windows.Errno(0)).Error(); got != "F failed" {
		t.Error(got)
	}
	if err := lastErr("F", windows.ERROR_ACCESS_DENIED); !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		t.Error(err)
	}
}

// When Windows refuses to mark the text as a secret, it must not stay on the
// clipboard: the caller gets no number to clear it with.
func TestCopyLeavesNothingWhenItCannotMark(t *testing.T) {
	owner := window(t, "STATIC", 0)
	formats := markFormats
	defer func() { markFormats = formats }()
	markFormats = append(slices.Clone(formats), "") // no name for a format
	seq, err := Copy(owner, []byte("SECRET-CODE"))
	if err == nil || seq != 0 {
		t.Fatalf("Copy: %d, %v; want an error", seq, err)
	}
	markFormats = formats
	if text, marks := clipboard(t, owner); text != "" || marks != 0 {
		t.Errorf("the clipboard has %q with %d marks", text, marks)
	}
}

// If another window copies right after Copy, before the number is read, that
// number would stand for its text, and ClearCopy would take that away.
func TestTheNumberIsOnlyForTheOwnSecret(t *testing.T) {
	owner := window(t, "STATIC", 0)
	other, _, err := procCreateWindowEx.Call(0, uintptr(unsafe.Pointer(utf16Ptr("STATIC"))), 0, 0, 0, 0, 10, 10, 0, 0, 0, 0)
	if other == 0 {
		t.Fatal(lastErr("CreateWindowEx", err))
	}
	defer procDestroyWindow.Call(other)

	seq, err := Copy(owner, []byte("SECRET-CODE"))
	if err != nil || seq == 0 || seq != Sequence() || seq != sequenceOf(owner) {
		t.Fatalf("Copy: %d, %v; now %d", seq, err, Sequence())
	}
	if err := CopyText(windows.HWND(other), "user's text"); err != nil {
		t.Fatal(err)
	}
	if got := sequenceOf(owner); got != 0 {
		t.Errorf("got the number %d of another window's text", got)
	}
	if err := ClearCopy(owner, sequenceOf(owner)); err != nil {
		t.Error(err)
	}
	if text, _ := clipboard(t, owner); text != "user's text" {
		t.Errorf("the clipboard has %q", text)
	}
}
