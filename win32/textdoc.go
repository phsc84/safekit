//go:build windows

package win32

//lint:file-ignore ST1003 names follow the Windows SDK headers, so they match the Win32 documentation

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// The lines and the colors of a rich edit, and the mouse wheel.
const (
	emGetLineCount     = 0x00BA
	emLineIndex        = 0x00BB
	emPosFromChar      = 0x00D6
	emGetOleInterface  = 0x043C
	spiGetWheelLines   = 0x0068
	selectionActiveEnd = 1 // tomSelStartActive

	tomSuspend = ^uintptr(9999995 - 1)
	tomResume  = ^uintptr(9999994 - 1)

	// Vtable indexes of ITextDocument, ITextRange (ITextSelection) and ITextFont.
	vtDocSelection = 8
	vtDocFreeze    = 18
	vtDocUnfreeze  = 19
	vtDocUndo      = 22
	vtDocRange     = 24
	vtRangeFont    = 18
	vtRangePoint   = 54
	vtSelFlags     = 58
	vtFontBack     = 18 // and the next one sets it
	vtFontColor    = 24
)

var iidTextDocument = windows.GUID{Data1: 0x8CC497C0, Data2: 0xA1DF, Data3: 0x11CE, Data4: [8]byte{0x80, 0x98, 0x00, 0xAA, 0x00, 0x47, 0xBE, 0x5D}}

// TextDoc is the document of a rich edit (ITextDocument). A nil TextDoc has no colors.
type TextDoc struct{ doc comObject }

// NoColor is the background of a part of a text that has none of its own (tomAutoColor).
const NoColor = ^uint32(9999997 - 1)

// ColorSpan is a part of a text and its color.
type ColorSpan struct {
	From, To int
	Color    uint32
}

// NewTextDoc returns the document of the rich edit hwnd, nil if there is none; Release frees it.
func NewTextDoc(hwnd HWND) *TextDoc {
	var ole, doc comObject
	SendMessage(hwnd, emGetOleInterface, 0, uintptr(unsafe.Pointer(&ole)))
	if ole == 0 {
		return nil
	}
	defer ole.release()
	ole.call(0, uintptr(unsafe.Pointer(&iidTextDocument)), uintptr(unsafe.Pointer(&doc)))
	if doc == 0 {
		return nil
	}
	return &TextDoc{doc}
}

// Release frees the document.
func (d *TextDoc) Release() {
	if d != nil {
		d.doc.release()
		d.doc = 0
	}
}

// CaretFirst reports whether the caret is at the start of the selection: it was made backwards.
func (d *TextDoc) CaretFirst() bool {
	if d == nil || d.doc == 0 {
		return false
	}
	var sel comObject
	d.doc.call(vtDocSelection, uintptr(unsafe.Pointer(&sel)))
	if sel == 0 {
		return false
	}
	defer sel.release()
	var flags int32
	sel.call(vtSelFlags, uintptr(unsafe.Pointer(&flags)))
	return flags&selectionActiveEnd != 0
}

// SetColors gives parts of the text their colors, and others their backgrounds. That is not a step of undo, and
// what has its color already is not painted again.
func (d *TextDoc) SetColors(text, back []ColorSpan) {
	if d == nil || d.doc == 0 || len(text)+len(back) == 0 {
		return
	}
	var n int32
	d.doc.call(vtDocUndo, tomSuspend, uintptr(unsafe.Pointer(&n)))
	d.doc.call(vtDocFreeze, uintptr(unsafe.Pointer(&n)))
	for _, s := range text {
		d.setColor(s, vtFontColor)
	}
	for _, s := range back {
		d.setColor(s, vtFontBack)
	}
	d.doc.call(vtDocUnfreeze, uintptr(unsafe.Pointer(&n)))
	d.doc.call(vtDocUndo, tomResume, uintptr(unsafe.Pointer(&n)))
}

// setColor sets the color that the ITextFont reads with method get.
func (d *TextDoc) setColor(s ColorSpan, get int) {
	if font := d.font(s.From, s.To); font != 0 {
		var now uint32
		font.call(get, uintptr(unsafe.Pointer(&now)))
		if now != s.Color { // a mixed part has a value that is no color
			font.call(get+1, uintptr(s.Color))
		}
		font.release()
	}
}

// Color returns the color of the character at a position, and its background, for tests.
func (d *TextDoc) Color(at int) (text, back uint32) {
	if font := d.font(at, at+1); font != 0 {
		font.call(vtFontColor, uintptr(unsafe.Pointer(&text)))
		font.call(vtFontBack, uintptr(unsafe.Pointer(&back)))
		font.release()
	}
	return text, back
}

// font returns the ITextFont of a part of the text, 0 if there is none.
func (d *TextDoc) font(from, to int) comObject {
	var part, font comObject
	d.doc.call(vtDocRange, uintptr(from), uintptr(to), uintptr(unsafe.Pointer(&part)))
	if part == 0 {
		return 0
	}
	part.call(vtRangeFont, uintptr(unsafe.Pointer(&font)))
	part.release()
	return font
}

