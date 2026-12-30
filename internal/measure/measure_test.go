package measure

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func parse(t *testing.T, src string) (*token.FileSet, *ast.File) {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "x.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	return fset, f
}

func TestComplexity(t *testing.T) {
	for src, want := range map[string]int{
		"func f() {}":                                                          1,
		"func f() { if a && b || c { } }":                                      4,
		"func f() { for i := range x { _ = i }; for { } }":                     3,
		"func f() { switch { case a: case b, c: default: } }":                  3,
		"func f() { select { case <-a: default: } }":                           2,
		"func f() { g := func() { if a { } }; g() }":                           2,
		"func (t *T[K]) f() { switch t.(type) { case int: case string: } }":    3,
		"func f() { if a { } else if b { } else { } }":                         3,
		"func f(xs []int) bool { return len(xs) > 0 && xs[0] == 1 && a == b }": 3,
	} {
		_, f := parse(t, "package p\n"+src)
		if got := complexity(f.Decls[0]); got != want {
			t.Errorf("%s: %d, want %d", src, got, want)
		}
	}
}

func TestSizeListsWhatIsAboveALimit(t *testing.T) {
	src := "package p\nfunc (t *T[K]) long() {\n" + strings.Repeat("\tx++\n", 99) + "}\n" + // 101 lines
		"func (T) fits() {\n" + strings.Repeat("\tx++\n", 98) + "}\n" + // 100 lines
		"func branches() {\n" + strings.Repeat("\tif a { }\n", 20) + "}\n" + // 21
		"func external()\n" + strings.Repeat("\n", 300)
	fset, f := parse(t, src)
	var s Size
	s.Add(fset, "internal/x/y.go", f)
	want := []Over{
		{"internal/x/y.go", FileLines, strings.Count(src, "\n")},
		{"internal/x/y.go T.long", Lines, 101},
		{"internal/x/y.go branches", Complexity, 21},
	}
	if !slices.Equal(s.Over, want) || s.Files != 1 || s.Functions != 3 {
		t.Errorf("got %+v, want %v", s, want)
	}
}

// Functions in the variables of a package count as well: of each variable, the
// largest one.
func TestSizeOfFunctionsInVariables(t *testing.T) {
	branches := func(n int) string { return "func() {\n" + strings.Repeat("\tif a { }\n", n) + "}" }
	src := "package p\nvar one, two = 1, " + branches(20) + "\n" +
		"var table = map[string]func(){\n\"a\": " + branches(25) + ",\n\"b\": " + branches(22) + ",\n}\n" +
		"var x, y = func() (int, int) { " + strings.Repeat("\n", 100) + "return 1, 2 }()\n" +
		"var outer = func() { _ = " + branches(1) + " }\n" +
		"const c = 1\ntype t struct{}\n"
	fset, f := parse(t, src)
	var s Size
	s.Add(fset, "y.go", f)
	want := []Over{{"y.go two", Complexity, 21}, {"y.go table", Complexity, 26}, {"y.go x", Lines, 101}}
	if !slices.Equal(s.Over, want) || s.Functions != 5 {
		t.Errorf("got %+v, want %v", s, want)
	}
}

// An exception or an older value of one init does not count for the next one, and a //line comment does not make a
// file shorter.
func TestSizeOfFunctionsWithOneName(t *testing.T) {
	long := "func init() {" + strings.Repeat("\n", MaxFunctionLines) + "}\n"
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "x.go", "package a\n"+long+"//line y.go:1\n"+long+strings.Repeat("\n", MaxFileLines), parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	var s Size
	s.Add(fset, "a/x.go", f)
	want := []Over{{"a/x.go", FileLines, 2*MaxFunctionLines + MaxFileLines + 4}, {"a/x.go init", Lines, MaxFunctionLines + 1}, {"a/x.go init (2)", Lines, MaxFunctionLines + 1}}
	if !slices.Equal(s.Over, want) {
		t.Errorf("got %v, want %v", s.Over, want)
	}
}

