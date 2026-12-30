package measure

import (
	"bytes"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Project is docs/quality/project.json: what differs between the projects.
type Project struct {
	// Gate says what runs the tool checks before a change is merged.
	Gate string `json:"gate"`
	// Targets are the systems the program is built for, as "goos/goarch".
	Targets []string `json:"targets"`
	// Tools maps staticcheck, govulncheck and deadcode to "path@version",
	// or to "go tool" where go.mod pins the version.
	Tools map[string]string `json:"tools"`
	// Skip are folders that are not measured, Support are folders whose
	// coverage does not count: tests and tools, not the program.
	Skip    []string `json:"skip"`
	Support []string `json:"support"`
	// Critical are the packages that can lose, overwrite or expose data.
	Critical []string `json:"critical"`
	// DeadcodeAllowed is a regular expression on "file function".
	DeadcodeAllowed string `json:"deadcodeAllowed,omitempty"`
	// Profiles names the coverage profiles needed besides that of this PC.
	Profiles   []string    `json:"profiles,omitempty"`
	Sandbox    Sandbox     `json:"sandbox,omitzero"`
	Exceptions []Exception `json:"exceptions"`
}

// Sandbox is what the test programs with mutants need to run in a sandbox. It
// changes nothing in the program itself.
type Sandbox struct {
	// Replace maps a source file to the one that is compiled in its place.
	Replace map[string]string `json:"replace,omitempty"`
	// Skip maps a test that cannot pass there to the reason. A mutant that
	// only such a test would notice counts as not noticed.
	Skip map[string]string `json:"skip,omitempty"`
}

// Exception allows one function or file to stay above a limit, up to Value.
type Exception struct {
	Over
	Reason string `json:"reason"`
}

// Evidence is docs/quality/evidence.json: what no tool can measure.
type Evidence struct {
	// Reviews are the full reviews, the oldest first.
	Reviews []Review `json:"reviews"`
	// RealUseSince is the date from which the program is used with real
	// data, "" before that. Defects are the serious ones since then.
	RealUseSince string    `json:"realUseSince"`
	Defects      []Defect  `json:"defects"`
	Checklist    Checklist `json:"checklist"`
	// Operations are those that change files of the user.
	Operations []Operation `json:"operations"`
	// NoOperations is the reason why there are none, for a library or a tool.
	NoOperations string `json:"noOperations,omitempty"`
}

// Review is a review of all critical packages.
type Review struct {
	Date    string `json:"date"`
	What    string `json:"what"`
	Serious int    `json:"serious"`
	Items   string `json:"items"`
}

// UnmarshalJSON makes Serious -1 if it is missing: Check refuses that, as 0 would
// be a review that found nothing.
func (r *Review) UnmarshalJSON(data []byte) error {
	v := struct {
		Date    string `json:"date"`
		What    string `json:"what"`
		Serious *int   `json:"serious"`
		Items   string `json:"items"`
	}{}
	if err := jsonv2.Unmarshal(data, &v, jsonv2.RejectUnknownMembers(true)); err != nil {
		return err
	}
	*r = Review{v.Date, v.What, -1, v.Items}
	if v.Serious != nil {
		r.Serious = *v.Serious
	}
	return nil
}

// Defect is a serious defect found in use.
type Defect struct {
	Date string `json:"date"`
	What string `json:"what"`
}

// Checklist is the manual test. Passed is the date on which all of it
// passed, "" before that.
type Checklist struct {
	File   string `json:"file"`
	Passed string `json:"passed"`
}

// Failures are the failures each Operation has a test for.
var Failures = []string{"crash", "disk full", "drive missing", "cancel"}

// Operation changes files of the user. Tests maps each of Failures to a test
// ("internal/x TestY"), to "n/a: reason", or to "" while there is none.
type Operation struct {
	Name  string            `json:"name"`
	Tests map[string]string `json:"tests"`
}

// ReadJSON reads path into v and refuses what would be left out without a word:
// fields v does not have, a field named twice, and text behind the last brace.
func ReadJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := jsonv2.Unmarshal(data, v, jsonv2.RejectUnknownMembers(true)); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// WriteJSON writes v to path, indented.
func WriteJSON(path string, v any) error {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return err
	}
	return os.WriteFile(path, b.Bytes(), 0o644)
}

