//go:build windows

package widget

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/phsc84/safekit/guitest"
	"github.com/phsc84/safekit/win32"

	"golang.org/x/sys/windows"
)

var procPeekMessage = windows.NewLazySystemDLL("user32.dll").NewProc("PeekMessageW")

// settle handles the messages that are waiting, also those to paint, and reports whether they came to an end.
func settle() bool {
	var m win32.Msg
	for range 2000 {
		if r, _, _ := procPeekMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 1); r == 0 {
			return true
		}
		win32.TranslateAndDispatch(&m)
	}
	return false
}

// shownEditor is an editor on a window that is shown, so it paints.
func shownEditor(t *testing.T, text string) *TextEditor {
	t.Helper()
	e := testEditor(t)
	top := win32.TopWindow(e.HWND())
	win32.SetWindowPos(top, win32.Rect{Left: 40, Top: 40, Right: 740, Bottom: 440})
	e.Place(win32.Rect{Right: 700, Bottom: 400}, 10)
	e.SetText(text)
	win32.ShowWindow(top, win32.SW_SHOWNOACTIVATE)
	if !settle() {
		t.Fatal("the editor paints without an end")
	}
	return e
}

func numbered(lines int) string {
	var b strings.Builder
	for i := range lines {
		fmt.Fprintf(&b, "key%d: \"text\" # comment\n", i+1)
	}
	return b.String()
}

func TestTextEditorColors(t *testing.T) {
	text := "a: 1 # c\nb: \"s\"\n" + numbered(300)
	e := shownEditor(t, text)
	expect := func(what string, at int, want Color) {
		t.Helper()
		if got, _ := e.view.doc.Color(at); Color(got) != want {
			t.Errorf("%s: color %06x, want %06x", what, got, want)
		}
	}
	expect("key", 0, Light.Key)
	expect("colon", 1, Light.Text)
	expect("number", 3, Light.Literal)
	expect("comment", 5, Light.Comment)
	expect("string", 12, Light.String)
	guitest.Shot(t, win32.TopWindow(e.HWND()), "editor")

	const undo, canUndo = 0x0304, 0x00C6
	if e.Changed() || win32.SendMessage(e.Field(), canUndo, 0, 0) != 0 {
		t.Error("the colors count as a change")
	}
	win32.SelectRange(e.Field(), 3, 4)
	for _, c := range "tru" {
		win32.SendMessage(e.Field(), win32.WM_CHAR, uintptr(c), 0)
		settle()
	}
	expect("a text", 3, Light.Text)
	win32.SendMessage(e.Field(), win32.WM_CHAR, 'e', 0)
	settle()
	expect("a constant", 3, Light.Literal)
	expect("comment that has moved", 9, Light.Comment)
	win32.SendMessage(e.Field(), undo, 0, 0)
	settle()
	if e.Changed() {
		t.Errorf("one step back: %.20q", e.Text())
	}
	expect("number again", 3, Light.Literal)

	at := strings.Index(text, "key300")
	win32.SelectRange(e.Field(), at, at)
	settle()
	expect("key far below", at, Light.Key)
	e.t.Palette.Key = Light.Error
	e.Recolor(Light.Surface)
	settle()
	expect("key after the colors of Windows changed", at, Light.Error)
	if win32.Text(e.Field()); e.Changed() {
		t.Error("the text has changed")
	}
}

func TestTextEditorNumbers(t *testing.T) {
	e := shownEditor(t, numbered(1200))
	first := func() (line int) {
		n, _ := slices.BinarySearch(e.view.starts, e.view.drawn[0].Start)
		return n + 1
	}
	if e.view.digits != 4 || first() != 1 || len(e.view.starts) != 1201 {
		t.Errorf("%d digits, first line %d of %d", e.view.digits, first(), len(e.view.starts))
	}
	if n, f := win32.ClientRect(e.view.hwnd), win32.WindowRect(e.Field()); n.Right != e.view.width() || f.Left != win32.WindowRect(e.view.hwnd).Right {
		t.Error("the text is not beside its numbers")
	}
	e.GoTo(700)
	settle()
	if n := first(); n > 700 || n+len(e.view.drawn) <= 700 {
		t.Errorf("line 700 is selected, the numbers start with %d", n)
	}
	guitest.Shot(t, win32.TopWindow(e.HWND()), "editor-700")
	px := render(t, e.view.hwnd, e.view.width(), 200)
	if !anyPixel(px, e.view.width(), 200, Light.TextSecondary) {
		t.Error("no numbers are drawn")
	}
	e.SetText("a\n")
	settle()
	if e.view.digits != numbersDigits || first() != 1 || len(e.view.drawn) != 2 {
		t.Errorf("a short text: %d digits, first line %d, %d lines", e.view.digits, first(), len(e.view.drawn))
	}
}