// TextLine is a line of a rich edit in view: where it starts in the text, and its top in client coordinates.
type TextLine struct {
	Start int
	Top   int32
}

// VisibleLines returns the lines of the rich edit hwnd in view, also those in view in part, and where the text
// behind them starts (or ends).
func VisibleLines(hwnd HWND) (lines []TextLine, end int) {
	height := ClientRect(hwnd).Height()
	for n := SendMessage(hwnd, EM_GETFIRSTVISIBLELINE, 0, 0); ; n++ {
		start := int32(SendMessage(hwnd, emLineIndex, n, 0))
		if start < 0 { // behind the last line
			return lines, TextLength(hwnd)
		}
		top := lineTop(hwnd, n)
		if top >= height {
			return lines, int(start)
		}
		lines = append(lines, TextLine{int(start), top})
	}
}

// TextLength returns the length of the text of a rich edit; each line end counts as one.
func TextLength(hwnd HWND) int {
	const getTextLengthEx = 0x045F
	opt := struct{ Flags, Codepage uint32 }{0x8 | 0x2, 1200} // GTL_NUMCHARS | GTL_PRECISE, UTF-16
	return int(int32(SendMessage(hwnd, getTextLengthEx, uintptr(unsafe.Pointer(&opt)), 0)))
}

// ScrollLines scrolls a rich edit by n lines at once, down or (negative) up, but not beyond its last line.
func ScrollLines(hwnd HWND, n int) {
	if n > 0 {
		last := SendMessage(hwnd, emGetLineCount, 0, 0) - 1
		if last == 0 {
			return
		}
		seen, _ := VisibleLines(hwnd)
		if first := SendMessage(hwnd, EM_GETFIRSTVISIBLELINE, 0, 0); int(first)+len(seen)+n < int(last) {
			SendMessage(hwnd, EM_LINESCROLL, 0, uintptr(n)) // the end is far away; to measure it takes long
			return
		}
		top := lineTop(hwnd, last)
		height := top - lineTop(hwnd, last-1)
		left := int(top + height - ClientRect(hwnd).Height()) // pixels to the end
		if left <= 0 {
			return
		}
		if left <= n*int(height) {
			SendMessage(hwnd, WM_VSCROLL, SB_BOTTOM, 0)
			return
		}
	}
	SendMessage(hwnd, EM_LINESCROLL, 0, uintptr(n))
}

// lineTop returns the top of a line (from 0) of a rich edit in client coordinates.
func lineTop(hwnd HWND, line uintptr) int32 {
	start := SendMessage(hwnd, emLineIndex, line, 0)
	if line > 0 && line == SendMessage(hwnd, emGetLineCount, 0, 0)-1 && int(start) == TextLength(hwnd) {
		// For the empty line behind the last line end, the rich edit gives the place of that line end.
		d := NewTextDoc(hwnd)
		defer d.Release()
		if y, ok := d.bottom(int(start) - 1); ok {
			return y
		}
	}
	var pt Point
	SendMessage(hwnd, emPosFromChar, uintptr(unsafe.Pointer(&pt)), start)
	return pt.Y
}

// bottom returns the bottom of the line with the character at a position, in client coordinates.
func (d *TextDoc) bottom(at int) (y int32, ok bool) {
	const start, bottom, client, alsoHidden = 32, 8, 256, 512
	if d == nil {
		return 0, false
	}
	var part comObject
	d.doc.call(vtDocRange, uintptr(at), uintptr(at), uintptr(unsafe.Pointer(&part)))
	if part == 0 {
		return 0, false
	}
	defer part.release()
	var x int32
	r := part.call(vtRangePoint, start|bottom|client|alsoHidden, uintptr(unsafe.Pointer(&x)), uintptr(unsafe.Pointer(&y)))
	return y, r == 0
}

// WheelLines returns how many lines a notch of the mouse wheel scrolls, as set in Windows; -1 is a page.
func WheelLines() int {
	n := uint32(3)
	procSystemParametersInfoW.Call(spiGetWheelLines, 0, uintptr(unsafe.Pointer(&n)), 0)
	return int(int32(n))
}

var procPeekMessageW = user32.NewProc("PeekMessageW")

// WaitingWheel takes the turns of the mouse wheel that wait for hwnd out of the queue and returns their sum.
func WaitingWheel(hwnd HWND) int {
	const remove = 1
	sum := 0
	var m Msg
	for {
		r, _, _ := procPeekMessageW.Call(uintptr(unsafe.Pointer(&m)), uintptr(hwnd), WM_MOUSEWHEEL, WM_MOUSEWHEEL, remove)
		if r == 0 || m.Message != WM_MOUSEWHEEL { // WM_QUIT comes whatever is asked for
			if r != 0 {
				PostQuitMessage(int32(m.WParam))
			}
			return sum
		}
		sum += int(int16(HiWord(m.WParam)))
	}
}
