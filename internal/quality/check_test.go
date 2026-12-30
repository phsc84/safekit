package quality

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/phsc84/safekit/internal/measure"
	"github.com/phsc84/safekit/internal/testproject"
)

const projectJSON = `{"gate": "CI", "targets": ["` + testproject.System + `"], ` + testproject.ToolSettings + `,
	"skip": ["tools"], "support": [], "critical": ["a"], "exceptions": []}`

// small writes a project with one package and everything check needs.
func small(t *testing.T, more map[string]string) string {
	t.Helper()
	files := testproject.Tools()
	for name, text := range map[string]string{
		"a/a.go":                     "package a\n\nfunc A(n int) bool { return n > 1 }\n\nfunc B() int { return 2 }\n",
		"a/a_test.go":                "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {\n\tif A(1) || !A(2) {\n\t\tt.Error(\"wrong\")\n\t}\n}\n",
		"docs/quality/project.json":  projectJSON,
		"docs/quality/evidence.json": `{"operations": [{"name": "save", "tests": {"crash": "a TestA", "cancel": "a TestGone"}}]}`,
	} {
		files[name] = text
	}
	for name, text := range more {
		files[name] = text
	}
	return testproject.New(t, files)
}

func results(t *testing.T) measure.Results {
	t.Helper()
	var r measure.Results
	if err := measure.ReadJSON(filepath.Join("docs", "quality", "results.json"), &r); err != nil {
		t.Fatal(err)
	}
	return r
}

// A complete measurement: what the tools say, the coverage of the tests and of
// another profile, the commit, and the tests that evidence.json names.
func TestCheck(t *testing.T) {
	root := small(t, map[string]string{
		"gui.cover": "mode: set\nex.org/m/a/a.go:3.22,3.36 1 0\nex.org/m/a/a.go:5.16,5.26 1 1\n",
		// Found by the real tools: gofmt, vet. By the others: what say/ holds.
		"b/b.go":            "package b\n\nvar x int\n\nfunc F()  { x = x }\n",
		"say/staticcheck":   "b/b.go:5:1: bad (SA1)\n",
		"say/govulncheck":   "Scanning\nVulnerability #1: GO-1\nMore about it\n",
		"say/deadcode-test": "b/b.go:5:6: unreachable func: F\n",
	})
	testproject.Commit(t)
	if err := Run([]string{"check", "-profile", "gui=gui.cover"}); err != nil {
		t.Fatal(err)
	}
	r := results(t)
	want := map[string]string{"gofmt": "b.go", "staticcheck": "SA1", "govulncheck": "Vulnerability #1: GO-1", "deadcode": "b/b.go F"}
	for name, text := range want {
		if found := r.Checks[name]; len(found) != 1 || !strings.Contains(found[0], text) {
			t.Errorf("%s: %q, want %q", name, found, text)
		}
	}
	if !slices.ContainsFunc(r.Checks["vet"], func(s string) bool { return strings.Contains(s, "self-assignment") }) {
		t.Errorf("vet: %q", r.Checks["vet"])
	}
	if len(r.Checks["tests"]) != 0 || r.Coverage["a"].Percent() != 100 || !slices.Equal(r.Profiles, []string{"gui"}) {
		t.Errorf("tests %q, coverage %v, profiles %q", r.Checks["tests"], r.Coverage, r.Profiles)
	}
	if !slices.Equal(r.Tests, []string{"a TestA"}) {
		t.Errorf("tests that evidence.json names and that exist: %q", r.Tests)
	}
	if len(r.Commit) != 7 || r.Date == "" || r.Sources["a"] == "" || r.Size.Files != 2 {
		t.Errorf("commit %q, date %q, sources %v, size %+v", r.Commit, r.Date, r.Sources, r.Size)
	}
	if out := testproject.Printed(t); !strings.Contains(out, "Level 0. Report: docs/quality/REPORT.md") {
		t.Errorf("printed\n%s", out)
	}
	report, err := os.ReadFile(filepath.Join(root, "docs", "quality", "REPORT.md"))
	if err != nil || !strings.HasPrefix(string(report), "# m: quality report") || !strings.Contains(string(report), "**Level 0") {
		t.Errorf("report: %v\n%.300s", err, report)
	}
}

