package quality

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/phsc84/safekit/internal/measure"
)

// unmeasured lists the files of the program that are built for one of its
// systems and have code, but are in no coverage profile. The tests of this
// system say nothing about those for another one.
func (r *repo) unmeasured(measured []string) ([]string, error) {
	var out []string
	for _, target := range r.project.Targets {
		goos, goarch, _ := strings.Cut(target, "/")
		const files = `{{range .GoFiles}}{{$.Dir}}/{{.}}{{"\n"}}{{end}}`
		list, err := output(r.root, []string{"GOOS=" + goos, "GOARCH=" + goarch, "CGO_ENABLED=0"}, "go", "list", "-e", "-f", files, "./...")
		if err != nil {
			return nil, err
		}
		for path := range strings.Lines(list) {
			if path = strings.TrimSpace(path); path == "" { // between two packages
				continue
			}
			file, err := filepath.Rel(r.root, path)
			if err != nil {
				return nil, err
			}
			file = filepath.ToSlash(file)
			if slices.Contains(measured, file) || slices.Contains(out, file) || measure.Under(file, r.project.Skip) || measure.Under(file, r.project.Support) {
				continue
			}
			blocks, err := r.blocks(file)
			if err != nil {
				return nil, err
			}
			if measure.HasBlocks(blocks) {
				out = append(out, file)
			}
		}
	}
	slices.Sort(out)
	return out, nil
}

// blocks returns what the coverage tool makes of a file: its text with the
// list of its blocks.
func (r *repo) blocks(file string) (string, error) {
	return output(r.root, nil, "go", "tool", "cover", "-mode=set", "-var=X", filepath.FromSlash(file))
}
