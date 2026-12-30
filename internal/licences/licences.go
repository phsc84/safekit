// Package licences writes the licence texts of the Go modules a project's
// programs are built from, and compares the project's list of them with what
// is built (docs/SPEC-licences.md). BSD, MIT and Apache licences ask for their
// texts in binary distributions. It uses the standard library only.
package licences

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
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
	Replace            *module
	// folders are those of its packages, and of the files embedded in them, that are built in.
	folders []string
}

// goName stands for Go itself, whose licence is asked for too. It sorts before
// all modules: their paths begin with a small letter or a digit.
const goName = "Go standard library and runtime"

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
	mods = slices.DeleteFunc(mods, func(m module) bool { return m.Path == goName })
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
	b, err := texts(mods)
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
	if err := jsonv2.Unmarshal(data, &s, jsonv2.RejectUnknownMembers(true)); err != nil {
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

// modules lists what the programs of the project in root are built from: Go
// itself, then the modules, each once, by path.
func modules(root string) ([]module, error) {
	s, err := load(filepath.Join(root, settingsFile))
	if err != nil {
		return nil, err
	}
	// In a workspace, go list calls each of its modules a main module, but only this one is the project's own.
	name, err := goCommand(root, []string{"GOWORK=off"}, "list", "-m")
	if err != nil {
		return nil, err
	}
	own := strings.TrimSpace(string(name))
	var mods []module
	for _, p := range s.Programs {
		goos, goarch, _ := strings.Cut(p.System, "/")
		b, err := goCommand(root, []string{"GOOS=" + goos, "GOARCH=" + goarch, "CGO_ENABLED=0"}, "list", "-deps", "-json=Module,Standard,Root,Dir,EmbedFiles", p.Package)
		if err != nil {
			return nil, err
		}
		if mods, err = decode(mods, b, own); err != nil {
			return nil, err
		}
	}
	slices.SortFunc(mods, func(a, b module) int { return cmp.Compare(a.Path, b.Path) })
	return mods, nil
}

// decode adds Go and the modules in the output of go list to mods, each once,
// without the project's own.
func decode(mods []module, b []byte, own string) ([]module, error) {
	for d := json.NewDecoder(bytes.NewReader(b)); ; {
		var p struct {
			Module     *module
			Standard   bool
			Root, Dir  string
			EmbedFiles []string
		}
		if err := d.Decode(&p); errors.Is(err, io.EOF) {
			return mods, nil
		} else if err != nil {
			return nil, err
		}
		m := p.Module
		switch {
		case p.Standard:
			m = &module{Path: goName, Dir: p.Root}
		case m == nil || m.Path == own:
			continue
		case m.Replace != nil:
			m.Dir = m.Replace.Dir
		}
		i := slices.IndexFunc(mods, func(o module) bool { return o.Path == m.Path })
		if i < 0 {
			i, mods = len(mods), append(mods, *m)
		}
		mods[i].folders = append(mods[i].folders, p.Dir)
		for _, f := range p.EmbedFiles {
			mods[i].folders = append(mods[i].folders, filepath.Dir(filepath.Join(p.Dir, f)))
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
		files, err := m.files(".")
		if err != nil {
			return nil, fmt.Errorf("%s: %w", m.Path, err)
		}
		own := len(files)
		below, err := m.below()
		if err != nil {
			return nil, err
		}
		for _, folder := range below {
			more, err := m.files(folder)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", m.Path, err)
			}
			files = append(files, more...)
		}
		found := false
		for i, file := range files {
			if slices.Contains(files[:i], file) { // a folder of licences that also leads to a package
				continue
			}
			t, err := os.ReadFile(filepath.Join(m.Dir, file))
			if err != nil {
				return nil, fmt.Errorf("%s: %w", m.Path, err)
			}
			text, ok := plain(t)
			if ok {
				found = found || i < own && isWhole(file, text)
			} else {
				text = "(This file is no text. It is in the source of the module.)"
			}
			title := strings.TrimSpace(m.Path+" "+m.Version) + ": " + filepath.ToSlash(file)
			fmt.Fprintf(&b, "%s\n%s\n\n%s\n\n\n", title, strings.Repeat("=", len(title)),
				strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n")))
		}
		if !found {
			return nil, fmt.Errorf("%s has no licence file", m.Path)
		}
	}
	return b.Bytes(), nil
}

// plain returns the text of a file as UTF-8, also of one in Latin-1, or in UTF-16
// with a byte order mark, as some Windows programs write; ok is false if it is no text.
func plain(data []byte) (text string, ok bool) {
	var order binary.ByteOrder
	switch {
	case bytes.HasPrefix(data, []byte{0xFF, 0xFE}):
		order = binary.LittleEndian
	case bytes.HasPrefix(data, []byte{0xFE, 0xFF}):
		order = binary.BigEndian
	default:
		if !utf8.Valid(data) { // Latin-1, the older encoding of most licences
			var b strings.Builder
			for _, c := range data {
				b.WriteRune(rune(c))
			}
			return b.String(), !bytes.Contains(data, []byte{0})
		}
		return strings.TrimPrefix(string(data), "\ufeff"), !bytes.Contains(data, []byte{0})
	}
	var u []uint16
	for i := 2; i+1 < len(data); i += 2 {
		u = append(u, order.Uint16(data[i:]))
	}
	return string(utf16.Decode(u)), true
}

// below lists the folders below that of the module that lead to what is built
// in, each once: code taken over from someone else has its licence there.
func (m module) below() ([]string, error) {
	var all []string
	for _, folder := range m.folders {
		rel, err := filepath.Rel(m.Dir, folder)
		if err != nil || !filepath.IsLocal(rel) {
			return nil, fmt.Errorf("%s: %s is not in %s", m.Path, folder, m.Dir)
		}
		for ; rel != "."; rel = filepath.Dir(rel) {
			all = append(all, rel)
		}
	}
	slices.Sort(all)
	return slices.Compact(all), nil
}

// files lists the licence files in a folder of the module, also those in a
// folder of licences in it.
func (m module) files(folder string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(m.Dir, folder))
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		file := filepath.Join(folder, e.Name())
		switch {
		case !e.IsDir() && isLicence(e.Name()):
			out = append(out, file)
		case e.IsDir() && licenceFolder.MatchString(e.Name()):
			err := fs.WalkDir(os.DirFS(m.Dir), filepath.ToSlash(file), func(p string, d fs.DirEntry, err error) error {
				if err == nil && !d.IsDir() && isText(p) {
					out = append(out, filepath.FromSlash(p))
				}
				return err
			})
			if err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// The names of files with a licence, of those that add to one, and of folders
// that hold licences: LICENSE.md, MIT-LICENSE.txt and UNLICENSE; also NOTICE,
// COPYRIGHT and THIRD_PARTY_LICENSES; LICENSES.
var (
	licenceName   = regexp.MustCompile(`(?i)^(LICEN[SC]E|COPYING)|LICEN[SC]E(\.[a-z]+)?$`)
	addsToLicence = regexp.MustCompile(`(?i)LICEN[SC]E|COPYING|NOTICE|COPYRIGHT`)
	licenceFolder = regexp.MustCompile(`(?i)LICEN[SC]ES?$`)
)

// isLicence says whether a file belongs to the licence of its folder. The source
// of a program about licences does only if its name begins like that of one.
func isLicence(name string) bool {
	at := addsToLicence.FindStringIndex(name)
	return at != nil && (at[0] == 0 || isText(name))
}

// isWhole says whether a file is a licence text: more than a notice, and no file
// about licences. The others are written all the same, as they may add to it.
func isWhole(file, text string) bool {
	folder, name := filepath.Split(file)
	return strings.TrimSpace(text) != "" && isText(name) && (folder != "" || licenceName.MatchString(name))
}

func isText(name string) bool {
	return !slices.Contains(notTexts, strings.ToLower(filepath.Ext(name)))
}

// notTexts are the endings of files about licences that are no licence: the
// source of a program, its settings and data.
var notTexts = strings.Fields(".go .mod .sum .s .c .h .cc .cpp .rs .java .js .mjs .ts .py .rb .pl .php .sh .bat .cmd .ps1 .json .yaml .yml .toml .xml .csv .ini .cfg .tmpl .tpl .gotmpl .css .png .svg .bak .orig")
