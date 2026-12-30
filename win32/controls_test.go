//go:build windows

package win32

import (
	"runtime"
	"testing"
	"unsafe"
)

// TestListViewStructSizes keeps the list view structs at their x64 SDK
// sizes.
func TestListViewStructSizes(t *testing.T) {
	for name, got := range map[string]uintptr{
		"LVITEMW":        unsafe.Sizeof(lvItem{}),
		"LVGROUP":        unsafe.Sizeof(lvGroup{}),
		"LVCOLUMNW":      unsafe.Sizeof(lvColumn{}),
		"LVHITTESTINFO":  unsafe.Sizeof(lvHitTestInfo{}),
		"NMLVCUSTOMDRAW": unsafe.Sizeof(NMLVCustomDraw{}),
		"NMLISTVIEW":     unsafe.Sizeof(NMListView{}),
		"NMLVGETINFOTIP": unsafe.Sizeof(NMLVGetInfoTip{}),
	} {
		want := map[string]uintptr{"LVITEMW": 88, "LVGROUP": 152, "LVCOLUMNW": 56, "LVHITTESTINFO": 24, "NMLVCUSTOMDRAW": 136, "NMLISTVIEW": 64, "NMLVGETINFOTIP": 64}[name]
		if got != want {
			t.Errorf("%s: %d bytes, want %d", name, got, want)
		}
	}
}

// The functions for secrets are tested in internal/secret; this one checks that
// each of these leads to the right one there.
func TestSecretFunctions(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	edit, err := CreateWindow(0, "EDIT", "", ES_PASSWORD|ES_AUTOHSCROLL, 0, 0, 200, 24, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer DestroyWindow(edit)

	SetSecretText(edit, []byte("pässwörd"))
	if !HasNonASCII(edit) || Text(edit) != "pässwörd" {
		t.Errorf("the field has %q", Text(edit))
	}
	if got, err := ReadSecret(edit); err != nil || string(got) != "pässwörd" || Text(edit) != "" {
		t.Errorf("ReadSecret = %q, %v; the field has %q", got, err, Text(edit))
	}
	SetText(edit, "abc")
	OverwriteText(edit)
	if Text(edit) != "" {
		t.Errorf("OverwriteText left %q", Text(edit))
	}
}
