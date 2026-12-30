//go:build windows

package widget

import (
	"encoding/binary"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/phsc84/safekit/win32"

	"golang.org/x/sys/windows"
)

// What a control draws is compared with a file in testdata: each call that fills, outlines or writes, with its place,
// the role of its color and its font. So a change of the look is seen in the difference of that file.

var updateGolden = flag.Bool("update", false, "write the files in testdata again; read the difference before a commit")

// golden compares text with a file in testdata.
func golden(t *testing.T, name, text string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *updateGolden {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	got := strings.Split(text, "\n")
	part := ""
	for i := range max(len(want), len(got)) {
		if i < len(want) && strings.HasPrefix(want[i], "# ") {
			part = want[i]
		}
		if i >= len(want) || i >= len(got) || want[i] != got[i] {
			t.Fatalf("%s differs from line %d on, in %q:\ngot  %q\nwant %q", name, i+1, part, got[min(i, len(got)):min(i+3, len(got))], want[min(i, len(want)):min(i+3, len(want))])
		}
	}
}

// roles is a palette in which no two roles have the same color, and names has the role of each color.
func roles() (p Palette, names map[Color]string) {
	names = map[Color]string{NoCircle: "NoCircle"}
	v := reflect.ValueOf(&p).Elem()
	for i := range v.NumField() {
		c := RGB(uint8(i+1), 0x40, 0x80)
		v.Field(i).Set(reflect.ValueOf(c))
		names[c] = v.Type().Field(i).Name
	}
	return p, names
}

// drawings collects what controls draw.
type drawings struct {
	*Theme
	host  win32.HWND
	names map[Color]string
	out   strings.Builder
}

// newDrawings has a theme at 150 %, with a font that every Windows has, so that the places are the same everywhere.
func newDrawings(t *testing.T) *drawings {
	t.Helper()
	_, host := testTheme(t)
	const scale = 144
	fonts := &Fonts{Glyphs: true}
	for style := range fonts.handles {
		lf := win32.LogFont{Height: -Scale(scale).Px(textPx[style]), Weight: weightRegular}
		if s := TextStyle(style); s == TextHero || s == TextTitle || s == TextStrong {
			lf.Weight = weightSemibold
		}
		copy(lf.FaceName[:], windows.StringToUTF16(MonoFontFace))
		h, err := win32.CreateFont(&lf)
		if err != nil {
			t.Fatal(err)
		}
		fonts.handles[style] = h
	}
	t.Cleanup(fonts.Close)
	d := &drawings{host: host}
	p, names := roles()
	d.Theme, d.names = &Theme{Palette: p, Fonts: fonts, Scale: scale}, names
	return d
}

var (
	gdi                    = windows.NewLazySystemDLL("gdi32.dll")
	procCreateEnhMetaFile  = gdi.NewProc("CreateEnhMetaFileW")
	procCloseEnhMetaFile   = gdi.NewProc("CloseEnhMetaFile")
	procGetEnhMetaFileBits = gdi.NewProc("GetEnhMetaFileBits")
	procDeleteEnhMetaFile  = gdi.NewProc("DeleteEnhMetaFile")
	procGetGuiResources    = windows.NewLazySystemDLL("user32.dll").NewProc("GetGuiResources")
	procValidateRect       = windows.NewLazySystemDLL("user32.dll").NewProc("ValidateRect")
	procGetUpdateRect      = windows.NewLazySystemDLL("user32.dll").NewProc("GetUpdateRect")
	procAccessibleObject   = windows.NewLazySystemDLL("oleacc.dll").NewProc("AccessibleObjectFromWindow")
	procSysFreeString      = windows.NewLazySystemDLL("oleaut32.dll").NewProc("SysFreeString")
	iidAccessible          = windows.GUID{Data1: 0x618736E0, Data2: 0x3C3D, Data3: 0x11CF, Data4: [8]byte{0x81, 0x0C, 0x00, 0xAA, 0x00, 0x38, 0x9B, 0x71}}
)

// add gives the control h a size, without the scroll bar, which is not as wide on every monitor, and notes what it
// draws.
func (d *drawings) add(what string, h win32.HWND, width, height int32) {
	for range 3 {
		client := win32.ClientRect(h)
		if client.Width() == width && client.Height() == height {
			break
		}
		// Not smaller in between: a control moves its content to fit.
		bar := win32.WindowRect(h).Width() - client.Width()
		win32.SetWindowPos(h, win32.Rect{Right: width + bar, Bottom: height})
	}
	d.addTo(what, func(hdc uintptr) { win32.SendMessage(h, win32.WM_PRINTCLIENT, hdc, 0) })
}

// addTo notes what draw draws.
func (d *drawings) addTo(what string, draw func(hdc uintptr)) {
	hdc, _, _ := procCreateEnhMetaFile.Call(0, 0, 0, 0)
	draw(hdc)
	file, _, _ := procCloseEnhMetaFile.Call(hdc)
	defer procDeleteEnhMetaFile.Call(file)
	size, _, _ := procGetEnhMetaFileBits.Call(file, 0, 0)
	data := make([]byte, size)
	procGetEnhMetaFileBits.Call(file, size, pointer(&data[0]))
	fmt.Fprintf(&d.out, "# %s\n", what)
	d.read(data)
}

// read writes the records of a metafile as text (their layout is in wingdi.h).
func (d *drawings) read(data []byte) {
	const (
		selectObject, createPen, createBrush, deleteObject, createFont          = 37, 38, 39, 40, 82
		textColor, clipRect, roundRect, clipRegion, bitBlt, stretchBlt, textOut = 24, 30, 44, 75, 76, 77, 84
	)
	objects := map[uint32]string{}
	var brush, pen, font, color string
	clipped := false // DrawText also takes a clip away that is not there
	for len(data) >= 8 {
		kind, size := binary.LittleEndian.Uint32(data), binary.LittleEndian.Uint32(data[4:])
		rec := data[:size]
		data = data[size:]
		u := func(at int) uint32 { return binary.LittleEndian.Uint32(rec[at:]) }
		n := func(at int) int32 { return int32(u(at)) }
		role := func(at int) string {
			if name := d.names[Color(u(at))]; name != "" {
				return name
			}
			return fmt.Sprintf("%06X", u(at))
		}
		switch kind {
		case createPen:
			objects[u(8)] = "pen " + role(24)
		case createBrush:
			objects[u(8)] = "brush " + role(16)
		case createFont:
			objects[u(8)] = fmt.Sprintf("font %d/%d", -n(12), n(28))
		case deleteObject:
			delete(objects, u(8))
		case selectObject:
			switch what, value, _ := strings.Cut(objects[u(8)], " "); what {
			case "pen":
				pen = value
			case "brush":
				brush = value
			case "font":
				font = value
			}
		case textColor:
			color = role(8)
		case bitBlt:
			fmt.Fprintf(&d.out, "fill %d,%d %d×%d %s\n", n(24), n(28), n(32), n(36), brush)
		case stretchBlt:
			fmt.Fprintf(&d.out, "picture %d,%d %d×%d from %d,%d %d×%d\n", n(24), n(28), n(32), n(36), n(44), n(48), n(100), n(104))
		case roundRect:
			fmt.Fprintf(&d.out, "round %d,%d–%d,%d corner %d %s, line %s\n", n(8), n(12), n(16), n(20), n(24), brush, pen)
		case clipRegion:
			switch {
			case u(8) != 0:
				clipped = true
				fmt.Fprintf(&d.out, "clip %d,%d–%d,%d\n", n(32), n(36), n(40), n(44))
			case clipped:
				clipped = false
				fmt.Fprintln(&d.out, "clip nothing")
			}
		case clipRect:
			fmt.Fprintf(&d.out, "clip to %d,%d–%d,%d\n", n(8), n(12), n(16), n(20))
		case textOut:
			units := make([]uint16, u(44))
			for i := range units {
				units[i] = binary.LittleEndian.Uint16(rec[int(u(48))+2*i:])
			}
			fmt.Fprintf(&d.out, "text %d,%d %+q %s %s", n(36), n(40), string(utf16.Decode(units)), font, color)
			if u(52)&4 != 0 { // ETO_CLIPPED
				fmt.Fprintf(&d.out, " in %d,%d–%d,%d", n(56), n(60), n(64), n(68))
			}
			fmt.Fprintln(&d.out)
		}
	}
}
