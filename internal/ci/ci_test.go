package ci

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/phsc84/safekit/internal/check"
	"github.com/phsc84/safekit/internal/measure"
	"github.com/phsc84/safekit/internal/testproject"
)

// project writes a module with these files and makes it the current folder.
func project(t *testing.T, files map[string]string) string {
	t.Helper()
	all := map[string]string{
		"docs/quality/project.json": `{"targets": ["windows/amd64"], "support": ["internal/testutil"], "critical": ["a"]}`,
		"scripts/ci/ci.json":        `{"out": "sandbox/ci", "fuzztime": "30s"}`,
	}
	maps.Copy(all, files)
	return testproject.New(t, all)
}

func TestConfigRefusesWhatItCannotUse(t *testing.T) {
	for name, text := range map[string]string{
		"unknown field":   `{"out": "o", "fuzztime": "30s", "fuzz": true}`,
		"no out":          `{"fuzztime": "30s"}`,
		"out is all":      `{"out": "./", "fuzztime": "30s"}`,
		"out is above":    `{"out": "a/../..", "fuzztime": "30s"}`,
		"no fuzztime":     `{"out": "o"}`,
		"no time":         `{"out": "o", "fuzztime": "0s"}`,
		"fuzztime":        `{"out": "o", "fuzztime": "long"}`,
		"step of no job":  `{"out": "o", "fuzztime": "30s", "steps": [{"job": "lint", "name": "n", "run": ["go"]}]}`,
		"step, no name":   `{"out": "o", "fuzztime": "30s", "steps": [{"job": "gui", "run": ["go"]}]}`,
		"step, no action": `{"out": "o", "fuzztime": "30s", "steps": [{"job": "gui", "name": "n"}]}`,
	} {
		root := project(t, map[string]string{"scripts/ci/ci.json": text})
		if _, err := readConfig(root); err == nil {
			t.Errorf("%s: expected an error", name)
		}
		if code := Main([]string{"gui"}); code != 2 {
			t.Errorf("%s: exit code %d, want 2", name, code)
		}
	}
}

// A folder the runner did not make is never emptied.
func TestOutKeepsTheFilesOfOthers(t *testing.T) {
	t.Setenv("GITHUB_ACTIONS", "")
	const step = `{"out": "sandbox/ci", "fuzztime": "30s", "steps": [{"job": "gui", "name": "good", "run": ["go", "version"]}]}`
	root := project(t, map[string]string{"scripts/ci/ci.json": step, "gui/work.txt": "mine", "sandbox/ci/gui/old.log": "of a runner before the mark"})
	if code := Main([]string{"-out", ".", "gui"}); code != 2 {
		t.Errorf("exit code %d, want 2", code)
	}
	if b, err := os.ReadFile(filepath.Join(root, "gui", "work.txt")); string(b) != "mine" {
		t.Errorf("the file is gone: %v", err)
	}
	if entries, err := os.ReadDir(filepath.Join(root, "gui")); len(entries) != 1 {
		t.Errorf("written into the folder: %v, %v", entries, err)
	}
	other := t.TempDir()
	for _, out := range []string{"", other, other} { // the second time, other has the logs of the first
		if code := Main([]string{"-out", out, "gui"}); code != 0 {
			t.Errorf("-out %q: exit code %d", out, code)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "sandbox", "ci", "gui", "old.log")); err == nil {
		t.Error("the folder of ci.json is not emptied")
	}
}