func TestProfilesOfTwoSystemsAddUp(t *testing.T) {
	p := Profile{}
	for _, text := range []string{
		"mode: set\nex.org/m/a/x.go:1.1,2.2 3 1\nex.org/m/a/x.go:3.1,4.2 1 0\nex.org/m/m.go:1.1,2.2 2 0\n",
		"mode: set\nex.org/m/a/x.go:1.1,2.2 3 0\nex.org/m/a/x.go:3.1,4.2 1 0\nex.org/m/a/mac.go:1.1,2.2 4 7\n",
	} {
		if err := p.Read(strings.NewReader(text)); err != nil {
			t.Fatal(err)
		}
	}
	got := p.Packages("ex.org/m")
	if len(got) != 2 || got["a"] != (Coverage{8, 7}) || got[""] != (Coverage{2, 0}) {
		t.Errorf("got %v", got)
	}
	if got["a"].Percent() != 87.5 || (Coverage{}).Percent() != 100 {
		t.Errorf("percent: %v, %v", got["a"].Percent(), Coverage{}.Percent())
	}
	if files := p.Files("ex.org/m"); !slices.Equal(files, []string{"a/mac.go", "a/x.go", "m.go"}) {
		t.Errorf("files %q", files)
	}
	for _, line := range []string{"nonsense", "x.go:1.1,2.2 3", "nonsense 3 1", "x.go:1.1,2.2 a 1", "x.go:1.1,2.2 3 a", "x.go:1.1,2.2 3 -1"} {
		if p.Read(strings.NewReader(line+"\n")) == nil {
			t.Errorf("%q was read", line)
		}
	}
	// A profile of an older state of the code.
	for _, old := range []string{"ex.org/m/m.go:1.1,2.2 3 1", "ex.org/m/m.go:1.1,3.2 2 1", "ex.org/m/m.go:1.1,2.2 2 1\nex.org/m/m.go:4.1,5.2 1 1"} {
		if err := p.Read(strings.NewReader(old)); err == nil || !strings.Contains(err.Error(), "ex.org/m/m.go") {
			t.Errorf("%q was mixed in: %v", old, err)
		}
	}
	if got := p.Packages("ex.org/m")[""]; got != (Coverage{2, 0}) {
		t.Errorf("a refused profile left %v", got)
	}
	// With a space in the name, and the same block twice in one profile.
	p = Profile{}
	if err := p.Read(strings.NewReader("ex.org/m/two words.go:1.1,2.2 3 1\nex.org/m/two words.go:1.1,2.2 3 0\n")); err != nil || p.Packages("ex.org/m")[""] != (Coverage{3, 3}) {
		t.Errorf("%v, %v", p, err)
	}
}

