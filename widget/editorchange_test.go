package widget

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
	"time"
)

// showMarks writes the marks before the lines: ! not saved, + saved; ^ and ~ stand where unsaved and saved
// lines are gone.
func showMarks(m lineMarks, now []string) string {
	var b strings.Builder
	for i := range m.gone {
		b.WriteString([]string{"", "~ ", "^ "}[m.gone[i]])
		if i < len(now) {
			b.WriteString([]string{"", "+", "!"}[m.lines[i]] + now[i] + " ")
		}
	}
	return strings.TrimSpace(b.String())
}

func TestMarks(t *testing.T) {
	for _, c := range []struct{ name, first, saved, now, want string }{
		{"nothing", "a b c", "a b c", "a b c", "a b c"},
		{"changed", "a b c", "a b c", "a x c", "a !x c"},
		{"changed and saved", "a b c", "a x c", "a x c", "a +x c"},
		{"one saved, one not", "a b c d", "a x c d", "a x c y", "a +x c !y"},
		{"saved, then as at first", "a b c", "a x c", "a b c", "a !b c"},
		{"added at both ends", "a b", "a b", "x a b y", "!x a b !y"},
		{"deleted", "a b c", "a b c", "a c", "a ^ c"},
		{"deleted and saved", "a b c", "a c", "a c", "a ~ c"},
		{"deleted at the ends", "a b c d", "b c d", "b c", "~ b c ^"},
		{"saved deletion at the end", "a b", "a", "a", "a ~"},
		{"deleted in two steps", "a b c d", "a c d", "a d", "a ^ d"},
		{"deleted, with a new line in its place", "a b c", "a b c", "a x y c", "a !x !y c"},
		{"all new", "a b", "a b", "x y z", "!x !y !z"},
	} {
		now := strings.Fields(c.now)
		if got := showMarks(marksOf(now, strings.Fields(c.saved), strings.Fields(c.first)), now); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// The lines that are found again are as many as possible, equal, and in their order.
func TestMatchLines(t *testing.T) {
	rnd := rand.New(rand.NewPCG(1, 2))
	text := func() []string {
		out := make([]string, rnd.IntN(14))
		for i := range out {
			out[i] = string(rune('a' + rnd.IntN(4)))
		}
		return out
	}
	for range 5000 {
		a, b := text(), text()
		found, last := 0, -1
		for j, i := range matchLines(a, b) {
			if i < 0 {
				continue
			}
			if i <= last || a[i] != b[j] {
				t.Fatalf("%v and %v: line %d is not line %d", a, b, j, i)
			}
			found, last = found+1, i
		}
		if want := longestCommon(a, b); found != want {
			t.Fatalf("%v and %v: %d lines found again, want %d", a, b, found, want)
		}
	}
}

func longestCommon(a, b []string) int {
	n := make([][]int, len(a)+1)
	n[0] = make([]int, len(b)+1)
	for i := range a {
		n[i+1] = make([]int, len(b)+1)
		for j := range b {
			n[i+1][j+1] = max(n[i][j+1], n[i+1][j])
			if a[i] == b[j] {
				n[i+1][j+1] = n[i][j] + 1
			}
		}
	}
	return n[len(a)][len(b)]
}

// A long text of which everything has changed takes no long time; the part counts as new.
func TestMatchLinesGivesUp(t *testing.T) {
	var a, b []string
	for i := range 20000 {
		a = append(a, fmt.Sprint("a", i))
		b = append(b, fmt.Sprint("b", i))
	}
	a[0], b[0] = "same", "same"
	a[10000], b[10000] = "same", "same"
	start := time.Now()
	match := matchLines(a, b)
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("took %v", took)
	}
	if match[0] != 0 || match[10000] != -1 {
		t.Errorf("line 0 is %d, line 10000 is %d", match[0], match[10000])
	}
}
