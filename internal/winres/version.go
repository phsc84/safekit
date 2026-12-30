package winres

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

func git(args ...string) (string, error) {
	out, err := exec.Command("git", args...).Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w", args[0], err)
	}
	return strings.TrimSpace(string(out)), nil
}

// workspace reports whether go build takes modules from a go.work: then the
// commit alone does not say what is built in, also if Git ignores that file.
func workspace() (bool, error) {
	out, err := exec.Command("go", "env", "GOWORK").Output()
	if err != nil {
		return false, fmt.Errorf("go env GOWORK: %w", err)
	}
	file := strings.TrimSpace(string(out))
	return file != "" && file != "off", nil
}

// devVersion names a build that is no release: the number, the time of the
// commit in UTC, and the commit. With uncommitted or untracked files, or with
// other code (changed), it ends in ".modified", and the time is now, so that
// the later of two such builds has the later time.
func devVersion(number string, changed bool, git func(...string) (string, error), now time.Time) (string, error) {
	line, err := git("log", "-1", "--format=%ct %h", "--abbrev=7")
	if err != nil {
		return "", err
	}
	seconds, commit, _ := strings.Cut(line, " ")
	unix, err := strconv.ParseInt(seconds, 10, 64)
	if err != nil || commit == "" {
		return "", fmt.Errorf("unexpected output of git log: %q", line)
	}
	status, err := git("status", "--porcelain", "--untracked-files=normal") // the settings of the user could hide them
	if err != nil {
		return "", err
	}
	t, end := time.Unix(unix, 0), ""
	if status != "" || changed {
		t, end = now, ".modified"
	}
	return number + "+dev." + t.UTC().Format("20060102T1504Z") + "." + commit + end, nil
}