func TestDead(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "internal", "a"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"x.go": "package a\n", "x_windows.go": "package a\n", "x_darwin.go": "package a\n",
		"unix.go": "//go:build !windows\n\npackage a\n", "cgo.go": "//go:build cgo\n\npackage a\n",
	} {
		if err := os.WriteFile(filepath.Join(root, "internal", "a", name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	line := func(file, name string) string { return file + ":3:6: unreachable func: " + name }
	windows := Unreached{"windows/amd64", []string{
		line(`internal\a\x.go`, "f"), line("internal/a/x.go", "T.g"), line("internal/copy/c.go", "h"),
		line("internal/a/x_windows.go", "onlyThere"), line("internal/a/cgo.go", "c"),
	}}
	mac := Unreached{"darwin/arm64", []string{
		line("internal/a/x.go", "f"), line("internal/copy/c.go", "h"), line("internal/a/unix.go", "onlyHere"),
	}}
	want := []string{"internal/a/x.go f", "internal/a/x_windows.go onlyThere", "internal/a/cgo.go c", "internal/a/unix.go onlyHere"}
	got, err := Dead(root, []Unreached{windows, mac}, "^internal/copy/")
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("got %q, %v", got, err)
	}
	if _, err := Dead(root, nil, "("); err == nil {
		t.Error("a broken expression was accepted")
	}
	gone := Unreached{"windows/amd64", []string{line("internal/a/gone.go", "f")}}
	if _, err := Dead(root, []Unreached{gone, mac}, ""); err == nil {
		t.Error("a file that is not there was accepted")
	}
}

func TestExceptionsHoldUpToTheirValue(t *testing.T) {
	p := Project{Exceptions: []Exception{
		{Over{"a.go f", Complexity, 30}, "one list"},
		{Over{"a.go gone", Lines, 200}, "one list"},
	}}
	before := []Over{{"a.go f", Complexity, 25}, {"b.go g", Complexity, 40}, {"b.go h", Lines, 120}}
	now := []Over{{"a.go f", Complexity, 31}, {"b.go g", Complexity, 39}, {"b.go h", Lines, 121}, {"c.go i", FileLines, 501}}
	open, stale := p.Unexcused(now)
	if len(open) != 4 || len(stale) != 1 || stale[0].Name != "a.go gone" {
		t.Errorf("open %v, stale %v", open, stale)
	}
	if got := p.Worse(before, now); !slices.Equal(got, []Over{now[0], now[2], now[3]}) {
		t.Errorf("worse: %v", got)
	}
	now[0].Value = 30
	if open, _ := p.Unexcused(now); len(open) != 3 {
		t.Errorf("the exception does not hold: %v", open)
	}
}

func TestProjectCheck(t *testing.T) {
	p := Project{Exceptions: []Exception{{Over{"a.go f", Complexity, 30}, " "}}, Sandbox: Sandbox{Skip: map[string]string{"TestX": ""}}}
	if got := p.Check(); len(got) != 3 {
		t.Errorf("got %q", got)
	}
	if got := (&Project{Critical: []string{"a"}, Targets: []string{"windows/amd64"}}).Check(); len(got) != 0 {
		t.Errorf("got %q", got)
	}
}

// go would take what a target does not say from this PC.
func TestTargetsAreSystems(t *testing.T) {
	for _, bad := range []string{"darwin", "darwin/", "/arm64", "windows/amd64/x", " windows/amd64", ""} {
		if got := (&Project{Critical: []string{"a"}, Targets: []string{"windows/amd64", bad}}).Check(); len(got) != 1 {
			t.Errorf("%q: %q", bad, got)
		}
	}
}

// What evidence.json leaves out must not count as good.
func TestEvidenceCheck(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.json")
	for text, want := range map[string]string{
		`{"reviews": [{"date": "2026-01-01", "what": "x", "serious": 0}, {"date": "2026-01-01", "what": "y", "serious": 1}]}`: "",
		`{"reviews": [{"date": "2026-01-01", "what": "x"}]}`:                                                                  "how many serious defects",
		`{"reviews": [{"date": "2026-01-01", "what": "x", "serious": null}]}`:                                                 "how many serious defects",
		`{"reviews": [{"date": "1.2.2026", "what": "x", "serious": 0}]}`:                                                      "no date",
		`{"reviews": [{"date": "2026-02-01", "serious": 0}, {"date": "2026-01-01", "serious": 1}]}`:                           "behind a newer one",
		`{"defects": [{"date": "1.2.2026", "what": "x"}]}`:                                                                    "no date",
		`{"realUseSince": "2026"}`:        "no date",
		`{"checklist": {"passed": "no"}}`: "no date",
		`{"operations": [{"name": "save", "tests": {"crash": "n/a: ", "cancel": "n/a: a reason"}}]}`: "save, crash",
	} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		var e Evidence
		if err := ReadJSON(path, &e); err != nil {
			t.Fatal(err)
		}
		got := e.Check()
		if want == "" && len(got) != 0 || want != "" && (len(got) != 1 || !strings.Contains(got[0], want)) {
			t.Errorf("%s: %q, want %q", text, got, want)
		}
	}
	if err := os.WriteFile(path, []byte(`{"reviews": [{"date": "2026-01-01", "seriuos": 1}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ReadJSON(path, &Evidence{}); err == nil || !strings.Contains(err.Error(), "seriuos") {
		t.Errorf("a misspelled field of a review: %v", err)
	}
	for name, text := range map[string]string{
		"behind a brace too many": `{"reviews": []}, "defects": [{"date": "2026-01-01", "what": "x"}]}`,
		"reviews twice":           `{"reviews": [{"date": "2026-01-01", "serious": 1}], "reviews": []}`,
		"serious twice":           `{"reviews": [{"date": "2026-01-01", "serious": 1, "serious": 0}]}`,
		"Serious and serious":     `{"reviews": [{"date": "2026-01-01", "serious": 1, "Serious": 0}]}`,
	} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := ReadJSON(path, &Evidence{}); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestReadJSONRefusesUnknownFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.json")
	if err := WriteJSON(path, map[string]any{"gate": "CI", "criticl": []string{"a"}}); err != nil {
		t.Fatal(err)
	}
	if err := ReadJSON(path, &Project{}); err == nil || !strings.Contains(err.Error(), "criticl") {
		t.Errorf("got %v", err)
	}
	var e Evidence
	if err := WriteJSON(path, &e); err != nil {
		t.Fatal(err)
	}
	if err := ReadJSON(path, &e); err != nil {
		t.Error(err)
	}
}

// mature returns a project that meets every condition on the day it returns.
func mature() (*Project, *Results, *Evidence, time.Time) {
	p := &Project{Gate: "CI", Targets: []string{"windows/amd64"}, Critical: []string{"a", "b"}, Support: []string{"tools"}, Profiles: []string{"mac"},
		Exceptions: []Exception{{Over{"a/x.go f", Complexity, 30}, "one list"}}}
	r := &Results{
		Commit: "abc1234", Date: "2026-12-24", Checks: map[string][]string{},
		Size:     Size{Files: 2, Functions: 5, Over: []Over{{"a/x.go f", Complexity, 30}}},
		Coverage: map[string]Coverage{"a": {100, 90}, "b": {100, 95}, "c": {200, 115}, "tools": {900, 0}},
		Profiles: []string{"mac"},
		Mutation: map[string]*Mutation{"a": {Source: "1", Total: 300, Tried: 150, Killed: 120, Survived: []string{"x.go:1 f: not (`a`)"}}, "b": {Source: "2", Total: 10, Tried: 10, Killed: 8}},
		Sources:  map[string]string{"a": "1", "b": "2"},
		Tests:    []string{"a TestCrash"},
	}
	for _, name := range CheckNames {
		r.Checks[name] = []string{}
	}
	e := &Evidence{
		Reviews:      []Review{{"2026-01-01", "first", 3, "R-1"}, {"2026-02-01", "second", 0, ""}, {"2026-03-01", "third", 0, ""}},
		RealUseSince: "2026-01-01", Checklist: Checklist{"LIST.md", "2026-04-01"},
		Operations: []Operation{{"delete", map[string]string{"crash": "a TestCrash", "disk full": "n/a: writes nothing", "drive missing": "a TestCrash", "cancel": "a TestCrash"}}},
	}
	return p, r, e, time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC) // 90 days
}

func TestLevels(t *testing.T) {
	for _, c := range []struct {
		name string
		do   func(*Project, *Results, *Evidence)
		want int
	}{
		{"everything met", func(*Project, *Results, *Evidence) {}, 4},
		{"no gate", func(p *Project, _ *Results, _ *Evidence) { p.Gate = "" }, 0},
		{"a finding", func(_ *Project, r *Results, _ *Evidence) { r.Checks["vet"] = []string{"x"} }, 0},
		{"a check that did not run", func(_ *Project, r *Results, _ *Evidence) { delete(r.Checks, "deadcode") }, 0},
		{"a function grew past its exception", func(_ *Project, r *Results, _ *Evidence) { r.Size.Over[0].Value = 31 }, 1},
		{"a long file", func(_ *Project, r *Results, _ *Evidence) {
			r.Size.Over = append(r.Size.Over, Over{"b/x.go", FileLines, 501})
		}, 1},
		{"total coverage", func(_ *Project, r *Results, _ *Evidence) { r.Coverage["c"] = Coverage{200, 114} }, 1},
		{"a critical package", func(_ *Project, r *Results, _ *Evidence) { r.Coverage["a"] = Coverage{100, 89} }, 1},
		{"a critical package without a result", func(_ *Project, r *Results, _ *Evidence) { delete(r.Coverage, "b") }, 1},
		{"the profile of the Mac is missing", func(_ *Project, r *Results, _ *Evidence) { r.Profiles = nil }, 1},
		{"a file in no profile", func(_ *Project, r *Results, _ *Evidence) { r.Unmeasured = []string{"c/x_darwin.go"} }, 1},
		{"mutants", func(_ *Project, r *Results, _ *Evidence) { r.Mutation["a"].Killed = 47 }, 2},
		{"mutants of old code", func(_ *Project, r *Results, _ *Evidence) { r.Sources["b"] = "3" }, 2},
		{"mutants that could not run", func(_ *Project, r *Results, _ *Evidence) { r.Mutation["b"].Error = "x" }, 2},
		{"no checks", func(_ *Project, r *Results, _ *Evidence) { r.Checks = nil }, 0},
		{"no mutants at all", func(_ *Project, r *Results, _ *Evidence) { r.Mutation = nil }, 2},
		{"a failure test that is gone", func(_ *Project, r *Results, _ *Evidence) { r.Tests = nil }, 2},
		{"no operations", func(_ *Project, _ *Results, e *Evidence) { e.Operations = nil }, 2},
		{"no operations, with a reason", func(_ *Project, _ *Results, e *Evidence) { e.Operations, e.NoOperations = nil, "a library" }, 4},
		{"no operations, with an empty reason", func(_ *Project, _ *Results, e *Evidence) { e.Operations, e.NoOperations = nil, " " }, 2},
		{"the last review found something", func(_ *Project, _ *Results, e *Evidence) { e.Reviews[2].Serious = 1 }, 2},
		{"no review", func(_ *Project, _ *Results, e *Evidence) { e.Reviews = nil }, 2},
		{"one clean review only", func(_ *Project, _ *Results, e *Evidence) { e.Reviews[1].Serious = 1 }, 3},
		{"the checklist", func(_ *Project, _ *Results, e *Evidence) { e.Checklist.Passed = "" }, 3},
		{"89 days", func(_ *Project, _ *Results, e *Evidence) { e.RealUseSince = "2026-01-02" }, 3},
		{"a defect in use", func(_ *Project, _ *Results, e *Evidence) { e.Defects = []Defect{{"2026-02-01", "x"}} }, 3},
		{"not in use", func(_ *Project, _ *Results, e *Evidence) { e.RealUseSince = "" }, 3},
		{"not in use, with a defect", func(_ *Project, _ *Results, e *Evidence) {
			e.RealUseSince, e.Defects = "", []Defect{{Date: "2025-01-01"}}
		}, 3},
	} {
		p, r, e, today := mature()
		c.do(p, r, e)
		if got := Level(Conditions(p, r, e, today)); got != c.want {
			t.Errorf("%s: level %d, want %d", c.name, got, c.want)
		}
	}
}

// Files for another system that no profile covers are named, and the coverage of their packages is unknown.
func TestUnmeasuredFiles(t *testing.T) {
	p, r, e, today := mature()
	r.Unmeasured = []string{"a/x_darwin.go", "c/x_darwin.go"}
	got := coverage(p, r)
	if got[0].Value != "75.0 %, without 2 files for another system" || got[1].Value != "2 of 2, without 1 files for another system" ||
		got[0].State != Unknown || got[1].State != Unknown {
		t.Errorf("got %+v", got)
	}
	if text := Report("x", p, r, e, today); !strings.Contains(text, "no coverage profile:\n\n- `a/x_darwin.go`\n- `c/x_darwin.go`\n") {
		t.Errorf("report:\n%s", text)
	}
	r.Unmeasured = []string{"c/x_darwin.go"}
	if got := coverage(p, r); got[0].State != Unknown || got[1].State != Met {
		t.Errorf("not in a critical package: %+v", got)
	}
}

// The packages count by their number of mutants, not of those that were tried.
func TestScoreIsWeighted(t *testing.T) {
	p, r, _, _ := mature()
	r.Mutation["a"].Killed, r.Mutation["b"].Killed = 150, 0
	if got, missing := Score(p, r); got < 96.7 || got > 96.8 || missing != nil {
		t.Errorf("got %v, %v", got, missing)
	}
}

// A result of a few mutants, tried with -n, says too little.
func TestTooFewMutants(t *testing.T) {
	for _, c := range []struct {
		total, tried int
		missing      bool
	}{{300, 150, false}, {300, 149, true}, {10, 10, false}, {10, 9, true}, {10, 0, true}, {0, 0, false}} {
		p, r, _, _ := mature()
		r.Mutation["b"].Total, r.Mutation["b"].Tried, r.Mutation["b"].Killed = c.total, c.tried, c.tried
		if _, missing := Score(p, r); slices.Contains(missing, "b") != c.missing {
			t.Errorf("%d of %d: missing %v", c.tried, c.total, missing)
		}
		noticed, _ := mutationCells(r.Mutation["b"], "2")
		if few := strings.Contains(noticed, "too few tried") || noticed == "none tried"; few != c.missing {
			t.Errorf("%d of %d: %s", c.tried, c.total, noticed)
		}
	}
}

func TestReport(t *testing.T) {
	p, r, e, today := mature()
	r.Checks["vet"] = []string{"x.go:1: a|b"}
	r.Size.Over = append(r.Size.Over, Over{"b/x.go g", Lines, 130}, Over{"b/x.go h", Lines, 140})
	p.Exceptions = append(p.Exceptions, Exception{Over{"b/x.go i", Lines, 130}, "x"})
	r.Mutation["b"].Source = "old"
	r.Tests = nil
	text := Report("demo", p, r, e, today)
	for _, want := range []string{
		"**Level 0 (below Clean).**", "| 2 | Functions over 100 lines | 0 without a reason | 2 | **open** |",
		"0, and 1 with a reason", "| `a` | 90.0 % | 80 % | 150 of 300 |", "80 %, out of date",
		"| `b/x.go h` | 140 lines |\n| `b/x.go g` | 130 lines |", "- `b/x.go i` (lines)", "`a TestCrash` does not exist",
		"n/a: writes nothing", `a\|b`, "- `x.go:1 f: not ('a')`", "| 2026-01-01 | first | 3 | R-1 |",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in\n%s", want, text)
		}
	}
}

func TestSampleFollowsCodeAndTests(t *testing.T) {
	var all, moved []Mutant
	for i := range 50 {
		m := Mutant{ID: i + 1, File: "a.go", Func: "f", Line: i, What: strings.Repeat("x", i%25)} // each twice
		all = append(all, m)
		m.Line, m.ID = m.Line+100, m.ID+7
		moved = append(moved, m)
	}
	a, b := Sample(all, 10, "s"), Sample(moved, 10, "s")
	if len(a) != 10 || len(Sample(all, 99, "s")) != 50 {
		t.Fatalf("%d and %d mutants", len(a), len(Sample(all, 99, "s")))
	}
	if slices.Equal(a, Sample(all, 10, "other tests")) {
		t.Error("other tests get the same mutants")
	}
	for i := range a {
		if b[i].ID != a[i].ID+7 {
			t.Errorf("mutant %d: %v became %v", i, a[i], b[i])
		}
	}
}

// What is written where, on code with several mutants at one place.
func TestInstrument(t *testing.T) {
	src := `package p

const small = 1 < 2

func f(a, b int, ok bool) (int, error) {
	if !ok { // a comment
		return 0, errFirst
	}
	if a < b && ok {
		g(a)
		log.Print(a)
		panic("x")
	}
	for a++; a < 3; a++ {
		b = a
	}
	x := func() bool { return a == b }
	_ = x
	return a, nil
}
`
	var in Instrumenter
	out, err := in.File("p.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "p.go", out, 0); err != nil {
		t.Fatalf("%v in\n%s", err, out)
	}
	var got []string
	for _, m := range in.Mutants {
		got = append(got, m.String())
	}
	want := []string{
		"p.go:6 f: not (!ok)",
		"p.go:7 f: return nil for the error errFirst",
		"p.go:9 f: a < b && ok with ||",
		"p.go:9 f: a < b with <=",
		"p.go:9 f: not (a < b)",
		"p.go:10 f: without g(a)",
		"p.go:14 f: a < 3 with <=",
		"p.go:14 f: not (a < 3)",
		"p.go:15 f: without b = a",
		"p.go:17 f: not (a == b)",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got\n%s", strings.Join(got, "\n"))
	}
	if !strings.Contains(string(out), "const small = 1 < 2\n") {
		t.Error("a constant was changed")
	}

	if !in.DropAt("p.go", 10) || len(in.Usable()) != len(want)-1 || in.DropAt("p.go", 3) || in.DropAt("q.go", 10) {
		t.Errorf("dropped: %v", in.Drop)
	}
	in.Mutants = nil
	if out, _ = in.File("p.go", []byte(src)); !strings.Contains(string(out), "\n\t\tg(a)\n") {
		t.Errorf("the dropped mutant is still there:\n%s", out)
	}
	if _, err := in.File("p.go", []byte("package")); err == nil {
		t.Error("a broken file was accepted")
	}
}

// Variables of the package are changed too, and so are the functions in them.
func TestInstrumentVariables(t *testing.T) {
	src := "package p\n\nvar big = size > 3\n\nvar table = map[string]func(int) error{\n\t\"a\": func(n int) error {\n\t\tif n < 1 {\n\t\t\treturn errSmall\n\t\t}\n\t\treturn nil\n\t},\n}\n"
	var in Instrumenter
	out, err := in.File("p.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "p.go", out, 0); err != nil {
		t.Fatalf("%v in\n%s", err, out)
	}
	var got []string
	for _, m := range in.Mutants {
		got = append(got, m.String())
	}
	want := []string{
		"p.go:3 big: size > 3 with >=",
		"p.go:3 big: not (size > 3)",
		"p.go:7 table: n < 1 with <=",
		"p.go:7 table: not (n < 1)",
		"p.go:8 table: return nil for the error errSmall",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got\n%s", strings.Join(got, "\n"))
	}
}

// A reason for having no operations is in the report, and can't hide some.
func TestNoOperations(t *testing.T) {
	p, r, e, now := mature()
	if bad := e.Check(); len(bad) != 0 {
		t.Errorf("operations without such a reason: %q", bad)
	}
	e.NoOperations = "a library"
	if bad := e.Check(); len(bad) != 1 {
		t.Errorf("a reason, and operations all the same: %q", bad)
	}
	e.Operations = nil
	if bad := e.Check(); len(bad) != 0 {
		t.Errorf("a reason: %q", bad)
	}
	text := Report("x", p, r, e, now)
	if !strings.Contains(text, "No operation changes files of the user: a library") || strings.Contains(text, "| Operation |") {
		t.Errorf("the report:\n%s", text)
	}
}
