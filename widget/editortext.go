package widget

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"
)

// The text of a TextEditor: the field has its own line ends; what the user did not change comes
// back byte for byte. Positions are UTF-16 units with one unit per line end, as the rich edit counts.

// editorText is a text as it was given. held is what the control made of it, with \n: it takes
// some characters, e.g. U+2028, for line ends.
type editorText struct{ orig, held string }

func newEditorText(orig string) editorText {
	t := editorText{orig: orig}
	t.held = t.shown()
	return t
}

var lineEnds = strings.NewReplacer("\r\n", "\n", "\r", "\n")

// shown is the text with \n as line end and without a BOM.
func (t editorText) shown() string { return lineEnds.Replace(strings.TrimPrefix(t.orig, "\ufeff")) }

// back is the text to save: field is what the control holds.
func (t editorText) back(field string) string {
	field = lineEnds.Replace(field)
	shown := t.shown()
	if field == t.held {
		return t.orig
	}
	if strings.HasSuffix(shown, "\n") && field != "" && !strings.HasSuffix(field, "\n") {
		field += "\n"
	}
	if crlf := strings.Count(t.orig, "\r\n"); crlf > 0 && crlf*2 >= strings.Count(shown, "\n") {
		field = strings.ReplaceAll(field, "\n", "\r\n")
	}
	return field
}

// lineRange returns where line (from 1) of a text with \n begins and ends.
func lineRange(text string, line int) (from, to int) {
	for n, l := range strings.Split(text, "\n") {
		size := len(utf16.Encode([]rune(l)))
		if n+1 >= line {
			return from, from + size
		}
		from += size + 1
	}
	return from - 1, from - 1 // behind the end: the last line
}

// lineColumn returns the line and column (from 1) of a position.
func lineColumn(text string, pos int) (line, col int) {
	line, col = 1, 1
	for _, c := range text { // only up to pos: it is asked for with every key
		size := max(utf16.RuneLen(c), 1)
		if pos <= 0 {
			break
		}
		col += min(size, pos)
		if pos -= size; c == '\n' {
			line, col = line+1, 1
		}
	}
	return line, col
}

// place is a part of a text.
type place struct{ from, to int }

// findAll returns the places of what in a text, without regard to case. They do not overlap.
func findAll(text, what string) []place {
	if what == "" { // it is asked for with every key
		return nil
	}
	t, w := foldCase(text), foldCase(what)
	var all []place
	for i := 0; i+len(w) <= len(t); {
		if slices.Equal(t[i:i+len(w)], w) {
			all = append(all, place{i, i + len(w)})
			i += len(w)
		} else {
			i++
		}
	}
	return all
}

func foldCase(s string) []uint16 {
	r := []rune(s)
	for i := range r {
		if l := unicode.ToLower(r[i]); utf16.RuneLen(l) == utf16.RuneLen(r[i]) {
			r[i] = l
		}
	}
	return utf16.Encode(r)
}

// nextPlace returns the index of the first of the places behind the selection sel, or (back) of the last one
// before it; it goes on at the other end. There is at least one place.
func nextPlace(all []place, sel place, back bool) int {
	if back {
		n, _ := slices.BinarySearchFunc(all, sel.from, func(p place, at int) int { return p.from - at })
		return (n - 1 + len(all)) % len(all)
	}
	n, _ := slices.BinarySearchFunc(all, sel.to, func(p place, at int) int { return p.from - at })
	return n % len(all)
}

// indentLines puts two spaces in front of every line that has something; the text is the selection.
func indentLines(text string) string {
	lines := strings.Split(lineEnds.Replace(text), "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = "  " + l
		}
	}
	return strings.Join(lines, "\n")
}

// units is the length of a text as the rich edit counts it.
func units(text string) int { return len(utf16.Encode([]rune(text))) }

// unitsOf cuts a part out of a text.
func unitsOf(text string, from, to int) string {
	u := utf16.Encode([]rune(text))
	return string(utf16.Decode(u[min(from, len(u)):min(to, len(u))]))
}
