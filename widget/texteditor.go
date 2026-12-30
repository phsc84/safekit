//go:build windows

package widget

import (
	"fmt"
	"strings"

	"github.com/phsc84/safekit/win32"
)

// Sizes of a TextEditor, in DIPs.
const (
	editorFindWidth = 190
	editorFindMin   = 60  // in a narrow window
	editorAboveMin  = 200 // the explanation has a row of its own if there is less room beside Find
	editorGap       = 8
	editorEdge      = 4 // above the first line, and around the position
	editorMinHeight = 60
)

// IDs of the controls of a TextEditor, which are on a panel of its own.
const (
	idEditorText = 1 + iota
	idEditorFind
	idEditorClear
	idEditorBack
	idEditorNext
)

// EditorOptions are what a TextEditor needs to know.
type EditorOptions struct {
	Name   string // what screen readers say for the text
	Above  string // the explanation over the text
	Limit  int    // characters the text can have
	Back   Color
	Syntax Syntax // the language whose parts have colors
}

// TextEditor edits a plain text, e.g. a YAML file: the text with line numbers and the colors of its language,
// a field Find with buttons and the number of places, and the line and column. It
// reads and writes no file. Text that was not changed comes back byte for byte; in a changed one, characters that the
// control cannot hold are shown as a box and come back as they were. The program passes it the
// keys (Key) before the dialog manager sees them, and gives it its place (Place).
type TextEditor struct {
	t     *Theme
	panel *Panel
	src   editorText
	above win32.HWND
	find  win32.HWND
	field win32.HWND
	count win32.HWND // how many places Find has found, and which one is selected
	clear win32.HWND // the buttons of Find
	back  win32.HWND
	next  win32.HWND
	pos   win32.HWND
	state win32.HWND // says that there are changes that are not saved, or that the text is full
	view  *editorView
	busy  bool
	full  bool       // there was no room for all that the user inserted
	area  win32.Rect // what Place was given
	pad   int32
	// OnEdit is told every change the user makes to the text.
	OnEdit  func()
	setting bool // SetText changes the text, not the user
}

// What stands under the text at the right.
const (
	editorUnsaved = "● Unsaved changes"
	editorFull    = "● No more room: the end was cut off"
)

