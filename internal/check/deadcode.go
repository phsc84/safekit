package check

import (
	"slices"
	"strings"
)

// TestOnly returns the functions of the program that only tests call:
// without are those deadcode reports without the tests, unreached those that
// nothing calls at all, both as "file function". Functions in the support
// folders exist for tests.
func TestOnly(without, unreached, support []string) []string {
	var out []string
	for _, f := range without {
		inSupport := slices.ContainsFunc(support, func(dir string) bool { return strings.HasPrefix(f, dir+"/") })
		if !inSupport && !slices.Contains(unreached, f) {
			out = append(out, f)
		}
	}
	return out
}

// Lines splits s into its non-empty lines, without CR.
func Lines(s string) []string {
	var out []string
	for _, l := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		if strings.TrimSpace(l) != "" {
			out = append(out, l)
		}
	}
	return out
}