// Clean tools have no findings, whatever they print about downloads; a test
// that fails is one, and a changed file is named with the commit.
func TestCheckWithAFailingTest(t *testing.T) {
	small(t, map[string]string{"docs/quality/results.json": `{"profiles": ["gui"]}`})
	testproject.Commit(t)
	testproject.Write(t, ".", map[string]string{"a/b_test.go": "package a\n\nimport \"testing\"\n\nfunc TestB(t *testing.T) { t.Error(\"no\") }\n"})
	if err := Run([]string{"check"}); err != nil {
		t.Fatal(err)
	}
	r := results(t)
	for _, name := range []string{"gofmt", "vet", "staticcheck", "govulncheck", "deadcode"} {
		if found, ok := r.Checks[name]; !ok || len(found) != 0 {
			t.Errorf("%s: %q, %v", name, found, ok)
		}
	}
	if !slices.ContainsFunc(r.Checks["tests"], func(s string) bool { return strings.HasPrefix(s, "--- FAIL: TestB") }) {
		t.Errorf("tests: %q", r.Checks["tests"])
	}
	if out := testproject.Printed(t); !strings.Contains(out, "b_test.go:5: no") {
		t.Errorf("why the test fails was not printed:\n%s", out)
	}
	if len(r.Profiles) != 0 {
		t.Errorf("a profile of the last measurement still counts: %q", r.Profiles)
	}
	if !strings.HasSuffix(r.Commit, " with changes") {
		t.Errorf("commit %q", r.Commit)
	}
}

// A measurement that can't be complete is an error and leaves no results.
func TestCheckStopsWhenItCannotMeasure(t *testing.T) {
	for name, c := range map[string]struct {
		files map[string]string
		args  []string
		want  string
	}{
		"code does not parse":  {files: map[string]string{"a/a.go": "package a\n\nfunc {\n"}, want: "a.go:3"},
		"critical is missing":  {files: map[string]string{"docs/quality/project.json": strings.Replace(projectJSON, `["a"]`, `["gone"]`, 1)}, want: "no Go files"},
		"tool without version": {files: map[string]string{"docs/quality/project.json": strings.Replace(projectJSON, `"staticcheck": "go tool"`, `"staticcheck": "ex.org/x"`, 1)}, want: "no version"},
		"profile without name": {args: []string{"-profile", "gone"}, want: "NAME=FILE"},
		"profile twice":        {args: []string{"-profile", "mac=x", "-profile", "mac=y"}, want: "mac has two files"},
		"argument":             {args: []string{"x"}, want: "unexpected argument"},
	} {
		t.Run(name, func(t *testing.T) {
			small(t, c.files)
			testproject.Commit(t)
			if err := Run(append([]string{"check"}, c.args...)); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("got %v, want %q", err, c.want)
			}
			if _, err := os.Stat("docs/quality/results.json"); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("results were written: %v", err)
			}
		})
	}
}

// A file for another target is measured by a profile of that system only. Until there is one, the coverage says
// nothing about it, and the report says so.
func TestFilesOfAnotherTargetNeedAProfile(t *testing.T) {
	small(t, map[string]string{
		"docs/quality/project.json": strings.Replace(projectJSON, `"support": []`, `"support": ["help"]`, 1),
		"a/x_plan9.go":              "package a\n\nfunc C() int { return 3 }\n",
		"a/y_plan9.go":              "package a\n\nconst D = 4\n", // nothing to measure
		"help/x_plan9.go":           "package help\n\nfunc C() int { return 3 }\n",
		"tools/x/x_plan9.go":        "package x\n\nfunc C() int { return 3 }\n",
		"mac":                       "mode: set\nex.org/m/a/x_plan9.go:3.16,3.26 1 1\n",
	})
	r, err := open()
	if err != nil {
		t.Fatal(err)
	}
	r.project.Targets = append(r.project.Targets, "plan9/amd64")
	for _, c := range []struct {
		profiles map[string]string
		want     []string
	}{{nil, []string{"a/x_plan9.go"}}, {map[string]string{"plan9": "mac"}, nil}} {
		r.results.Checks = map[string][]string{}
		if err := r.coverage(c.profiles); err != nil || !slices.Equal(r.results.Unmeasured, c.want) {
			t.Errorf("profiles %v: %q, %v; want %q", c.profiles, r.results.Unmeasured, err, c.want)
		}
	}
}

