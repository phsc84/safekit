package ci

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/phsc84/safekit/internal/check"
)

// simple runs a step that fails when its command fails.
func (r *runner) simple(step string, cgo bool, name string, args ...string) bool {
	return r.step(step, func() bool {
		out, ok := r.stream(r.command(cgo, name, args...))
		if !ok {
			return r.failStep(step, out)
		}
		return true
	})
}

// test: tests, coverage floors, benchmarks, total coverage (SPEC-ci 6.2).
func (r *runner) test() {
	cover := filepath.Join(r.jobDir, "cover.out")
	var run *check.TestRun
	r.step("go test", func() bool {
		var ok bool
		run, ok = r.goTest(false, filepath.Join(r.jobDir, "test.json"), "test", "-count=1", "-json", "-coverprofile="+cover, "./...")
		return ok
	})
	if r.config.Floors != "" {
		r.step("floors", func() bool {
			if run == nil {
				fmt.Println("not run: go test reported nothing")
				return false
			}
			return r.floors(run)
		})
	}
	if r.config.Benchmarks {
		r.simple("benchmarks", false, "go", "test", "-count=1", "-run", "^$", "-bench", ".", "-benchtime", "1x", "./...")
	}
	r.step("total", func() bool {
		out, err := r.output("go", "tool", "cover", "-func="+cover)
		if err != nil {
			return true // shows a number only; never fails
		}
		fmt.Println(check.LastLines(out, 1))
		return true
	})
}

// goTest runs go test -json with args, saves the events to file, shows what
// go test without -v shows, and annotates every failure. It returns what
// the events reported, nil when they could not be read.
func (r *runner) goTest(cgo bool, file string, args ...string) (*check.TestRun, bool) {
	cmd := r.command(cgo, "go", args...)
	f, err := os.Create(file)
	if err != nil {
		r.setup(err)
		return nil, false
	}
	defer f.Close()
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		r.setup(err)
		return nil, false
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		r.started(err)
		return nil, false
	}
	run, readErr := check.ReadTest(io.TeeReader(pipe, f), os.Stdout)
	if readErr != nil {
		fmt.Println(readErr)
		io.Copy(io.Discard, pipe) //nolint:errcheck // drain so go test can finish
	}
	waitErr := cmd.Wait()
	r.started(waitErr)
	if run == nil {
		return nil, false
	}
	for _, failure := range run.Failures {
		r.fail(failure.Title(), check.FirstLines(failure.Output, check.MaxAnnotationLines))
	}
	return run, waitErr == nil && len(run.Failures) == 0
}

// floors compares the coverage of each package with its floor.
func (r *runner) floors(run *check.TestRun) bool {
	data, err := os.ReadFile(filepath.Join(r.root, r.config.Floors))
	if err != nil {
		r.setup(err)
		return false
	}
	floors, err := check.ParseFloors(bytes.NewReader(data))
	if err != nil {
		r.setup(fmt.Errorf("%s: %w", r.config.Floors, err))
		return false
	}
	ok := true
	for _, res := range check.CheckFloors(floors, run.Coverage, r.module) {
		fmt.Println(res)
		if res.Failed() {
			r.fail("coverage floor", res.String())
			ok = false
		}
	}
	return ok
}

// race: the tests with the race detector, which needs a gcc (SPEC-ci 6.3).
// It returns the reason when the job is skipped.
func (r *runner) race() string {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		const reason = "no gcc in PATH"
		if r.hosted {
			r.step("gcc", func() bool {
				fmt.Println(reason)
				r.fail("race: gcc", reason)
				return false
			})
			return ""
		}
		return reason
	}
	r.step("go test -race", func() bool {
		if out, err := exec.Command(gcc, "--version").Output(); err == nil {
			fmt.Println(check.LastLines(strings.SplitN(string(out), "\n", 2)[0], 1))
		}
		_, ok := r.goTest(true, filepath.Join(r.jobDir, "race.json"), "test", "-count=1", "-race", "-timeout", "45m", "-json", "./...")
		return ok
	})
	return ""
}

