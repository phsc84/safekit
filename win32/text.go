//go:build windows

package win32

import (
	"slices"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Texts for Windows: none of them loses its end without a sign (docs/SPEC-toolkit.md, TK-5).

// UTF16 converts s for a Windows call. A NUL would end the text there, so it
// becomes the sign for it, ␀.
func UTF16(s string) *uint16 { return &utf16Of(s)[0] }

// utf16Of is UTF16 with the length; the NUL at the end is part of it.
func utf16Of(s string) []uint16 {
	return windows.StringToUTF16(strings.ReplaceAll(s, "\x00", "␀"))
}

// longestTitle is how long a text can be with which Windows creates a window, with the NUL. Edit fields and combo
// boxes take a longer one afterwards; other windows are empty then, without an error.
const longestTitle = 1 << 16

// SetText sets the text of a window or control. If it is too long for one that is no edit field, it ends with "…".
// In a multi-line edit field every line end becomes \r\n, and in a label or button of one line ↵ (see OneLine), also
// in what Text returns then.
func SetText(hwnd HWND, text string) {
	if strings.ContainsAny(text, "\r\n\t\x1c\x1d\x1e\x1f\u0085\u2028\u2029") {
		given := text
		if text = shownIn(Class(hwnd), Style(hwnd), text); text != given && text == Text(hwnd) {
			return // a program that compares with Text sets it again and again: the selection stays
		}
	}
	setText(hwnd, utf16Of(text))
}

// shownIn is the text for a control of a class and style that shows nothing for some line ends or a tab: two words
// or lines would read as one. A multi-line edit field knows \r\n only, a button and a label with "…" no line end.
// An edit field keeps the ends of Lines if the user can change its text, which is theirs.
func shownIn(class string, style uint32, text string) string {
	switch strings.ToUpper(class) {
	case "EDIT":
		if style&ES_MULTILINE != 0 && style&ES_READONLY != 0 {
			text = Lines(text)
		}
		if style&ES_MULTILINE != 0 {
			return anyLineEnd.Replace(text)
		}
	case "STATIC":
		if style&(SS_ENDELLIPSIS|SS_PATHELLIPSIS) != 0 {
			return OneLine(text)
		}
		return Lines(text)
	case "BUTTON":
		if style&BS_MULTILINE == 0 {
			return OneLine(text)
		}
		return Lines(text)
	}
	return text
}

var (
	anyLineEnd = strings.NewReplacer("\r\n", "\r\n", "\r", "\r\n", "\n", "\r\n")
	noLineEnd  = strings.NewReplacer("\r\n", "↵", "\r", "↵", "\n", "↵", "\t", " ")
	otherEnds  = strings.NewReplacer("\x1c", "\n", "\x1d", "\n", "\x1e", "\n", "\x1f", "\t", "\u0085", "\n", "\u2028", "\n", "\u2029", "\n")
)

// Lines is a text with \n for the characters that end a line or a part of it only for Unicode, such as U+2028, and
// a tab for the one between two fields. Windows shows nothing for any of them.
func Lines(text string) string { return otherEnds.Replace(text) }

// OneLine is a text as a place with a single line shows it: ↵ for a line end, also one of Lines, and a space for a
// tab. Windows would show nothing for them.
func OneLine(text string) string { return noLineEnd.Replace(Lines(text)) }

func setText(hwnd HWND, u []uint16) {
	procSetWindowTextW.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&u[0])))
	if len(u) <= longestTitle {
		return
	}
	if n, _, _ := procGetWindowTextLengthW.Call(uintptr(hwnd)); n == 0 {
		procSetWindowTextW.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&cutText(u, longestTitle)[0])))
	}
}

// cutText shortens u, which ends with a NUL, to room units, at least 2; "…" at its end says so.
func cutText(u []uint16, room int) []uint16 {
	if len(u) <= room {
		return u
	}
	n := room - 2
	if n > 0 && u[n-1]&0xFC00 == 0xD800 { // the first half of a character
		n--
	}
	return append(slices.Clone(u[:n]), '…', 0)
}

// richText is RTF for a rich edit. A NUL would end it there, so it becomes the sign for it, ␀.
func richText(rtf string) []byte {
	return append([]byte(strings.ReplaceAll(rtf, "\x00", `\u9216?`)), 0)
}

// SetRichText sets the content of a rich edit control from RTF (UTF-8).
func SetRichText(hwnd HWND, rtf string) {
	st := SetTextEx{Flags: ST_DEFAULT, Codepage: CP_UTF8}
	b := richText(rtf)
	SendMessage(hwnd, EM_SETTEXTEX, uintptr(unsafe.Pointer(&st)), uintptr(unsafe.Pointer(&b[0])))
}