func TestCoverageProfileThatCannotBeRead(t *testing.T) {
	small(t, nil)
	r, err := open()
	if err != nil {
		t.Fatal(err)
	}
	r.results.Checks = map[string][]string{}
	// The last three are from another state of the code: with other blocks, and with a file that is gone.
	testproject.Write(t, ".", map[string]string{"old": "mode: set\nex.org/m/a/a.go:9.1,9.9 1 1\n", "older": "mode: set\nex.org/m/a/away.go:1.1,2.2 1 1\n",
		"a/x_plan9.go": "package a\n\nfunc C() int { return 3 }\n", "changed": "mode: set\nex.org/m/a/x_plan9.go:3.16,3.30 1 1\n", "current": "mode: set\nex.org/m/a/x_plan9.go:3.16,3.26 1 1\n"})
	if err := r.coverage(map[string]string{"plan9": "current"}); err != nil {
		t.Errorf("a file for another system: %v", err)
	}
	for file, want := range map[string]string{"gone": "gone", "go.mod": "go.mod", "old": "a/a.go has other blocks", "older": "away.go", "changed": "x_plan9.go"} {
		if err := r.coverage(map[string]string{"gui": file}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", file, err)
		}
	}
}

// In a workspace the project is still the one of the folder, and a new file counts whatever the settings of Git say.
func TestWorkspaceAndNewFiles(t *testing.T) {
	small(t, map[string]string{"other/go.mod": "module ex.org/other\n\ngo 1.27\n", "go.work": "go 1.27\n\nuse (\n\t.\n\t./other\n)\n"})
	testproject.Commit(t)
	t.Setenv("GOWORK", "")
	r, err := open()
	if err != nil || r.module != "ex.org/m" {
		t.Fatalf("%+v, %v", r, err)
	}
	if out, err := exec.Command("git", "config", "status.showUntrackedFiles", "no").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if id, err := r.commit(); err != nil || strings.Contains(id, "changes") {
		t.Errorf("nothing is changed: %q, %v", id, err)
	}
	testproject.Write(t, ".", map[string]string{"a/new.go": "package a\n"})
	if id, err := r.commit(); err != nil || !strings.HasSuffix(id, " with changes") {
		t.Errorf("with a new file: %q, %v", id, err)
	}
}

func TestCheckNeedsGit(t *testing.T) {
	small(t, nil)
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(must(os.Getwd())))
	if err := Run([]string{"check"}); err == nil || !strings.Contains(err.Error(), "git") {
		t.Errorf("got %v", err)
	}
}

func must(s string, err error) string {
	if err != nil {
		panic(err)
	}
	return s
}

// guard fails for what is new above a limit or grew, not for what was there.
func TestGuard(t *testing.T) {
	long := func(n int) map[string]string {
		return map[string]string{"a/long.go": "package a\n\nfunc Long() {\n" + strings.Repeat("\tB()\n", n) + "}\n"}
	}
	small(t, nil)
	testproject.Commit(t)
	if err := Run([]string{"guard"}); err != nil {
		t.Errorf("nothing is above a limit: %v", err)
	}
	if out := testproject.Printed(t); out != "No function or file went above a limit.\n" {
		t.Errorf("printed %q", out)
	}
	testproject.Write(t, ".", long(120))
	if err := Run([]string{"guard"}); err == nil || !strings.Contains(err.Error(), "1 places") {
		t.Errorf("a long function is new: %v", err)
	}
	if out := testproject.Printed(t); out != "a/long.go Long: lines 122\n" {
		t.Errorf("printed %q", out)
	}
	if err := measure.WriteJSON("docs/quality/results.json", measure.Results{Size: measure.Size{Over: []measure.Over{
		{Name: "a/long.go Long", Measure: measure.Lines, Value: 122}}}}); err != nil {
		t.Fatal(err)
	}
	if err := Run([]string{"guard"}); err != nil {
		t.Errorf("the function was there and did not grow: %v", err)
	}
	testproject.Write(t, ".", long(121))
	if err := Run([]string{"guard"}); err == nil {
		t.Error("the function grew")
	}
	if err := Run([]string{"guard", "x"}); err == nil || !strings.Contains(err.Error(), "no arguments") {
		t.Errorf("an argument: %v", err)
	}
	// Generated code has no limits, and a file that is gone is not read.
	testproject.Write(t, ".", map[string]string{"a/long.go": "// Code generated by x. DO NOT EDIT.\n\n" + long(200)["a/long.go"]})
	if err := os.Remove("a/a_test.go"); err != nil {
		t.Fatal(err)
	}
	if err := Run([]string{"guard"}); err != nil {
		t.Errorf("generated code: %v", err)
	}
}

