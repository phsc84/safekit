package licences

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestTexts(t *testing.T) {
	dir := t.TempDir()
	mod := func(name, file, text string) module {
		put(t, filepath.Join(dir, name, file), text)
		return module{Path: name, Version: "v1", Dir: filepath.Join(dir, name)}
	}
	a := mod("a", "LICENSE.md", "text A\r\nmore")
	mod("a", "NOTICE", "notice A")
	mod("a", "LICENSE.csv", "list A")
	b, err := texts([]module{a, mod("b", "copying", "text B")})
	if s := string(b); err != nil || !strings.Contains(s, "a v1: LICENSE.md\n================\n\ntext A\nmore") ||
		!strings.Contains(s, "notice A") || !strings.Contains(s, "list A") || !strings.Contains(s, "text B") {
		t.Errorf("%s, %v", b, err)
	}
	// Other names, and a folder of licences, which also has a program.
	for _, file := range []string{"COPYRIGHT", "third-party-notices.txt", "LICENSES/MIT.txt", "LICENSES/list.go", "add-license.sh"} {
		mod("g", file, "text of "+file)
	}
	g := mod("g", "MIT-LICENSE.txt", "text G")
	g.folders = []string{filepath.Join(g.Dir, "LICENSES")}
	b, err = texts([]module{g, mod("h", "LICENSES/others/BSD", "text H"), mod("i", "UNLICENSE", "text I")})
	var titles []string
	for line := range strings.Lines(string(b)) {
		if name, ok := strings.CutPrefix(line, "g v1: "); ok {
			titles = append(titles, strings.TrimSpace(name))
		}
	}
	if err != nil || !slices.Equal(titles, []string{"COPYRIGHT", "LICENSES/MIT.txt", "MIT-LICENSE.txt", "third-party-notices.txt"}) || !strings.Contains(string(b), "text H") {
		t.Errorf("%q, %v", titles, err)
	}
	for name, m := range map[string]module{"only a copyright": mod("j", "COPYRIGHT", "x"), "only those of others": mod("k", "THIRD_PARTY_LICENSES", "x"), "no licence": mod("c", "README", "x"), "only a notice": mod("d", "NOTICE", "x"),
		"only a program about licences": mod("e", "license.go", "package e"), "an empty licence": mod("f", "LICENSE", " \n")} {
		if _, err := texts([]module{a, m}); err == nil || !strings.Contains(err.Error(), "has no licence file") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := texts([]module{{Path: "gone", Dir: filepath.Join(dir, "gone")}}); err == nil {
		t.Error("a missing folder is no error")
	}
	for _, folder := range []string{filepath.Join(dir, "b"), filepath.Join(a.Dir, "gone")} {
		a.folders = []string{a.Dir, folder}
		if _, err := texts([]module{a}); err == nil {
			t.Errorf("a package in %s is no error", folder)
		}
	}
}

// The texts are UTF-8, whatever a file has; one that is no text is named, but is no licence.
func TestTextsInOtherEncodings(t *testing.T) {
	dir := t.TempDir()
	mod := func(name string, files map[string]string) module {
		for file, text := range files {
			put(t, filepath.Join(dir, name, file), text)
		}
		return module{Path: name, Version: "v1", Dir: filepath.Join(dir, name)}
	}
	b, err := texts([]module{
		mod("a", map[string]string{"LICENSE": "\xFF\xFEL\x00\xE4\x00\r\x00\n\x00!\x00"}),
		mod("b", map[string]string{"LICENSE": "\xFE\xFF\x00B\xD8\x3D\xDE\x00\x00."}),
		mod("c", map[string]string{"LICENSE": "\ufeffmarked", "LICENSE.pdf": "%PDF\x00", "NOTICE": "\xA9 M\xFCller"}),
	})
	for _, want := range []string{"\n\nLä\n!\n", "\n\nB😀.\n", "\n\nmarked\n", "\n\n© Müller\n", "c v1: LICENSE.pdf\n=================\n\n(This file is no text."} {
		if !strings.Contains(string(b), want) {
			t.Errorf("%q is missing in\n%q", want, b)
		}
	}
	if err != nil || strings.Contains(string(b), "\x00") {
		t.Errorf("%q, %v", b, err)
	}
	for name, text := range map[string]string{"d": "%PDF\x00", "e": "\xFF\xFE \x00"} {
		if _, err := texts([]module{mod(name, map[string]string{"LICENSE": text})}); err == nil || !strings.Contains(err.Error(), "has no licence file") {
			t.Errorf("%q: %v", text, err)
		}
	}
}

func TestCompare(t *testing.T) {
	mods := []module{{Path: "example.com/a"}, {Path: "example.com/b"}}
	const head = "Text about and/or, see\nhttps://example.com/x for more, or\nlicenses/Go-modules.txt of a release\n  example.com/indented MIT\n"
	for _, c := range []struct{ name, list, want string }{
		{"complete", head + "example.com/a   MIT\nexample.com/b   BSD\n", ""},
		{"one missing", head + "example.com/a   MIT\n", "example.com/b isn't in THIRD_PARTY_LICENSES"},
		{"one too many", "example.com/a MIT\nexample.com/b MIT\nexample.com/old MIT\n", "example.com/old is in THIRD_PARTY_LICENSES, but in no program"},
	} {
		got := ""
		if err := compare(mods, c.list); err != nil {
			got = err.Error()
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestDecode(t *testing.T) {
	mods, err := decode(nil, []byte(`{} {"Module":{"Path":"own","Main":true}} {"Module":{"Path":"a","Dir":"x","Replace":{"Path":"../a","Dir":"y"}}}`), "own")
	if err != nil || len(mods) != 1 || mods[0].Path != "a" || mods[0].Dir != "y" {
		t.Errorf("%v, %v", mods, err)
	}
	mods, err = decode(mods, []byte(`{"Standard":true,"Root":"go","Dir":"go/src/fmt"} {"Dir":"y/b","EmbedFiles":["f/x"],"Module":{"Path":"a","Dir":"y"}}`), "own")
	if err != nil || len(mods) != 2 || len(mods[0].folders) != 3 || mods[0].folders[2] != filepath.Join("y", "b", "f") || mods[1].Path != goName || mods[1].Dir != "go" {
		t.Errorf("%+v, %v", mods, err)
	}
	if _, err := decode(nil, []byte("{"), "own"); err == nil {
		t.Error("broken output is no error")
	}
}

func TestLoad(t *testing.T) {
	file := filepath.Join(t.TempDir(), "licences.json")
	for text, ok := range map[string]bool{
		`{"programs":[{"system":"windows/amd64","package":"./cmd/x"}]}`: true,
		`{"programs":[]}`: false,
		`{"programs":[{"system":"windows/amd64","package":"./cmd/x"}]}, {}`:                                                          false,
		`{"programs":[{"system":"windows/amd64","package":"./cmd/x"}], "programs":[{"system":"windows/amd64","package":"./cmd/y"}]}`: false,
		`{"programs":[{"system":"windows","package":"./cmd/x"}]}`:                                                                    false,
		`{"programs":[{"system":"windows/amd64"}]}`:                                                                                  false,
		`{"programs":[{"system":"windows/amd64","pkg":"./cmd/x"}]}`:                                                                  false,
	} {
		put(t, file, text)
		if _, err := load(file); (err == nil) != ok {
			t.Errorf("%s: %v", text, err)
		}
	}
	if _, err := load(file + "x"); err == nil {
		t.Error("a missing file is no error")
	}
}

// TestRun: the whole way in a small project with one module of someone else,
// which only one of two systems uses.
func TestRun(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	t.Setenv("GOFLAGS", "-mod=mod")
	t.Setenv("GOWORK", "off")
	put(t, "go.mod", "module own\n\ngo 1.27\n\nrequire example.com/dep v1.0.0\n\nreplace example.com/dep => ./dep\n")
	put(t, "dep/go.mod", "module example.com/dep\n\ngo 1.27\n")
	put(t, "dep/dep.go", "package dep\n\nimport _ \"example.com/dep/other/code\"\n")
	put(t, "dep/other/LICENSE", "of someone else")
	put(t, "dep/other/code/code.go", "package code\n\nimport _ \"embed\"\n\n//go:embed fonts/a.txt\nvar A string\n")
	put(t, "dep/other/code/fonts/a.txt", "a")
	put(t, "dep/other/code/fonts/COPYING", "of the font")
	put(t, "dep/unused/unused.go", "package unused\n")
	put(t, "dep/unused/LICENSE", "of what is not built in")
	put(t, "dep/LICENSE", "the licence of dep")
	put(t, "cmd/p/main.go", "package main\n\nfunc main() {}\n")
	put(t, "cmd/p/x_darwin.go", "package main\n\nimport _ \"example.com/dep\"\n")
	put(t, "THIRD_PARTY_LICENSES", "example.com/dep   MIT\n")
	settings := func(systems ...string) {
		var p []string
		for _, s := range systems {
			p = append(p, `{"system":"`+s+`","package":"./cmd/p"}`)
		}
		put(t, "scripts/licences.json", `{"programs":[`+strings.Join(p, ",")+`]}`)
	}
	if Used(root) {
		t.Error("a project without settings uses the tool")
	}
	var out bytes.Buffer
	settings("windows/amd64")
	if !Used(root) {
		t.Error("a project with settings doesn't use the tool")
	}
	if err := Run([]string{"check"}, &out); err == nil || !strings.Contains(err.Error(), "example.com/dep is in") {
		t.Errorf("a module that isn't built in: %v", err)
	}
	settings("windows/amd64", "darwin/arm64")
	if err := Run([]string{"check"}, &out); err != nil || !strings.Contains(out.String(), "names all 1 modules") {
		t.Errorf("%s, %v", out.String(), err)
	}
	if err := Run([]string{"write", "texts.txt"}, &out); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile("texts.txt")
	if s := string(b); err != nil || !strings.Contains(s, "the licence of dep") || !strings.HasPrefix(s, "Go standard library and runtime: LICENSE") {
		t.Errorf("%.200s, %v", b, err)
	}
	if s := string(b); !strings.Contains(s, "example.com/dep v1.0.0: other/LICENSE\n") || !strings.Contains(s, "of someone else") ||
		!strings.Contains(s, "other/code/fonts/COPYING\n") || strings.Contains(s, "not built in") {
		t.Errorf("the licences inside a module: %.200s", s[strings.Index(s, "example.com/dep"):])
	}
	for _, args := range [][]string{nil, {"write"}, {"check", "x"}, {"other"}} {
		if err := Run(args, &out); err == nil || !strings.HasPrefix(err.Error(), "usage") {
			t.Errorf("%v: %v", args, err)
		}
	}
}

// The other modules of a workspace are those of someone else, as without it.
func TestWorkspace(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("GOWORK", "")
	put(t, "go.work", "go 1.27\n\nuse (\n\t./own\n\t./dep\n)\n")
	put(t, "dep/go.mod", "module example.com/dep\n\ngo 1.27\n")
	put(t, "dep/dep.go", "package dep\n")
	put(t, "dep/LICENSE", "the licence of dep")
	put(t, "own/go.mod", "module own\n\ngo 1.27\n\nrequire example.com/dep v1.0.0\n")
	put(t, "own/cmd/p/main.go", "package main\n\nimport _ \"example.com/dep\"\n\nfunc main() {}\n")
	put(t, "own/scripts/licences.json", `{"programs":[{"system":"windows/amd64","package":"./cmd/p"}]}`)
	put(t, "own/THIRD_PARTY_LICENSES", "example.com/dep   MIT\n")
	t.Chdir("own")
	var out bytes.Buffer
	if err := Run([]string{"check"}, &out); err != nil || !strings.Contains(out.String(), "names all 1 modules") {
		t.Errorf("%s, %v", out.String(), err)
	}
	if err := Run([]string{"write", "texts.txt"}, &out); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile("texts.txt"); err != nil || !strings.Contains(string(b), "example.com/dep: LICENSE\n") {
		t.Errorf("no licence of the other module: %v", err)
	}
}

// What can't be compared or written is an error, never a list that passes.
func TestRunFails(t *testing.T) {
	const good = `{"programs":[{"system":"windows/amd64","package":"./cmd/p"}]}`
	for name, c := range map[string]struct{ settings, list, program string }{
		"no settings":     {"", "x", "package main\n\nfunc main() {}\n"},
		"no list":         {good, "", "package main\n\nfunc main() {}\n"},
		"no such package": {strings.Replace(good, "cmd/p", "cmd/gone", 1), "x", "package main\n\nfunc main() {}\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			t.Setenv("GOWORK", "off")
			put(t, "go.mod", "module own\n\ngo 1.27\n")
			put(t, "cmd/p/main.go", c.program)
			if c.settings != "" {
				put(t, "scripts/licences.json", c.settings)
			}
			if c.list != "" {
				put(t, "THIRD_PARTY_LICENSES", c.list)
			}
			var out bytes.Buffer
			if err := Run([]string{"check"}, &out); err == nil || out.Len() > 0 {
				t.Errorf("check: %v, %q", err, out.String())
			}
			if name == "no list" {
				return // write needs none
			}
			if err := Run([]string{"write", "texts.txt"}, &out); err == nil {
				t.Error("write reports nothing")
			}
			if _, err := os.Stat("texts.txt"); err == nil {
				t.Error("write left a file")
			}
		})
	}
}
