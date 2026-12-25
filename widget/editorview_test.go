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
		if got := Color(e.view.doc.Color(at)); got != want {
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
	quick := func(what string, do func()) {
		t.Helper()
		start := time.Now()
		for range 10 {
			do()
			settle()
		}
		each := time.Since(start) / 10
		t.Logf("%s: %v", what, each)
		if each > 250*time.Millisecond { // far above what it takes, for a slow runner
			t.Errorf("%s takes %v", what, each)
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
