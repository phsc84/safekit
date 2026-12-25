//go:build windows

package widget

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf16"

	"github.com/phsc84/safekit/win32"
)

// Sizes of the line numbers, in DIPs.
const (
	numbersPad    = 6 // at both sides
	numbersDigits = 3 // there is room for at least
)

// editorView is what a TextEditor shows with the text of its field: the line numbers beside it, which are a
// control of their own, and the colors. It also scrolls the field with the mouse wheel.
type editorView struct {
	t      *Theme
	hwnd   win32.HWND // the line numbers
	field  win32.HWND
	doc    *win32.TextDoc
	syntax Syntax
	stale  bool    // the text has changed since read
	starts []int   // where the lines start
	tokens []token // the parts with a color
	text   int     // the length of the text
	// colored is the part of the text that has its colors, drawn are the lines beside which the numbers are.
	colored place
	drawn   []win32.TextLine
	digits  int
	wheel   wheel
	// onWidth is called when the line numbers need another width.
	onWidth func()
}

func newEditorView(t *Theme, p *Panel, field win32.HWND, syntax Syntax) (*editorView, error) {
	v := &editorView{t: t, field: field, syntax: syntax, digits: numbersDigits, stale: true}
	h, err := create(v, classLines, p.HWND(), 0, 0, 0)
	if err != nil {
		return nil, err
	}
	v.hwnd = h
	v.doc = win32.NewTextDoc(field)
	win32.Subclass(field, v.fieldMessage)
	return v, nil
}

// fieldMessage handles the messages of the field. Everything that moves or changes the text makes the field
// paint, so that is when the colors are set (before) and the numbers follow (after).
func (v *editorView) fieldMessage(_ win32.HWND, msg uint32, wparam, _ uintptr, def func() uintptr) uintptr {
	switch msg {
	case win32.WM_PAINT:
		v.color()
		r := def()
		v.follow()
		return r
	case win32.WM_MOUSEWHEEL:
		if !win32.KeyDown(win32.VK_CONTROL) { // Ctrl zooms
			v.scroll(wparam)
			return 0
		}
	case win32.WM_DESTROY:
		v.doc.Release()
	}
	return def()
}

// scroll scrolls at once. The field itself would show an animation for every notch, one after the other, and go
// on after the wheel has stopped. As it paints with every movement, the turns that are waiting become one.
func (v *editorView) scroll(wparam uintptr) {
	delta := int(int16(win32.HiWord(wparam))) + win32.WaitingWheel(v.field)
	per := win32.WheelLines()
	if per < 0 {
		lines, _ := win32.VisibleLines(v.field)
		per = max(len(lines)-1, 1)
	}
	win32.ScrollLines(v.field, -v.wheel.lines(delta, per))
}

// wheel adds up the parts of a notch that touchpads and fine wheels send.
type wheel struct{ rest int }

// lines returns how many lines to scroll (positive: up) for a turn by delta, when a notch is per lines.
func (w *wheel) lines(delta, per int) int {
	if delta > 0 != (w.rest > 0) { // the other direction counts at once
		w.rest = 0
	}
	w.rest += delta * per
	n := w.rest / win32.WHEEL_DELTA
	w.rest -= n * win32.WHEEL_DELTA
	return n
}

// changed says that the text or its look has changed.
func (v *editorView) changed() {
	v.stale = true
	win32.Invalidate(v.hwnd)
	win32.Invalidate(v.field)
}

// read reads the text if it has changed.
func (v *editorView) read() {
	if !v.stale {
		return
	}
	v.stale = false
	text := utf16.Encode([]rune(lineEnds.Replace(win32.Text(v.field))))
	v.text = len(text)
	v.starts = append(v.starts[:0], 0)
	for i, c := range text {
		if c == '\n' {
			v.starts = append(v.starts, i+1)
		}
	}
	v.tokens = v.syntax.tokens(text)
	v.colored = place{}
	if n := max(len(fmt.Sprint(len(v.starts))), numbersDigits); n != v.digits {
		v.digits = n
		v.onWidth()
	}
}

// color gives the lines in view their colors.
func (v *editorView) color() {
	v.read()
	lines, end := win32.VisibleLines(v.field)
	if v.syntax == SyntaxNone || len(lines) == 0 {
		return
	}
	seen := place{lines[0].Start, min(end, v.text)}
	if seen.from >= v.colored.from && seen.to <= v.colored.to {
		return
	}
	v.colored = seen
	v.doc.SetColors(v.spans(seen))
}

// spans returns the colors of all parts of p, also of those between the tokens.
func (v *editorView) spans(p place) []win32.ColorSpan {
	pal := v.t.Palette
	colors := [...]Color{tokenKey: pal.Key, tokenString: pal.String, tokenLiteral: pal.Literal, tokenComment: pal.Comment}
	var out []win32.ColorSpan
	at := p.from
	add := func(to int, c Color) {
		if to = min(to, p.to); to > at {
			out = append(out, win32.ColorSpan{From: at, To: to, Color: uint32(c)})
			at = to
		}
	}
	first, _ := slices.BinarySearchFunc(v.tokens, p.from, func(t token, from int) int { return t.to - from })
	for _, t := range v.tokens[first:] {
		if t.from >= p.to {
			break
		}
		add(t.from, pal.Text)
		add(t.to, colors[t.kind])
	}
	add(p.to, pal.Text)
	return out
}

// width returns the width of the line numbers in pixels.
func (v *editorView) width() int32 {
	w, _ := v.t.Fonts.Measure(strings.Repeat("0", v.digits), TextMono)
	return w + 2*v.t.Scale.Px(numbersPad)
}

// follow draws the line numbers anew if other lines are in view, or at another place.
func (v *editorView) follow() {
	if lines, _ := win32.VisibleLines(v.field); !slices.Equal(lines, v.drawn) {
		win32.RedrawNow(v.hwnd)
	}
}

func (v *editorView) paint(hdc uintptr, r win32.Rect) {
	v.read()
	pal := v.t.Palette
	fill(hdc, r, pal.SurfaceAlt)
	// The field has a border, so its text starts lower than the field.
	top := win32.ClientToScreen(v.field, win32.Point{}).Y - win32.ClientToScreen(v.hwnd, win32.Point{}).Y
	v.drawn, _ = win32.VisibleLines(v.field)
	_, height := v.t.Fonts.Measure("0", TextMono)
	r.Right -= v.t.Scale.Px(numbersPad)
	for i, l := range v.drawn {
		n, ok := slices.BinarySearch(v.starts, l.Start)
		if !ok { // Windows breaks a line that is very long
			continue
		}
		r.Top = top + l.Top
		r.Bottom = r.Top + height
		if i+1 < len(v.drawn) {
			r.Bottom = top + v.drawn[i+1].Top
		}
		text(hdc, v.t, fmt.Sprint(n+1), r, TextMono, pal.TextSecondary, win32.DT_RIGHT|win32.DT_SINGLELINE|win32.DT_VCENTER|win32.DT_NOPREFIX)
	}
}

func (v *editorView) message(_ win32.HWND, msg uint32, wparam, lparam uintptr) (uintptr, bool) {
	switch msg {
	case win32.WM_MOUSEWHEEL:
		return win32.SendMessage(v.field, msg, wparam, lparam), true
	case win32.WM_LBUTTONDOWN:
		win32.SetFocus(v.field)
	}
	return 0, false
}
