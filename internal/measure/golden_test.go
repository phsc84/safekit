package measure

import (
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

var updateGolden = flag.Bool("update", false, "write the files in testdata again; read the difference before a commit")

// golden compares text with a file in testdata.
func golden(t *testing.T, name, text string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *updateGolden {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	got := strings.Split(text, "\n")
	for i := range max(len(want), len(got)) {
		if i >= len(want) || i >= len(got) || want[i] != got[i] {
			t.Fatalf("%s differs from line %d on:\ngot  %q\nwant %q", name, i+1, got[min(i, len(got)):min(i+3, len(got))], want[min(i, len(want)):min(i+3, len(want))])
		}
	}
}

// The whole report: of a project that is ready, of one with something open in
// every part, and of one that was never measured.
func TestWholeReports(t *testing.T) {
	p, r, e, today := mature()
	golden(t, "report-mature.md", Report("demo", p, r, e, today))

	p.Critical = append(p.Critical, "d", "e", "f")
	p.Exceptions = append(p.Exceptions, Exception{Over{"b/x.go i", Lines, 130}, "x"}, Exception{Over{"b/x.go j", Complexity, 30}, "x"})
	r.Checks["vet"] = []string{"x.go:1: a|b", "x.go:2: c"}
	r.Checks["tests"] = []string{"--- FAIL: TestX"}
	r.Size.Over = append(r.Size.Over, Over{"b/x.go g", Lines, 130}, Over{"b/x.go h", Lines, 140}, Over{"b/x.go", FileLines, 600}, Over{"b/x.go g", Complexity, 21})
	r.Profiles = nil
	r.Mutation["b"].Source = "old"
	r.Mutation["b"].Survived = []string{"y.go:1 g: a", "y.go:2 g: b"}
	r.Mutation["d"] = &Mutation{Error: "the tests fail\nwithout a mutant"}
	r.Mutation["e"] = &Mutation{}
	r.Tests = nil
	e.Operations = append(e.Operations, Operation{Name: "write"})
	e.Reviews[2] = Review{"2026-03-01", "third|again", 1, "R-2"}
	e.Defects = []Defect{{"2026-03-15", "x"}}
	e.Checklist.Passed = ""
	golden(t, "report-open.md", Report("demo", p, r, e, today))

	golden(t, "report-first.md", Report("demo", &Project{Critical: []string{"a"}, Profiles: []string{"mac"}}, &Results{}, &Evidence{NoOperations: "a library"}, today))
}

const mutated = `package p

import "log"

type server struct{ log *log.Logger }

const small = 1 < 2

func f(a, b int, ok bool) (n int, err error) {
	if !ok { // a comment
		return 0, errFirst
	}
	if (a < b && ok) || a >= 3 {
		g(a)
		log.Print(a)
		slog.Info("x")
		logger.Info("x")
		s.log.Print(a)
		s.logger.Print(a)
		s.other.Print(a)
		get().Print(a)
		(func() {})()
		panic("x")
	}
	for a++; a <= 3; a-- {
		b = a
		b--
		b++
		_ = b
		_, b = g(a)
		c := b
		list[0] = c
	}
	switch {
	case a > 1:
		b = 1
	default:
		b = 2
	}
	select {
	case <-ch:
		b = 3
	}
	x := func() bool { return a == b }
	y := func() error { return errSecond }
	z := func() (int, *myError) { return 1, errThird }
	go func() { return }()
	if x() {
		return g(a)
	}
	return a, nil
}

func (s *server) long() error {
	return fmt.Errorf("a text that is much longer than what fits into one line of the report: %d",
		1)
}

func external()
`

// The whole instrumented file, and the list of its mutants.
func TestWholeInstrumentedFile(t *testing.T) {
	var in Instrumenter
	out, err := in.File("p.go", []byte(mutated))
	if err != nil {
		t.Fatal(err)
	}
	var list strings.Builder
	for _, m := range in.Mutants {
		list.WriteString(strconv.Itoa(m.ID) + " " + m.String() + "\n")
	}
	golden(t, "instrumented.txt", string(out)+"\n"+list.String())
}

// The compiler names a line: of the mutants there, the smallest goes, of equal
// ones the outer; the next call takes the next.
func TestDropAt(t *testing.T) {
	in := Instrumenter{Mutants: []Mutant{
		{ID: 1, File: "a.go", first: 1, last: 9},
		{ID: 2, File: "a.go", first: 4, last: 5},
		{ID: 3, File: "a.go", first: 4, last: 5},
		{ID: 4, File: "b.go", first: 4, last: 4},
		{ID: 5, File: "a.go"}, // left out already, so on no line
	}}
	var dropped []int
	for in.DropAt("a.go", 5) {
		for id := range in.Drop {
			if !slices.Contains(dropped, id) {
				dropped = append(dropped, id)
			}
		}
	}
	if !slices.Equal(dropped, []int{2, 3, 1}) {
		t.Errorf("dropped %v", dropped)
	}
	if left := in.Usable(); len(left) != 2 || left[0].ID != 4 || left[1].ID != 5 {
		t.Errorf("left %v", left)
	}
	for _, line := range []int{3, 5} { // before the first line and after the last
		if in.DropAt("b.go", line) {
			t.Errorf("line %d belongs to no mutant", line)
		}
	}
	if in.DropAt("a.go", 0) {
		t.Error("a mutant on no line was dropped")
	}
}

// Each limit: at it is fine, one more is above.
func TestLimits(t *testing.T) {
	for lines, over := range map[int]int{MaxFileLines: 0, MaxFileLines + 1: 1} {
		fset, f := parse(t, "package p"+strings.Repeat("\n", lines))
		var s Size
		if s.Add(fset, "x.go", f); len(s.Over) != over {
			t.Errorf("a file of %d lines: %v", lines, s.Over)
		}
	}
	for branches, over := range map[int]int{MaxComplexity - 1: 0, MaxComplexity: 1} {
		fset, f := parse(t, "package p\nfunc f() {\n"+strings.Repeat("if a { }\n", branches)+"}\n")
		var s Size
		if s.Add(fset, "x.go", f); len(s.Over) != over {
			t.Errorf("%d branches: %v", branches, s.Over)
		}
	}
	over := []Over{{"a.go f", Lines, 120}}
	if got := (&Project{}).Worse(over, over); len(got) != 0 {
		t.Errorf("unchanged counts as worse: %v", got)
	}
}

func TestProjectNeedsPackagesAndTargets(t *testing.T) {
	for _, p := range []Project{{Critical: []string{"a"}}, {Targets: []string{"a/b"}}} {
		if len(p.Check()) != 1 {
			t.Errorf("%+v: %q", p, p.Check())
		}
	}
}

// What deadcode prints besides its findings is no function, but must not be
// lost: it may say that it did not work.
func TestDeadKeepsOtherLines(t *testing.T) {
	got, err := Dead(t.TempDir(), []Unreached{{"windows/amd64", []string{"no packages", "go: downloading x v1"}}, {"darwin/arm64", []string{"no packages"}}, {"linux/amd64", nil}}, "")
	if err != nil || !slices.Equal(got, []string{"no packages"}) {
		t.Errorf("%q, %v", got, err)
	}
}

// Results stay readable: texts of a program with <, > and & are not escaped.
func TestWriteJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.json")
	if err := WriteJSON(path, []string{"a < b && c"}); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "[\n  \"a < b && c\"\n]\n" {
		t.Errorf("%q, %v", b, err)
	}
	if err := WriteJSON(path, func() {}); err == nil {
		t.Error("what JSON can't hold was written")
	}
	if err := ReadJSON(path+"x", &Project{}); err == nil {
		t.Error("a missing file was read")
	}
}

func TestProfileWithALineThatIsTooLong(t *testing.T) {
	if (Profile{}).Read(strings.NewReader("mode: set\n"+strings.Repeat("x", 1<<17))) == nil {
		t.Error("the profile was cut off without an error")
	}
}

// A package counts only with its result; the value names how many are missing.
func TestValuesOfWhatIsMissing(t *testing.T) {
	p, r, e, today := mature()
	value := func(name string) string {
		for _, c := range Conditions(p, r, e, today) {
			if strings.HasPrefix(c.Name, name) {
				return c.Value
			}
		}
		return ""
	}
	r.Sources["b"] = "3"
	if got := value("Deliberate bugs"); got != "80.0 %, 1 packages missing or out of date" {
		t.Errorf("mutants: %q", got)
	}
	r.Mutation = nil
	if got := value("Deliberate bugs"); got != "not measured" {
		t.Errorf("no mutants: %q", got)
	}
	r.Coverage = nil
	if a, b := value("Test coverage"), value("Critical packages"); a != "not measured" || b != "not measured" {
		t.Errorf("no coverage: %q, %q", a, b)
	}
	e.RealUseSince = today.Add(-91 * 24 * time.Hour).Format(time.DateOnly)
	if got := value("Days of real use"); got != "91" {
		t.Errorf("days: %q", got)
	}
}
