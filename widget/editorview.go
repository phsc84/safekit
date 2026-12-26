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
	markRoom      = 6 // between the numbers and the text, for the marks of changed lines
	markWide      = 4 // not saved: the width tells the marks apart without colors, too
	markNarrow    = 2 // saved; also the height of the mark where lines are gone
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
	held   string  // the text, with \n
	starts []int   // where the lines start
	tokens []token // the parts with a color
	text   int     // the length of the text
	find   string  // what the field Find looks for
	hits   []place // where it is
	// first are the lines that were opened, saved those that were saved last; marks compares the text with them.
	first, saved []string
	marks        lineMarks
	coloring     bool // the colors are being set, which is no change of the text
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
	p.Adopt(h)
	c := p.find(h)
	c.tipFunc = v.tip
	p.addTool(c)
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
	held := lineEnds.Replace(win32.Text(v.field))
	v.held = held
	v.marks = marksOf(strings.Split(held, "\n"), v.saved, v.first)
	text := utf16.Encode([]rune(held))
	v.text = len(text)
	v.starts = append(v.starts[:0], 0)
	for i, c := range text {
		if c == '\n' {
			v.starts = append(v.starts, i+1)
		}
	}
	v.tokens = v.syntax.tokens(text)
	v.hits = findAll(held, v.find)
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
	if len(lines) == 0 {
		return
	}
	seen := place{lines[0].Start, min(end, v.text)}
	if seen.from >= v.colored.from && seen.to <= v.colored.to {
		return
	}
	v.colored = seen
	v.coloring = true
	v.doc.SetColors(v.spans(seen))
	v.coloring = false
}

// spans returns the colors of all parts of p, also of those between the tokens, and their backgrounds. What the
// field Find finds has a color and a background of its own.
func (v *editorView) spans(p place) (fore, back []win32.ColorSpan) {
	pal := v.t.Palette
	colors := [...]Color{tokenKey: pal.Key, tokenString: pal.String, tokenLiteral: pal.Literal, tokenComment: pal.Comment}
	t, _ := slices.BinarySearchFunc(v.tokens, p.from, func(t token, from int) int { return t.to - from })
	// tokensTo adds the colors up to a position.
	tokensTo := func(at, to int) {
		add := func(end int, c Color) {
			if end = min(end, to); end > at {
				fore = append(fore, win32.ColorSpan{From: at, To: end, Color: uint32(c)})
				at = end
			}
		}
		for ; t < len(v.tokens) && v.tokens[t].from < to; t++ {
			add(v.tokens[t].from, pal.Text)
			add(v.tokens[t].to, colors[v.tokens[t].kind])
			if v.tokens[t].to > to { // it goes on behind what was found
				break
			}
		}
		add(to, pal.Text)
	}
	at := p.from
	first, _ := slices.BinarySearchFunc(v.hits, p.from+1, func(h place, from int) int { return h.to - from })
	for _, h := range v.hits[first:] {
		if h.from >= p.to {
			break
		}
		from, to := max(h.from, p.from), min(h.to, p.to)
		tokensTo(at, from)
		if from > at {
			back = append(back, win32.ColorSpan{From: at, To: from, Color: win32.NoColor})
		}
		fore = append(fore, win32.ColorSpan{From: from, To: to, Color: uint32(pal.FoundText)})
		back = append(back, win32.ColorSpan{From: from, To: to, Color: uint32(pal.Found)})
		at = to
	}
	tokensTo(at, p.to)
	if p.to > at {
		back = append(back, win32.ColorSpan{From: at, To: p.to, Color: win32.NoColor})
	}
	return fore, back
}

// width returns the width of the line numbers in pixels.
func (v *editorView) width() int32 {
	w, _ := v.t.Fonts.Measure(strings.Repeat("0", v.digits), TextMono)
	return w + 2*v.t.Scale.Px(numbersPad) + v.t.Scale.Px(markRoom)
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
	edge := r.Right
	r.Right -= v.t.Scale.Px(numbersPad + markRoom)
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
		v.paintMarks(hdc, n, win32.Rect{Left: r.Right, Top: r.Top, Right: edge, Bottom: r.Bottom})
		text(hdc, v.t, fmt.Sprint(n+1), r, TextMono, pal.TextSecondary, win32.DT_RIGHT|win32.DT_SINGLELINE|win32.DT_VCENTER|win32.DT_NOPREFIX)
	}
}

// paintMarks draws the marks of line n (from 0) at the right edge of r, which is beside the line.
func (v *editorView) paintMarks(hdc uintptr, n int, r win32.Rect) {
	s, pal := v.t.Scale, v.t.Palette
	look := func(m lineMark) (width int32, c Color) {
		if m == markUnsaved {
			return s.Px(markWide), pal.Unsaved
		}
		return s.Px(markNarrow), pal.Saved
	}
	if m := v.marks.lines[n]; m != markNone {
		width, c := look(m)
		fill(hdc, win32.Rect{Left: r.Right - width, Top: r.Top, Right: r.Right, Bottom: r.Bottom}, c)
	}
	gone := func(m lineMark, top int32) {
		if m != markNone {
			_, c := look(m)
			fill(hdc, win32.Rect{Left: r.Left, Top: top, Right: r.Right, Bottom: top + s.Px(markNarrow)}, c)
		}
	}
	gone(v.marks.gone[n], r.Top)
	if n+1 == len(v.marks.lines) {
		gone(v.marks.gone[n+1], r.Bottom-s.Px(markNarrow))
	}
}

// tip explains the marks when there are any.
func (v *editorView) tip() string {
	v.read()
	marked := func(m lineMark) bool { return m != markNone }
	if !slices.ContainsFunc(v.marks.lines, marked) && !slices.ContainsFunc(v.marks.gone, marked) {
		return ""
	}
	return "Wide mark (amber): changed, not saved yet\nNarrow mark (green): changed and saved\nMark between two lines: lines were deleted there"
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
