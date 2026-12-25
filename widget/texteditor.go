//go:build windows

package widget

import (
	"fmt"

	"github.com/phsc84/safekit/win32"
)

// Sizes of a TextEditor, in DIPs.
const (
	editorFindWidth = 190
	editorGap       = 8
	editorEdge      = 4 // above the first line, and around the position
	editorMinHeight = 60
)

// IDs of the controls of a TextEditor, which are on a panel of its own.
const (
	idEditorText = 1 + iota
	idEditorFind
)

// EditorOptions are what a TextEditor needs to know.
type EditorOptions struct {
	Name  string // what screen readers say for the text
	Above string // the explanation over the text
	Limit int    // characters the text can have
	Back  Color
}

// TextEditor edits a plain text, e.g. a YAML file: the text, a field Find, and the line and column. It
// reads and writes no file. Text that was not changed comes back byte for byte. The program passes it the
// keys (Key) before the dialog manager sees them, and gives it its place (Place).
type TextEditor struct {
	t     *Theme
	panel *Panel
	src   editorText
	above win32.HWND
	find  win32.HWND
	field win32.HWND
	pos   win32.HWND
	busy  bool
	// OnNotFound is told a text that Find did not find.
	OnNotFound func(what string)
}

// NewTextEditor creates a TextEditor on parent; the program has called win32.LoadRichEdit.
func NewTextEditor(t *Theme, parent win32.HWND, o EditorOptions) (*TextEditor, error) {
	p, err := NewPanel(t, parent, 0, PanelStyle{Back: o.Back})
	if err != nil {
		return nil, err
	}
	e := &TextEditor{t: t, panel: p}
	e.above = p.Paragraph(o.Above, TextBody, t.Palette.TextSecondary)
	e.find = p.Edit(win32.ES_AUTOHSCROLL, TextBody, idEditorFind)
	win32.SetCue(e.find, "Find (Ctrl+F)")
	win32.SetAccessibleName(e.find, "Find")
	e.field = p.TextEdit(o.Limit, idEditorText)
	win32.SetAccessibleName(e.field, o.Name)
	e.pos = p.Paragraph("Line 1, column 1", TextSmall, t.Palette.TextSecondary)
	p.OnNotify = func(h *win32.NMHdr) uintptr {
		if h.HwndFrom == e.field && h.Code == win32.EN_SELCHANGE {
			e.showPosition()
		}
		return 0
	}
	return e, nil
}

// HWND returns the window that holds the controls.
func (e *TextEditor) HWND() win32.HWND { return e.panel.HWND() }

// Field returns the control of the text, e.g. for the focus.
func (e *TextEditor) Field() win32.HWND { return e.field }

// Find returns the field Find.
func (e *TextEditor) Find() win32.HWND { return e.find }

// Show shows or hides the editor; hidden, it keeps the text and what can be undone.
func (e *TextEditor) Show(shown bool) { e.panel.Show(shown) }

// Destroy destroys the editor.
func (e *TextEditor) Destroy() { e.panel.Destroy() }

// Restyle applies the theme's current fonts, after a DPI change.
func (e *TextEditor) Restyle() { e.panel.Restyle() }

// Recolor applies the theme's current colors, after those of Windows changed.
func (e *TextEditor) Recolor(back Color) {
	pal := e.t.Palette
	e.panel.SetBack(back)
	win32.SetTextEditColors(e.field, uint32(pal.Text), uint32(back))
	e.panel.SetColor(e.above, pal.TextSecondary)
	e.panel.SetColor(e.pos, pal.TextSecondary)
}

// SetText puts a text into the field; Changed compares with it, and nothing can be undone.
func (e *TextEditor) SetText(text string) {
	e.src = newEditorText(text)
	win32.SetTextEditText(e.field, e.src.shown())
	e.src.held = e.shown()
	e.showPosition()
}

// Text returns the text as it is to be saved, with the line ends of the text that SetText was given.
func (e *TextEditor) Text() string { return e.src.back(win32.Text(e.field)) }

// Changed reports whether the text differs from the one that SetText was given.
func (e *TextEditor) Changed() bool { return e.Text() != e.src.orig }

// SetReadOnly makes the text read only or not, e.g. while it is saved.
func (e *TextEditor) SetReadOnly(on bool) {
	e.busy = on
	win32.SetReadOnly(e.field, on)
}

// GoTo selects a line (from 1) and moves the focus there.
func (e *TextEditor) GoTo(line int) {
	from, to := lineRange(e.shown(), line)
	win32.SetFocus(e.field)
	win32.SelectRange(e.field, from, to)
}

