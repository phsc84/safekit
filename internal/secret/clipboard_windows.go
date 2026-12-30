//go:build windows

package secret

import (
	"errors"
	"fmt"
	"slices"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	cfUnicodeText = 13
	gmemMoveable  = 0x0002
)

var (
	procOpenClipboard     = user32.NewProc("OpenClipboard")
	procEmptyClipboard    = user32.NewProc("EmptyClipboard")
	procSetClipboardData  = user32.NewProc("SetClipboardData")
	procCloseClipboard    = user32.NewProc("CloseClipboard")
	procGetClipboardOwner = user32.NewProc("GetClipboardOwner")
	procGetClipboardSeq   = user32.NewProc("GetClipboardSequenceNumber")
	procRegisterClipFmt   = user32.NewProc("RegisterClipboardFormatW")
	procIsFormatAvailable = user32.NewProc("IsClipboardFormatAvailable")
	kernel32              = windows.NewLazySystemDLL("kernel32.dll")
	procGlobalAlloc       = kernel32.NewProc("GlobalAlloc")
	procGlobalLock        = kernel32.NewProc("GlobalLock")
	procGlobalUnlock      = kernel32.NewProc("GlobalUnlock")
	procGlobalFree        = kernel32.NewProc("GlobalFree")
	procRtlMoveMemory     = kernel32.NewProc("RtlMoveMemory")
)

// CopyText puts text that is no secret on the clipboard.
func CopyText(owner windows.HWND, text string) error {
	u, err := windows.UTF16FromString(text)
	if err != nil {
		return err
	}
	return copyUTF16(owner, u, false)
}

// Copy puts a secret, given as UTF-8 bytes, on the clipboard, marked
// so that Windows keeps it out of the clipboard history and the cloud
// clipboard, and clipboard monitors leave it alone. It zeroes its UTF-16
// copy afterwards; the clipboard keeps its own. It returns the clipboard's
// sequence number with the secret on it, for ClearCopy; 0 if another program
// has replaced it already, so there is nothing to clear. With an error, it has
// put nothing there.
func Copy(owner windows.HWND, secret []byte) (uint32, error) {
	if !utf8.Valid(secret) || slices.Contains(secret, 0) {
		return 0, errNoText
	}
	u := toUTF16(secret)
	defer clear(u)
	if err := copyUTF16(owner, u, true); err != nil {
		return 0, err
	}
	seq := sequenceOf(owner)
	lastCopy.Lock()
	defer lastCopy.Unlock()
	lastCopy.seq = seq
	return seq, nil
}

// lastCopy is the number that the last Copy returned.
var lastCopy struct {
	sync.Mutex
	seq uint32
}

// errNoText is Copy's error for bytes that would be pasted as something else: no
// UTF-8, or with a NUL, which ends the text on the clipboard.
var errNoText = errors.New("the secret is no text")

// sequenceOf returns the clipboard's sequence number while owner is the last
// that wrote to it, else 0. The number is read first: if another program
// writes in between, owner is no longer the last one.
func sequenceOf(owner windows.HWND) uint32 {
	seq := Sequence()
	if last, _, _ := procGetClipboardOwner.Call(); last != uintptr(owner) {
		return 0
	}
	return seq
}

// Sequence returns the clipboard's sequence number, which Windows
// raises whenever its content changes.
func Sequence() uint32 {
	n, _, _ := procGetClipboardSeq.Call()
	return uint32(n)
}

// holds reports whether the clipboard still has the secret that owner put on
// it at sequence number seq. Another program can add a format without emptying
// the clipboard: that raises the number, but owner and marks stay.
func holds(owner windows.HWND, seq uint32) bool {
	if Sequence() == seq {
		return true
	}
	lastCopy.Lock()
	last := lastCopy.seq
	lastCopy.Unlock()
	return seq == last && sequenceOf(owner) != 0 && marked()
}

// marked reports whether the clipboard has a format that marks a secret.
func marked() bool {
	return slices.ContainsFunc(markFormats, func(name string) bool {
		format, err := registerFormat(name)
		if err != nil {
			return false
		}
		r, _, _ := procIsFormatAvailable.Call(format)
		return r != 0
	})
}

