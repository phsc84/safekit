package ci

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/phsc84/safekit/internal/check"
	"github.com/phsc84/safekit/internal/measure"
)

// configFile holds what differs between the projects, relative to the root.
var configFile = filepath.Join("scripts", "ci", "ci.json")

// config is scripts/ci/ci.json. The systems to check for, the tools and the
// support folders come from docs/quality/project.json.
type config struct {
	// Out is the folder for logs and artifacts; Git must ignore it.
	Out string `json:"out"`
	// Fuzztime is the time for each fuzz target.
	Fuzztime string `json:"fuzztime"`
	// Floors is the file of the coverage floors, "" for none.
	Floors string `json:"floors,omitempty"`
	// Benchmarks runs each benchmark once.
	Benchmarks bool `json:"benchmarks,omitempty"`
	// TestOnly fails for functions of the program that only tests call.
	TestOnly bool `json:"testOnly,omitempty"`
	// Steps are the project's own checks.
	Steps []ownStep `json:"steps,omitempty"`
}

// ownStep is a command of the project that runs at the end of a job, or that
// makes up the job gui.
type ownStep struct {
	Job  string `json:"job"`
	Name string `json:"name"`
	// Run is the command; {out} stands for the folder of the job.
	Run []string `json:"run"`
	// Desktop says that it opens windows, which the user's mouse and keyboard
	// can disturb: on a PC, the runner warns first.
	Desktop bool `json:"desktop,omitempty"`
}

func readConfig(root string) (*config, error) {
	c := &config{}
	if err := measure.ReadJSON(filepath.Join(root, configFile), c); err != nil {
		return nil, err
	}
	// The runner empties the folders in it, so it is one of its own.
	if out := filepath.Clean(c.Out); c.Out == "" || out == "." || !filepath.IsLocal(out) {
		return nil, fmt.Errorf("%s: out %q is no folder inside the project", configFile, c.Out)
	}
	if d, err := time.ParseDuration(c.Fuzztime); err != nil || d <= 0 {
		return nil, fmt.Errorf("%s: fuzztime %q is no duration", configFile, c.Fuzztime)
	}
	for _, s := range c.Steps {
		if s.Name == "" || len(s.Run) == 0 || !slices.Contains(check.Jobs, s.Job) {
			return nil, fmt.Errorf("%s: step %q needs a name, a command and one of the jobs %s", configFile, s.Name, strings.Join(check.Jobs, ", "))
		}
	}
	return c, nil
}

// program returns the program to start for the name in a step. On Windows,
// "bash" is the one of Git: that of the system starts Linux.
func program(name string) string {
	if name != "bash" || runtime.GOOS != "windows" {
		return name
	}
	git := filepath.Join(os.Getenv("ProgramFiles"), "Git", "bin", "bash.exe")
	if _, err := exec.LookPath(git); err == nil {
		return git
	}
	return name
}