// fuzz: every fuzz target, one after the other (SPEC-ci 6.4).
func (r *runner) fuzz() {
	var targets []check.FuzzTarget
	ok := r.step("list", func() bool {
		out, err := r.output("go", "test", "-list", "^Fuzz", "-json", "./...")
		if err != nil {
			// A package that does not build reports why in the events.
			var build bytes.Buffer
			if run, _ := check.ReadTest(strings.NewReader(out), io.Discard); run != nil {
				for _, f := range run.Failures {
					fmt.Fprintln(&build, check.FirstLines(f.Output, check.MaxAnnotationLines))
				}
			}
			fmt.Print(build.String())
			return r.failStep("list", build.String()+err.Error())
		}
		targets, err = check.FuzzTargets(strings.NewReader(out))
		if err != nil || len(targets) == 0 {
			fmt.Println("no fuzz target found; the listing broke:", err)
			r.fail("fuzz: list", "no fuzz target found")
			return false
		}
		for _, t := range targets {
			fmt.Printf("%s (%s)\n", t.Name, t.Package)
		}
		return true
	})
	if !ok {
		return
	}
	logFile, err := os.Create(filepath.Join(r.jobDir, "fuzz.log"))
	if err != nil {
		r.setup(err)
		return
	}
	defer logFile.Close()
	r.step("fuzz", func() bool {
		all := true
		for _, t := range targets {
			header := fmt.Sprintf("== %s (%s)\n", t.Name, t.Package)
			fmt.Print(header)
			fmt.Fprint(logFile, header)
			cmd := r.command(false, "go", "test", "-run", "^$", "-fuzz", "^"+t.Name+"$", "-fuzztime", r.fuzztime.String(), t.Package)
			var buf bytes.Buffer
			w := io.MultiWriter(os.Stdout, logFile, &buf)
			cmd.Stdout, cmd.Stderr = w, w
			err := cmd.Run()
			r.started(err)
			if err != nil {
				all = false
				r.fail("fuzz "+t.Name, check.LastLines(buf.String(), check.MaxAnnotationLines))
				for _, p := range check.FailingInputs(buf.String()) {
					r.notes = append(r.notes, "failing input: "+p)
				}
			} else if check.TriedNothing(buf.String()) {
				all = false
				text := t.Name + " tried no input in " + r.fuzztime.String() + ": give it more time with -fuzztime"
				fmt.Fprintln(w, text)
				r.fail("fuzz "+t.Name, text)
			}
		}
		return all
	})
}

// withoutVar returns env without the variable name (case-insensitive, as
// on Windows).
func withoutVar(env []string, name string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		if !strings.HasPrefix(strings.ToUpper(kv), strings.ToUpper(name)+"=") {
			out = append(out, kv)
		}
	}
	return out
}

// gui: the project's own checks of its window (SPEC-ci 6.5). It returns the
// reason when the project has none.
func (r *runner) gui() string {
	if !slices.ContainsFunc(r.config.Steps, func(s ownStep) bool { return s.Job == "gui" }) {
		return "the project has no steps for it in ci.json"
	}
	return ""
}

// ownSteps runs the project's own steps of the job.
func (r *runner) ownSteps(job string) {
	for _, s := range r.config.Steps {
		if s.Job != job {
			continue
		}
		if s.Desktop && !r.hosted {
			fmt.Printf("\nThe step %q opens windows on this desktop. Leave mouse and keyboard alone until it ends. Starting in 5 s, Ctrl+C to cancel.\n", s.Name)
			time.Sleep(5 * time.Second)
		}
		var args []string
		for _, a := range s.Run[1:] {
			args = append(args, strings.ReplaceAll(a, "{out}", r.jobDir))
		}
		r.step(s.Name, func() bool {
			cmd := r.command(false, program(s.Run[0]), args...)
			// Started from PowerShell 7 (the shell of the CI runner), Windows
			// PowerShell would inherit its module path and miss its own modules
			// (Get-FileHash); without it, it uses its default.
			if strings.HasPrefix(strings.ToLower(s.Run[0]), "powershell") {
				cmd.Env = withoutVar(cmd.Env, "PSModulePath")
			}
			out, ok := r.stream(cmd)
			if !ok {
				return r.failStep(s.Name, out)
			}
			return true
		})
	}
}
