package winres

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/phsc84/safekit/internal/testproject"
)

var sample = Settings{Name: "Test & Co", Version: "2.4.1", Company: "phsc84", Copyright: "Copyright (c) 2026", Filename: "Test.exe", Icon: "app.ico"}

// ico is an icon file of the images given, which need not be pictures.
func ico(images ...string) []byte {
	b := []byte{0, 0, 1, 0, byte(len(images)), 0}
	offset := 6 + 16*len(images)
	for i, img := range images {
		b = append(b, byte(16*(i+1)), byte(16*(i+1)), 0, 0, 1, 0, 32, 0)
		b = le.AppendUint32(b, uint32(len(img)))
		b = le.AppendUint32(b, uint32(offset))
		offset += len(img)
	}
	return append(b, strings.Join(images, "")...)
}

const settingsText = `{"name": "Test & Co", "version": "2.4.1", "company": "phsc84", "copyright": "Copyright (c) 2026", "filename": "Test.exe", "icon": "app.ico"}`

// project writes the settings and an icon and returns the path of the settings.
func project(t *testing.T, settings string) string {
	t.Helper()
	dir := t.TempDir()
	file := filepath.Join(dir, "winres.json")
	for path, data := range map[string][]byte{file: []byte(settings), filepath.Join(dir, "app.ico"): ico("small", "larger image")} {
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return file
}

func TestLoad(t *testing.T) {
	if got, err := Load(project(t, settingsText)); err != nil || got != sample {
		t.Errorf("%+v, %v", got, err)
	}
	for text, want := range map[string]string{
		`{`:                "winres.json",
		settingsText + "}": "winres.json",
		strings.Replace(settingsText, `"company"`, `"firm"`, 1):    "firm",
		strings.Replace(settingsText, `"phsc84"`, `""`, 1):         "company is missing",
		strings.Replace(settingsText, `2.4.1`, `2.4`, 1):           "1.2.3",
		strings.Replace(settingsText, `2.4.1`, `2.4.1+dev`, 1):     "1.2.3",
		strings.Replace(settingsText, `2.4.1`, `2.4.100000000`, 1): "1.2.3",
	} {
		if _, err := Load(project(t, text)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", text, err, want)
		}
	}
	if _, err := Load(filepath.Join(t.TempDir(), "no.json")); !errors.Is(err, os.ErrNotExist) {
		t.Error(err)
	}
}

func TestDevVersion(t *testing.T) {
	now := time.Date(2026, 12, 27, 0, 30, 0, 0, time.FixedZone("CET", 3600))
	fail := errors.New("no git")
	for _, c := range []struct {
		log, status        string
		changed            bool
		logFail, statusErr error
		want, wantErr      string
	}{
		{log: "1798279800 5c924b2", changed: true, want: "2.4.0+dev.20261226T2330Z.5c924b2.modified"},
		{log: "1798279800 5c924b2", want: "2.4.0+dev.20261226T1010Z.5c924b2"},
		{log: "1798279800 5c924b2", status: "?? new.txt", want: "2.4.0+dev.20261226T2330Z.5c924b2.modified"},
		{logFail: fail, wantErr: "no git"},
		{log: "1798279800 5c924b2", statusErr: fail, wantErr: "no git"},
		{log: "nonsense", wantErr: "unexpected output"},
		{log: "1798279800", wantErr: "unexpected output"},
	} {
		got, err := devVersion("2.4.0", c.changed, func(args ...string) (string, error) {
			if args[0] == "log" {
				return c.log, c.logFail
			}
			return c.status, c.statusErr
		}, now)
		if got != c.want || (err == nil) != (c.wantErr == "") || err != nil && !strings.Contains(err.Error(), c.wantErr) {
			t.Errorf("%+v: %q, %v", c, got, err)
		}
	}
}

// A build says that it is changed also when the settings of Git hide a new file, or Git ignores the workspace.
func TestVersionOfAChangedProject(t *testing.T) {
	testproject.New(t, map[string]string{"winres/winres.json": settingsText, ".gitignore": "go.work\n"})
	testproject.Commit(t)
	t.Setenv("GOWORK", "")
	version := func() string {
		t.Helper()
		var b bytes.Buffer
		if err := Run([]string{"version"}, &b); err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(b.String())
	}
	if v := version(); strings.HasSuffix(v, ".modified") {
		t.Errorf("nothing is changed: %s", v)
	}
	testproject.Write(t, ".", map[string]string{"go.work": "go 1.27\n\nuse .\n"})
	if v := version(); !strings.HasSuffix(v, ".modified") {
		t.Errorf("in a workspace: %s", v)
	}
	t.Setenv("GOWORK", "off")
	if v := version(); strings.HasSuffix(v, ".modified") {
		t.Errorf("with the workspace off: %s", v)
	}
	if out, err := exec.Command("git", "config", "status.showUntrackedFiles", "no").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	testproject.Write(t, ".", map[string]string{"new.go": "package m\n"})
	if v := version(); !strings.HasSuffix(v, ".modified") {
		t.Errorf("with a new file: %s", v)
	}
}

func TestSplitIcon(t *testing.T) {
	good := ico("small", "larger image")
	images, group, err := splitIcon(good)
	if err != nil || len(images) != 2 || string(images[0]) != "small" || string(images[1]) != "larger image" {
		t.Fatalf("%q, %v", images, err)
	}
	// The group has 14 bytes per image, the last two the ID.
	if len(group) != 6+2*14 || !bytes.Equal(group[6:18], good[6:18]) || group[18] != 1 || group[32] != 2 {
		t.Errorf("group % x", group)
	}
	empty := ico()
	cursor := ico("x")
	cursor[2] = 2
	none := ico("")
	far := ico("x")
	le.PutUint32(far[18:], 0xFFFFFFFF)
	for name, b := range map[string][]byte{"nothing": nil, "no images": empty, "cursor": cursor, "empty image": none,
		"outside": far, "cut": good[:20], "cut image": good[:len(good)-1], "png": []byte("\x89PNG\r\n\x1a\n")} {
		if _, _, err := splitIcon(b); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestRun(t *testing.T) {
	file := project(t, settingsText)
	out := filepath.Join(t.TempDir(), "rsrc.syso")
	var b bytes.Buffer
	if err := Run([]string{"version", "-release", "-f", file}, &b); err != nil || b.String() != "2.4.1\n" {
		t.Errorf("%q, %v", b.String(), err)
	}
	b.Reset()
	if err := Run([]string{"version", "-f", file}, &b); err != nil || !strings.HasPrefix(b.String(), "2.4.1+dev.2") {
		t.Errorf("%q, %v", b.String(), err)
	}
	if err := Run([]string{"make", "-f", file, "-version", "2.4.1", "-o", out}, &b); err != nil {
		t.Fatal(err)
	}
	first, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	again, err := Object(sample, "2.4.1", filepath.Dir(file))
	if err != nil || !bytes.Equal(first, again) {
		t.Errorf("the same input gives another file: %v", err)
	}
	for want, args := range map[string][]string{
		"usage":               nil,
		"unknown command":     {"build"},
		"needs -version":      {"make", "-f", file},
		"does not belong":     {"make", "-f", file, "-version", "2.4.10", "-o", out},
		"unexpected argument": {"version", "-f", file, "more"},
		"not defined":         {"version", "-nonsense"},
		"no.json":             {"make", "-f", "no.json"},
	} {
		if err := Run(args, &b); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%v: %v, want %q", args, err, want)
		}
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(file), "app.ico"), []byte("no icon"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Run([]string{"make", "-f", file, "-version", "2.4.1", "-o", out}, &b); err == nil || !strings.Contains(err.Error(), "app.ico") {
		t.Error(err)
	}
	if err := os.Remove(filepath.Join(filepath.Dir(file), "app.ico")); err != nil {
		t.Fatal(err)
	}
	if err := Run([]string{"make", "-f", file, "-version", "2.4.1", "-o", out}, &b); !errors.Is(err, os.ErrNotExist) {
		t.Error(err)
	}
}
