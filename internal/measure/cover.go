package measure

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Profile holds the blocks of one or more coverage profiles. A block that
// one of them reached counts as reached: tests that skip on one system run
// on the other.
type Profile map[string]block

type block struct {
	statements int
	reached    bool
}

// Read adds a profile written by go test -coverprofile. A file in both must
// have the same blocks: else they are from different states of the code, and
// together they would say nothing about either.
func (p Profile) Read(r io.Reader) error {
	added := Profile{}
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := sc.Text()
		if line == "" || strings.HasPrefix(line, "mode:") {
			continue
		}
		key, b, err := parseBlock(line)
		if err != nil {
			return fmt.Errorf("coverage profile: unexpected line %s: %w", strconv.Quote(line), err)
		}
		b.reached = b.reached || added[key].reached
		added[key] = b
	}
	if err := sc.Err(); err != nil {
		return err
	}
	before, now := p.blocks(), added.blocks()
	for file, blocks := range now {
		if old, ok := before[file]; ok && !maps.Equal(old, blocks) {
			return fmt.Errorf("coverage profile: %s has other blocks than in the profile before: they are from different states of the code", file)
		}
	}
	for key, b := range added {
		b.reached = b.reached || p[key].reached
		p[key] = b
	}
	return nil
}

// parseBlock reads "file.go:1.2,3.4 5 1". The name of the file may have spaces.
func parseBlock(line string) (key string, b block, err error) {
	f := strings.Split(line, " ")
	if len(f) < 3 {
		return "", b, errors.New("too short")
	}
	n := len(f) - 2
	key = strings.Join(f[:n], " ")
	if !strings.Contains(key, ".go:") {
		return "", b, errors.New("no file")
	}
	if b.statements, err = strconv.Atoi(f[n]); err != nil {
		return "", b, err
	}
	count, err := strconv.ParseUint(f[n+1], 10, 64)
	b.reached = count > 0
	return key, b, err
}

// blocks returns the blocks of each file, with their numbers of statements.
func (p Profile) blocks() map[string]map[string]int {
	out := map[string]map[string]int{}
	for key, b := range p {
		file := fileOf(key)
		if out[file] == nil {
			out[file] = map[string]int{}
		}
		out[file][key] = b.statements
	}
	return out
}

func fileOf(key string) string { return key[:strings.LastIndex(key, ".go:")+len(".go")] }

// instrumentedBlock is a block in what "go tool cover -mode=set" writes: its
// lines, and its columns as end<<16 | start.
var instrumentedBlock = regexp.MustCompile(`(?m)^\s*(\d+), (\d+), 0x([0-9a-f]+), // \[\d+\]`)

// HasBlocks reports whether a file has code whose coverage counts. instrumented
// is what "go tool cover -mode=set" makes of it.
func HasBlocks(instrumented string) bool { return instrumentedBlock.MatchString(instrumented) }

// Same reports whether the blocks of file, by its path in the module, are those
// of its present source. instrumented is what "go tool cover -mode=set" makes of it.
func (p Profile) Same(module, file, instrumented string) bool {
	key := module + "/" + file
	now := map[string]bool{}
	for _, m := range instrumentedBlock.FindAllStringSubmatch(instrumented, -1) {
		columns, _ := strconv.ParseUint(m[3], 16, 32)
		now[fmt.Sprintf("%s:%s.%d,%s.%d", key, m[1], columns&0xFFFF, m[2], columns>>16)] = true
	}
	blocks := p.blocks()[key]
	for b := range blocks {
		if !now[b] {
			return false
		}
	}
	return len(blocks) == len(now)
}

// Files returns the files, by their paths in the module.
func (p Profile) Files(module string) []string {
	var out []string
	for file := range p.blocks() {
		out = append(out, strings.TrimPrefix(file, module+"/"))
	}
	slices.Sort(out)
	return out
}

// Coverage is a number of statements and how many of them ran.
type Coverage struct {
	Statements int `json:"statements"`
	Reached    int `json:"reached"`
}

// Percent is 100 without statements: there is nothing left to test.
func (c Coverage) Percent() float64 {
	if c.Statements == 0 {
		return 100
	}
	return 100 * float64(c.Reached) / float64(c.Statements)
}

// Packages returns the coverage of each package, by its path in the module.
func (p Profile) Packages(module string) map[string]Coverage {
	out := map[string]Coverage{}
	for key, b := range p {
		pkg := strings.TrimPrefix(strings.TrimPrefix(path.Dir(fileOf(key)), module), "/")
		c := out[pkg]
		c.Statements += b.statements
		if b.reached {
			c.Reached += b.statements
		}
		out[pkg] = c
	}
	return out
}
