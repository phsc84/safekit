//go:build windows

package widget

import (
	"fmt"
	"slices"

	"github.com/phsc84/safekit/win32"
)

// The search of a TextEditor: the field Find, its buttons and the number of places. All places are highlighted
// from the first character that is typed until the field is empty again.

// What the number of places says; the longest text decides on its room.
const (
	findPlace   = "%d of %d"
	findPlaces  = "%d found"
	findNothing = "Not found"
	findRoom    = "0000 of 0000"
)

// newFind creates the controls of the search, in the order of the Tab key.
func (e *TextEditor) newFind() {
	p := e.panel
	e.count = p.add(child{style: TextSmall, color: e.t.Palette.TextSecondary, styled: true}, "STATIC", "", win32.SS_NOPREFIX|win32.SS_RIGHT, 0)
	e.find = p.Edit(win32.ES_AUTOHSCROLL, TextBody, idEditorFind)
	win32.SetCue(e.find, "Find (Ctrl+F)")
	win32.SetAccessibleName(e.find, "Find")
	button := func(g Glyph, name, keys string, id uintptr) win32.HWND {
		h := p.GlyphButton(g, name, id)
		p.Tip(h, name+" ("+keys+")")
		win32.Enable(h, false)
		return h
	}
	e.clear = button(GlyphError, "Clear the search", "Esc in the field", idEditorClear)
	e.back = button(GlyphChevronUp, "Previous place", "Shift+F3 or Shift+Enter", idEditorBack)
	e.next = button(GlyphChevronDown, "Next place", "F3 or Enter", idEditorNext)
}

// findCommand handles what the user does with the search, and reports whether it was that.
func (e *TextEditor) findCommand(id, code uint16) bool {
	switch {
	case id == idEditorFind && code == win32.EN_CHANGE:
		e.view.find = win32.UnitText(e.find)
		e.view.changed()
		e.showCount()
	case id == idEditorClear && code == win32.BN_CLICKED:
		win32.SetFocus(e.find)
		win32.SetText(e.find, "")
	case id == idEditorBack && code == win32.BN_CLICKED:
		e.Search(true)
	case id == idEditorNext && code == win32.BN_CLICKED:
		e.Search(false)
	default:
		return id == idEditorFind
	}
	return true
}

// Search selects the next place of the text in the field Find, or the one before.
func (e *TextEditor) Search(back bool) {
	e.view.read()
	if len(e.view.hits) == 0 {
		return
	}
	from, to := win32.TextRange(e.field)
	hit := e.view.hits[nextPlace(e.view.hits, place{from, to}, back)]
	win32.SelectRange(e.field, hit.from, hit.to)
	e.showCount()
}

// showCount says how many places there are and which one is selected, and enables the buttons that can be used.
func (e *TextEditor) showCount() {
	e.view.read()
	text, hits := "", e.view.hits
	from, to := win32.TextRange(e.field)
	switch n := slices.Index(hits, place{from, to}); {
	case e.view.find == "":
	case len(hits) == 0:
		text = findNothing
	case n >= 0:
		text = fmt.Sprintf(findPlace, n+1, len(hits))
	default:
		text = fmt.Sprintf(findPlaces, len(hits))
	}
	if win32.Text(e.count) != text {
		win32.SetText(e.count, text)
		win32.SetAccessibleDescription(e.find, text)
	}
	for h, on := range map[win32.HWND]bool{e.clear: e.view.find != "", e.back: len(hits) > 0, e.next: len(hits) > 0} {
		if win32.IsEnabled(h) == on {
			continue
		}
		if !on && win32.Focus() == h { // a disabled button would keep the keys
			win32.SetFocus(e.find)
		}
		win32.Enable(h, on)
	}
}

// placeFind places the explanation and the search between left and right, and returns their height: beside each
// other, or below each other in a narrow window.
func (e *TextEditor) placeFind(left, right int32) int32 {
	s, f := e.t.Scale, e.t.Fonts
	gap, edge, height := s.Px(editorGap), s.Px(editorEdge), s.Px(EditHeight-2)
	countWidth, countHeight := f.Measure(findRoom, TextSmall)
	others := countWidth + gap + 3*(height+edge) // all but the field
	find := max(min(s.Px(editorFindWidth), right-left-others), s.Px(editorFindMin))
	explanation := win32.Text(e.above)
	width := right - left - others - find - 2*gap
	beside := explanation == "" || width >= s.Px(editorAboveMin)
	if !beside {
		width = right - left
	}
	width = max(width, 0)
	above := int32(0)
	if explanation != "" {
		above = f.MeasureWrapped(explanation, TextBody, max(width, s.Px(40)))
	}
	row, top := max(s.Px(EditHeight), above), edge
	if !beside {
		row, top = above+gap+s.Px(EditHeight), edge+above+gap
	}
	win32.SetWindowPos(e.above, win32.Rect{Left: left, Top: edge, Right: left + width, Bottom: edge + above})
	if beside {
		top += (row - height) / 2
	}
	x := right
	for _, h := range []win32.HWND{e.next, e.back, e.clear} {
		win32.SetWindowPos(h, win32.Rect{Left: x - height, Top: top, Right: x, Bottom: top + height})
		x -= height + edge
	}
	win32.SetWindowPos(e.find, win32.Rect{Left: x - find, Top: top, Right: x, Bottom: top + height})
	x -= find + gap
	top += (height - countHeight) / 2
	win32.SetWindowPos(e.count, win32.Rect{Left: x - countWidth, Top: top, Right: x, Bottom: top + countHeight})
	return row
}
