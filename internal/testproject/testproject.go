// Package testproject makes small Go projects for the tests of the tools that
// check a project from outside. Only tests use it.
package testproject

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// System is this one, as in project.json.
const System = runtime.GOOS + "/" + runtime.GOARCH

// New writes a module with these files, makes it the current folder and keeps
// what is printed for Printed. Without a go.mod in files, it gets one.
func New(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	all := map[string]string{"go.mod": "module ex.org/m\n\ngo 1.27\n"}
	maps.Copy(all, files)
	Write(t, root, all)
	t.Chdir(root)
	// The same code gives the same programs in every folder, so that Go builds
	// the tools of Tools only once.
	t.Setenv("GOFLAGS", "-trimpath")
	t.Setenv("GOWORK", "off")
	capture(t)
	return root
}

// Write writes the files below root.
func Write(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// Commit makes the current folder a Git repository with all files in it.
func Commit(t *testing.T) {
	t.Helper()
	for _, args := range [][]string{
		{"init", "-q"},
		{"-c", "core.autocrlf=false", "add", "-A"},
		{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "all"},
	} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
}

// Tools are files for a project whose staticcheck, govulncheck and deadcode
// are programs of its own, for "go tool": they need no network, and say what
// the test wants. Each prints the file say/NAME of the project, if there is
// one, with the variables of the environment in it ($GOOS), and then ends with
// an error, as the real ones do; deadcode ends without. For "deadcode -test" the
// file is say/deadcode-test.
func Tools() map[string]string {
	files := map[string]string{
		"go.mod": "module ex.org/m\n\ngo 1.27\n\n" +
			"tool (\n\tex.org/tools/deadcode\n\tex.org/tools/govulncheck\n\tex.org/tools/staticcheck\n)\n\n" +
			"require ex.org/tools v0.0.0 // indirect\n\nreplace ex.org/tools => ./tools\n",
		"tools/go.mod": "module ex.org/tools\n\ngo 1.27\n",
	}
	for name, code := range map[string]string{"staticcheck": "1", "govulncheck": "3", "deadcode": "0"} {
		files["tools/"+name+"/main.go"] = "package main\n\nimport \"os\"\n\nfunc main() {\n" +
			"\tname := \"say/" + name + "\"\n\tif os.Args[1] == \"-test\" {\n\t\tname += \"-test\"\n\t}\n" +
			"\ttext, err := os.ReadFile(name)\n\tif err == nil {\n" +
			"\t\tos.Stdout.WriteString(os.ExpandEnv(string(text)))\n\t\tos.Exit(" + code + ")\n\t}\n}\n"
	}
	return files
}

// ToolSettings is the part "tools" of project.json for Tools.
const ToolSettings = `"tools": {"staticcheck": "go tool", "govulncheck": "go tool", "deadcode": "go tool"}`

// capture puts what the tools print into a file. go test would take the
// coverage of the small module for that of the package.
func capture(t *testing.T) {
	t.Helper()
	file, err := os.Create(filepath.Join(t.TempDir(), "printed"))
	if err != nil {
		t.Fatal(err)
	}
	stdout, stderr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = file, file
	t.Cleanup(func() {
		os.Stdout, os.Stderr = stdout, stderr
		file.Close()
	})
}

// Printed returns what was printed since New or the last call.
func Printed(t *testing.T) string {
	t.Helper()
	text, err := os.ReadFile(os.Stdout.Name())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Stdout.Truncate(0); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stdout.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	return string(text)
}