// Place gives the editor the rectangle r of its parent; pad is the space at its sides, in pixels.
func (e *TextEditor) Place(r win32.Rect, pad int32) {
	win32.SetWindowPos(e.HWND(), r)
	s, f := e.t.Scale, e.t.Fonts
	gap, edge, right := s.Px(editorGap), s.Px(editorEdge), r.Width()-pad
	findWidth := s.Px(editorFindWidth)
	aboveWidth := max(right-pad-gap-findWidth, 0)
	row := max(s.Px(EditHeight), f.MeasureWrapped(win32.Text(e.above), TextBody, max(aboveWidth, s.Px(40))))
	win32.SetWindowPos(e.above, win32.Rect{Left: pad, Top: edge, Right: pad + aboveWidth, Bottom: edge + row})
	findHeight := s.Px(EditHeight - 2)
	top := edge + (row-findHeight)/2
	win32.SetWindowPos(e.find, win32.Rect{Left: right - findWidth, Top: top, Right: right, Bottom: top + findHeight})

	y := edge + row + gap
	line := f.MeasureWrapped(win32.Text(e.pos), TextSmall, right-pad)
	bottom := max(r.Height()-line-2*edge, y+s.Px(editorMinHeight))
	win32.SetWindowPos(e.field, win32.Rect{Left: pad, Top: y, Right: right, Bottom: bottom})
	win32.SetWindowPos(e.pos, win32.Rect{Left: pad, Top: bottom + edge, Right: right, Bottom: bottom + edge + line})
	win32.InvalidateAll(e.HWND())
}

// Key handles a key that was pressed in the window and reports whether it was one of the editor's: Ctrl+F,
// F3 and Shift+F3, Enter and Esc in the field Find, and Tab in the text, which leaves it with Ctrl or
// Shift.
func (e *TextEditor) Key(vk uintptr) bool {
	ctrl, shift := win32.KeyDown(win32.VK_CONTROL), win32.KeyDown(win32.VK_SHIFT)
	if win32.KeyDown(win32.VK_MENU) { // AltGr is Ctrl+Alt
		return false
	}
	at := win32.Focus()
	switch {
	case ctrl && vk == 'F':
		win32.SetFocus(e.find)
		win32.SetSelection(e.find, 0, 0xFFFF)
	case vk == win32.VK_F3, vk == win32.VK_RETURN && at == e.find:
		e.Search(shift)
	case vk == win32.VK_ESCAPE && at == e.find:
		win32.SetFocus(e.field)
	case vk == win32.VK_TAB && at == e.field && (ctrl || shift):
		win32.FocusNext(win32.TopWindow(e.field), shift)
	case vk == win32.VK_TAB && at == e.field:
		e.tab()
	default:
		return false
	}
	return true
}

// Search selects the next place of the text in the field Find, or the one before.
func (e *TextEditor) Search(back bool) {
	what := win32.Text(e.find)
	from, to := win32.TextRange(e.field)
	start := to
	if back {
		start = from - 1
	}
	at, size := findText(e.shown(), what, start, back)
	if at >= 0 {
		win32.SelectRange(e.field, at, at+size)
	} else if what != "" && e.OnNotFound != nil {
		e.OnNotFound(what)
	}
}

// shown is the text in the field, with \n.
func (e *TextEditor) shown() string { return lineEnds.Replace(win32.Text(e.field)) }

func (e *TextEditor) showPosition() {
	_, to := win32.TextRange(e.field)
	l, c := lineColumn(e.shown(), to)
	win32.SetText(e.pos, fmt.Sprintf("Line %d, column %d", l, c))
}

// tab inserts two spaces, as YAML forbids tabs; several selected lines are indented.
func (e *TextEditor) tab() {
	if e.busy {
		return
	}
	text := e.shown()
	from, to := win32.TextRange(e.field)
	a, _ := lineColumn(text, from)
	b, _ := lineColumn(text, to)
	if a == b {
		win32.ReplaceSelection(e.field, "  ")
		return
	}
	from, _ = lineRange(text, a)
	if start, end := lineRange(text, b); to > start {
		to = end
	} else {
		_, to = lineRange(text, b-1) // the last line is not part of the selection
	}
	win32.SelectRange(e.field, from, to)
	lines := indentLines(unitsOf(text, from, to))
	win32.ReplaceSelection(e.field, lines)
	win32.SelectRange(e.field, from, from+units(lines))
}
