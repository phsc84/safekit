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
	"time"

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
		"say/deadcode-test":     "a/a.go:3:6: unreachable func: Nobody\n",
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
	for _, title := range []string{"deadcode: functions nothing calls", "deadcode: production functions only tests call"} {
		if !slices.Contains(res.Notes, title) {
			t.Errorf("no note %q in %q", title, res.Notes)
		}
	}
	out := testproject.Printed(t)
	for _, text := range []string{"a/a.go:3:1: bad", "licences.json names no program", "places went above a limit", "a/a.go Nobody", "a/a.go Long"} {
		if !strings.Contains(out, text) {
			t.Errorf("%q was not printed:\n%s", text, out)
		}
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
		"gcc/main.go": "package main\n\nimport \"os\"\n\nfunc main() {\n\tos.Stdout.WriteString(\"gcc of the test\\nmore\\n\")\n\tif len(os.Args) != 2 || os.Args[1] != \"--version\" {\n\t\tos.Exit(1)\n\t}\n}\n",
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
	if out := testproject.Printed(t); strings.Count(out, "no gcc in PATH") != 2 || !strings.Contains(out, "::error title=race%3A gcc::") {
		t.Errorf("printed %q", out)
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
	if out := testproject.Printed(t); !strings.Contains(out, "gcc of the test\n") {
		t.Errorf("the version was not printed: %q", out)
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
	testproject.Printed(t)
	if res := r.job("fuzz"); !slices.Equal(res.Failed, []string{"list"}) {
		t.Errorf("fuzz with a package that doesn't build: %+v", res)
	}
	if out := testproject.Printed(t); !strings.Contains(out, "undefined: x") {
		t.Errorf("the reason was not printed:\n%s", out)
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

// What Main prints: the usage, or the summary and what kept it from working.
func TestMainPrints(t *testing.T) {
	t.Setenv("GITHUB_ACTIONS", "")
	project(t, map[string]string{"scripts/ci/ci.json": `{"out": "sandbox/ci", "fuzztime": "30s", "steps": [
		{"job": "gui", "name": "gone", "run": ["no-such-program"]}]}`})
	for _, c := range []struct {
		args []string
		want []string
	}{
		{[]string{"-h"}, []string{"Usage: go tool ci", "-fuzztime"}},
		{[]string{"lint"}, []string{"lint", "Usage: go tool ci"}},
		{[]string{"gui"}, []string{"\n== gui: gone\n", "FAIL  gui", "gui: exec: \"no-such-program\""}},
	} {
		Main(c.args)
		out := testproject.Printed(t)
		for _, want := range c.want {
			if !strings.Contains(out, want) {
				t.Errorf("%v: %q was not printed:\n%s", c.args, want, out)
			}
		}
		if strings.Contains(out, "::") {
			t.Errorf("%v: commands for GitHub on a PC:\n%s", c.args, out)
		}
	}
}

// On a CI runner, steps are grouped and failures become annotations.
func TestOutputOnACIRunner(t *testing.T) {
	t.Setenv("GITHUB_ACTIONS", "true")
	project(t, map[string]string{"scripts/ci/ci.json": `{"out": "sandbox/ci", "fuzztime": "30s", "steps": [
		{"job": "gui", "name": "bad", "run": ["go", "nonsense"]}]}`})
	if code := Main([]string{"gui"}); code != 1 {
		t.Errorf("exit code %d", code)
	}
	out := testproject.Printed(t)
	for _, want := range []string{"::group::gui: bad\n", "\n::endgroup::\n", "::error title=gui%3A bad::", "unknown command"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q was not printed:\n%s", want, out)
		}
	}
}

// The runner works from every folder of the module (CI-1), and the flags count
// more than ci.json.
func TestRunnerFromAnotherFolder(t *testing.T) {
	t.Setenv("GITHUB_ACTIONS", "")
	root := project(t, map[string]string{"a/a.go": "package a\n"})
	t.Chdir("a")
	elsewhere := t.TempDir()
	for _, c := range []struct {
		out  string
		time time.Duration
		want string
		took time.Duration
	}{
		{"", 0, filepath.Join(root, "sandbox", "ci"), 30 * time.Second},
		{"x", time.Second, filepath.Join(root, "x"), time.Second},
		{elsewhere, 0, elsewhere, 30 * time.Second},
	} {
		r, err := newRunner(c.out, c.time)
		if err != nil {
			t.Fatal(err)
		}
		// The names of folders may be written in two ways, as RUNNER~1.
		same := func(a, b string) bool { return filepath.Base(a) == filepath.Base(b) && filepath.IsAbs(a) }
		if !same(r.out, c.want) || r.fuzztime != c.took || r.module != "ex.org/m" {
			t.Errorf("%q, %v: out %q, fuzztime %v, module %q", c.out, c.time, r.out, r.fuzztime, r.module)
		}
		if out, ok := r.stream(r.command(false, "go", "list", "./a")); !ok || strings.TrimSpace(out) != "ex.org/m/a" {
			t.Errorf("a command does not run in the root: %q", out)
		}
	}
	testproject.Write(t, root, map[string]string{"go.mod": "modul x\n"})
	if _, err := newRunner("", 0); err == nil || !strings.Contains(err.Error(), "go list -m") {
		t.Errorf("a broken go.mod: %v", err)
	}
}

// What kept a command from running is never lost: else a job that checked
// nothing would pass.
// In a workspace the module is still the one of the folder.
func TestRunnerInAWorkspace(t *testing.T) {
	project(t, map[string]string{"other/go.mod": "module ex.org/other\n\ngo 1.27\n", "go.work": "go 1.27\n\nuse (\n\t.\n\t./other\n)\n"})
	t.Setenv("GOWORK", "")
	if r, err := newRunner("", 0); err != nil || r.module != "ex.org/m" {
		t.Errorf("%+v, %v", r, err)
	}
}

func TestErrorsOfTheSetup(t *testing.T) {
	t.Setenv("GITHUB_ACTIONS", "")
	project(t, map[string]string{"file": ""})
	r, err := newRunner("", 0)
	if err != nil {
		t.Fatal(err)
	}
	failed := func(what string, do func()) {
		t.Helper()
		r.setupErr = nil
		if do(); r.setupErr == nil {
			t.Errorf("%s: no error", what)
		}
	}
	failed("output", func() { r.output("no-such-program") }) //nolint:errcheck
	failed("a static check", func() { r.together([]*task{{name: "x", command: []string{"no-such-program"}}}) })
	failed("the folder of the job", func() { r.out = filepath.Join(r.root, "file"); r.job("gui") })

	r.setupErr = nil
	if _, err := r.output("go", "nonsense"); err == nil || !strings.Contains(err.Error(), "go nonsense") || !strings.Contains(err.Error(), "unknown command") {
		t.Errorf("a command that fails: %v", err)
	}
	if r.setupErr != nil {
		t.Errorf("a command that ran and failed is no error of the setup: %v", r.setupErr)
	}
	r.failed = nil
	r.together([]*task{{name: "deadcode", dead: true, command: []string{"go", "nonsense"}}, {name: "found", dead: true, command: []string{"go", "version"}}})
	if len(r.failed) != 1 || !strings.HasPrefix(r.failed[0], "deadcode") {
		t.Errorf("only a deadcode that did not run fails here: %q", r.failed)
	}

	testproject.Printed(t)
	events := filepath.Join(t.TempDir(), "x.json")
	if _, ok := r.goTest(false, events, "version"); ok {
		t.Error("output that is no event passes")
	}
	if out := testproject.Printed(t); out == "" {
		t.Error("nothing says that the events can't be read")
	}
	if _, ok := r.goTest(false, events, "test"); ok {
		t.Error("go test failed without an event, and passes")
	}
	if out := testproject.Printed(t); !strings.Contains(out, "no Go files") {
		t.Errorf("what go test said was not printed: %q", out)
	}

	r.failed, r.config.Floors = nil, "floors.txt"
	r.jobDir = filepath.Join(r.root, "gone")
	r.test()
	if out := testproject.Printed(t); !slices.Equal(r.failed, []string{"go test", "floors"}) || !strings.Contains(out, "not run: go test reported nothing") {
		t.Errorf("failed %q, printed\n%s", r.failed, out)
	}
}

// Windows PowerShell gets no module path from PowerShell 7.
func TestPowerShellHasItsOwnModules(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows only")
	}
	t.Setenv("GITHUB_ACTIONS", "")
	t.Setenv("PSModulePath", "from-powershell-7")
	project(t, map[string]string{"scripts/ci/ci.json": `{"out": "sandbox/ci", "fuzztime": "30s", "steps": [
		{"job": "gui", "name": "path", "run": ["powershell", "-NoProfile", "-Command", "$env:PSModulePath"]}]}`})
	Main([]string{"gui"})
	if out := testproject.Printed(t); strings.Contains(out, "from-powershell-7") || !strings.Contains(out, "WindowsPowerShell") {
		t.Errorf("printed\n%s", out)
	}
}

// Only the race detector needs cgo (CI-4), whatever the environment says.
func TestCommandSetsCgo(t *testing.T) {
	t.Setenv("cgo_enabled", "x")
	for cgo, want := range map[bool]string{false: "CGO_ENABLED=0", true: "CGO_ENABLED=1"} {
		var got []string
		for _, kv := range (&runner{}).command(cgo, "go").Env {
			if strings.HasPrefix(strings.ToUpper(kv), "CGO_ENABLED=") {
				got = append(got, kv)
			}
		}
		if !slices.Equal(got, []string{want}) {
			t.Errorf("cgo %v: %q", cgo, got)
		}
	}
}