// The text moves with the notch of the wheel, not after it, and not beyond its end.
func TestTextEditorScrollsAtOnce(t *testing.T) {
	const lines = 300
	e := shownEditor(t, strings.TrimSuffix(numbered(lines), "\n"))
	per := win32.WheelLines()
	if per <= 0 {
		t.Skip("the wheel scrolls by pages")
	}
	first := func() int { return int(win32.SendMessage(e.Field(), win32.EM_GETFIRSTVISIBLELINE, 0, 0)) }
	turn := func(h win32.HWND, delta int16) {
		win32.SendMessage(h, win32.WM_MOUSEWHEEL, uintptr(uint16(delta))<<16, 0)
	}
	for range 3 {
		turn(e.Field(), -win32.WHEEL_DELTA)
	}
	if got := first(); got != 3*per {
		t.Errorf("three notches: line %d, want %d", got, 3*per)
	}
	for end := time.Now().Add(400 * time.Millisecond); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		settle()
	}
	if got := first(); got != 3*per {
		t.Errorf("it went on to line %d", got)
	}
	turn(e.view.hwnd, win32.WHEEL_DELTA) // over the numbers
	if got := first(); got != 2*per {
		t.Errorf("a notch back: line %d, want %d", got, 2*per)
	}
	for range 20 { // a fast wheel: what waits is one movement
		if err := win32.PostMessage(e.Field(), win32.WM_MOUSEWHEEL, uintptr(uint16(0x10000-win32.WHEEL_DELTA))<<16, 0); err != nil {
			t.Fatal(err)
		}
	}
	turn(e.Field(), -win32.WHEEL_DELTA)
	if got := first(); got != 23*per {
		t.Errorf("21 notches more: line %d, want %d", got, 23*per)
	}
	for range 4 {
		e.GoTo(lines - 5)
		turn(e.Field(), -win32.WHEEL_DELTA)
	}
	for range 10 {
		turn(e.Field(), -win32.WHEEL_DELTA)
	}
	settle()
	seen, _ := win32.VisibleLines(e.Field())
	if last := first() + len(seen); last != lines {
		t.Errorf("the last line in view is %d, want %d", last, lines)
	}
	if height := win32.ClientRect(e.Field()).Height(); seen[len(seen)-1].Top < height-40 {
		t.Errorf("space behind the last line: it is at %d of %d", seen[len(seen)-1].Top, height)
	}
	guitest.Shot(t, win32.TopWindow(e.HWND()), "editor-end")
	turn(e.Field(), 200*win32.WHEEL_DELTA)
	if first() != 0 {
		t.Errorf("at the top: line %d", first())
	}
	e.SetText("a\nb")
	turn(e.Field(), -win32.WHEEL_DELTA)
	if first() != 0 {
		t.Error("a text that fits scrolls")
	}
}

// With the longest text, a key and a notch of the wheel stay quick.
func TestTextEditorIsQuick(t *testing.T) {
	text := numbered(18000) // about 500,000 characters
	e := shownEditor(t, text)
	limit := 250 * time.Millisecond // far above what it takes, for a slow runner
	if raceDetector {
		limit = time.Second
	}
	quick := func(what string, do func()) {
		t.Helper()
		// The fastest of ten: other test programs that run at the same time
		// slow down some of them, slow code slows down all.
		var took []time.Duration
		for range 10 {
			start := time.Now()
			do()
			settle()
			took = append(took, time.Since(start))
		}
		t.Logf("%s: %v", what, took)
		if fastest := slices.Min(took); fastest > limit {
			t.Errorf("%s takes %v", what, fastest)
		}
	}
	notch := -win32.WHEEL_DELTA
	quick("a notch", func() { win32.SendMessage(e.Field(), win32.WM_MOUSEWHEEL, uintptr(uint16(notch))<<16, 0) })
	quick("a key", func() { win32.SendMessage(e.Field(), win32.WM_CHAR, 'x', 0) })
	if !strings.HasPrefix(e.Text(), "xxxxxxxxxx") {
		t.Error("the keys did not reach the text")
	}
	win32.SetText(e.Find(), "key")
	quick("a search", func() { e.Search(false) })
}

func TestTextEditorPositionIsTheCaret(t *testing.T) {
	e := shownEditor(t, "one\ntwo\n")
	win32.SetFocus(e.Field())
	win32.SelectRange(e.Field(), 6, 6)
	holding(win32.VK_SHIFT, func() {
		win32.SendMessage(e.Field(), win32.WM_KEYDOWN, win32.VK_UP, 0)
	})
	if from, to := win32.TextRange(e.Field()); from != 2 || to != 6 {
		t.Fatalf("selected %d–%d", from, to)
	}
	if got := win32.Text(e.pos); got != "Line 1, column 3" {
		t.Errorf("selected upwards: %q", got)
	}
}

func TestWheel(t *testing.T) {
	var w wheel
	for i, c := range []struct{ delta, per, want int }{{120, 3, 3}, {-120, 3, -3}, {-240, 3, -6}, {30, 3, 0}, {30, 3, 1}, {-30, 3, 0}, {-30, 3, -1}, {120, 0, 0}} {
		if got := w.lines(c.delta, c.per); got != c.want {
			t.Errorf("turn %d by %d: %d lines, want %d", i, c.delta, got, c.want)
		}
	}
}

