package ci

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/phsc84/safekit/internal/check"
	"github.com/phsc84/safekit/internal/testproject"
)

// The static job with the fake tools of testproject: a clean project passes,
// and each check that finds something is named.
func TestTheStaticJob(t *testing.T) {
	t.Setenv("GITHUB_ACTIONS", "")
	files := testproject.Tools()
	maps.Copy(files, map[string]string{
		"a/a.go":                     "package a\n",
		"docs/quality/project.json":  `{"targets": ["` + testproject.System + `"], ` + testproject.ToolSettings + `, "skip": ["tools"], "critical": ["a"]}`,
		"docs/quality/evidence.json": `{}`,
		"scripts/ci/ci.json":         `{"out": "sandbox/ci", "fuzztime": "30s", "testOnly": true}`,
	})
	project(t, files)
	testproject.Commit(t)
	r, err := newRunner("", 0)
	if err != nil {
		t.Fatal(err)
	}
	if res := r.job("static"); res.Status != check.Pass {
		t.Fatalf("a clean project: %+v", res)
	}

	testproject.Write(t, ".", map[string]string{
		"a/a.go":                "package a\n\nfunc  Long() {\n" + strings.Repeat("\tprintln()\n", 120) + "}\n",
		"say/staticcheck":       "a/a.go:3:1: bad\n",
		"say/govulncheck":       "Vulnerability #1: GO-1\n",
		"say/deadcode":          "a/a.go:3:6: unreachable func: Long\n",
		"scripts/licences.json": `{}`,
	})
	res := r.job("static")
	var failed []string
	for _, name := range res.Failed {
		name, _, _ = strings.Cut(name, " ") // without the system and the time
		failed = append(failed, name)
	}
	slices.Sort(failed)
	if want := []string{"deadcode", "gofmt", "govulncheck", "licences", "size", "staticcheck"}; !slices.Equal(failed, want) {
		t.Errorf("failed %q, want %q", failed, want)
	}
	if r.setupErr != nil {
		t.Errorf("findings are no error of the setup: %v", r.setupErr)
	}

	r.project.Tools = nil
	if res := r.job("static"); res.Status != check.Fail || r.setupErr == nil {
		t.Errorf("a tool without a version: %+v, %v", res, r.setupErr)
	}
}

// path makes PATH hold only go and what is in dir.
func path(t *testing.T, dir string) {
	t.Helper()
	exe, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+filepath.Dir(exe))
	if gcc, err := exec.LookPath("gcc"); err == nil && filepath.Dir(gcc) != dir {
		t.Skip("gcc is beside go")
	}
}

// Without a gcc the race job is skipped on a PC and fails on a CI runner. With
// one that does not work, it fails.
func TestTheRaceJob(t *testing.T) {
	t.Setenv("GITHUB_ACTIONS", "")
	project(t, map[string]string{
		"a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n",
		"gcc/main.go": "package main\n\nimport \"os\"\n\nfunc main() {\n\tprintln(\"no compiler\")\n\tif len(os.Args) != 2 || os.Args[1] != \"--version\" {\n\t\tos.Exit(1)\n\t}\n}\n",
	})
	bin := t.TempDir()
	path(t, bin)
	r, err := newRunner("", 0)
	if err != nil {
		t.Fatal(err)
	}
	if res := r.job("race"); res.Status != check.Skip || !strings.Contains(res.Reason, "gcc") {
		t.Errorf("on a PC: %+v", res)
	}
	r.hosted = true
	if res := r.job("race"); !slices.Equal(res.Failed, []string{"gcc"}) {
		t.Errorf("on a CI runner: %+v", res)
	}
	name := "gcc"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", filepath.Join(bin, name), "./gcc").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	t.Setenv("CC", filepath.Join(bin, name))
	if res := r.job("race"); !slices.Equal(res.Failed, []string{"go test -race"}) {
		t.Errorf("with a gcc that doesn't work: %+v", res)
	}
}

// A test that fails, and a package that does not build, fail the test job and
// are named; what can't be read or written is an error of the setup.
func TestTheTestJobFails(t *testing.T) {
	t.Setenv("GITHUB_ACTIONS", "")
	root := project(t, map[string]string{
		"a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) { t.Error(\"no\") }\n",
		"b/b_test.go": "package b\n\nfunc broken() { x }\n",
		"broken.txt":  "a much\n",
	})
	r, err := newRunner("", 0)
	if err != nil {
		t.Fatal(err)
	}
	res := r.job("test")
	if notes := strings.Join(res.Notes, "\n"); !slices.Equal(res.Failed, []string{"go test"}) || !strings.Contains(notes, "TestA") || !strings.Contains(notes, "/b") {
		t.Errorf("%+v", res)
	}
	if res := r.job("fuzz"); !slices.Equal(res.Failed, []string{"list"}) {
		t.Errorf("fuzz with a package that doesn't build: %+v", res)
	}
	if r.setupErr != nil {
		t.Errorf("a failing test is no error of the setup: %v", r.setupErr)
	}
	for _, floors := range []string{"gone.txt", "broken.txt"} {
		r.config.Floors, r.setupErr = floors, nil
		if r.floors(&check.TestRun{}) || r.setupErr == nil {
			t.Errorf("floors in %s: no error", floors)
		}
	}
	r.setupErr = nil
	if run, ok := r.goTest(false, filepath.Join(root, "gone", "x.json"), "test"); run != nil || ok || r.setupErr == nil {
		t.Error("the events can't be written: no error")
	}
}

// Exit code 2 says that the runner itself could not work, not that a check
// failed (CI-5).
func TestExitCodes(t *testing.T) {
	t.Setenv("GITHUB_ACTIONS", "true")
	project(t, map[string]string{"file": "", "scripts/ci/ci.json": `{"out": "sandbox/ci", "fuzztime": "30s", "steps": [
		{"job": "gui", "name": "gone", "run": ["no-such-program"]}]}`})
	for _, c := range []struct {
		name string
		args []string
		want int
	}{
		{"help", []string{"-h"}, 0},
		{"unknown flag", []string{"-x"}, 2},
		{"no job", nil, 2},
		{"unknown job", []string{"lint"}, 2},
		{"program that does not start", []string{"gui"}, 2},
		{"out is below a file", []string{"-out", "file/x", "gui"}, 2},
	} {
		if code := Main(c.args); code != c.want {
			t.Errorf("%s: exit code %d, want %d", c.name, code, c.want)
		}
	}
	if err := os.Remove("docs/quality/project.json"); err != nil {
		t.Fatal(err)
	}
	if code := Main([]string{"gui"}); code != 2 {
		t.Errorf("without project.json: exit code %d", code)
	}
	t.Chdir(t.TempDir())
	if code := Main([]string{"gui"}); code != 2 {
		t.Errorf("outside a module: exit code %d", code)
	}
}

// On Windows, "bash" is the one of Git: that of the system starts Linux.
func TestBashIsTheOneOfGit(t *testing.T) {
	if got := program("go"); got != "go" {
		t.Errorf("go: %q", got)
	}
	if runtime.GOOS != "windows" {
		t.Skip("Windows only")
	}
	programs := t.TempDir()
	t.Setenv("ProgramFiles", programs)
	if got := program("bash"); got != "bash" {
		t.Errorf("without Git: %q", got)
	}
	git := filepath.Join(programs, "Git", "bin", "bash.exe")
	testproject.Write(t, programs, map[string]string{"Git/bin/bash.exe": ""})
	if got := program("bash"); got != git {
		t.Errorf("got %q, want %q", got, git)
	}
}