func TestCallsThatCannotWork(t *testing.T) {
	small(t, nil)
	for _, args := range [][]string{nil, {"other"}} {
		if err := Run(args); ExitCode(err) != 2 {
			t.Errorf("%v: %v, exit code %d", args, err, ExitCode(err))
		}
		if out := testproject.Printed(t); !strings.HasPrefix(out, "Usage: go tool quality") {
			t.Errorf("%v: printed %q", args, out)
		}
	}
	if ExitCode(errors.New("x")) != 1 {
		t.Error("a command that failed is no wrong call")
	}
	commands := []string{"check", "guard", "report"}
	for name, text := range map[string]string{
		"evidence.json": `{"x": 1}`,
		"results.json":  `{`,
		"project.json":  `{"critical": []}`,
	} {
		path := filepath.Join("docs", "quality", name)
		before, readErr := os.ReadFile(path)
		testproject.Write(t, ".", map[string]string{"docs/quality/" + name: text})
		for _, command := range commands {
			if err := Run([]string{command}); err == nil {
				t.Errorf("%s with a broken %s", command, name)
			}
		}
		if readErr != nil {
			os.Remove(path)
		} else {
			testproject.Write(t, ".", map[string]string{"docs/quality/" + name: string(before)})
		}
	}
	if err := os.Remove("docs/quality/project.json"); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"guard"}, {"prepare", "-out", t.TempDir()}} {
		if err := Run(args); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%v without project.json: %v", args, err)
		}
	}
	testproject.Write(t, ".", map[string]string{"go.mod": "modul x\n"})
	if err := Run([]string{"guard"}); err == nil || !strings.Contains(err.Error(), "go list -m") {
		t.Errorf("a broken go.mod: %v", err)
	}
	t.Chdir(t.TempDir())
	if err := Run([]string{"guard"}); err == nil {
		t.Error("outside a module")
	}
}

// A tool with a version is taken from the folder of its version, and only
// installed when it is not there.
func TestTool(t *testing.T) {
	small(t, nil)
	cache := t.TempDir()
	goCache := must(output("", nil, "go", "env", "GOCACHE"))
	t.Setenv("GOCACHE", strings.TrimSpace(goCache))
	t.Setenv("GOPROXY", "off")
	if got, err := Tool(".", "lint", "go tool"); err == nil {
		t.Errorf("a tool go.mod does not name: %q", got)
	}
	t.Setenv("LocalAppData", cache)
	t.Setenv("XDG_CACHE_HOME", cache)
	if runtime.GOOS == "darwin" {
		t.Skip("the cache folder of a Mac can't be set")
	}
	if _, err := Tool(".", "lint", "ex.org/none/lint@v1.0.0"); err == nil || !strings.Contains(err.Error(), "go install") {
		t.Errorf("a tool that can't be installed: %v", err)
	}
	if out := testproject.Printed(t); !strings.Contains(out, "installing ex.org/none/lint@v1.0.0") {
		t.Errorf("printed %q", out)
	}
	exe := filepath.Join(cache, "quality-tools", "lint-1.0.0", "lint")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	if _, err := output("", nil, "go", "build", "-o", exe, "ex.org/tools/deadcode"); err != nil {
		t.Fatal(err)
	}
	if got, err := Tool(".", "lint", "ex.org/none/lint@v1.0.0"); err != nil || len(got) != 1 || !strings.EqualFold(got[0], exe) {
		t.Errorf("got %q, %v; want %s", got, err, exe)
	}
	if _, err := Tool(".", "lint", "ex.org/none/lint@v2.0.0"); err == nil {
		t.Error("another version counts as installed")
	}
}

