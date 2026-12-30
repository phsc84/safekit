//go:build windows

package secret

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	cfUnicodeText = 13
	gmemMoveable  = 0x0002
)

var (
	procOpenClipboard    = user32.NewProc("OpenClipboard")
	procEmptyClipboard   = user32.NewProc("EmptyClipboard")
	procSetClipboardData = user32.NewProc("SetClipboardData")
	procCloseClipboard   = user32.NewProc("CloseClipboard")
	procGetClipboardSeq  = user32.NewProc("GetClipboardSequenceNumber")
	procRegisterClipFmt  = user32.NewProc("RegisterClipboardFormatW")
	kernel32             = windows.NewLazySystemDLL("kernel32.dll")
	procGlobalAlloc      = kernel32.NewProc("GlobalAlloc")
	procGlobalLock       = kernel32.NewProc("GlobalLock")
	procGlobalUnlock     = kernel32.NewProc("GlobalUnlock")
	procGlobalFree       = kernel32.NewProc("GlobalFree")
	procRtlMoveMemory    = kernel32.NewProc("RtlMoveMemory")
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
// sequence number with the secret on it, for ClearCopy.
func Copy(owner windows.HWND, secret []byte) (uint32, error) {
	u := toUTF16(secret)
	defer clear(u)
	if err := copyUTF16(owner, u, true); err != nil {
		return 0, err
	}
	return Sequence(), nil
}

// Sequence returns the clipboard's sequence number, which Windows
// raises whenever its content changes.
func Sequence() uint32 {
	n, _, _ := procGetClipboardSeq.Call()
	return uint32(n)
}

// ClearCopy empties the clipboard if it still holds what Copy
// put on it at sequence number seq; something copied since is left alone.
// It reports whether it emptied it.
func ClearCopy(owner windows.HWND, seq uint32) bool {
	if seq == 0 || Sequence() != seq {
		return false
	}
	if r, _, _ := procOpenClipboard.Call(uintptr(owner)); r == 0 {
		return false
	}
	defer procCloseClipboard.Call()
	r, _, _ := procEmptyClipboard.Call()
	return r != 0
}

// Clipboard formats that mark a secret; their value is a DWORD 0.
var markFormats = []string{"ExcludeClipboardContentFromMonitorProcessing", "CanIncludeInClipboardHistory", "CanUploadToCloudClipboard"}

// copyUTF16 puts the NUL-terminated text u on the clipboard.
func copyUTF16(owner windows.HWND, u []uint16, secret bool) error {
	if r, _, err := procOpenClipboard.Call(uintptr(owner)); r == 0 {
		return lastErr("OpenClipboard", err)
	}
	defer procCloseClipboard.Call()
	procEmptyClipboard.Call()
	if err := setClipboardData(cfUnicodeText, unsafe.Pointer(&u[0]), uintptr(len(u)*2)); err != nil {
		return err
	}
	if !secret {
		return nil
	}
	var zero uint32
	for _, name := range markFormats {
		n, err := windows.UTF16PtrFromString(name)
		if err != nil {
			return err
		}
		format, _, err := procRegisterClipFmt.Call(uintptr(unsafe.Pointer(n)))
		if format == 0 {
			return lastErr("RegisterClipboardFormat", err)
		}
		if err := setClipboardData(format, unsafe.Pointer(&zero), unsafe.Sizeof(zero)); err != nil {
			return err
		}
	}
	return nil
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
