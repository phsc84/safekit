//go:build windows

package widget

import (
	"slices"
	"testing"

	"github.com/phsc84/safekit/guitest"
	"github.com/phsc84/safekit/win32"

	"golang.org/x/sys/windows"
)

var procGetObjectType = windows.NewLazySystemDLL("gdi32.dll").NewProc("GetObjectType")

// A label is drawn in memory and then copied to the window. Drawn in the window, its background is there for a
// moment without the text, which is seen as flicker when a program sets a text several times per second.
func TestLabelIsNeverSeenEmpty(t *testing.T) {
	_, p := coverPage(t)
	const memoryDC = 10
	drawn, inWindow := 0, 0
	win32.Subclass(p.HWND(), func(_ win32.HWND, msg uint32, wparam, _ uintptr, def func() uintptr) uintptr {
		if msg == win32.WM_CTLCOLORSTATIC {
			drawn++
			if kind, _, _ := procGetObjectType.Call(wparam); kind != memoryDC {
				inWindow++
			}
		}
		return def()
	})
	for name, h := range map[string]win32.HWND{
		"Label":     p.Label("Backing up", TextTitle, Light.Text),
		"Paragraph": p.Paragraph("Backing up", TextBody, Light.Text),
		"PathLabel": p.PathLabel(`C:\Backing up`, TextBody, Light.Text),
	} {
		win32.SetWindowPos(h, win32.Rect{Left: 10, Top: 10, Right: 200, Bottom: 40})
		win32.UpdateAll(p.HWND())
		for what, change := range map[string]func(){
			"the same text": func() { win32.SetText(h, win32.Text(h)) },
			"another text":  func() { win32.SetText(h, "Verifying") },
			"painted anew":  func() { win32.Invalidate(h) },
		} {
			drawn, inWindow = 0, 0
			change()
			win32.UpdateAll(p.HWND())
			if drawn == 0 || inWindow > 0 {
				t.Errorf("%s, %s: drawn %d times, %d of them in the window", name, what, drawn, inWindow)
			}
		}
		win32.DestroyWindow(h)
	}
}

// nearly lets the channels of a color differ by one: Windows rounds differently now and then.
func nearly(a, b byte) bool { return max(a, b)-min(a, b) <= 1 }

// Drawn in memory, a label looks as Windows draws it: cut off with "…", wrapped, disabled, in its color.
func TestLabelLooksAsWindowsDrawsIt(t *testing.T) {
	_, p := coverPage(t)
	const long = `C:\Users\Somebody\A folder with a long name\Backups`
	for name, c := range map[string]struct {
		make  func(text string) win32.HWND
		style uint32
	}{
		"Label":     {func(s string) win32.HWND { return p.Label(s, TextBody, Light.Text) }, win32.SS_ENDELLIPSIS},
		"Paragraph": {func(s string) win32.HWND { return p.Paragraph(s, TextBody, Light.Text) }, win32.SS_EDITCONTROL},
		"PathLabel": {func(s string) win32.HWND { return p.PathLabel(s, TextBody, Light.Text) }, win32.SS_PATHELLIPSIS},
	} {
		own := c.make("before")
		native, err := win32.CreateWindow(0, "STATIC", "before", win32.WS_CHILD|win32.WS_VISIBLE|win32.SS_NOPREFIX|c.style, 0, 0, 0, 0, p.HWND(), 0)
		if err != nil {
			t.Fatal(err)
		}
		win32.SetFont(native, p.theme.Fonts.Get(TextBody))
		win32.SetWindowPos(own, win32.Rect{Left: 10, Top: 10, Right: 190, Bottom: 60})
		win32.SetWindowPos(native, win32.Rect{Left: 10, Top: 70, Right: 190, Bottom: 120})
		for _, text := range []string{"before", "Backing up", long, "two\nlines", ""} {
			for _, enabled := range []bool{true, false} {
				for _, h := range []win32.HWND{own, native} {
					win32.SetText(h, text)
					win32.Enable(h, enabled)
				}
				win32.UpdateAll(p.HWND())
				got, _ := guitest.Screen(own)
				want, _ := guitest.Screen(native)
				if !slices.EqualFunc(got, want, nearly) {
					t.Errorf("%s %q, enabled %v: does not look as Windows draws it", name, text, enabled)
				}
				if win32.Text(own) != win32.Text(native) {
					t.Errorf("%s: the text is %q, want %q", name, win32.Text(own), win32.Text(native))
				}
			}
		}
		win32.DestroyWindow(own)
		win32.DestroyWindow(native)
	}
}

// A button gets its text without Windows drawing its own look into the window first. It asks its parent for the
// background when it does, with WM_CTLCOLORBTN or, for some kinds, WM_CTLCOLORSTATIC.
func TestButtonTextIsSetWithoutTheLookOfWindows(t *testing.T) {
	_, p := coverPage(t)
	native := 0
	win32.Subclass(p.HWND(), func(_ win32.HWND, msg uint32, _, _ uintptr, def func() uintptr) uintptr {
		if msg == win32.WM_CTLCOLORBTN || msg == win32.WM_CTLCOLORSTATIC {
			native++
		}
		return def()
	})
	for name, h := range map[string]win32.HWND{
		"Button":        p.Button("Cancel", 1),
		"PrimaryButton": p.PrimaryButton("Back up", 2),
		"LinkButton":    p.LinkButton("Show log", 3),
	} {
		win32.SetWindowPos(h, win32.Rect{Left: 10, Top: 10, Right: 200, Bottom: 42})
		win32.UpdateAll(p.HWND())
		for _, text := range []string{win32.Text(h), "Another text"} {
			native = 0
			win32.SetText(h, text)
			got, _ := guitest.Screen(h)
			if native > 0 {
				t.Errorf("%s: Windows drew it %d times", name, native)
			}
			win32.RedrawNow(h)
			if want, _ := guitest.Screen(h); !slices.Equal(got, want) || win32.Text(h) != text {
				t.Errorf("%s: does not show %q", name, text)
			}
		}
		win32.DestroyWindow(h)
	}
}
