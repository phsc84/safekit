package widget

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// The text of a TextEditor: the field has its own line ends; what the user did not change comes
// back byte for byte. Positions are UTF-16 units with one unit per line end, as the rich edit counts.

// editorText is a text as it was given. The control changes some characters, e.g. U+2028 to a line end. In their
// place it gets stand-ins, which become the characters again when the text is read, wherever they are then.
type editorText struct {
	orig   string
	shown  string // what the control gets: with \n, without a BOM, with the stand-ins
	held   string // what the control made of it, with \n
	end    string // the line end that most lines have
	ended  bool   // there is one behind the last line
	hidden map[rune]string
}

func newEditorText(orig string) editorText {
	t := editorText{orig: orig}
	t.measure()
	text := strings.TrimPrefix(orig, "\ufeff")
	if t.end == "\r" {
		text = strings.ReplaceAll(text, "\r", "\n")
	}
	t.shown = t.hide(strings.ReplaceAll(text, "\r\n", "\n"))
	t.held = t.shown
	return t
}

// savedAs is the text after it was saved as orig, while the control held held. The stand-ins stay.
func (t editorText) savedAs(orig, held string) editorText {
	t.orig, t.shown, t.held = orig, held, held
	t.measure()
	return t
}

// measure notes the line ends of orig. A \r alone is one only in a text without \n.
func (t *editorText) measure() {
	lf, crlf := strings.Count(t.orig, "\n"), strings.Count(t.orig, "\r\n")
	switch {
	case crlf > 0 && crlf*2 >= lf:
		t.end = "\r\n"
	case lf == 0 && strings.Contains(t.orig, "\r"):
		t.end = "\r"
	default:
		t.end = "\n"
	}
	t.ended = strings.HasSuffix(t.orig, "\n") || t.end == "\r" && strings.HasSuffix(t.orig, "\r")
}

// changes reports whether the rich edit does not keep a character: it makes a line end or a space of it, or ends
// the text there. A test tries all of Unicode.
func changes(r rune) bool {
	switch r {
	case 0, '\a', '\v', '\r', '\u2028', '\u2029':
		return true
	}
	return r >= 0xFDD0 && r <= 0xFDEF || r >= 0xFFF9 && r <= 0xFFFF
}

// hide puts stand-ins in the place of the characters the control changes, and of bytes that are no UTF-8. They
// are characters for private use that the text does not have. A byte that is no UTF-8 counts as U+FFFD.
func (t *editorText) hide(text string) string {
	if !strings.ContainsFunc(text, changes) {
		return text
	}
	used := map[rune]bool{}
	for _, r := range text {
		if r >= firstStandIn {
			used[r] = true
		}
	}
	t.hidden = map[rune]string{}
	standIns := map[string]rune{}
	next := lastStandIn
	var b strings.Builder
	for len(text) > 0 {
		r, size := utf8.DecodeRuneInString(text)
		part := text[:size]
		text = text[size:]
		if !changes(r) {
			b.WriteString(part)
			continue
		}
		if standIns[part] == 0 {
			for used[next] {
				next--
			}
			standIns[part], t.hidden[next] = next, part
			next--
		}
		b.WriteRune(standIns[part])
	}
	return b.String()
}

// The last plane of Unicode is for private use.
const firstStandIn, lastStandIn rune = 0x100000, 0x10FFFD

// back is the text to save: field is what the control holds.
func (t editorText) back(field string) string {
	field = lineEnds.Replace(field)
	if field == t.held {
		return t.orig
	}
	if t.ended && field != "" && !strings.HasSuffix(field, "\n") {
		field += "\n"
	}
	if t.end != "\n" {
		field = strings.ReplaceAll(field, "\n", t.end)
	}
	if len(t.hidden) == 0 {
		return field
	}
	var b strings.Builder
	for _, r := range field {
		if part, ok := t.hidden[r]; ok {
			b.WriteString(part)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

var lineEnds = strings.NewReplacer("\r\n", "\n", "\r", "\n")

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