// Under reports whether path is one of dirs or below one.
func Under(path string, dirs []string) bool {
	return slices.ContainsFunc(dirs, func(d string) bool {
		return path == d || strings.HasPrefix(path, d+"/")
	})
}

var target = regexp.MustCompile(`^[a-z0-9]+/[a-z0-9]+$`)

// Check returns what is wrong with the project's own data.
func (p *Project) Check() []string {
	var bad []string
	for _, e := range p.Exceptions {
		if strings.TrimSpace(e.Reason) == "" {
			bad = append(bad, "exception without a reason: "+e.Name)
		}
	}
	for test, reason := range p.Sandbox.Skip {
		if strings.TrimSpace(reason) == "" {
			bad = append(bad, "test skipped in the sandbox without a reason: "+test)
		}
	}
	for _, t := range p.Targets { // go would take what is missing from this PC
		if !target.MatchString(t) {
			bad = append(bad, fmt.Sprintf("target %q is no system such as windows/amd64", t))
		}
	}
	if len(p.Critical) == 0 || len(p.Targets) == 0 {
		bad = append(bad, "project.json names no critical packages or no targets")
	}
	return bad
}

// none reports whether there are no operations, for a reason.
func (e *Evidence) none() bool {
	return len(e.Operations) == 0 && strings.TrimSpace(e.NoOperations) != ""
}

// Check returns what is wrong with the evidence.
func (e *Evidence) Check() []string {
	var bad []string
	if e.NoOperations != "" && len(e.Operations) > 0 {
		bad = append(bad, "evidence.json gives a reason for having no operations, and names some")
	}
	date := func(what, s string) {
		if _, err := time.Parse(time.DateOnly, s); err != nil {
			bad = append(bad, fmt.Sprintf("evidence.json: %s: %q is no date such as 2026-12-31", what, s))
		}
	}
	for i, r := range e.Reviews {
		date("review "+r.What, r.Date)
		if r.Serious < 0 {
			bad = append(bad, "evidence.json: the review of "+r.Date+" does not say how many serious defects it found")
		}
		if i > 0 && r.Date < e.Reviews[i-1].Date { // the last one counts
			bad = append(bad, "evidence.json: the review of "+r.Date+" stands behind a newer one")
		}
	}
	for _, d := range e.Defects {
		date("defect "+d.What, d.Date)
	}
	if e.RealUseSince != "" {
		date("realUseSince", e.RealUseSince)
	}
	if e.Checklist.Passed != "" {
		date("checklist", e.Checklist.Passed)
	}
	for _, op := range e.Operations {
		for _, f := range Failures {
			if reason, ok := strings.CutPrefix(op.Tests[f], "n/a:"); ok && strings.TrimSpace(reason) == "" {
				bad = append(bad, fmt.Sprintf("evidence.json: %s, %s: n/a without a reason", op.Name, f))
			}
		}
	}
	return bad
}

// Unexcused returns what no exception covers, and the exceptions that are no
// longer needed.
func (p *Project) Unexcused(over []Over) (open []Over, stale []Exception) {
	covers := func(e Exception, o Over) bool { return e.Name == o.Name && e.Measure == o.Measure }
	for _, o := range over {
		if !slices.ContainsFunc(p.Exceptions, func(e Exception) bool { return covers(e, o) && o.Value <= e.Value }) {
			open = append(open, o)
		}
	}
	for _, e := range p.Exceptions {
		if !slices.ContainsFunc(over, func(o Over) bool { return covers(e, o) }) {
			stale = append(stale, e)
		}
	}
	return open, stale
}

// Worse compares with the last results: what is above a limit now, has no
// exception, and was not there or was smaller.
func (p *Project) Worse(before, now []Over) []Over {
	open, _ := p.Unexcused(now)
	return slices.DeleteFunc(open, func(o Over) bool {
		return slices.ContainsFunc(before, func(b Over) bool {
			return b.Name == o.Name && b.Measure == o.Measure && o.Value <= b.Value
		})
	})
}
