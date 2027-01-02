//go:build windows

package widget

import (
	"strings"

	"github.com/phsc84/safekit/win32"

	"golang.org/x/sys/windows"
)

// LinkButton creates a button that looks like a link, for places in the window. In contrast to
// SysLink it shows its text as it is, & included, so the text may come from a file or a server.
func (p *Panel) LinkButton(label string, id uintptr) win32.HWND {
	return p.linkButton(label, id, false)
}

// AccessLinkButton is a LinkButton whose text marks its access key with &. The program escapes what it
// did not write itself (&&).
func (p *Panel) AccessLinkButton(label string, id uintptr) win32.HWND {
	return p.linkButton(label, id, true)
}

func (p *Panel) linkButton(label string, id uintptr, access bool) win32.HWND {
	h := p.add(child{style: TextBody, styled: true}, "BUTTON", label, win32.WS_TABSTOP|win32.BS_PUSHBUTTON, id)
	paintWith(h, func(hdc uintptr, r win32.Rect) { paintLink(p.theme, h, hdc, r, p.style.Back, access) })
	return h
}

// BadgeButton creates a button on a filled badge; colors returns what it is drawn with.
func (p *Panel) BadgeButton(label string, id uintptr, colors func() (fore, back Color)) win32.HWND {
	h := p.add(child{style: TextCaption, styled: true}, "BUTTON", label, win32.WS_TABSTOP|win32.BS_PUSHBUTTON, id)
	paintWith(h, func(hdc uintptr, r win32.Rect) {
		fill(hdc, r, p.style.Back)
		fore, back := colors()
		line := back
		if focusShown(h) || win32.IsHot(h) {
			line = fore
		}
		r.Right--
		r.Bottom--
		roundRect(hdc, r, p.theme.Scale.Px(ControlRadius*2), back, line)
		buttonText(h, hdc, r, fore, win32.DT_CENTER|win32.DT_NOPREFIX)
	})
	return h
}

func focusShown(h win32.HWND) bool {
	return win32.SendMessage(h, win32.BM_GETSTATE, 0, 0)&win32.BST_FOCUS != 0 && win32.SendMessage(h, win32.WM_QUERYUISTATE, 0, 0)&win32.UISF_HIDEFOCUS == 0
}

// buttonText draws the text; with DT_NOPREFIX, & is shown as such, else it marks the access key.
func buttonText(h win32.HWND, hdc uintptr, r win32.Rect, color Color, flags uint32) {
	old := win32.SelectFont(hdc, windows.Handle(win32.SendMessage(h, win32.WM_GETFONT, 0, 0)))
	win32.SetBkModeTransparent(hdc)
	win32.SetTextColor(hdc, uint32(color))
	if win32.SendMessage(h, win32.WM_QUERYUISTATE, 0, 0)&win32.UISF_HIDEACCEL != 0 {
		flags |= win32.DT_HIDEPREFIX
	}
	win32.DrawText(hdc, win32.Text(h), r, flags|win32.DT_VCENTER|win32.DT_SINGLELINE|win32.DT_END_ELLIPSIS)
	win32.SelectFont(hdc, old)
}

func paintLink(t *Theme, h win32.HWND, hdc uintptr, r win32.Rect, back Color, access bool) {
	fill(hdc, r, back)
	label, flags := win32.Text(h), uint32(win32.DT_LEFT|win32.DT_NOPREFIX)
	if access {
		label, flags = shown(label), win32.DT_LEFT
	}
	color := t.Palette.AccentText
	if !win32.IsEnabled(h) {
		color = t.Palette.TextSecondary
	}
	if focusShown(h) {
		o := r
		o.Right--
		o.Bottom--
		roundRect(hdc, o, t.Scale.Px(ControlRadius*2), back, t.Palette.Text)
	}
	inner := r
	inner.Left += t.Scale.Px(LinkPadding)
	buttonText(h, hdc, inner, color, flags)
	if win32.IsHot(h) && win32.IsEnabled(h) {
		w, th := t.Fonts.Measure(label, TextBody)
		y := r.Top + (r.Height()+th)/2
		fill(hdc, win32.Rect{Left: inner.Left, Top: y, Right: min(inner.Left+w, r.Right), Bottom: y + max(t.Scale.Px(1), 1)}, color)
	}
}

// LinkPadding is the space left of a link's text, for the outline of the focus.
const LinkPadding = 3

// paintWith draws the native button h with paint; it keeps its behavior.
func paintWith(h win32.HWND, paint func(hdc uintptr, r win32.Rect)) {
	win32.TrackHover(h)
	win32.Subclass(h, func(h win32.HWND, msg uint32, wparam, lparam uintptr, def func() uintptr) uintptr {
		switch msg {
		case win32.WM_ERASEBKGND:
			return 1
		case win32.WM_PAINT:
			var ps win32.PaintStruct
			hdc := win32.BeginPaint(h, &ps)
			buffered(hdc, win32.ClientRect(h), paint)
			win32.EndPaint(h, &ps)
			return 0
		case win32.WM_PRINTCLIENT:
			paint(wparam, win32.ClientRect(h))
			return 0
		case win32.WM_SETTEXT:
			return setTextOnly(h, wparam, lparam)
		}
		r := def()
		if win32.ButtonStateChange(msg) && win32.IsWindow(h) {
			win32.RedrawNow(h)
		}
		return r
	})
}