func TestOwnSteps(t *testing.T) {
	t.Setenv("GITHUB_ACTIONS", "")
	root := project(t, map[string]string{
		"say/main.go": "package main\n\nimport \"os\"\n\nfunc main() {\n\tif len(os.Args) < 2 || os.WriteFile(os.Args[1], nil, 0o600) != nil {\n\t\tos.Exit(3)\n\t}\n}\n",
		"scripts/ci/ci.json": `{"out": "sandbox/ci", "fuzztime": "30s", "steps": [
			{"job": "gui", "name": "good", "run": ["go", "run", "./say", "{out}/made"]},
			{"job": "race", "name": "other job", "run": ["go", "run", "./say"]}]}`,
	})
	if code := Main([]string{"gui"}); code != 0 {
		t.Errorf("exit code %d, want 0", code)
	}
	if _, err := os.Stat(filepath.Join(root, "sandbox", "ci", "gui", "made")); err != nil {
		t.Errorf("{out} is not the folder of the job: %v", err)
	}

	r, err := newRunner("", 0)
	if err != nil {
		t.Fatal(err)
	}
	r.config.Steps = append(r.config.Steps, ownStep{Job: "gui", Name: "bad", Run: []string{"go", "run", "./say"}})
	if res := r.job("gui"); res.Status != check.Fail || !slices.Equal(res.Failed, []string{"bad"}) {
		t.Errorf("a step that fails: %+v", res)
	}
	r.config.Steps = []ownStep{{Job: "race", Name: "other job", Run: []string{"go", "version"}}}
	if res := r.job("gui"); res.Status != check.Skip || res.Reason == "" {
		t.Errorf("no step for the window: %+v", res)
	}
}

// The test job: go test, the floors and the benchmarks, each as ci.json says.
func TestTheTestJob(t *testing.T) {
	t.Setenv("GITHUB_ACTIONS", "")
	project(t, map[string]string{
		"a/a.go":             "package a\n\nfunc A() int { return 1 }\n\nfunc B() int { return 2 }\n",
		"a/a_test.go":        "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) { A() }\n\nfunc BenchmarkA(b *testing.B) { b.Fatal(\"it ran\") }\n",
		"floors.txt":         "a 60\n",
		"scripts/ci/ci.json": `{"out": "sandbox/ci", "fuzztime": "30s"}`,
	})
	r, err := newRunner("", 0)
	if err != nil {
		t.Fatal(err)
	}
	if res := r.job("test"); res.Status != check.Pass {
		t.Errorf("without floors and benchmarks: %+v", res)
	}
	r.config.Floors, r.config.Benchmarks = "floors.txt", true
	if res := r.job("test"); !slices.Equal(res.Failed, []string{"floors", "benchmarks"}) {
		t.Errorf("with a floor above the coverage and a benchmark that fails: %+v", res)
	}
	if out := testproject.Printed(t); !strings.Contains(out, "FAIL") || !strings.Contains(out, "total:") || !slices.ContainsFunc(r.failures, func(a check.Annotation) bool { return a.Title == "coverage floor" && strings.Contains(out, a.Message) }) {
		t.Errorf("annotations %+v, printed\n%s", r.failures, out)
	}
}

func TestDeadcode(t *testing.T) {
	root := project(t, map[string]string{"a/a.go": "package a\n", "a/w_windows.go": "package a\n", "internal/testutil/x.go": "package testutil\n"})
	r := &runner{root: root, project: measure.Project{Support: []string{"internal/testutil"}}}
	line := func(file, name string) string { return file + ":1:2: unreachable func: " + name + "\r\n" }
	windows := &task{target: "windows/amd64", out: line(`a\a.go`, "Nobody") + line(`a\a.go`, "ForTheMac") + line(`a\w_windows.go`, "OnlyWindows")}
	darwin := &task{target: "darwin/arm64", out: line("a/a.go", "Nobody")}
	if r.deadcode([]*task{windows, darwin}, nil) || !strings.Contains(r.failures[0].Message, "a/a.go Nobody") ||
		!strings.Contains(r.failures[0].Message, "a/w_windows.go OnlyWindows") || strings.Contains(r.failures[0].Message, "ForTheMac") {
		t.Errorf("unreachable on every system the file is built for: %+v", r.failures)
	}
	if out := testproject.Printed(t); !strings.Contains(out, "functions nothing calls:\na/a.go Nobody\na/w_windows.go OnlyWindows\n") {
		t.Errorf("printed %q", out)
	}
	r.failures = nil
	without := &task{out: line(`a\a.go`, "ForTests") + line(`internal\testutil\x.go`, "Fixture")}
	if r.deadcode([]*task{{}}, []*task{without}) || len(r.failures) != 1 || r.failures[0].Message != "a/a.go ForTests" {
		t.Errorf("only tests call it: %+v", r.failures)
	}
	if !r.deadcode([]*task{{}}, nil) {
		t.Error("nothing found")
	}
	testproject.Printed(t)
	if r.deadcode([]*task{{err: os.ErrPermission}}, nil) {
		t.Error("a run that failed counts as good")
	}
	if out := testproject.Printed(t); !strings.Contains(out, "did not run through") {
		t.Errorf("printed %q", out)
	}
}