// A text that ends with a line end has an empty last line, with a place and a number of its own.
func TestTextEditorEmptyLastLine(t *testing.T) {
	for _, text := range []string{"a\n", "a\n\n", numbered(12), numbered(300)} {
		e := shownEditor(t, text)
		for range 3 {
			e.GoTo(len(e.view.starts) - 10)
			win32.ScrollLines(e.Field(), 100)
		}
		settle()
		lines, _ := win32.VisibleLines(e.Field())
		n := len(lines)
		if lines[n-1].Start != len(text) {
			t.Fatalf("%.12q: the end is not in view", text)
		}
		height := int32(14)
		if n > 2 {
			height = lines[1].Top - lines[0].Top
		}
		if got := lines[n-1].Top - lines[n-2].Top; got != height {
			t.Errorf("%.12q: the last line is %d px below the one before, want %d", text, got, height)
		}
		if bottom := win32.ClientRect(e.Field()).Height(); lines[n-1].Top+height > bottom+1 {
			t.Errorf("%.12q: the last line is cut off: %d + %d of %d", text, lines[n-1].Top, height, bottom)
		}
		guitest.Shot(t, win32.TopWindow(e.HWND()), fmt.Sprintf("editor-last-%d", len(e.view.starts)))
	}
}

func TestTextEditorShowsChanges(t *testing.T) {
	e := shownEditor(t, "one\r\ntwo\r\nthree\r\nfour\r\n")
	edits := 0
	e.OnEdit = func() { edits++ }
	mark := func(line int) Color { // the pixel beside the text, in the middle of the line
		settle()
		px := render(t, e.view.hwnd, e.view.width(), win32.ClientRect(e.view.hwnd).Height())
		top := win32.ClientToScreen(e.Field(), win32.Point{}).Y - win32.ClientToScreen(e.view.hwnd, win32.Point{}).Y
		e.Place(e.area, e.pad)
		settle()
		return px(e.view.width()-1, top+e.view.drawn[line].Top+7)
	}
	state := func(what string, unsaved bool) {
		t.Helper()
		if got := win32.Text(e.state) != ""; got != unsaved || e.Changed() != unsaved {
			t.Errorf("%s: says unsaved: %t, changed: %t", what, got, e.Changed())
		}
	}
	state("opened", false)
	if e.view.tip() != "" || edits != 0 {
		t.Errorf("without a change: tip %q, %d edits", e.view.tip(), edits)
	}
	win32.SelectRange(e.Field(), 4, 7)
	win32.ReplaceSelection(e.Field(), "zwei")
	state("changed", true)
	if edits != 1 || e.view.tip() == "" {
		t.Errorf("%d edits, tip %q", edits, e.view.tip())
	}
	if mark(0) != Light.SurfaceAlt || mark(1) != Light.Unsaved {
		t.Errorf("marks %06x and %06x", mark(0), mark(1))
	}
	guitest.Shot(t, win32.TopWindow(e.HWND()), "editor-unsaved")
	if edits != 1 {
		t.Errorf("the colors count as an edit: %d", edits)
	}
	text := e.Text()
	e.Saved(text)
	state("saved", false)
	if mark(1) != Light.Saved || text != "one\r\nzwei\r\nthree\r\nfour\r\n" || e.Text() != text {
		t.Errorf("saved: mark %06x, text %q", mark(1), e.Text())
	}
	const undo = 0x0304
	win32.SendMessage(e.Field(), undo, 0, 0) // back to what was opened, which is not what is saved
	state("undone", true)
	if mark(1) != Light.Unsaved {
		t.Errorf("undone: mark %06x", mark(1))
	}
	e.Saved(e.Text())
	if state("saved again", false); mark(1) != Light.SurfaceAlt {
		t.Errorf("as at first: mark %06x", mark(1))
	}
	win32.SelectRange(e.Field(), 4, 8)
	win32.ReplaceSelection(e.Field(), "") // the line is gone
	settle()
	if e.view.marks.gone[1] != markUnsaved {
		t.Errorf("a deleted line: %v", e.view.marks)
	}
	win32.SelectRange(e.Field(), 0, 0)
	win32.ReplaceSelection(e.Field(), "zero: 0\n")
	e.Saved(e.Text())
	win32.SelectRange(e.Field(), 14, 19)
	win32.ReplaceSelection(e.Field(), "4")
	settle()
	guitest.Shot(t, win32.TopWindow(e.HWND()), "editor-changes")
	if m := e.view.marks.lines; len(m) != 4 || m[0] != markSaved || m[2] != markUnsaved || m[3] != markNone {
		t.Errorf("marks %v", m)
	}
	above := win32.WindowRect(e.above).Height()
	e.SetAbove(strings.Repeat("A long explanation. ", 30))
	if win32.WindowRect(e.above).Height() <= above {
		t.Error("the longer explanation has no room")
	}
	e.SetText("new")
	if state("another text", false); e.view.tip() != "" {
		t.Error("another text has marks")
	}
}
