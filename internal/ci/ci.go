// Package ci runs the jobs of CI (docs/SPEC-ci.md). It checks a project from
// outside, by running go commands; internal/check reads what they say.
package ci

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/phsc84/safekit/internal/check"
)

// Main runs the jobs args name and returns the exit code (CI-5).
func Main(args []string) int {
	fs := flag.NewFlagSet("ci", flag.ContinueOnError)
	out := fs.String("out", "", "folder for logs and artifacts, relative to the module root (default: out in ci.json)")
	fuzztime := fs.Duration("fuzztime", 0, "time per fuzz target (default: fuzztime in ci.json)")
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "Usage: go tool ci [flags] <job or group>...\n\nJobs: %s\nGroups: fast (static test), all (static test race fuzz)\n\nFlags:\n", strings.Join(check.Jobs, ", "))
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	jobs, err := check.Expand(fs.Args())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		fs.Usage()
		return 2
	}
	r, err := newRunner(*out, *fuzztime)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	var results []check.JobResult
	for _, job := range jobs {
		results = append(results, r.job(job))
	}
	fmt.Println()
	fmt.Print(check.Summary(results, r.out))
	if r.setupErr != nil {
		fmt.Fprintln(os.Stderr, r.setupErr)
		return 2
	}
	return check.ExitCode(results)
}
