package widget

import "slices"

// lineMark says how a line differs from the text that was opened.
type lineMark int

const (
	markNone    lineMark = iota
	markSaved            // changed, and saved
	markUnsaved          // changed since the text was saved
)

// lineMarks are the marks of a text: of its lines, and of the places where lines are gone. gone[i] is the place
// above line i; the last one is behind the end.
type lineMarks struct{ lines, gone []lineMark }

// marksOf compares the lines of a text with those that were saved last, and with those that were opened first.
// It compares texts and does not follow what was typed: a line that is again as it was has no mark.
func marksOf(now, saved, first []string) lineMarks {
	m := lineMarks{make([]lineMark, len(now)), make([]lineMark, len(now)+1)}
	before := matchLines(first, saved)
	goneBefore := goneLines(before, len(first))
	match := matchLines(saved, now)
	for i, gone := range goneLines(match, len(saved)) {
		at := len(saved) // where the place above line i was in the saved text
		if i < len(now) {
			at = match[i]
		}
		switch {
		case gone:
			m.gone[i] = markUnsaved
		case at >= 0 && goneBefore[at]:
			m.gone[i] = markSaved
		}
	}
	for i, at := range match {
		switch {
		case at < 0:
			m.lines[i] = markUnsaved
		case before[at] < 0:
			m.lines[i] = markSaved
		}
	}
	return m
}

// goneLines reports for the place above each line, and behind the last one, whether lines of the old text are
// gone there and no new ones have taken their place. match is what matchLines returned, old the number of old lines.
func goneLines(match []int, old int) []bool {
	gone := make([]bool, len(match)+1)
	before := -1 // the old line that the line above is, -2: none
	for i := range gone {
		next := old
		if i < len(match) {
			next = match[i]
		}
		if next >= 0 && before != -2 {
			gone[i] = next > before+1
		}
		if before = next; next < 0 {
			before = -2
		}
	}
	return gone
}

// matchLines returns for each line of b which line of a it is, -1 for a new one, so that as many as possible are
// found again in their order.
func matchLines(a, b []string) []int {
	match := make([]int, len(b))
	for i := range match {
		match[i] = -1
	}
	start := 0
	for start < min(len(a), len(b)) && a[start] == b[start] {
		match[start] = start
		start++
	}
	endA, endB := len(a), len(b)
	for endA > start && endB > start && a[endA-1] == b[endB-1] {
		endA--
		endB--
		match[endB] = endA
	}
	matchMiddle(a[start:endA], b[start:endB], func(i, j int) { match[start+j] = start + i })
	return match
}

// maxEdits is how many lines matchMiddle adds and removes at most. Behind that, the whole part counts as new: to
// go on would take long with every key.
const maxEdits = 1000

// matchMiddle finds the shortest way from a to b (Myers, "An O(ND) Difference Algorithm") and calls same for every
// line that stays.
func matchMiddle(a, b []string, same func(i, j int)) {
	if len(a) == 0 || len(b) == 0 {
		return
	}
	limit := min(len(a)+len(b), maxEdits)
	// far[k+limit+1] is how far in a the best way on the diagonal k = i-j has come.
	far := make([]int, 2*limit+3)
	var trace [][]int // far before each step, for the way back
	for d := 0; d <= limit; d++ {
		trace = append(trace, slices.Clone(far[limit+1-d:limit+2+d]))
		for k := -d; k <= d; k += 2 {
			i := far[limit+k] + 1
			if k == -d || k != d && far[limit+k] < far[limit+k+2] {
				i = far[limit+k+2]
			}
			j := i - k
			for i < len(a) && j < len(b) && a[i] == b[j] {
				i++
				j++
			}
			far[limit+1+k] = i
			if i == len(a) && j == len(b) {
				wayBack(trace, len(a), len(b), same)
				return
			}
		}
	}
}

// wayBack follows the steps of matchMiddle from the end to the start.
func wayBack(trace [][]int, i, j int, same func(i, j int)) {
	for d := len(trace) - 1; d >= 0; d-- {
		far := func(k int) int { // before step d
			if k < -d || k > d {
				return 0
			}
			return trace[d][k+d]
		}
		k := i - j
		if k == -d || k != d && far(k-1) < far(k+1) {
			k++
		} else {
			k--
		}
		fromI := far(k)
		fromJ := fromI - k
		for i > fromI && j > fromJ && i > 0 && j > 0 {
			i--
			j--
			same(i, j)
		}
		i, j = fromI, fromJ
	}
}
