//go:build windows

package win32

import (
	"encoding/binary"
	"runtime"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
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

// The configuration of a task dialog has the addresses of its buttons and texts as numbers. What they
// lead to stays there when the stack grows, which moves everything on it, and when memory is collected.
func TestTaskDialogKeepsItsButtons(t *testing.T) {
	texts := []string{"Delete", "Keep"}
	d := TaskDialog{Title: "Title", Buttons: []TaskButton{{ID: 101, Text: texts[0]}, {ID: 102, Text: texts[1]}},
		Radios: []TaskButton{{ID: 201, Text: texts[0]}}}
	done := make(chan bool)
	go func() { // with a small stack of its own
		defer close(done)
		var pin runtime.Pinner
		defer pin.Unpin()
		cfg := d.config(0, &pin)
		growStack(2000)
		runtime.GC()
		at := func(b []byte, i int) unsafe.Pointer { // the addresses are at odd places
			p := uintptr(binary.LittleEndian.Uint64(b[i:]))
			return *(*unsafe.Pointer)(unsafe.Pointer(&p))
		}
		if title := windows.UTF16PtrToString((*uint16)(at(cfg, 28))); title != d.Title {
			t.Errorf("the title is %q", title)
		}
		for place, want := range map[int][]TaskButton{64: d.Buttons, 80: d.Radios} {
			b := unsafe.Slice((*byte)(at(cfg, place)), 12*len(want))
			for i, w := range want {
				id, text := int32(binary.LittleEndian.Uint32(b[12*i:])), windows.UTF16PtrToString((*uint16)(at(b, 12*i+4)))
				if id != w.ID || text != w.Text {
					t.Errorf("button %d is %d %q, want %d %q", i, id, text, w.ID, w.Text)
				}
			}
		}
	}()
	<-done
}

//go:noinline
func growStack(n int) byte {
	var a [512]byte
	if n > 0 {
		a[n%len(a)] = growStack(n - 1)
	}
	return a[n%len(a)]
}
