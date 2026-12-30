//go:build windows

package secret

import (
	"errors"
	"runtime"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wmSetText         = 0x000C
	emEmptyUndoBuffer = 0x00CD
)

var (
	user32                   = windows.NewLazySystemDLL("user32.dll")
	procGetWindowTextW       = user32.NewProc("GetWindowTextW")
	procGetWindowTextLengthW = user32.NewProc("GetWindowTextLengthW")
	procSetWindowTextW       = user32.NewProc("SetWindowTextW")
	procSendMessageW         = user32.NewProc("SendMessageW")
)

// Buffer returns the text of a window or control as UTF-16.
func Buffer(hwnd windows.HWND) []uint16 {
	n, _, _ := procGetWindowTextLengthW.Call(uintptr(hwnd))
	buf := make([]uint16, n+1)
	r, _, _ := procGetWindowTextW.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&buf[0])), n+1)
	return buf[:r]
}

// ErrLoneSurrogate is Read's error for text that is not valid UTF-16:
// a surrogate without its other half, which a paste or an input method can
// produce. Converting it would change or swallow a
// character, so two different texts could give the same password.
var ErrLoneSurrogate = errors.New("the text contains a lone surrogate")

// Read returns the text of an edit control as UTF-8 bytes without
// creating Go strings, zeroes the buffers it used, and overwrites the
// control's text (see Overwrite), so neither keeps the secret. The
// caller zeroes the returned bytes. Text with a lone surrogate returns
// ErrLoneSurrogate and no bytes; the control is cleared all the same.
func Read(hwnd windows.HWND) ([]byte, error) {
	out, err := decode(Buffer(hwnd))
	Overwrite(hwnd)
	return out, err
}

// decode converts buf to UTF-8 and zeroes it.
func decode(buf []uint16) ([]byte, error) {
	// At most 3 UTF-8 bytes per UTF-16 unit: out never grows, so no copy of
	// the secret is left behind by a reallocation.
	out := make([]byte, 0, len(buf)*3)
	var enc [4]byte
	var err error
	for i := 0; i < len(buf); {
		r := rune(buf[i])
		size := 1
		if utf16.IsSurrogate(r) {
			// A valid pair never decodes to U+FFFD; a lone half, or a low
			// one first, always does.
			pair := utf8.RuneError
			if i+1 < len(buf) {
				pair = utf16.DecodeRune(r, rune(buf[i+1]))
			}
			if r = pair; r == utf8.RuneError {
				err = ErrLoneSurrogate
				break
			}
			size = 2
		}
		out = append(out, enc[:encodeRune(enc[:], r)]...)
		i += size
	}
	enc = [4]byte{}
	for i := range buf {
		buf[i] = 0
	}
	runtime.KeepAlive(enc)
	if err != nil {
		for i := range out {
			out[i] = 0
		}
		runtime.KeepAlive(out)
		return nil, err
	}
	return out, nil
}

// HasNonASCII reports whether the text of an edit control has a character
// outside printable ASCII, one that not every keyboard layout can type.
// It reads the text into a buffer that it zeroes, as Read
// does, and leaves the control's text as it is.
func HasNonASCII(hwnd windows.HWND) bool { return nonASCII(Buffer(hwnd)) }

// nonASCII looks through buf and zeroes it.
func nonASCII(buf []uint16) bool {
	found := false
	for i, u := range buf {
		if u < 0x20 || u > 0x7E {
			found = true
		}
		buf[i] = 0
	}
	runtime.KeepAlive(buf)
	return found
}

// Overwrite replaces the text of a control with filler of the same
// length before clearing it, so the control's own buffer does not keep the
// previous text, and empties an edit control's undo buffer.
func Overwrite(hwnd windows.HWND) {
	n, _, _ := procGetWindowTextLengthW.Call(uintptr(hwnd))
	filler := make([]uint16, n+1)
	for i := uintptr(0); i < n; i++ {
		filler[i] = '*'
	}
	procSendMessageW.Call(uintptr(hwnd), wmSetText, 0, uintptr(unsafe.Pointer(&filler[0])))
	procSendMessageW.Call(uintptr(hwnd), wmSetText, 0, uintptr(unsafe.Pointer(&filler[n])))
	procSendMessageW.Call(uintptr(hwnd), emEmptyUndoBuffer, 0, 0)
	runtime.KeepAlive(filler)
}

// SetText sets the text of hwnd to a secret given as UTF-8 bytes and
// zeroes its UTF-16 copy afterwards; the window keeps its own. A NUL, which
// would end the text, is shown as ␀.
func SetText(hwnd windows.HWND, secret []byte) {
	u := toUTF16(secret)
	defer clear(u)
	for i := range u[:len(u)-1] {
		if u[i] == 0 {
			u[i] = '␀'
		}
	}
	procSetWindowTextW.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&u[0])))
}

// toUTF16 converts a secret from UTF-8 to NUL-terminated UTF-16 without
// a string in between, so that the caller can zero the result.
func toUTF16(secret []byte) []uint16 {
	// A UTF-8 sequence never needs more UTF-16 units than bytes, so the
	// buffer never grows and leaves no copy behind.
	u := make([]uint16, 0, len(secret)+1)
	for i := 0; i < len(secret); {
		r, size := utf8.DecodeRune(secret[i:])
		i += size
		u = utf16.AppendRune(u, r)
	}
	return append(u, 0)
}

// encodeRune writes r as UTF-8 into p and returns the number of bytes.
func encodeRune(p []byte, r rune) int {
	switch {
	case r < 0x80:
		p[0] = byte(r)
		return 1
	case r < 0x800:
		p[0] = 0xC0 | byte(r>>6)
		p[1] = 0x80 | byte(r)&0x3F
		return 2
	case r < 0x10000:
		p[0] = 0xE0 | byte(r>>12)
		p[1] = 0x80 | byte(r>>6)&0x3F
		p[2] = 0x80 | byte(r)&0x3F
		return 3
	default:
		p[0] = 0xF0 | byte(r>>18)
		p[1] = 0x80 | byte(r>>12)&0x3F
		p[2] = 0x80 | byte(r>>6)&0x3F
		p[3] = 0x80 | byte(r)&0x3F
		return 4
	}
}
