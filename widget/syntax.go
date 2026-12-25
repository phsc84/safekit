package widget

import (
	"regexp"
	"unicode/utf16"
)

// Syntax is a language whose parts a TextEditor shows in colors.
type Syntax int

const (
	// SyntaxNone shows all text in one color.
	SyntaxNone Syntax = iota
	// SyntaxYAML is YAML.
	SyntaxYAML
	// SyntaxJSON is JSON.
	SyntaxJSON
)

// tokenKind is what a part of a text is.
type tokenKind int

const (
	tokenKey     tokenKind = iota
	tokenString            // in quotes, or a block of YAML (| and >)
	tokenLiteral           // a number, true, false or null
	tokenComment
)

// token is a part of a text; its positions are UTF-16 units, as the rich edit counts.
type token struct {
	from, to int
	kind     tokenKind
}

// tokens returns the parts of a text (line ends \n) that have a color, in their order. It never fails: what it
// does not understand has no color.
func (s Syntax) tokens(text []uint16) []token {
	x := scanner{text: text}
	switch s {
	case SyntaxYAML:
		x.yaml()
	case SyntaxJSON:
		x.json()
	}
	return x.out
}

// scanner goes through a text; i is where it is.
type scanner struct {
	text  []uint16
	i     int
	depth int // open [ and { of YAML
	out   []token
}

func (x *scanner) add(from int, kind tokenKind) {
	if x.i > from {
		x.out = append(x.out, token{from, x.i, kind})
	}
}

// at returns the character at i, 0 behind the end.
func (x *scanner) at(i int) uint16 {
	if i < 0 || i >= len(x.text) {
		return 0
	}
	return x.text[i]
}

// blank reports whether at i is a space, a tab, a line end or the end of the text.
func (x *scanner) blank(i int) bool {
	c := x.at(i)
	return i >= len(x.text) || c == ' ' || c == '\t' || c == '\n'
}

func (x *scanner) toLineEnd() {
	for x.i < len(x.text) && x.text[x.i] != '\n' {
		x.i++
	}
}

func (x *scanner) spaces() {
	for x.at(x.i) == ' ' || x.at(x.i) == '\t' {
		x.i++
	}
}

var (
	jsonLiteral = regexp.MustCompile(`^(true|false|null|-?\d+(\.\d+)?([eE][-+]?\d+)?)$`)
	yamlLiteral = regexp.MustCompile(`^(~|null|Null|NULL|true|True|TRUE|false|False|FALSE|[-+]?(\.\d+|\d+(\.\d*)?)([eE][-+]?\d+)?|0o[0-7]+|0x[0-9a-fA-F]+|[-+]?\.(inf|Inf|INF)|\.(nan|NaN|NAN))$`)
)

// literal colors the word from–i if it is one of the language's numbers and constants.
func (x *scanner) literal(from int, words *regexp.Regexp) {
	const longest = 40
	if n := x.i - from; n > 0 && n <= longest && words.MatchString(string(utf16.Decode(x.text[from:x.i]))) {
		x.add(from, tokenLiteral)
	}
}

func (x *scanner) json() {
	for x.i < len(x.text) {
		from := x.i
		switch c := x.text[x.i]; {
		case c == '"':
			x.quoted('"', false)
			next := x.i
			for next < len(x.text) && x.blank(next) {
				next++
			}
			if x.at(next) == ':' {
				x.add(from, tokenKey)
			} else {
				x.add(from, tokenString)
			}
		case jsonWord(c):
			for jsonWord(x.at(x.i)) {
				x.i++
			}
			x.literal(from, jsonLiteral)
		default:
			x.i++
		}
	}
}

func jsonWord(c uint16) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '-' || c == '+' || c == '.' || c == '_'
}

// quoted goes behind the text in quotes that starts at i. In JSON it ends with the line at the latest.
func (x *scanner) quoted(quote uint16, lines bool) {
	for x.i++; x.i < len(x.text); x.i++ {
		switch c := x.text[x.i]; {
		case c == '\n' && !lines:
			return
		case c == '\\' && quote == '"' && x.at(x.i+1) != '\n':
			x.i++
		case c == quote && quote == '\'' && x.at(x.i+1) == quote: // '' is a quote in the text
			x.i++
		case c == quote:
			x.i++
			return
		}
	}
	x.i = len(x.text) // also behind a last \
}

