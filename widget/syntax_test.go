package widget

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
)

// marked shows the tokens of a text: ‹k key›, s string, l literal, c comment.
func marked(s Syntax, text string) string {
	u := utf16.Encode([]rune(text))
	var b strings.Builder
	at := 0
	for _, t := range s.tokens(u) {
		b.WriteString(string(utf16.Decode(u[at:t.from])))
		b.WriteString("‹" + string("kslc"[t.kind]) + " " + string(utf16.Decode(u[t.from:t.to])) + "›")
		at = t.to
	}
	return b.String() + string(utf16.Decode(u[at:]))
}

func TestSyntaxYAML(t *testing.T) {
	for _, c := range []struct{ name, text, want string }{
		{"key and text", "a: b c\n", "‹k a›: b c\n"},
		{"a key with spaces, at the end", "my key:", "‹k my key›:"},
		{"path, address and time are no keys", "- C:\\Users\\x\n- http://x\n- 12:30\n", "- C:\\Users\\x\n- http://x\n- 12:30\n"},
		{"comments", "# a: b\na: b # c\na: b#c\n", "‹c # a: b›\n‹k a›: b ‹c # c›\n‹k a›: b#c\n"},
		{"numbers and constants", "a: 1\nb: -2.5e3\nc: true\nd: ~\ne: 1.2.3\nf: truely\ng: 0x1F # h\n",
			"‹k a›: ‹l 1›\n‹k b›: ‹l -2.5e3›\n‹k c›: ‹l true›\n‹k d›: ‹l ~›\n‹k e›: 1.2.3\n‹k f›: truely\n‹k g›: ‹l 0x1F› ‹c # h›\n"},
		{"quotes", `a: "x # \" y" # z` + "\n" + `b: 'it''s: x'` + "\n", `‹k a›: ‹s "x # \" y"› ‹c # z›` + "\n" + `‹k b›: ‹s 'it''s: x'›` + "\n"},
		{"apostrophe in a text", "a: it's\nb: 1\n", "‹k a›: it's\n‹k b›: ‹l 1›\n"},
		{"key in quotes", "\"a b\": 1\n'c' : 2\n", "‹k \"a b\"›: ‹l 1›\n‹k 'c'› : ‹l 2›\n"},
		{"quotes over two lines", "a: \"x\n  y: z\"\nb: 1\n", "‹k a›: ‹s \"x\n  y: z\"›\n‹k b›: ‹l 1›\n"},
		{"quotes left open", "a: \"x\nb: 1\\", "‹k a›: ‹s \"x\nb: 1\\›"},
		{"list", "- a: 1\n  b: 2\n- 3\n- - true\n", "- ‹k a›: ‹l 1›\n  ‹k b›: ‹l 2›\n- ‹l 3›\n- - ‹l true›\n"},
		{"flow", "a: [1, b c, \"d\", {e: true, \"f\":2}] # g\nh: x, y]\n",
			"‹k a›: [‹l 1›, b c, ‹s \"d\"›, {‹k e›: ‹l true›, ‹k \"f\"›:‹l 2›}] ‹c # g›\n‹k h›: x, y]\n"},
		{"block", "a: |\n  x: 1\n\n   # y\nb: 2\n", "‹k a›: |\n‹s   x: 1\n\n   # y›\n‹k b›: ‹l 2›\n"},
		{"block in a list", "- k: >- # c\n    x: 1\n  l: 2\n- |\n  y\n- 3", "- ‹k k›: >- ‹c # c›\n‹s     x: 1›\n  ‹k l›: ‹l 2›\n- |\n‹s   y›\n- ‹l 3›"},
		{"block at the end", "a: |", "‹k a›: |"},
		{"empty block", "a: |\nb: 1", "‹k a›: |\n‹k b›: ‹l 1›"},
		{"documents", "---\na: 1\n...\n--- |\nx: 1\n", "---\n‹k a›: ‹l 1›\n...\n--- |\n‹s x: 1\n›"},
		{"anchors and tags", "a: &x !!int 5\nb: *x\n", "‹k a›: &x !!int ‹l 5›\n‹k b›: *x\n"},
		{"two units for a character", "😀: 1\nä: \"😀\"\n", "‹k 😀›: ‹l 1›\n‹k ä›: ‹s \"😀\"›\n"},
	} {
		if got := marked(SyntaxYAML, c.text); got != c.want {
			t.Errorf("%s:\ngot  %q\nwant %q", c.name, got, c.want)
		}
	}
}

func TestSyntaxJSON(t *testing.T) {
	for _, c := range []struct{ name, text, want string }{
		{"all kinds", `{"a": [1, -2.5e+3, true, null], "b" : "c: \"d\""}`, `{‹k "a"›: [‹l 1›, ‹l -2.5e+3›, ‹l true›, ‹l null›], ‹k "b"› : ‹s "c: \"d\""›}`},
		{"colon on the next line", "{\"a\"\n: 1}", "{‹k \"a\"›\n: ‹l 1›}"},
		{"no JSON", "nullx 01x 1.2.3 +", "nullx 01x 1.2.3 +"},
		{"quotes left open", "[\"a\\\n1]", "[‹s \"a\\›\n‹l 1›]"},
		{"quotes at the end", `"a\`, `‹s "a\›`},
	} {
		if got := marked(SyntaxJSON, c.text); got != c.want {
			t.Errorf("%s:\ngot  %q\nwant %q", c.name, got, c.want)
		}
	}
	if got := marked(SyntaxNone, "a: 1"); got != "a: 1" {
		t.Errorf("no language: %q", got)
	}
}

// Whatever the text is, the scanner ends, and its tokens are in the text, in order and not empty.
func FuzzSyntax(f *testing.F) {
	for _, s := range []string{"a: |\n x\n#", "- [a, {b: 'c''", "? \"\\", "|", "--- >\n", "&a]", "{\"a\\\n:1.e"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, text string) {
		u := utf16.Encode([]rune(text))
		for _, s := range []Syntax{SyntaxYAML, SyntaxJSON} {
			at := 0
			for _, k := range s.tokens(u) {
				if k.from < at || k.to <= k.from || k.to > len(u) {
					t.Fatalf("syntax %d of %q: %v after %d", s, text, k, at)
				}
				at = k.to
			}
		}
	})
}

func TestFindAll(t *testing.T) {
	const text = "äb\n😀c\n\nlast aaa"
	for _, c := range []struct {
		what string
		want []place
	}{{"C", []place{{5, 6}}}, {"ÄB", []place{{0, 2}}}, {"aa", []place{{13, 15}}}, {"a", []place{{9, 10}, {13, 14}, {14, 15}, {15, 16}}},
		{"x", nil}, {"", nil}, {text + text, nil}} {
		if got := findAll(text, c.what); !slices.Equal(got, c.want) {
			t.Errorf("find %q: %v, want %v", c.what, got, c.want)
		}
	}
	all := []place{{4, 7}, {14, 17}, {20, 23}}
	for _, c := range []struct {
		sel  place
		back bool
		want int
	}{{place{0, 0}, false, 0}, {place{4, 4}, false, 0}, {place{4, 7}, false, 1}, {place{5, 5}, false, 1}, {place{20, 23}, false, 0},
		{place{0, 0}, true, 2}, {place{4, 7}, true, 2}, {place{14, 17}, true, 0}, {place{30, 30}, true, 2}} {
		if got := nextPlace(all, c.sel, c.back); got != c.want {
			t.Errorf("from %v (back %v): %d, want %d", c.sel, c.back, got, c.want)
		}
	}
}
