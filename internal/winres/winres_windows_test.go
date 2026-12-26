package winres

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows reads from a program built with the object file what went into it.
func TestWindowsReadsTheResources(t *testing.T) {
	const version = "2.4.1+dev.20261226T1010Z.5c924b2"
	settings := project(t, settingsText)
	dir := t.TempDir()
	for name, text := range map[string]string{"go.mod": "module resources\n\ngo 1.27\n", "main.go": "package main\n\nfunc main() {}\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := Run([]string{"make", "-f", settings, "-version", version, "-o", filepath.Join(dir, "rsrc_windows_amd64.syso")}, nil); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, "resources.exe")
	build := exec.Command("go", "build", "-o", exe, ".")
	build.Dir = dir
	build.Env = append(os.Environ(), "GOOS=windows", "GOARCH=amd64", "CGO_ENABLED=0", "GOWORK=off")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	// Windows refuses to start a program with a broken manifest.
	if out, err := exec.Command(exe).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	checkVersion(t, exe, version)
	checkResources(t, exe)
}

func checkVersion(t *testing.T, exe, version string) {
	size, err := windows.GetFileVersionInfoSize(exe, nil)
	if err != nil {
		t.Fatal(err)
	}
	info := make([]byte, size)
	if err := windows.GetFileVersionInfo(exe, 0, size, unsafe.Pointer(&info[0])); err != nil {
		t.Fatal(err)
	}
	var fixed *windows.VS_FIXEDFILEINFO
	var n uint32
	if err := windows.VerQueryValue(unsafe.Pointer(&info[0]), `\`, unsafe.Pointer(&fixed), &n); err != nil {
		t.Fatal(err)
	}
	if fixed.FileVersionMS != 2<<16|4 || fixed.FileVersionLS != 1<<16 || fixed.ProductVersionMS != 2<<16|4 || fixed.ProductVersionLS != 1<<16 {
		t.Errorf("numbers: %+v", fixed)
	}
	for key, want := range map[string]string{"CompanyName": sample.Company, "FileDescription": sample.Name, "FileVersion": sample.Version,
		"InternalName": sample.Name, "LegalCopyright": sample.Copyright, "OriginalFilename": sample.Filename, "ProductName": sample.Name, "ProductVersion": version} {
		var text *uint16
		if err := windows.VerQueryValue(unsafe.Pointer(&info[0]), `\StringFileInfo\040904B0\`+key, unsafe.Pointer(&text), &n); err != nil {
			t.Errorf("%s: %v", key, err)
		} else if got := windows.UTF16PtrToString(text); got != want {
			t.Errorf("%s: %q, want %q", key, got, want)
		}
	}
}

func checkResources(t *testing.T, exe string) {
	module, err := windows.LoadLibraryEx(exe, 0, windows.LOAD_LIBRARY_AS_DATAFILE)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.FreeLibrary(module)
	read := func(id, kind windows.ResourceID) string {
		info, err := windows.FindResource(module, id, kind)
		if err != nil {
			t.Fatalf("resource %v of type %v: %v", id, kind, err)
		}
		data, err := windows.LoadResourceData(module, info)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if a, b := read(1, typeIcon), read(2, typeIcon); a != "small" || b != "larger image" {
		t.Errorf("images %q, %q", a, b)
	}
	_, group, err := splitIcon(ico("small", "larger image"))
	if err != nil || read(1, typeIconGroup) != string(group) {
		t.Errorf("icon group % x, %v", read(1, typeIconGroup), err)
	}
	if m := read(1, typeManifest); m != string(manifest(sample)) || !strings.Contains(m, `name="Test &amp; Co" version="2.4.1.0"`) {
		t.Errorf("manifest:\n%s", m)
	}
}