// NewTextEditor creates a TextEditor on parent; the program has called win32.LoadRichEdit.
func NewTextEditor(t *Theme, parent win32.HWND, o EditorOptions) (*TextEditor, error) {
	p, err := NewPanel(t, parent, 0, PanelStyle{Back: o.Back})
	if err != nil {
		return nil, err
	}
	e := &TextEditor{t: t, panel: p}
	e.above = p.Paragraph(o.Above, TextBody, t.Palette.TextSecondary)
	e.newFind()
	e.field = p.TextEdit(o.Limit, idEditorText)
	win32.SetAccessibleName(e.field, o.Name)
	e.pos = p.Paragraph("Line 1, column 1", TextSmall, t.Palette.TextSecondary)
	e.state = p.add(child{style: TextSmall, color: t.Palette.Warning, styled: true}, "STATIC", "", win32.SS_NOPREFIX|win32.SS_RIGHT, 0)
	if err = p.Err(); err == nil {
		e.view, err = newEditorView(t, p, e.field, o.Syntax)
	}
	if err != nil {
		p.Destroy()
		return nil, err
	}
	e.view.onWidth = func() { e.Place(e.area, e.pad) }
	p.OnCommand = func(id, code uint16) {
		if id == idEditorText && code == win32.EN_MAXTEXT { // comes before the change
			e.setFull(true)
			return
		}
		if e.findCommand(id, code) || code != win32.EN_CHANGE || e.setting || e.view.coloring {
			return
		}
		e.view.changed()
		// A character of two units that did not fit leaves room for one.
		e.setFull(e.full && win32.TextLength(e.field)+2 >= win32.TextLimit(e.field))
		e.showCount()
		if e.OnEdit != nil {
			e.OnEdit()
		}
	}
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
func (e *TextEditor) Restyle() {
	e.panel.Restyle()
	e.view.changed()
}

// Recolor applies the theme's current colors, after those of Windows changed.
func (e *TextEditor) Recolor(back Color) {
	pal := e.t.Palette
	e.panel.SetBack(back)
	win32.SetTextEditColors(e.field, uint32(pal.Text), uint32(back))
	e.panel.SetColor(e.above, pal.TextSecondary)
	e.panel.SetColor(e.count, pal.TextSecondary)
	e.panel.SetColor(e.pos, pal.TextSecondary)
	e.panel.SetColor(e.state, pal.Warning)
	e.view.changed()
}

// SetText puts a text into the field; Changed compares with it, and nothing can be undone.
func (e *TextEditor) SetText(text string) {
	e.src = newEditorText(text)
	e.setting = true
	win32.SetTextEditText(e.field, e.src.shown)
	e.setting = false
	e.src.held = e.shown()
	e.view.first = strings.Split(e.src.held, "\n")
	e.view.saved = e.view.first
	e.view.changed()
	e.showPosition()
	e.setFull(false)
}

// Saved says that the program has saved text, which Text returned and the user has not changed since. From now on
// Changed compares with it. What was done before can still be undone.
func (e *TextEditor) Saved(text string) {
	e.src = e.src.savedAs(text, e.shown())
	e.view.saved = strings.Split(e.src.held, "\n")
	e.view.changed()
	e.showState()
}

// SetAbove changes the explanation over the text.
func (e *TextEditor) SetAbove(text string) {
	win32.SetText(e.above, text)
	e.Place(e.area, e.pad)
}

// setFull notes whether the control has cut off what the user inserted, which it does without a word.
func (e *TextEditor) setFull(full bool) {
	if e.full != full {
		e.full = full
		e.Place(e.area, e.pad) // the text about it is longer
	}
	e.showState()
}

// stateText is what stands under the text at the right, if anything does.
func (e *TextEditor) stateText() string {
	if e.full {
		return editorFull
	}
	return editorUnsaved
}

// showState says whether there are changes that are not saved, or that there is no more room. The view knows that
// the text has changed.
func (e *TextEditor) showState() {
	e.view.read()
	text := ""
	if e.full || e.src.back(e.view.held) != e.src.orig {
		text = e.stateText()
	}
	if win32.Text(e.state) != text {
		win32.SetText(e.state, text)
		win32.SetAccessibleDescription(e.field, strings.TrimPrefix(text, "● "))
	}
}

// Text returns the text as it is to be saved, with the line ends of the text that SetText or Saved was given.
func (e *TextEditor) Text() string { return e.src.back(win32.UnitText(e.field)) }

// Changed reports whether the text differs from the one that SetText or Saved was given.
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
	e.area, e.pad = r, pad
	win32.SetWindowPos(e.HWND(), r)
	s, f := e.t.Scale, e.t.Fonts
	gap, edge, right := s.Px(editorGap), s.Px(editorEdge), r.Width()-pad
	y := edge + e.placeFind(pad, right) + gap
	line := f.MeasureWrapped(win32.Text(e.pos), TextSmall, right-pad)
	bottom := max(r.Height()-line-2*edge, y+s.Px(editorMinHeight))
	text := pad + e.view.width()
	win32.SetWindowPos(e.view.hwnd, win32.Rect{Left: pad, Top: y, Right: text, Bottom: bottom})
	win32.SetWindowPos(e.field, win32.Rect{Left: text, Top: y, Right: right, Bottom: bottom})
	stateWidth, _ := f.Measure(e.stateText(), TextSmall)
	win32.SetWindowPos(e.pos, win32.Rect{Left: pad, Top: bottom + edge, Right: right - stateWidth - gap, Bottom: bottom + edge + line})
	win32.SetWindowPos(e.state, win32.Rect{Left: right - stateWidth, Top: bottom + edge, Right: right, Bottom: bottom + edge + line})
	win32.InvalidateAll(e.HWND())
}

// Key handles a key that was pressed in the window and reports whether it was one of the editor's: Ctrl+F,
// F3 and Shift+F3, Enter and Esc (which clears it) in the field Find, and Tab in the text, which leaves it with Ctrl or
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
		win32.SetSelection(e.find, 0, -1)
	case vk == win32.VK_F3, vk == win32.VK_RETURN && at == e.find:
		e.Search(shift)
	case vk == win32.VK_ESCAPE && at == e.find:
		win32.SetText(e.find, "")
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

// shown is the text in the field, with \n.
func (e *TextEditor) shown() string { return lineEnds.Replace(win32.UnitText(e.field)) }

func (e *TextEditor) showPosition() {
	from, to := win32.TextRange(e.field)
	e.showCount()
	at := to
	if e.view.doc.CaretFirst() {
		at = from
	}
	l, c := lineColumn(e.shown(), at)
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