// From prepare over run to merge, as on a GitHub runner. The sandbox may be
// left out here: these mutants only compute.
func TestMutantsFromPrepareToMerge(t *testing.T) {
	small(t, map[string]string{
		"docs/quality/project.json": strings.Replace(strings.Replace(projectJSON, `["a"]`, `["a", "where"]`, 1), "{", `{"sandbox": {
			"replace": {"where/where.go": "where/testdata/where.go.txt"}, "skip": {"TestOutside": "needs what the sandbox forbids"}}, `, 1),
		"where/where.go":              "package where\n\nfunc Sandbox() bool { return false }\n",
		"where/testdata/where.go.txt": "package where\n\nfunc Sandbox() bool { return true }\n",
		"a/where_test.go": "package a\n\nimport (\n\t\"testing\"\n\n\t\"ex.org/m/where\"\n)\n\n" +
			"func TestInside(t *testing.T) {\n\tif !where.Sandbox() {\n\t\tt.Error(\"the file was not replaced\")\n\t}\n}\n\n" +
			"func TestOutside(t *testing.T) {\n\tif where.Sandbox() {\n\t\tt.Error(\"the test was not skipped\")\n\t}\n}\n",
		// -src: a test finds the files of its package.
		"a/folder_test.go": "package a\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\n" +
			"func TestFolder(t *testing.T) {\n\tif _, err := os.Stat(\"a.go\"); err != nil {\n\t\tt.Error(err)\n\t}\n}\n",
	})
	r, err := open()
	if err != nil {
		t.Fatal(err)
	}
	if r.results.Sources, err = r.sources(); err != nil {
		t.Fatal(err)
	}
	r.results.Checks = map[string][]string{"vet": {}}
	if err := measure.WriteJSON(r.path("results.json"), &r.results); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	if err := Run([]string{"prepare", "-out", out, "-only", "a"}); err != nil {
		t.Fatal(err)
	}
	if text := testproject.Printed(t); !regexp.MustCompile(`(?m)^a: \d+ mutants, \d+ to try$`).MatchString(text) {
		t.Errorf("printed %q", text)
	}
	if _, err := os.Stat(filepath.Join(out, "where")); err == nil {
		t.Error("-only built another package too")
	}
	t.Setenv("GITHUB_ACTIONS", "true")
	t.Setenv("RUNNER_ENVIRONMENT", "github-hosted")
	testproject.Printed(t)
	if err := Run([]string{"run", "-src", "-j", "2", "-dir", out}); err != nil {
		t.Fatal(err)
	}
	if text := testproject.Printed(t); !regexp.MustCompile(`(?m)^a: \d+ of \d+ noticed`).MatchString(text) {
		t.Errorf("printed %q", text)
	}
	if err := Run([]string{"merge", out}); err != nil {
		t.Fatal(err)
	}
	merged := results(t)
	m := merged.Mutation["a"]
	if m == nil || m.Error != "" || m.Tried == 0 || m.Killed == 0 || m.Source != merged.Sources["a"] {
		t.Fatalf("got %+v", m)
	}
	if merged.Checks["vet"] == nil {
		t.Error("merge lost the other results")
	}
	if err := Run([]string{"run", "-dir", t.TempDir()}); err == nil || !strings.Contains(err.Error(), "no plan.json") {
		t.Errorf("run without prepare: %v", err)
	}

	other := filepath.Join(t.TempDir(), "other.json")
	if err := measure.WriteJSON(other, map[string]*measure.Mutation{"b": {}}); err != nil {
		t.Fatal(err)
	}
	for want, args := range map[string][]string{
		"needs the result files": {"merge"},
		"not a critical package": {"merge", other},
		"no result.json":         {"merge", t.TempDir()},
		"gone":                   {"merge", "gone"},
		"needs -out":             {"prepare"},
		"b is not a critical":    {"prepare", "-out", out, "-only", "b"},
		"unexpected argument":    {"prepare", "x"},
		"-target as":             {"prepare", "-out", out, "-target", "windows"},
		"-n of at least 1":       {"prepare", "-out", out, "-n", "-1"},
		"-j of at least 1":       {"run", "-dir", out, "-j", "0"},
	} {
		if err := Run(args); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%v: %v, want %q", args, err, want)
		}
	}
	if err := Run([]string{"run", "x"}); err == nil {
		t.Error("run with an argument")
	}
	testproject.Write(t, ".", map[string]string{"a/a_test.go": "package a\n\nfunc broken( {\n"})
	if err := Run([]string{"prepare", "-out", out}); err == nil || !strings.HasPrefix(err.Error(), "a: ") {
		t.Errorf("tests that don't compile: %v", err)
	}
}

