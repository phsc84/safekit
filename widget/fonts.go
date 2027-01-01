//go:build windows

package widget

import (
	"crypto/sha256"
	"sync"

	"github.com/phsc84/safekit/win32"

	"golang.org/x/sys/windows"
)

// Font weights.
const (
	weightRegular  = 400
	weightSemibold = 600
)

const clearTypeQuality = 5

// Fonts are the fonts of the text styles at one DPI. Create new Fonts when
// the DPI changes and Close the old ones after applying the new ones.
type Fonts struct {
	handles [textStyles]windows.Handle
	// Glyphs is set when the icon font is installed; without it, icons are
	// drawn as text markers.
	Glyphs bool

	mu    sync.Mutex
	sizes map[sizeKey]size
}

// sizeKey is a text in a style, and the width it wraps at or noWrap. The text is a hash, because a measured text
// can be a secret, which must not stay in memory for it.
type sizeKey struct {
	text  [sha256.Size]byte
	style TextStyle
	width int32
}

type size struct{ w, h int32 }

const (
	noWrap   = -1 << 31
	maxSizes = 4096 // then the memory starts again
)

// NewFonts creates the fonts for scale s.
func NewFonts(s Scale) (*Fonts, error) {
	f := &Fonts{}
	for style := TextStyle(0); style < textStyles; style++ {
		lf := win32.LogFont{Height: -s.Px(textPx[style]), Weight: weightRegular, Quality: clearTypeQuality}
		face := FontFace
		switch style {
		case TextHero, TextTitle, TextStrong:
			lf.Weight = weightSemibold
		case TextMono:
			face = MonoFontFace
		case TextIcon, TextIconSmall:
			face = IconFontFace
		}
		copy(lf.FaceName[:len(lf.FaceName)-1], windows.StringToUTF16(face))
		h, err := win32.CreateFont(&lf)
		if err != nil {
			f.Close()
			return nil, err
		}
		f.handles[style] = h
	}
	f.Glyphs = f.faceOf(TextIcon) == IconFontFace
	return f, nil
}

// Get returns the font of style.
func (f *Fonts) Get(style TextStyle) windows.Handle { return f.handles[style] }

// Close deletes the fonts.
func (f *Fonts) Close() {
	f.mu.Lock()
	f.sizes = nil
	f.mu.Unlock()
	for i, h := range f.handles {
		if h != 0 {
			win32.DeleteObject(h)
			f.handles[i] = 0
		}
	}
}

// faceOf returns the face Windows uses for the font of style.
func (f *Fonts) faceOf(style TextStyle) string {
	hdc := win32.GetDC(0)
	defer win32.ReleaseDC(0, hdc)
	old := win32.SelectFont(hdc, f.handles[style])
	defer win32.SelectFont(hdc, old)
	return win32.TextFace(hdc)
}

// GlyphText returns the text that draws g: its code point in the icon font,
// or its text marker when the icon font is missing.
func (f *Fonts) GlyphText(g Glyph) string {
	if f.Glyphs {
		return string(g.Code)
	}
	return g.Fallback
}

// Measure returns the size in pixels that text needs in style.
func (f *Fonts) Measure(text string, style TextStyle) (w, h int32) {
	return f.measure(text, style, noWrap, win32.Rect{}, win32.DT_SINGLELINE)
}

// MeasureWrapped returns the height in pixels that text needs in style when
// it wraps within width pixels as in a Paragraph.
func (f *Fonts) MeasureWrapped(text string, style TextStyle, width int32) int32 {
	_, h := f.measure(text, style, width, win32.Rect{Right: width}, win32.DT_WORDBREAK|win32.DT_EDITCONTROL|win32.DT_EXPANDTABS)
	return h
}

// measure asks Windows once for each text, style and width: the fonts never change, so neither does the answer,
// and the layout of a page asks for the same text many times.
func (f *Fonts) measure(text string, style TextStyle, width int32, r win32.Rect, flags uint32) (w, h int32) {
	key := sizeKey{sha256.Sum256([]byte(text)), style, width}
	f.mu.Lock()
	known, ok := f.sizes[key]
	f.mu.Unlock()
	if ok {
		return known.w, known.h
	}
	hdc := win32.GetDC(0)
	defer win32.ReleaseDC(0, hdc)
	old := win32.SelectFont(hdc, f.handles[style])
	defer win32.SelectFont(hdc, old)
	r = win32.DrawText(hdc, text, r, flags|win32.DT_CALCRECT|win32.DT_NOPREFIX)
	w, h = r.Width(), r.Height()
	if h <= 0 {
		return w, h // no text, or Windows failed this time
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.sizes == nil || len(f.sizes) >= maxSizes {
		f.sizes = map[sizeKey]size{}
	}
	f.sizes[key] = size{w, h}
	return w, h
}
