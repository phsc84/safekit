package widget

import (
	"strings"
	"testing"
	"unicode/utf16"
)

func TestEditorText(t *testing.T) {
	// field is what a control returns for the text: \r\n everywhere.
	field := func(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") }
	for _, orig := range []string{"", "a", "a\n", "a\nb", "a\r\nb\r\n", "a\r\nb\nc\r\n", "\ufeffa\nÄpfel 😀\n", "a\rb", "\n\n"} {
		e := newEditorText(orig)
		if got := e.back(field(e.shown)); got != orig {
			t.Errorf("unchanged %q came back as %q", orig, got)
		}
	}
	for _, c := range []struct{ orig, edited, want string }{
		{"a\nb\n", "a\nc\n", "a\nc\n"},
		{"a\nb\n", "a\nc", "a\nc\n"}, // the last line end stays
		{"a\nb", "a\nc", "a\nc"},     // as does a missing one
		{"a\r\nb\r\n", "x\nb", "x\r\nb\r\n"},
		{"\ufeffa\n", "b\n", "b\n"}, // no BOM
		{"a\n", "", ""},
		{"a\rb\r", "a\nc", "a\rc\r"},                      // \r is the line end if there is no other
		{"a\r\nb\nc\r\n", "x\nb\nc\n", "x\r\nb\r\nc\r\n"}, // the kind most lines have
	} {
		if got := newEditorText(c.orig).back(field(c.edited)); got != c.want {
			t.Errorf("%q edited to %q: %q, want %q", c.orig, c.edited, got, c.want)
		}
	}
}

// What the control cannot hold comes back as it was, whatever is typed around it and also after saving.
func TestEditorTextHidesWhatTheControlChanges(t *testing.T) {
	const odd = "\x00|\a|\v|\u2028|\u2029|\ufdd0|\ufdef|\ufff9|\ufffc|\ufffd|\xff|\xfe\n\U0010fffd\U0010fffc\rz\u2028\n"
	e := newEditorText(odd)
	if strings.ContainsFunc(e.shown, changes) {
		t.Fatalf("the control gets %+q", e.shown)
	}
	if got := e.back(e.shown); got != odd {
		t.Errorf("unchanged: %+q", got)
	}
	edited := "x" + strings.Replace(e.shown, "|", "+", 3) + "y\n"
	want := "x" + strings.Replace(odd, "|", "+", 3) + "y\n"
	if got := e.back(edited); got != want {
		t.Errorf("edited: %+q, want %+q", got, want)
	}
	e = e.savedAs(want, edited)
	if got := e.back(edited); got != want {
		t.Errorf("saved: %+q", got)
	}
	if got := e.back(edited + "z\n"); got != want+"z\n" {
		t.Errorf("edited after saving: %+q", got)
	}
	if e = newEditorText("\U0010fffd\n"); e.hidden != nil || e.back("\U0010fffda\n") != "\U0010fffda\n" {
		t.Error("a text without such characters has stand-ins")
	}
}

func TestEditorPositions(t *testing.T) {
	const text = "äb\n😀c\n\nlast"
	for line, want := range map[int][2]int{1: {0, 2}, 2: {3, 6}, 3: {7, 7}, 4: {8, 12}, 9: {12, 12}} {
		if from, to := lineRange(text, line); from != want[0] || to != want[1] {
			t.Errorf("line %d: %d–%d, want %v", line, from, to, want)
		}
	}
	for pos, want := range map[int][2]int{0: {1, 1}, 2: {1, 3}, 3: {2, 1}, 7: {3, 1}, 12: {4, 5}, 99: {4, 5}} {
		if l, c := lineColumn(text, pos); l != want[0] || c != want[1] {
			t.Errorf("position %d: line %d, column %d, want %v", pos, l, c, want)
		}
	}
	if got := indentLines("a\r\n\r\n  b"); got != "  a\n\n    b" {
		t.Errorf("indent: %q", got)
	}
}

func TestUnits(t *testing.T) {
	const text = "a😀b\nc"
	if units(text) != 6 || unitsOf(text, 1, 4) != "😀b" || unitsOf(text, 5, 99) != "c" || unitsOf(text, 9, 99) != "" {
		t.Errorf("%d %q %q", units(text), unitsOf(text, 1, 4), unitsOf(text, 5, 99))
	}
}

func TestLineColumnCountsAsWindows(t *testing.T) {
	text := "a😀b\nüx\n\xff\n" // the smiley is two units, a byte that is no UTF-8 is one
	line, col := 1, 1
	for pos, u := range utf16.Encode([]rune(text)) {
		if l, c := lineColumn(text, pos); l != line || c != col {
			t.Errorf("position %d: line %d, column %d, want %d, %d", pos, l, c, line, col)
		}
		if col++; u == '\n' {
			line, col = line+1, 1
		}
	}
	if l, c := lineColumn(text, units(text)+5); l != line || c != col {
		t.Errorf("behind the end: line %d, column %d", l, c)
	}
}