// Every static check that fails is named, and the others still run.
func TestTogether(t *testing.T) {
	project(t, nil)
	r, err := newRunner("", 0)
	if err != nil {
		t.Fatal(err)
	}
	r.hosted = false
	r.together([]*task{
		{name: "good", command: []string{"go", "version"}},
		{name: "silent", command: []string{"go", "version"}, silent: true},
		{name: "bad", target: "darwin/arm64", command: []string{"go", "build", "./missing"}},
		{name: "target", target: "darwin/arm64", command: []string{"go", "env", "GOOS"}, silent: true},
	})
	slices.Sort(r.failed)
	if len(r.failed) != 3 || !strings.HasPrefix(r.failed[0], "bad darwin/arm64") || !strings.HasPrefix(r.failed[1], "silent") {
		t.Errorf("failed %q", r.failed)
	}
	if !slices.ContainsFunc(r.failures, func(a check.Annotation) bool { return strings.TrimSpace(a.Message) == "darwin" }) {
		t.Errorf("GOOS was not set: %+v", r.failures)
	}
}

// The fuzz job finds the targets itself, tries all of them, and names the
// input that failed.
func TestTheFuzzJob(t *testing.T) {
	t.Setenv("GITHUB_ACTIONS", "true")
	root := project(t, map[string]string{
		"a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc FuzzBad(f *testing.F) {\n\tf.Fuzz(func(t *testing.T, n int) {\n\t\tif n != 0 {\n\t\t\tt.Error(\"not zero\")\n\t\t}\n\t})\n}\n\nfunc FuzzGood(f *testing.F) { f.Fuzz(func(*testing.T, int) {}) }\n",
	})
	r, err := newRunner("", time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if res := r.job("fuzz"); !slices.Equal(res.Failed, []string{"fuzz"}) || len(r.failures) != 2 || !strings.Contains(r.failures[1].Message, "FuzzGood tried no input in 1ms") {
		t.Errorf("without time for a single input: %+v, %+v", res, r.failures)
	}
	if out := testproject.Printed(t); !strings.Contains(out, "FuzzBad tried no input in 1ms") {
		t.Errorf("printed\n%s", out)
	}
	res := check.JobResult{}
	for r.fuzztime = time.Second; r.fuzztime < 2*time.Minute && len(res.Notes) == 0; r.fuzztime *= 3 { // a busy computer needs longer
		testproject.Printed(t)
		res = r.job("fuzz")
	}
	if !slices.Equal(res.Failed, []string{"fuzz"}) || len(res.Notes) != 1 || !strings.Contains(res.Notes[0], "FuzzBad") {
		t.Errorf("%+v", res)
	}
	if !slices.ContainsFunc(r.failures, func(a check.Annotation) bool { return a.Title == "fuzz FuzzBad" && strings.Contains(a.Message, "FAIL") }) {
		t.Errorf("annotations: %+v", r.failures)
	}
	if out := testproject.Printed(t); !strings.Contains(out, "FuzzBad (ex.org/m/a)\nFuzzGood (ex.org/m/a)\n") || !strings.Contains(out, "\n== FuzzGood (ex.org/m/a)\n") {
		t.Errorf("printed\n%s", out)
	}
	if log, err := os.ReadFile(filepath.Join(root, "sandbox", "ci", "fuzz", "fuzz.log")); err != nil || !strings.Contains(string(log), "== FuzzGood") {
		t.Errorf("the target after the one that failed did not run: %v", err)
	}
	if err := os.Remove("a/a_test.go"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("a/a.go", []byte("package a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if res := r.job("fuzz"); !slices.Equal(res.Failed, []string{"list"}) {
		t.Errorf("no target at all means that the listing broke: %+v", res)
	}
}