// yaml goes through the lines of a YAML text.
func (x *scanner) yaml() {
	for x.i < len(x.text) {
		line := x.i
		for x.at(x.i) == ' ' {
			x.i++
		}
		// The column of the key or list item that a block belongs to: the block is indented more.
		parent := x.i - line - 1
		if parent < 0 && (x.marker('-') || x.marker('.')) {
			x.i += 3
		}
		for x.i < len(x.text) && x.text[x.i] != '\n' {
			line, parent = x.yamlPart(line, parent)
		}
		x.i++
	}
}

// marker reports whether at i is --- or ..., which divide documents.
func (x *scanner) marker(c uint16) bool {
	return x.at(x.i) == c && x.at(x.i+1) == c && x.at(x.i+2) == c && x.blank(x.i+3)
}

// yamlPart goes behind the next part of a line. line is where the line starts: text in quotes can end on
// another one.
func (x *scanner) yamlPart(line, parent int) (newLine, newParent int) {
	from := x.i
	c := x.text[from]
	switch {
	case c == '#' && (from == line || x.blank(from-1)):
		x.toLineEnd()
		x.add(from, tokenComment)
	case (c == '-' || c == '?') && x.blank(from+1):
		x.i++
		parent = from - line
	case c == '"' || c == '\'':
		return x.yamlQuoted(line, parent)
	case (c == '|' || c == '>') && x.depth == 0:
		x.block(parent)
	case x.yamlMark(c):
	default:
		if x.plain(); x.at(x.i) == ':' {
			x.add(from, tokenKey)
			parent = from - line
		}
	}
	return line, parent
}

// yamlMark goes behind a space or a mark that has no color, and reports whether there was one.
func (x *scanner) yamlMark(c uint16) bool {
	switch c {
	case '[', '{':
		x.depth++
	case ']', '}':
		x.depth = max(x.depth-1, 0)
	case ' ', '\t', ',', ':':
	case '&', '*', '!': // anchor, alias, tag
		for !x.blank(x.i) && !x.closes(x.i) {
			x.i++
		}
		return true
	default:
		return false
	}
	x.i++
	return true
}

// yamlQuoted goes behind text in quotes, which is a key or not.
func (x *scanner) yamlQuoted(line, parent int) (newLine, newParent int) {
	from := x.i
	x.quoted(x.text[from], true)
	if x.keyEnds() {
		x.add(from, tokenKey)
		return line, from - line
	}
	x.add(from, tokenString)
	for i := from; i < x.i; i++ {
		if x.text[i] == '\n' {
			line = i + 1
		}
	}
	return line, parent
}

// keyEnds reports whether a colon follows, which makes the text in quotes before it a key.
func (x *scanner) keyEnds() bool {
	i := x.i
	for x.at(i) == ' ' {
		i++
	}
	return x.at(i) == ':' && (x.depth > 0 || x.blank(i+1))
}

// closes reports whether the character at i ends a part of [ ] or { }.
func (x *scanner) closes(i int) bool {
	c := x.at(i)
	return x.depth > 0 && (c == ',' || c == ']' || c == '}')
}

// plain goes behind text without quotes: to its colon if it is a key, else to its end.
func (x *scanner) plain() {
	from, end := x.i, x.i // end: without the spaces behind it
	for ; x.i < len(x.text) && x.text[x.i] != '\n' && !x.closes(x.i); x.i++ {
		c := x.text[x.i]
		if c == ':' && (x.blank(x.i+1) || x.closes(x.i+1)) {
			return
		}
		if c == '#' && x.blank(x.i-1) {
			break
		}
		if !x.blank(x.i) {
			end = x.i + 1
		}
	}
	x.i = end
	x.literal(from, yamlLiteral)
}

// block goes behind a text of several lines (| or >), which ends before the first line that is not indented
// more than parent.
func (x *scanner) block(parent int) {
	for !x.blank(x.i) {
		x.i++
	}
	x.spaces()
	if from := x.i; x.at(x.i) == '#' {
		x.toLineEnd()
		x.add(from, tokenComment)
	}
	if x.at(x.i) != '\n' { // no block
		return
	}
	from, end := x.i+1, x.i // end: the line end before the first line that is not part of it
	for x.i < len(x.text) {
		x.i++
		line := x.i
		for x.at(x.i) == ' ' {
			x.i++
		}
		indent := x.i - line
		if text := x.i < len(x.text) && x.text[x.i] != '\n'; text && indent <= parent {
			break
		}
		x.toLineEnd()
		end = x.i
	}
	if x.i = end; end > from {
		x.add(from, tokenString)
	}
}