// ClearCopy empties the clipboard if it still holds what Copy
// put on it at sequence number seq; something copied since is left alone.
// With an error, the secret is still there: the program has to tell the user.
func ClearCopy(owner windows.HWND, seq uint32) error {
	if seq == 0 || !holds(owner, seq) {
		return nil
	}
	if err := open(owner); err != nil {
		return err
	}
	defer procCloseClipboard.Call()
	if !holds(owner, seq) { // while it is open, nobody else can change it
		return nil
	}
	if r, _, err := procEmptyClipboard.Call(); r == 0 {
		return lastErr("EmptyClipboard", err)
	}
	return nil
}

// Another program that has the clipboard open, such as a clipboard monitor,
// mostly closes it after a moment.
const (
	openTries = 20
	openPause = 50 * time.Millisecond
)

// open opens the clipboard. While another program has it open, it tries again
// for a second.
func open(owner windows.HWND) error {
	for try := 1; ; try++ {
		r, _, err := procOpenClipboard.Call(uintptr(owner))
		if r != 0 {
			return nil
		}
		if try == openTries {
			return lastErr("OpenClipboard", err)
		}
		time.Sleep(openPause)
	}
}

// Clipboard formats that mark a secret; their value is a DWORD 0.
var markFormats = []string{"ExcludeClipboardContentFromMonitorProcessing", "CanIncludeInClipboardHistory", "CanUploadToCloudClipboard"}

// copyUTF16 puts the NUL-terminated text u on the clipboard. After an error
// the clipboard is empty, or as it was if it could not be opened.
func copyUTF16(owner windows.HWND, u []uint16, secret bool) (err error) {
	if err := open(owner); err != nil {
		return err
	}
	defer procCloseClipboard.Call()
	if r, _, err := procEmptyClipboard.Call(); r == 0 { // owner would not be the owner of what follows
		return lastErr("EmptyClipboard", err)
	}
	defer func() {
		if err != nil {
			procEmptyClipboard.Call()
		}
	}()
	if secret { // first, so that the text is never there without its marks
		if err := markSecret(); err != nil {
			return err
		}
	}
	return setClipboardData(cfUnicodeText, unsafe.Pointer(&u[0]), uintptr(len(u)*2))
}

// markSecret puts the formats that mark a secret on the open clipboard.
func markSecret() error {
	var zero uint32
	for _, name := range markFormats {
		format, err := registerFormat(name)
		if err != nil {
			return err
		}
		if err := setClipboardData(format, unsafe.Pointer(&zero), unsafe.Sizeof(zero)); err != nil {
			return err
		}
	}
	return nil
}

// registerFormat returns the number of the clipboard format called name.
func registerFormat(name string) (uintptr, error) {
	n, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0, err
	}
	format, _, err := procRegisterClipFmt.Call(uintptr(unsafe.Pointer(n)))
	if format == 0 {
		return 0, lastErr("RegisterClipboardFormat", err)
	}
	return format, nil
}

// setClipboardData copies size bytes at p to the open clipboard as format.
func setClipboardData(format uintptr, p unsafe.Pointer, size uintptr) error {
	h, _, err := procGlobalAlloc.Call(gmemMoveable, size)
	if h == 0 {
		return lastErr("GlobalAlloc", err)
	}
	dst, _, _ := procGlobalLock.Call(h)
	if dst == 0 {
		procGlobalFree.Call(h)
		return errors.New("GlobalLock failed")
	}
	procRtlMoveMemory.Call(dst, uintptr(p), size)
	procGlobalUnlock.Call(h)
	if r, _, err := procSetClipboardData.Call(format, h); r == 0 {
		procGlobalFree.Call(h)
		return lastErr("SetClipboardData", err)
	}
	return nil
}

// lastErr turns the error of a failed call into a descriptive error.
func lastErr(fn string, err error) error {
	if errno, ok := err.(syscall.Errno); ok && errno == 0 {
		return fmt.Errorf("%s failed", fn)
	}
	return fmt.Errorf("%s failed: %w", fn, err)
}
