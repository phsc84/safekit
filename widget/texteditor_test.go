//go:build windows

package widget

import (
	"strings"
	"testing"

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

func TestTextEditorFinds(t *testing.T) {
	e := testEditor(t)
	e.SetText("one\ntwo\nthree\nTwo\n")
	missing := ""
	e.OnNotFound = func(what string) { missing = what }
	win32.SetText(e.Find(), "TWO")
	for i, c := range []struct {
		back  bool
		want  int
		count string
	}{{false, 4, "1 of 2"}, {false, 14, "2 of 2"}, {false, 4, "1 of 2"}, {true, 14, "2 of 2"}} { // at the end it goes on from the start
		e.Search(c.back)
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
	win32.SelectRange(e.Field(), 0, 0) // the count is only about what was found
	if got := win32.Text(e.count); got != "" {
		t.Errorf("count at another place: %q", got)
	}
	e.Search(false)
	win32.SetText(e.Find(), "")
	if got := win32.Text(e.count); got != "" {
		t.Errorf("count of another text: %q", got)
	}
	if e.Search(false); missing != "" {
		t.Errorf("nothing to find: told %q", missing)
	}
	win32.SetText(e.Find(), "nowhere")
	if e.Search(false); missing != "nowhere" {
		t.Errorf("not found: told %q", missing)
	}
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
	if !e.Key(win32.VK_ESCAPE) || win32.Focus() != e.Field() {
		t.Error("Esc does not go back to the text")
	}
}

func TestTextEditorPlaces(t *testing.T) {
	e := testEditor(t)
	for _, width := range []int32{700, 320} {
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
		if a, c, f := win32.WindowRect(e.above), win32.WindowRect(e.count), win32.WindowRect(e.find); a.Right > c.Left || c.Right > f.Left {
			t.Errorf("width %d: %v, %v, %v lie over each other", width, a, c, f)
		}
		if need := e.t.Fonts.MeasureWrapped(win32.Text(e.above), TextBody, win32.ClientRect(e.above).Width()); need > win32.ClientRect(e.above).Height() {
			t.Errorf("width %d: the explanation is cut off", width)
		}
		if a, f := win32.WindowRect(e.above), win32.WindowRect(e.find); a.Right > f.Left || f.Right != area.Right-20 {
			t.Errorf("width %d: Find at %v beside %v", width, f, a)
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