// report rates again after a change of evidence.json, without measuring.
func TestReport(t *testing.T) {
	small(t, map[string]string{"docs/quality/results.json": `{"commit": "abc1234", "date": "2026-12-25"}`,
		"docs/quality/evidence.json": `{"reviews": [{"date": "2026-12-24", "what": "first", "serious": 2, "items": "X-1"}]}`})
	if err := Run([]string{"report"}); err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile("docs/quality/REPORT.md")
	if err != nil || !strings.Contains(string(text), "at `abc1234`") || !strings.Contains(string(text), "2 (2026-12-24)") {
		t.Errorf("%v\n%.900s", err, text)
	}
	if err := os.Remove("docs/quality/REPORT.md"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir("docs/quality/REPORT.md", 0o750); err != nil {
		t.Fatal(err)
	}
	if err := Run([]string{"report"}); err == nil {
		t.Error("the report can't be written: no error")
	}
}

// A test that passes only the first time says nothing about mutants, so the
// package gets no result.
func TestMutantsNeedTestsThatStillPassAfterwards(t *testing.T) {
	r := project(t, "package a\n\nfunc F(a int) bool { return a > 1 }\n", `package a

import (
	"os"
	"testing"
)

func TestOnce(t *testing.T) {
	F(1)
	if err := os.Mkdir("mark", 0o700); err != nil {
		t.Error(err)
	}
}
`)
	dir := t.TempDir()
	p, err := r.build("a", nil, dir, 60)
	if err != nil {
		t.Fatal(err)
	}
	m := trial{program: filepath.Join(dir, testBinary), dir: filepath.Join(r.root, "a")}.all(p, 1)
	if !strings.Contains(m.Error, "afterwards") || m.Killed != 0 {
		t.Errorf("got %+v", m)
	}
}

// Files of prepare and run that are damaged or missing are errors, or a result
// that says so; none counts as measured.
func TestDamagedFilesOfTheMutants(t *testing.T) {
	small(t, nil)
	t.Setenv("GITHUB_ACTIONS", "true")
	t.Setenv("RUNNER_ENVIRONMENT", "github-hosted")
	if err := Run([]string{"prepare", "-out", "go.mod"}); err == nil {
		t.Error("prepare into a file")
	}
	testproject.Write(t, ".", map[string]string{"bad/a/plan.json": "{", "bad/a/result.json": "{", "none/a/plan.json": `{"package": "a"}`})
	for _, command := range [][]string{{"run", "-dir", "bad"}, {"merge", "bad"}} {
		if err := Run(command); err == nil {
			t.Errorf("%v: no error", command)
		}
	}
	if err := Run([]string{"run", "-dir", "none"}); err != nil {
		t.Fatal(err)
	}
	var res map[string]*measure.Mutation
	if err := measure.ReadJSON("none/a/result.json", &res); err != nil || res["a"] == nil || res["a"].Error == "" {
		t.Errorf("without a test program: %+v, %v", res["a"], err)
	}
}

// A tool runs for the system asked for. One that fails and says nothing did not
// work; that is no result without findings.
func TestFindings(t *testing.T) {
	small(t, map[string]string{"say/staticcheck": "for $GOOS and $GOARCH, cgo $CGO_ENABLED\n\n", "say/govulncheck": "Scanning\n"})
	r, err := open()
	if err != nil {
		t.Fatal(err)
	}
	tool := func(name string) []string {
		command, err := Tool(".", name, "go tool")
		if err != nil {
			t.Fatal(err)
		}
		return append(command, "./...")
	}
	got, err := r.findings("staticcheck", "plan9/386", tool("staticcheck"))
	if err != nil || !slices.Equal(got, []string{"for plan9 and 386, cgo 0"}) {
		t.Errorf("got %q, %v", got, err)
	}
	if got, err := r.findings("govulncheck", testproject.System, tool("govulncheck")); err == nil {
		t.Errorf("a tool that did not work: %q", got)
	}
}

// go test that does not even start is no result without failures.
func TestCoverageNeedsGoTest(t *testing.T) {
	small(t, nil)
	r, err := open()
	if err != nil {
		t.Fatal(err)
	}
	r.results.Checks = map[string][]string{}
	t.Setenv("GOFLAGS", "-no-such-flag")
	if err := r.coverage(nil); err == nil || !strings.Contains(err.Error(), "no-such-flag") {
		t.Errorf("got %v", err)
	}
}

func TestOutput(t *testing.T) {
	got, err := output("", []string{"GOOS=plan9"}, "go", "env", "GOOS")
	if err != nil || strings.TrimSpace(got) != "plan9" {
		t.Errorf("got %q, %v", got, err)
	}
	if _, err := output("", nil, "go", "nonsense"); err == nil || !strings.Contains(err.Error(), "go nonsense: ") || !strings.Contains(err.Error(), "unknown command") {
		t.Errorf("got %v", err)
	}
}

// The first five lines that say what failed.
func TestFailure(t *testing.T) {
	log := "=== RUN TestA\n--- FAIL: TestA (0.0s)\n    a_test.go:5: wrong\nother\npanic: x\n"
	if got := failure(log); got != "--- FAIL: TestA (0.0s) / a_test.go:5: wrong / panic: x" {
		t.Errorf("got %q", got)
	}
	if got := failure(strings.Repeat("panic: x\n", 9)); strings.Count(got, "panic") != 5 {
		t.Errorf("got %q", got)
	}
	if got := failure("PASS\n\nException 0xc0000005\nPC=1\n"); got != "PASS / Exception 0xc0000005 / PC=1" {
		t.Errorf("got %q", got)
	}
	if got := failure(""); got != "" {
		t.Errorf("got %q", got)
	}
	ctx, cancel := context.WithCancel(t.Context())
	if got := late(ctx); got != "" {
		t.Errorf("got %q", got)
	}
	cancel()
	if got := late(ctx); got != ", stopped after its time limit" {
		t.Errorf("got %q", got)
	}
}

// A tool that crashes ends the measurement: its part must not count as clean.
func TestCheckStopsWhenAToolCrashes(t *testing.T) {
	small(t, map[string]string{"say/govulncheck": "Scanning\n"}) // no finding, but an exit code
	testproject.Commit(t)
	if err := Run([]string{"check"}); err == nil || !strings.HasPrefix(err.Error(), "govulncheck "+testproject.System) {
		t.Errorf("got %v", err)
	}
}

// What go vet says without finding anything, such as downloads, is no finding;
// what it finds is.
func TestVetWithoutFindings(t *testing.T) {
	small(t, map[string]string{"quiet/main.go": "package main\n\nfunc main() { println(\"go: downloading x\") }\n"})
	r, err := open()
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]int{"vet": 0, "govulncheck": 0, "staticcheck": 1} {
		if got, err := r.findings(name, "", []string{"go", "run", "./quiet"}); err != nil || len(got) != want {
			t.Errorf("%s: %q, %v; want %d", name, got, err, want)
		}
	}
}

