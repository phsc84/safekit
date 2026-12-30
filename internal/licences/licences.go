// Package licences writes the licence texts of the Go modules a project's
// programs are built from, and compares the project's list of them with what
// is built (docs/SPEC-licences.md). BSD, MIT and Apache licences ask for their
// texts in binary distributions. It uses the standard library only.
package licences

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

const (
	settingsFile = "scripts/licences.json"
	listFile     = "THIRD_PARTY_LICENSES"
)

// Settings is scripts/licences.json: the programs of a release.
type Settings struct {
	Programs []Program `json:"programs"`
}

// Program is one of them, with the system it is built for.
type Program struct {
	System  string `json:"system"`  // "windows/amd64"
	Package string `json:"package"` // "./cmd/program"
}

// module is what go list says about a module.
type module struct {
	Path, Version, Dir string
	Main               bool
	Replace            *module
}

// Run is the command line; the current folder is the root of the project.
func Run(args []string, out io.Writer) error {
	switch {
	case len(args) == 1 && args[0] == "check":
		return Check(".", out)
	case len(args) == 2 && args[0] == "write":
		return write(args[1])
	}
	return errors.New("usage: licences check | licences write FILE")
}

// Used says whether the project in root has settings for this tool.
func Used(root string) bool {
	_, err := os.Stat(filepath.Join(root, settingsFile))
	return !errors.Is(err, os.ErrNotExist)
}

// Check compares the list of the project in root with what is built.
func Check(root string, out io.Writer) error {
	mods, err := modules(root)
	if err != nil {
		return err
	}
	list, err := os.ReadFile(filepath.Join(root, listFile))
	if err != nil {
		return err
	}
	if err := compare(mods, string(list)); err != nil {
		return err
	}
	fmt.Fprintf(out, "%s names all %d modules that are built in\n", listFile, len(mods))
	return nil
}

// write puts the licence texts into a file.
func write(file string) error {
	mods, err := modules(".")
	if err != nil {
		return err
	}
	goroot, err := goCommand(".", nil, "env", "GOROOT")
	if err != nil {
		return err
	}
	std := module{Path: "Go standard library and runtime", Dir: strings.TrimSpace(string(goroot))}
	b, err := texts(append([]module{std}, mods...))
	if err != nil {
		return err
	}
	return os.WriteFile(file, b, 0o644)
}

func load(path string) (Settings, error) {
	var s Settings
	data, err := os.ReadFile(path)
	if err != nil {
		return s, err
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&s); err != nil {
		return s, fmt.Errorf("%s: %w", path, err)
	}
	if len(s.Programs) == 0 {
		return s, fmt.Errorf("%s names no program", path)
	}
	for _, p := range s.Programs {
		if goos, goarch, ok := strings.Cut(p.System, "/"); !ok || goos == "" || goarch == "" || p.Package == "" {
			return s, fmt.Errorf("%s: a program needs a system such as windows/amd64 and a package", path)
		}
	}
	return s, nil
}

func goCommand(dir string, env []string, args ...string) ([]byte, error) {
	c := exec.Command("go", args...)
	c.Dir, c.Env = dir, append(os.Environ(), env...)
	c.Stderr = os.Stderr
	b, err := c.Output()
	if err != nil {
		return nil, fmt.Errorf("go %s: %w", args[0], err)
	}
	return b, nil
}

// modules lists the modules the programs of the project in root are built
// from, each once, by path.
func modules(root string) ([]module, error) {
	s, err := load(filepath.Join(root, settingsFile))
	if err != nil {
		return nil, err
	}
	var mods []module
	for _, p := range s.Programs {
		goos, goarch, _ := strings.Cut(p.System, "/")
		b, err := goCommand(root, []string{"GOOS=" + goos, "GOARCH=" + goarch, "CGO_ENABLED=0"}, "list", "-deps", "-json=Module", p.Package)
		if err != nil {
			return nil, err
		}
		if mods, err = decode(mods, b); err != nil {
			return nil, err
		}
	}
	slices.SortFunc(mods, func(a, b module) int { return cmp.Compare(a.Path, b.Path) })
	return slices.CompactFunc(mods, func(a, b module) bool { return a.Path == b.Path }), nil
}

