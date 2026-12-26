//go:build windows

package widget

import (
	"strings"
	"testing"
	"time"

	"github.com/phsc84/safekit/guitest"
	"github.com/phsc84/safekit/win32"
)

// All places are highlighted until the search is cleared, whatever is selected or typed.
func TestTextEditorHighlights(t *testing.T) {
	text := "a: \"one two\" # two\n" + numbered(300) + "two\n"
	e := shownEditor(t, text)
	want := func(when string, at int, found bool, color Color) {
		t.Helper()
		settle()
		fore, back := e.view.doc.Color(at)
		if (back == uint32(Light.Found)) != found || !found && back != win32.NoColor || Color(fore) != color {
			t.Errorf("%s, character %d: color %06x on %06x", when, at, fore, back)
		}
	}
	win32.SetText(e.Find(), "TWO")
	for i := range 2 {
		want("typed", 7, false, Light.String)
		want("typed", 8, true, Light.FoundText)
		want("typed", 10, true, Light.FoundText)
		want("typed", 11, false, Light.String)
		want("typed", 13, false, Light.Comment)
		want("typed", 15, true, Light.FoundText)
		if i == 0 {
			e.Search(false)
			win32.SelectRange(e.Field(), 0, 0) // a click into the text
		}
	}
	guitest.Shot(t, win32.TopWindow(e.HWND()), "editor-find")
	last := strings.LastIndex(text, "two")
	e.Search(true)
	want("far below", last, true, Light.FoundText)
	win32.SelectRange(e.Field(), 0, 0)
	win32.SendMessage(e.Field(), win32.WM_CHAR, 'x', 0)
	want("typed before it", 8, false, Light.String)
	want("typed before it", 9, true, Light.FoundText)
	const undo, canUndo = 0x0304, 0x00C6
	win32.SendMessage(e.Field(), undo, 0, 0)
	if settle(); e.Changed() || win32.SendMessage(e.Field(), canUndo, 0, 0) != 0 {
		t.Error("the highlights are a change or a step of undo")
	}
	win32.SendMessage(e.clear, win32.BM_CLICK, 0, 0)
	want("cleared", 8, false, Light.String)
	want("cleared", 15, false, Light.Comment)
	win32.SelectRange(e.Field(), last, last)
	want("cleared, far below", last, false, Light.Text)
}

func TestTextEditorHighlightsQuickly(t *testing.T) {
	e := shownEditor(t, strings.Repeat("key: \"eeeeeeeeeeeeeeeeeeee\" # e e e\n", 14000)) // 500 KB
	for _, what := range []string{"e", "ee"} {
		start := time.Now()
		win32.SetText(e.Find(), what)
		settle()
		typed := time.Since(start)
		start = time.Now()
		e.Search(false)
		settle()
		next := time.Since(start)
		t.Logf("%q: %v to type, %v to the next", what, typed, next)
		if typed > 2*time.Second || next > 2*time.Second {
			t.Errorf("%q: %v to type, %v to the next", what, typed, next)
		}
	}
}