// The files are those Git knows; without Git, nothing is measured. Two results
// of the same state are the same text, so lists have an order.
func TestFilesAndTestsHaveAnOrder(t *testing.T) {
	small(t, map[string]string{
		"docs/quality/evidence.json": `{"operations": [{"name": "save", "tests": {"crash": "b TestB", "cancel": "a TestA", "disk full": "b TestB", "drive missing": "a TestA2"}}, {"name": "load", "tests": {"crash": "a TestGone", "cancel": "a helper"}}]}`,
		"a/z_test.go":                "package a\n\nimport \"testing\"\n\nfunc TestA2(t *testing.T) {}\n\nfunc TestA(t *testing.T) {}\n",
		"b/b_test.go":                "package b\n\nimport \"testing\"\n\nfunc TestB(t *testing.T) {}\n",
		"a/a_test.go":                "package a\n\nfunc helper() {}\n\n/*\nfunc TestGone(t *testing.T) {}\n*/\n",
	})
	r, err := open()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(must(os.Getwd())))
	if _, err := r.size(); err == nil {
		t.Error("size without Git")
	}
	if _, err := r.tests(); err == nil {
		t.Error("tests without Git")
	}
	testproject.Commit(t)
	got, err := r.tests()
	if err != nil || !slices.Equal(got, []string{"a TestA", "a TestA2", "b TestB"}) {
		t.Errorf("got %q, %v", got, err)
	}
	r.results.Checks = map[string][]string{}
	testproject.Write(t, ".", map[string]string{"p": "mode: set\n"})
	if err := r.coverage(map[string]string{"z": "p", "mac": "p", "gui": "p", "b": "p"}); err != nil || !slices.Equal(r.results.Profiles, []string{"b", "gui", "mac", "z"}) {
		t.Errorf("profiles %q, %v", r.results.Profiles, err)
	}
}