// decode adds the modules in the output of go list to mods, without the
// project's own.
func decode(mods []module, b []byte) ([]module, error) {
	for d := json.NewDecoder(bytes.NewReader(b)); ; {
		var p struct{ Module *module }
		if err := d.Decode(&p); errors.Is(err, io.EOF) {
			return mods, nil
		} else if err != nil {
			return nil, err
		}
		if m := p.Module; m != nil && !m.Main {
			if m.Replace != nil {
				m.Dir = m.Replace.Dir
			}
			mods = append(mods, *m)
		}
	}
}

// compare says which modules the list doesn't name, and which it names that
// are not built in. A line of a module begins with its path, and that with a
// domain, unlike the path of a file.
func compare(mods []module, list string) error {
	listed := map[string]bool{}
	for line := range strings.Lines(list) {
		f := strings.Fields(line)
		if len(f) < 2 || line[0] == ' ' {
			continue
		}
		if domain, _, ok := strings.Cut(f[0], "/"); ok && strings.Contains(domain, ".") && !strings.Contains(domain, ":") {
			listed[f[0]] = true
		}
	}
	var wrong []error
	for _, m := range mods {
		if !listed[m.Path] {
			wrong = append(wrong, fmt.Errorf("%s isn't in %s", m.Path, listFile))
		}
		delete(listed, m.Path)
	}
	for _, path := range sorted(listed) {
		wrong = append(wrong, fmt.Errorf("%s is in %s, but in no program", path, listFile))
	}
	return errors.Join(wrong...)
}

func sorted(set map[string]bool) []string {
	var names []string
	for name := range set {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// texts puts the licence files of mods together. A module without one is an
// error: it must not get into a release unnoticed.
func texts(mods []module) ([]byte, error) {
	var b bytes.Buffer
	for _, m := range mods {
		entries, err := os.ReadDir(m.Dir)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", m.Path, err)
		}
		found := false
		for _, e := range entries {
			if e.IsDir() || !isLicence(e.Name()) {
				continue
			}
			t, err := os.ReadFile(filepath.Join(m.Dir, e.Name()))
			if err != nil {
				return nil, err
			}
			found = found || isWhole(e.Name(), t)
			title := strings.TrimSpace(m.Path+" "+m.Version) + ": " + e.Name()
			fmt.Fprintf(&b, "%s\n%s\n\n%s\n\n\n", title, strings.Repeat("=", len(title)),
				strings.TrimSpace(strings.ReplaceAll(string(t), "\r\n", "\n")))
		}
		if !found {
			return nil, fmt.Errorf("%s has no licence file", m.Path)
		}
	}
	return b.Bytes(), nil
}

// isWhole says whether a file is a licence text: more than a notice, and no file
// about licences. The others are written all the same, as they may add to it.
func isWhole(name string, text []byte) bool {
	return len(bytes.TrimSpace(text)) > 0 && !strings.HasPrefix(strings.ToUpper(name), "NOTICE") &&
		!slices.Contains(notTexts, strings.ToLower(filepath.Ext(name)))
}

// notTexts are the endings of files about licences that are no licence: the
// source of a program, its settings and data.
var notTexts = strings.Fields(".go .mod .sum .s .c .h .cc .cpp .rs .java .js .mjs .ts .py .rb .pl .php .sh .bat .cmd .ps1 .json .yaml .yml .toml .xml .csv .ini .cfg .tmpl .tpl .gotmpl .css .png .svg .bak .orig")

func isLicence(name string) bool {
	n := strings.ToUpper(name)
	return slices.ContainsFunc([]string{"LICENSE", "LICENCE", "COPYING", "NOTICE"}, func(p string) bool { return strings.HasPrefix(n, p) })
}
