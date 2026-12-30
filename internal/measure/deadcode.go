package measure

import (
	"fmt"
	"go/build"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var unreachable = regexp.MustCompile(`^(.+?):\d+:\d+: unreachable func: (.+)$`)

// Unreached is what deadcode printed for one system, such as "windows/amd64".
type Unreached struct {
	System string
	Lines  []string
}

// Dead returns the functions, as "file function", that deadcode reports for
// every system their file in root is built for, without those that allowed
// matches. In a file for all systems, a function that only the code for one of
// them calls is unreachable on the others; one in a file for a single system
// is reported there only. Other lines are kept: they may say that deadcode did
// not work.
func Dead(root string, systems []Unreached, allowed string) ([]string, error) {
	keep, err := regexp.Compile(allowed)
	if err != nil {
		return nil, err
	}
	reported := make([]map[string]bool, len(systems))
	files := map[string]string{} // of each function
	out := []string{}
	for i, s := range systems {
		reported[i] = map[string]bool{}
		for _, line := range s.Lines {
			m := unreachable.FindStringSubmatch(line)
			if m == nil {
				if !strings.HasPrefix(line, "go: downloading ") && !slices.Contains(out, line) {
					out = append(out, line)
				}
				continue
			}
			file := strings.ReplaceAll(m[1], `\`, "/")
			name := file + " " + m[2]
			reported[i][name] = true
			if _, ok := files[name]; !ok && (allowed == "" || !keep.MatchString(name)) {
				files[name] = file
				out = append(out, name)
			}
		}
	}
	var failed error
	out = slices.DeleteFunc(out, func(name string) bool {
		file, ok := files[name]
		if !ok {
			return false
		}
		for i, s := range systems {
			if reported[i][name] {
				continue
			}
			built, err := builtFor(root, file, s.System)
			if err != nil {
				failed = err
			}
			if built {
				return true
			}
		}
		return false
	})
	return out, failed
}

// builtFor says whether file is part of the program for a system.
func builtFor(root, file, system string) (bool, error) {
	c := build.Default
	c.CgoEnabled = false
	if goos, goarch, ok := strings.Cut(system, "/"); ok {
		c.GOOS, c.GOARCH = goos, goarch
	}
	path := filepath.FromSlash(file)
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	built, err := c.MatchFile(filepath.Dir(path), filepath.Base(path))
	if err != nil {
		return false, fmt.Errorf("deadcode names a file that can't be read: %w", err)
	}
	return built, nil
}