// -n limits the mutants, and each package gets the reason when it has no result.
func TestPrepareAFewMutants(t *testing.T) {
	small(t, map[string]string{"a/bad_test.go": "package a\n\nimport \"testing\"\n\nfunc TestBad(t *testing.T) { t.Error(\"always\") }\n"})
	if err := Run([]string{"prepare", "-out", "out", "-n", "1"}); err != nil {
		t.Fatal(err)
	}
	if out := testproject.Printed(t); !strings.Contains(out, " mutants, 1 to try") {
		t.Errorf("printed %q", out)
	}
	t.Setenv("GITHUB_ACTIONS", "true")
	t.Setenv("RUNNER_ENVIRONMENT", "github-hosted")
	if err := Run([]string{"run", "-src", "-dir", "out"}); err != nil {
		t.Fatal(err)
	}
	if out := testproject.Printed(t); !strings.Contains(out, "a: the tests fail without a mutant: TestBad: ") || !strings.Contains(out, "always") {
		t.Errorf("printed %q", out)
	}
}

// A file counts whatever its name is; one that is deleted, but still in Git,
// does not.
func TestEveryFileCounts(t *testing.T) {
	small(t, map[string]string{"a/two words.go": "package a\n", "a/grün.go": "package a\n", "a/gone.go": "package a\n"})
	testproject.Commit(t)
	if err := os.Remove("a/gone.go"); err != nil {
		t.Fatal(err)
	}
	r, err := open()
	if err != nil {
		t.Fatal(err)
	}
	files, err := r.goFiles()
	if err != nil || !slices.Contains(files, "a/two words.go") || !slices.Contains(files, "a/grün.go") || slices.Contains(files, "a/gone.go") {
		t.Errorf("got %q, %v", files, err)
	}
}

// What deadcode says when it fails is no list of functions: as the list of one
// system, it would hide what the others have found.
func TestDeadcodeThatFails(t *testing.T) {
	small(t, map[string]string{"say/deadcode": "deadcode: no main packages\n"})
	r, err := open()
	if err != nil {
		t.Fatal(err)
	}
	fails := []string{"go", "run", "./gone"}
	if got, err := r.findings("deadcode", "", fails); err == nil {
		t.Errorf("no error, but %q", got)
	}
	if got, err := r.findings("vet", "", fails); err != nil || len(got) == 0 {
		t.Errorf("vet: %q, %v", got, err)
	}
}

// A mutant whose test program does not start has not been noticed by a test:
// the package has no result.
func TestMutantThatCannotBeTried(t *testing.T) {
	r := project(t, "package a\n\nfunc F(a int) bool { return a > 1 }\n", `package a

import (
	"os"
	"testing"
)

func TestF(t *testing.T) {
	F(1)
	if err := os.Rename(os.Getenv("PROGRAM"), os.Getenv("PROGRAM")+".away"); err != nil {
		t.Error(err)
	}
}
`)
	dir := t.TempDir()
	p, err := r.build("a", nil, dir, 60)
	if err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(dir, testBinary)
	t.Setenv("PROGRAM", program)
	m := trial{program: program}.all(p, 1)
	if !strings.Contains(m.Error, errNotRun.Error()) || m.Killed != 0 {
		t.Errorf("got %+v", m)
	}
	if err := os.WriteFile(program, []byte("no program"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := (trial{program: program}).once([]string{"TestF"}, 1, "", time.Second); !errors.Is(err, errNotRun) {
		t.Errorf("a file that is no program: %v", err)
	}
}
