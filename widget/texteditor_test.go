//go:build windows

package widget

import (
	"strings"
	"testing"
	"unsafe"

	"github.com/phsc84/safekit/win32"
)

func testEditor(t *testing.T) *TextEditor {
	t.Helper()
	if err := win32.LoadRichEdit(); err != nil {
		t.Fatal(err)
	}
	th, host := testTheme(t)
	e, err := NewTextEditor(th, host, EditorOptions{Name: "Settings", Above: "Lines that begin with # are comments.", Limit: 512 << 10, Back: Light.Surface, Syntax: SyntaxYAML})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// What the field shows and gives back, with the control itself.
func TestTextEditorKeepsText(t *testing.T) {
	e := testEditor(t)
	long := strings.Repeat("- \"Müller 😀 a line that is longer than the field is wide, so that it would wrap if it could\"\r\n", 3000)
	for _, text := range []string{"", "a", "a\nb", "a\n\n", "a\r\nb\r\n", "{\\rtf1 x}\n", "\ufeffä: 😀\n", "a\tb\u2028c\u00a0d\n", long} {
		if e.SetText(text); e.Text() != text || e.Changed() {
			t.Errorf("%.40q came back as %.40q", text, e.Text())
		}
	}
	e.SetText("a\r\nb\r\n")
	win32.SelectRange(e.Field(), 0, 1)
	win32.ReplaceSelection(e.Field(), "x")
	if !e.Changed() || e.Text() != "x\r\nb\r\n" {
		t.Errorf("changed: %q", e.Text())
	}
}

// Every character is either kept by the control or known to be changed by it; a text that has some of them all
// is only changed where the user has changed it.
func TestTextEditorKeepsEveryCharacter(t *testing.T) {
	e := testEditor(t)
	var b strings.Builder
	n := 0
	check := func() {
		text := b.String()
		e.SetText(text)
		if got := e.shown(); got != e.src.shown {
			t.Errorf("the control changes something from %+.60q", text)
		}
		win32.SelectRange(e.Field(), 0, 1)
		win32.ReplaceSelection(e.Field(), "x")
		if got := e.Text(); got != "x"+text[1:] {
			t.Errorf("after a change in the first line, another one differs in %+.60q", text)
		}
		b.Reset()
	}
	for r := rune(0); r <= 0xFFFF; r++ {
		if r == '\n' || r >= 0xD800 && r < 0xE000 {
			continue
		}
		b.WriteString("a" + string(r) + "b\n")
		if n++; n%2048 == 0 {
			check()
		}
	}
	for r := rune(0x10000); r <= 0x10FFFF; r += 0xFFF1 { // some of each plane, and its end
		b.WriteString("a" + string(r) + string(r|0xFFFF) + "b\n")
	}
	check()
}

func TestTextEditorTab(t *testing.T) {
	e := testEditor(t)
	const text = "one\ntwo\nthree\nTwo\n"
	e.SetText(text)
	e.tab()
	if got := e.Text(); got != "  "+text {
		t.Errorf("Tab: %q", got)
	}
	win32.SelectRange(e.Field(), 3, 10) // from the first line to the start of the third
	e.tab()
	if got := e.Text(); got != "    one\n  two\nthree\nTwo\n" {
		t.Errorf("Tab with a selection: %q", got)
	}
	const undo = 0x0304 // WM_UNDO
	win32.SendMessage(e.Field(), undo, 0, 0)
	win32.SendMessage(e.Field(), undo, 0, 0)
	if e.Changed() {
		t.Errorf("two steps back: %q", e.Text())
	}
	win32.SelectRange(e.Field(), 1, 6) // into the second line
	e.tab()
	if got := e.Text(); got != "  one\n  two\nthree\nTwo\n" {
		t.Errorf("Tab with a part of the second line: %q", got)
	}
	e.SetReadOnly(true)
	e.tab()
	if got := e.Text(); got != "  one\n  two\nthree\nTwo\n" {
		t.Errorf("Tab while it is read only: %q", got)
	}
}

// A paste or an input method can leave half of a character. It counts as one, or Tab would replace other text than
// what is selected.
func TestTextEditorWithHalfACharacter(t *testing.T) {
	e := testEditor(t)
	e.SetText("x: \na: 1\nb: 2\nc: 3\n")
	win32.SelectRange(e.Field(), 3, 3)
	half := []uint16{0xD83D, 0}
	win32.SendMessage(e.Field(), win32.EM_REPLACESEL, 1, uintptr(unsafe.Pointer(&half[0])))
	win32.SelectRange(e.Field(), 5, 14)
	e.tab()
	if got := e.Text(); got != "x: \uFFFD\n  a: 1\n  b: 2\nc: 3\n" {
		t.Errorf("Tab: %q", got)
	}
	win32.SetText(e.Find(), "c: 3")
	e.Search(false)
	if from, to := win32.TextRange(e.Field()); from != 19 || to != 23 {
		t.Errorf("found at %d to %d", from, to)
	}
}

func TestTextEditorFinds(t *testing.T) {
	e := shownEditor(t, "one\ntwo\nthree\nTwo\n") // a hidden button takes no clicks
	enabled := func(clear, step bool) {
		t.Helper()
		if a, b, c := win32.IsEnabled(e.clear), win32.IsEnabled(e.back), win32.IsEnabled(e.next); a != clear || b != step || c != step {
			t.Errorf("find %q: buttons enabled %t %t %t", win32.Text(e.find), a, b, c)
		}
	}
	enabled(false, false)
	win32.SetText(e.Find(), "TWO")
	if got := win32.Text(e.count); got != "2 found" {
		t.Errorf("count before a search: %q", got)
	}
	enabled(true, true)
	for i, c := range []struct {
		back  bool
		want  int
		count string
	}{{false, 4, "1 of 2"}, {false, 14, "2 of 2"}, {false, 4, "1 of 2"}, {true, 14, "2 of 2"}} { // at the end it goes on from the start
		if i%2 == 0 {
			e.Search(c.back)
		} else if c.back {
			win32.SendMessage(e.back, win32.BM_CLICK, 0, 0)
		} else {
			win32.SendMessage(e.next, win32.BM_CLICK, 0, 0)
		}
		if from, to := win32.TextRange(e.Field()); from != c.want || to != c.want+3 {
			t.Errorf("search %d: found %d–%d, want %d", i, from, to, c.want)
		}
		if got := win32.Text(e.count); got != c.count {
			t.Errorf("search %d: count %q, want %q", i, got, c.count)
		}
	}
	if got := win32.Text(e.pos); got != "Line 4, column 4" {
		t.Errorf("position %q", got)
	}
	win32.SelectRange(e.Field(), 0, 0) // no place is selected
	if got := win32.Text(e.count); got != "2 found" {
		t.Errorf("count at another place: %q", got)
	}
	win32.ReplaceSelection(e.Field(), "two ")
	if got := win32.Text(e.count); got != "3 found" {
		t.Errorf("count after typing: %q", got)
	}
	e.SetText("one\ntwo\nthree\nTwo\n")
	win32.SetText(e.Find(), "nowhere")
	enabled(true, false)
	if e.Search(false); win32.Text(e.count) != "Not found" {
		t.Errorf("count of what is not there: %q", win32.Text(e.count))
	}
	win32.SendMessage(e.clear, win32.BM_CLICK, 0, 0)
	if win32.Text(e.find) != "" || win32.Text(e.count) != "" {
		t.Errorf("cleared: %q, %q", win32.Text(e.find), win32.Text(e.count))
	}
	enabled(false, false)
	e.GoTo(3)
	if from, to := win32.TextRange(e.Field()); from != 8 || to != 13 {
		t.Errorf("line 3: %d–%d", from, to)
	}
}

func TestTextEditorKeys(t *testing.T) {
	e := testEditor(t)
	e.SetText("one\n")
	win32.ShowWindow(win32.TopWindow(e.HWND()), win32.SW_SHOWNORMAL)
	win32.SetFocus(e.Field())
	if !e.Key(win32.VK_TAB) || e.Text() != "  one\n" {
		t.Errorf("Tab: %q", e.Text())
	}
	if e.Key('X') || e.Key(win32.VK_ESCAPE) || e.Key(win32.VK_RETURN) {
		t.Error("takes a key that belongs to the window")
	}
	win32.SetFocus(e.Find())
	win32.SetText(e.Find(), "one")
	if !e.Key(win32.VK_RETURN) {
		t.Error("Enter does not find")
	}
	if from, to := win32.TextRange(e.Field()); from != 2 || to != 5 {
		t.Errorf("Enter found %d–%d", from, to)
	}
	if e.Key(win32.VK_TAB) {
		t.Error("Tab does not leave the field Find")
	}
	if !e.Key(win32.VK_ESCAPE) || win32.Focus() != e.Field() || win32.Text(e.Find()) != "" {
		t.Error("Esc does not clear the search and go back to the text")
	}
	// A button that has the focus and is disabled gives it away.
	win32.SetText(e.Find(), "one")
	win32.SetFocus(e.next)
	e.SetText("two\n")
	if win32.Focus() != e.Find() {
		t.Error("a disabled button keeps the focus")
	}
}

func TestTextEditorPlaces(t *testing.T) {
	e := testEditor(t)
	for _, width := range []int32{900, 560, 320} {
		e.Place(win32.Rect{Right: width, Bottom: 400}, 20)
		area := win32.WindowRect(e.HWND())
		last := area.Top
		for _, h := range []win32.HWND{e.above, e.view.hwnd, e.pos} {
			r := win32.WindowRect(h)
			if r.Top < last || r.Bottom > area.Bottom || r.Left != area.Left+20 || r.Right > area.Right-20 {
				t.Errorf("width %d: %s at %v in %v", width, win32.Class(h), r, area)
			}
			last = r.Bottom
		}
		if n, f := win32.WindowRect(e.view.hwnd), win32.WindowRect(e.field); f.Left != n.Right || f.Top != n.Top || f.Bottom != n.Bottom || f.Right != area.Right-20 {
			t.Errorf("width %d: the text at %v beside its numbers at %v", width, f, n)
		}
		a, x := win32.WindowRect(e.above), area.Left+20
		if (width == 900) != (a.Bottom > win32.WindowRect(e.find).Top) {
			t.Errorf("width %d: the explanation at %v, Find at %v", width, a, win32.WindowRect(e.find))
		}
		if width == 900 {
			x = a.Right
		}
		for _, h := range []win32.HWND{e.count, e.find, e.clear, e.back, e.next} {
			r := win32.WindowRect(h)
			if r.Left < x || r.Right <= r.Left || r.Bottom > win32.WindowRect(e.field).Top {
				t.Errorf("width %d: %s at %v, expected behind %d", width, win32.Class(h), r, x)
			}
			x = r.Right
		}
		if x != area.Right-20 {
			t.Errorf("width %d: the buttons end at %d in %v", width, x, area)
		}
		if need := e.t.Fonts.MeasureWrapped(win32.Text(e.above), TextBody, win32.ClientRect(e.above).Width()); need > win32.ClientRect(e.above).Height() {
			t.Errorf("width %d: the explanation is cut off", width)
		}
	}
	e.Recolor(Light.SurfaceAlt)
	e.Restyle()
	expect(t, "background", render(t, e.HWND(), 300, 200)(2, 2), Light.SurfaceAlt)
	e.Show(false)
	if win32.Style(e.HWND())&win32.WS_VISIBLE != 0 {
		t.Error("still shown")
	}
	e.Destroy()
	if win32.IsWindow(e.HWND()) {
		t.Error("still there")
	}
}

// The control cuts off what has no room, without a word; the editor says it until there is room again.
func TestTextEditorSaysThatItIsFull(t *testing.T) {
	if err := win32.LoadRichEdit(); err != nil {
		t.Fatal(err)
	}
	th, host := testTheme(t)
	e := must[*TextEditor](t)(NewTextEditor(th, host, EditorOptions{Limit: 6, Back: Light.Surface}))
	press := func(key uintptr, text, state string) {
		t.Helper()
		msg := uint32(win32.WM_CHAR)
		if key == '\b' {
			msg = win32.WM_KEYDOWN
		}
		win32.SendMessage(e.Field(), msg, key, 0)
		if e.Text() != text || win32.Text(e.state) != state {
			t.Errorf("after %q: the text is %q, and the editor says %q", rune(key), e.Text(), win32.Text(e.state))
		}
	}
	e.SetText("abcde")
	win32.SelectRange(e.Field(), 5, 5)
	press('f', "abcdef", editorUnsaved)
	press('g', "abcdef", editorFull)
	press('\b', "abcde", editorFull)
	press('\b', "abcd", editorFull)
	press('\b', "abc", editorUnsaved)
	press('d', "abcd", editorUnsaved)
	win32.ReplaceSelection(e.Field(), "ef")
	press('g', "abcdef", editorFull)
	if e.SetText("abc"); win32.Text(e.state) != "" {
		t.Errorf("another text: the editor says %q", win32.Text(e.state))
	}
}
