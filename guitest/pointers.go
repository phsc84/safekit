package guitest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// escaping are the exported functions of win32 with the directive //go:uintptrescapes.
var escaping = []string{"PostMessage", "SendMessage"}

// PointerArguments fails for every call in the module at root (tests excluded) that passes
// uintptr(unsafe.Pointer(...)) to a function that does not keep the pointer alive.
//
// A Go pointer converted to uintptr in a call's arguments stays alive and in place until the call
// returns only when the callee is a system call (Proc.Call, syscall.SyscallN) or carries
// //go:uintptrescapes (unsafe.Pointer rule 4). A wrapper that takes uintptr and calls Proc.Call itself
// doesn't count: without the directive, the garbage collector may free the object or stack growth may
// move it before Windows uses it.
//
// It also fails for uintptr(unsafe.Pointer(...)) put into a variable or returned: from then on it is a plain number.
//
// A pointer stored in a struct as an integer is not a call argument, so this does not see it: its code
// pins what it points to with runtime.Pinner. runtime.KeepAlive does not keep it in place.
func PointerArguments(t testing.TB, root string) {
	t.Helper()
	bad, err := pointerArguments(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range bad {
		t.Errorf("%s gets uintptr(unsafe.Pointer(...)), which keeps nothing alive: add //go:uintptrescapes to the function, or keep an unsafe.Pointer and convert it in the Proc.Call", b)
	}
}

func pointerArguments(root string) ([]string, error) {
	fset := token.NewFileSet()
	files, err := sources(fset, root)
	if err != nil {
		return nil, err
	}
	keeps := keeping(files)
	var bad []string
	for f, dir := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			if name := plainNumber(n); name != "" {
				bad = append(bad, fset.Position(n.Pos()).String()+": "+name)
			}
			call, ok := n.(*ast.CallExpr)
			if !ok || !slices.ContainsFunc(call.Args, isPointerNumber) {
				return true
			}
			name, system := callee(call)
			if name != "" && !system && !keeps(dir, name) {
				bad = append(bad, fset.Position(call.Pos()).String()+": "+name)
			}
			return true
		})
	}
	slices.Sort(bad)
	return bad, nil
}

// sources parses the files of the module, each with the folder of its package. Folders Go ignores and
// those of other modules are left out.
func sources(fset *token.FileSet, root string) (map[*ast.File]string, error) {
	files := map[*ast.File]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if path != root && (strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") || name == "testdata" || name == "vendor") {
				return filepath.SkipDir
			}
			if other, _ := filepath.Glob(filepath.Join(path, "go.mod")); path != root && len(other) > 0 {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			return err
		}
		files[f] = filepath.Dir(path)
		return nil
	})
	return files, err
}

// keeping returns what tells whether the function name, called in the package of folder dir, keeps the
// pointers in its arguments alive. A name counts by its declaration in the same package; else every
// declaration of the module, or win32 of this one, must carry the directive.
func keeping(files map[*ast.File]string) func(dir, name string) bool {
	escapes, declared := map[string]bool{}, map[string]bool{}
	for f, dir := range files {
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok {
				continue
			}
			has := hasDirective(fn.Doc)
			for _, name := range []string{fn.Name.Name, dir + "." + fn.Name.Name} {
				escapes[name] = has && (escapes[name] || !declared[name])
				declared[name] = true
			}
		}
	}
	return func(dir, name string) bool {
		if own := dir + "." + name; declared[own] {
			return escapes[own]
		}
		if declared[name] {
			return escapes[name]
		}
		return slices.Contains(escaping, name)
	}
}

// hasDirective reports whether doc has //go:uintptrescapes, which Text drops.
func hasDirective(doc *ast.CommentGroup) bool {
	return doc != nil && slices.ContainsFunc(doc.List, func(c *ast.Comment) bool { return c.Text == "//go:uintptrescapes" })
}

// plainNumber names the variable that a statement or declaration puts uintptr(unsafe.Pointer(...)) into, or
// the result it returns it as; "" if it does neither.
func plainNumber(n ast.Node) string {
	switch s := n.(type) {
	case *ast.ReturnStmt:
		if slices.ContainsFunc(s.Results, isPointerNumber) {
			return "the result"
		}
	case *ast.AssignStmt:
		for i, value := range s.Rhs {
			if v, ok := s.Lhs[i].(*ast.Ident); ok && v.Name != "_" && isPointerNumber(value) {
				return "the variable " + v.Name
			}
		}
	case *ast.ValueSpec:
		if i := slices.IndexFunc(s.Values, isPointerNumber); i >= 0 && s.Names[i].Name != "_" {
			return "the variable " + s.Names[i].Name
		}
	}
	return ""
}

// isPointerNumber reports whether e is uintptr(unsafe.Pointer(...)).
func isPointerNumber(e ast.Expr) bool {
	conv, ok := e.(*ast.CallExpr)
	if !ok || len(conv.Args) != 1 {
		return false
	}
	if id, ok := conv.Fun.(*ast.Ident); !ok || id.Name != "uintptr" {
		return false
	}
	inner, ok := conv.Args[0].(*ast.CallExpr)
	return ok && of(inner.Fun, "Pointer", "unsafe")
}

// of reports whether e is pkg.name for one of pkgs.
func of(e ast.Expr, name string, pkgs ...string) bool {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != name {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && slices.Contains(pkgs, pkg.Name)
}

// callee returns the name of the function call calls, and whether it is a system call that keeps its
// arguments alive itself: a (Lazy)Proc's Call or a syscall or windows Syscall function. Conversions to a
// numeric type (uint64(uintptr(...))) have no callee.
func callee(call *ast.CallExpr) (name string, system bool) {
	switch fn := call.Fun.(type) {
	case *ast.Ident:
		switch fn.Name {
		case "uint64", "uint32", "uintptr", "int64":
			return "", false
		}
		return fn.Name, false
	case *ast.SelectorExpr:
		name = fn.Sel.Name
		return name, name == "Call" || strings.HasPrefix(strings.TrimPrefix(name, "Raw"), "Syscall") && of(fn, name, "syscall", "windows")
	}
	return "", false
}
