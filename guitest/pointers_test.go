package guitest

import (
	"go/ast"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestPointerArgumentsOfThisModule(t *testing.T) { PointerArguments(t, "..") }

// The names other modules rely on are those win32 has.
func TestEscapingFunctionsOfWin32(t *testing.T) {
	files, err := sources(token.NewFileSet(), filepath.Join("..", "win32"))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for f := range files {
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Name.IsExported() && hasDirective(fn.Doc) {
				got = append(got, fn.Name.Name)
			}
		}
	}
	slices.Sort(got)
	if !slices.Equal(got, escaping) {
		t.Errorf("win32 has %v, the check knows %v", got, escaping)
	}
}

func TestPointerArgumentsFindsWhatIsMissing(t *testing.T) {
	root := t.TempDir()
	write := func(path, text string) {
		t.Helper()
		path = filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const p = "uintptr(unsafe.Pointer(&x))"
	write("a/a.go", "package a\nfunc bare(p uintptr) { proc.Call(p) }\n\n// kept\n//\n//go:uintptrescapes\nfunc kept(p uintptr) { proc.Call(p) }\n\n"+
		"func f() {\n\tproc.Call("+p+")\n\tsyscall.SyscallN(1, "+p+")\n\twin32.SendMessage(h, 1, 0, "+p+")\n\tkept("+p+")\n\t_ = uint64("+p+")\n\tbare(uintptr(x))\n\tbare("+p+")\n}\n")
	write("b/b.go", "package b\n// SendMessage lacks the directive.\nfunc SendMessage(p uintptr) {}\nfunc f() { SendMessage("+p+"); other.Unknown("+p+") }\n")
	write("b/b_test.go", "package b\nfunc g() { SendMessage("+p+") }\n")
	write("c/c.go", "package c\nfunc f() {\n\tp := "+p+"\n\tp = "+p+"\n\ts.p = "+p+"\n\t_ = "+p+"\n\tvar q = "+p+"\n\t_, r := 1, "+p+"\n\tvar _ = "+p+"\n\ta, b := g()\n}\nfunc g() uintptr { return "+p+" }\n")
	write("other/go.mod", "module other\n")
	write("other/o.go", "package other\nfunc g() { Unknown("+p+") }\n")
	bad, err := pointerArguments(root)
	if err != nil {
		t.Fatal(err)
	}
	for i := range bad {
		bad[i] = filepath.ToSlash(strings.TrimPrefix(bad[i], root+string(filepath.Separator)))
	}
	// win32.SendMessage in a: a package of the module declares the name without the directive.
	want := []string{"a/a.go:12:2: SendMessage", "a/a.go:16:2: bare", "b/b.go:4:12: SendMessage", "b/b.go:4:54: Unknown", "c/c.go:12:20: the result",
		"c/c.go:3:2: the variable p", "c/c.go:4:2: the variable p", "c/c.go:7:6: the variable q", "c/c.go:8:2: the variable r"}
	if !slices.Equal(bad, want) {
		t.Errorf("found %q, want %q", bad, want)
	}
}
