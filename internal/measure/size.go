// Package measure holds the parts of the quality tool that need no command:
// the size and complexity of functions, coverage profiles, mutants, the
// levels, and the report. docs/SPEC-quality.md defines all of them.
// What differs between the projects is in their docs/quality.
package measure

import (
	"fmt"
	"go/ast"
	"go/token"
	"iter"
)

// Limits of SPEC-quality section 3. They are the same for all projects and
// are not settings: an exception needs a reason in project.json.
const (
	MaxComplexity    = 20
	MaxFunctionLines = 100
	MaxFileLines     = 500
	// MutantsTried is how many mutants of a package are tried, if it has more (section 5.1).
	MutantsTried = 150
)

// The measures an Exception can name.
const (
	Complexity = "complexity"
	Lines      = "lines"
	FileLines  = "file"
)

// Over is a function or file above a limit.
type Over struct {
	Name    string `json:"name"` // "internal/x/y.go" or "internal/x/y.go T.method"
	Measure string `json:"measure"`
	Value   int    `json:"value"`
}

// Size counts what was looked at and lists what is above a limit.
type Size struct {
	Files     int    `json:"files"`
	Functions int    `json:"functions"`
	Over      []Over `json:"over"`
}

// Add measures one parsed production file.
func (s *Size) Add(fset *token.FileSet, path string, file *ast.File) {
	s.Files++
	if n := lineOf(fset, file.FileEnd); n > MaxFileLines {
		s.Over = append(s.Over, Over{path, FileLines, n})
	}
	seen := map[string]int{}
	unique := func(name string) string { // a file can have several init and _
		if seen[name]++; seen[name] > 1 {
			name = fmt.Sprintf("%s (%d)", name, seen[name])
		}
		return path + " " + name
	}
	for _, d := range file.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Body != nil {
			s.add(fset, unique(funcName(fn)), fn)
		}
		for name, value := range variables(d) {
			if functions := literals(value); len(functions) > 0 {
				s.add(fset, unique(name), functions...)
			}
		}
	}
}

// lineOf is the line in the file, whatever a //line comment says.
func lineOf(fset *token.FileSet, p token.Pos) int { return fset.PositionFor(p, false).Line }

// add measures the functions with one name. There can be several in the value
// of a variable: the largest counts.
func (s *Size) add(fset *token.FileSet, name string, functions ...ast.Node) {
	branches, lines := 0, 0
	for _, fn := range functions {
		s.Functions++
		branches = max(branches, complexity(fn))
		lines = max(lines, lineOf(fset, fn.End())-lineOf(fset, fn.Pos())+1)
	}
	if branches > MaxComplexity {
		s.Over = append(s.Over, Over{name, Complexity, branches})
	}
	if lines > MaxFunctionLines {
		s.Over = append(s.Over, Over{name, Lines, lines})
	}
}

// variables yields the values of the package's variables in d, each with the
// name of its variable; of "a, b = f()", with the first.
func variables(d ast.Decl) iter.Seq2[string, ast.Expr] {
	return func(yield func(string, ast.Expr) bool) {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok != token.VAR {
			return
		}
		for _, spec := range g.Specs {
			v := spec.(*ast.ValueSpec)
			for i, value := range v.Values {
				if !yield(v.Names[min(i, len(v.Names)-1)].Name, value) {
					return
				}
			}
		}
	}
}

// literals returns the function literals in value that stand in no other.
func literals(value ast.Expr) []ast.Node {
	var out []ast.Node
	ast.Inspect(value, func(n ast.Node) bool {
		fn, ok := n.(*ast.FuncLit)
		if ok {
			out = append(out, fn)
		}
		return !ok
	})
	return out
}

// complexity is the cyclomatic complexity: 1, and 1 more for each if, for,
// case other than default, && and ||. Function literals count for the
// function they stand in.
func complexity(fn ast.Node) int {
	n := 1
	ast.Inspect(fn, func(node ast.Node) bool {
		switch x := node.(type) {
		case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt:
			n++
		case *ast.CaseClause:
			if x.List != nil {
				n++
			}
		case *ast.CommClause:
			if x.Comm != nil {
				n++
			}
		case *ast.BinaryExpr:
			if x.Op == token.LAND || x.Op == token.LOR {
				n++
			}
		}
		return true
	})
	return n
}

// funcName returns "f", or "T.f" for a method.
func funcName(fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return fn.Name.Name
	}
	t := fn.Recv.List[0].Type
	for {
		switch x := t.(type) {
		case *ast.StarExpr:
			t = x.X
		case *ast.IndexExpr:
			t = x.X
		case *ast.IndexListExpr:
			t = x.X
		case *ast.Ident:
			return x.Name + "." + fn.Name.Name
		default:
			return fn.Name.Name
		}
	}
}