func buffered(hdc uintptr, r win32.Rect, paint func(hdc uintptr, r win32.Rect)) {
	if r.Width() <= 0 || r.Height() <= 0 {
		return
	}
	mem := win32.CreateCompatibleDC(hdc)
	defer win32.DeleteDC(mem)
	bmp := win32.CreateCompatibleBitmap(hdc, r.Width(), r.Height())
	defer win32.DeleteObject(bmp)
	old := win32.SelectObject(mem, bmp)
	defer win32.SelectObject(mem, old)
	paint(mem, r)
	win32.BitBlt(hdc, 0, 0, r.Width(), r.Height(), mem, 0, 0)
}

// Quote creates a text the user can select and copy; it wraps. It is no tab stop.
func (p *Panel) Quote(label string, style TextStyle, color Color) win32.HWND {
	h := p.add(child{style: style, color: color, styled: true}, "EDIT", label, win32.ES_MULTILINE|win32.ES_READONLY, 0)
	win32.SendMessage(h, win32.EM_SETMARGINS, win32.EC_LEFTMARGIN|win32.EC_RIGHTMARGIN, 0)
	return h
}

// Combo creates a drop-down list.
func (p *Panel) Combo(id uintptr) win32.HWND {
	return p.add(child{style: TextBody, styled: true}, "COMBOBOX", "", win32.WS_TABSTOP|win32.WS_VSCROLL|win32.CBS_DROPDOWNLIST, id)
}

// TipFunc shows what f returns when the mouse rests on the adopted control h, e.g. a table.
func (p *Panel) TipFunc(h win32.HWND, f func() string) {
	if c := p.find(h); c != nil {
		c.tipFunc = f
		p.addTool(c)
	}
}

// PopTip takes the tip away: the mouse is over another part of its control.
func (p *Panel) PopTip() {
	if p.tip != 0 {
		win32.HideTooltip(p.tip)
	}
}

// GlyphCalendar opens the calendar of a date field.
var GlyphCalendar = Glyph{0xE787, "▦"}

// GlyphButton creates a push button with a glyph; name is what screen readers say.
func (p *Panel) GlyphButton(g Glyph, name string, id uintptr) win32.HWND {
	style := TextIconSmall
	if !p.theme.Fonts.Glyphs {
		style = TextBody
	}
	h := p.add(child{style: style, styled: true, button: true}, "BUTTON", p.theme.Fonts.GlyphText(g), win32.WS_TABSTOP|win32.BS_PUSHBUTTON, id)
	win32.SetAccessibleName(h, name)
	return h
}

// List creates a list box: the suggestions of a field.
func (p *Panel) List(id uintptr) win32.HWND {
	return p.add(child{style: TextBody, styled: true}, "LISTBOX", "", win32.WS_VSCROLL|win32.LBS_NOTIFY|win32.LBS_NOINTEGRALHEIGHT, id)
}

// TextEdit creates a plain text editor: monospaced, no line wrap, at most limit characters.
func (p *Panel) TextEdit(limit int, id uintptr) win32.HWND {
	const style = win32.ES_MULTILINE | win32.ES_AUTOVSCROLL | win32.ES_AUTOHSCROLL | win32.ES_NOHIDESEL | win32.ES_WANTRETURN |
		win32.WS_VSCROLL | win32.WS_HSCROLL | win32.WS_TABSTOP | win32.WS_BORDER
	h := p.add(child{style: TextMono, styled: true}, win32.MSFTEDIT_CLASS, "", style, id)
	win32.InitTextEdit(h, limit)
	win32.SetTextEditColors(h, uint32(p.theme.Palette.Text), uint32(p.style.Back))
	return h
}

// shown is a text without the marks of access keys, as it is drawn.
func shown(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(s, "&&", "\x00"), "&", ""), "\x00", "&")
}

// AccessLabel creates a text whose access key (&) leads to the next field; it is cut off with "…" when there
// is no room.
func (p *Panel) AccessLabel(label string, style TextStyle, color Color) win32.HWND {
	return p.add(child{style: style, color: color, styled: true, cuts: true}, "STATIC", label, win32.SS_ENDELLIPSIS, 0)
}

// Radio creates a radio button; & marks its access key. One after the other they form a group, which first starts.
func (p *Panel) Radio(label string, first bool, id uintptr) win32.HWND {
	style := uint32(win32.BS_AUTORADIOBUTTON)
	if first {
		style |= win32.WS_GROUP
	}
	return p.add(child{style: TextBody, styled: true}, "BUTTON", label, style, id)
}

// Progress creates a progress bar from 0 to 1000.
func (p *Panel) Progress(name string) win32.HWND {
	h := p.add(child{}, win32.PROGRESS_CLASS, "", 0, 0)
	win32.SendMessage(h, win32.PBM_SETRANGE32, 0, 1000)
	win32.SetAccessibleName(h, name)
	return h
}
