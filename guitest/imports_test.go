package guitest

import (
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
)

// The programs check their own packages for what may touch files, the network or other programs. They
// can't look into this module, so the toolkit promises it here (docs/SPEC-toolkit.md, TK-1, TK-2).
func TestToolkitImports(t *testing.T) {
	const win32, secret = "github.com/phsc84/safekit/win32", "github.com/phsc84/safekit/internal/secret"
	allowed := []string{"crypto/sha256", "encoding/binary", "errors", "fmt", "image", "image/draw", "maps", "math", "path/filepath", "regexp", "runtime", "slices", "strings", "sync", "syscall", "time",
		"unicode", "unicode/utf16", "unicode/utf8", "unsafe", "golang.org/x/sys/windows"}
	for dir, list := range map[string][]string{"internal/secret": allowed, "win32": append([]string{secret}, allowed...), "widget": append([]string{win32}, allowed...)} {
		files, err := sources(token.NewFileSet(), filepath.Join("..", dir))
		if err != nil || len(files) < 3 {
			t.Fatalf("%s: %d files, %v", dir, len(files), err)
		}
		for f := range files {
			for _, imp := range f.Imports {
				if path, _ := strconv.Unquote(imp.Path.Value); !slices.Contains(list, path) {
					t.Errorf("%s imports %s", dir, path)
				}
			}
		}
	}
}
