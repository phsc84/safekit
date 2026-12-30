package ci

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/phsc84/safekit/internal/check"
	"github.com/phsc84/safekit/internal/licences"
	"github.com/phsc84/safekit/internal/measure"
	"github.com/phsc84/safekit/internal/quality"
)

// slots is how many static checks run at a time.
const slots = 4

// task is one static check. Its output is shown when it has ended.
type task struct {
	name    string
	command []string
	target  string // GOOS/GOARCH, "" for this system
	silent  bool   // any output is a failure
	dead    bool   // findings of deadcode, judged when all systems are done
	out     string
	err     error
	took    time.Duration
}

// static: format, vet, build, analysis (SPEC-ci 6.1).
func (r *runner) static() {
	bin := map[string][]string{}
	for _, name := range []string{"staticcheck", "govulncheck", "deadcode"} {
		command, err := quality.Tool(r.root, name, r.project.Tools[name])
		if err != nil {
			r.setup(err)
			r.failed = append(r.failed, name)
			return
		}
		bin[name] = command
	}
	tool := func(name string, args ...string) []string { return slices.Concat(bin[name], args) }

	// The longest first.
	var tasks, dead, deadWithout []*task
	for _, target := range r.project.Targets {
		tasks = append(tasks,
			&task{name: "staticcheck", target: target, command: tool("staticcheck", "./...")},
			&task{name: "vet", target: target, command: []string{"go", "vet", "./..."}},
			&task{name: "build", target: target, command: []string{"go", "build", "-trimpath", "./..."}},
			&task{name: "govulncheck", target: target, command: tool("govulncheck", "./...")})
		dead = append(dead, &task{name: "deadcode", target: target, dead: true, command: tool("deadcode", "-test", "./...")})
		if r.config.TestOnly {
			deadWithout = append(deadWithout, &task{name: "deadcode without tests", target: target, dead: true, command: tool("deadcode", "./...")})
		}
	}
	tasks = slices.Concat(tasks, dead, deadWithout)
	tasks = append(tasks,
		// -diff changes nothing; it fails when go mod tidy would change something.
		&task{name: "tidy", command: []string{"go", "mod", "tidy", "-diff"}},
		&task{name: "gofmt", command: []string{"gofmt", "-l", "."}, silent: true})
	r.together(tasks)

	r.step("deadcode", func() bool { return r.deadcode(dead, deadWithout) })
	// The list of third-party code names what is built in (SPEC-licences LI-1).
	if licences.Used(r.root) {
		r.step("licences", func() bool {
			if err := licences.Check(r.root, os.Stdout); err != nil {
				fmt.Println(err)
				return r.failStep("licences", err.Error())
			}
			return true
		})
	}
	// No function or file goes above a size limit (SPEC-quality section 3).
	r.step("size", func() bool {
		if err := quality.Run([]string{"guard"}); err != nil {
			fmt.Println(err)
			return r.failStep("size", err.Error())
		}
		return true
	})
}

// together runs the tasks, slots at a time, and shows each when it has ended.
func (r *runner) together(tasks []*task) {
	free := make(chan struct{}, slots)
	done := make(chan *task)
	for _, t := range tasks {
		go func() {
			free <- struct{}{}
			defer func() { <-free }()
			start := time.Now()
			cmd := r.command(false, t.command[0], t.command[1:]...)
			if goos, goarch, ok := strings.Cut(t.target, "/"); ok {
				cmd.Env = append(cmd.Env, "GOOS="+goos, "GOARCH="+goarch)
			}
			out, err := cmd.CombinedOutput()
			t.out, t.err, t.took = string(out), err, time.Since(start)
			done <- t
		}()
	}
	for range tasks {
		t := <-done
		r.started(t.err)
		name := strings.TrimSpace(t.name + " " + t.target)
		r.step(fmt.Sprintf("%s (%s)", name, t.took.Round(time.Second)), func() bool {
			if t.dead && t.err == nil {
				return true // judged by deadcode
			}
			fmt.Print(t.out)
			if t.err != nil || t.silent && strings.TrimSpace(t.out) != "" {
				return r.failStep(name, t.out)
			}
			return true
		})
	}
}

// deadcode judges what the runs of deadcode found: functions nothing calls,
// tests included, and, if the project wants it, functions of the program that
// only tests call. A function counts when it is unreachable on every system its
// file is built for.
func (r *runner) deadcode(with, without []*task) bool {
	find := func(tasks []*task) ([]string, error) {
		var systems []measure.Unreached
		for _, t := range tasks {
			if t.err != nil {
				return nil, errors.New("deadcode did not run through")
			}
			systems = append(systems, measure.Unreached{System: t.target, Lines: check.Lines(t.out)})
		}
		return measure.Dead(r.root, systems, r.project.DeadcodeAllowed)
	}
	unreached, err1 := find(with)
	calledByTests, err2 := find(without)
	if err := errors.Join(err1, err2); err != nil {
		fmt.Println(err)
		return false // the run itself is reported already
	}
	testOnly := check.TestOnly(calledByTests, unreached, r.project.Support)
	ok := true
	for _, f := range []struct {
		title string
		names []string
	}{{"functions nothing calls", unreached}, {"production functions only tests call", testOnly}} {
		if len(f.names) > 0 {
			text := strings.Join(f.names, "\n")
			fmt.Println(f.title + ":\n" + text)
			r.fail("deadcode: "+f.title, text)
			ok = false
		}
	}
	return ok
}
