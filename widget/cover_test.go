//go:build windows

package widget

import (
	"bytes"
	"strings"
	"testing"

	"github.com/phsc84/safekit/guitest"
	"github.com/phsc84/safekit/win32"

	"golang.org/x/sys/windows"
)

var procGetWindow = windows.NewLazySystemDLL("user32.dll").NewProc("GetWindow")

// behind is the next visible window behind h.
func behind(h win32.HWND) win32.HWND {
	const next = 2
	for range 20 {
		r, _, _ := procGetWindow.Call(uintptr(h), next)
		if h = win32.HWND(r); h == 0 || win32.IsWindowVisible(h) {
			break
		}
	}
	return h
}

// coverPage is a visible window with a panel in one color.
func coverPage(t *testing.T) (host win32.HWND, p *Panel) {
	t.Helper()
	th, host := testTheme(t)
	show(host)
	win32.SetWindowPos(host, win32.Rect{Left: 40, Top: 40, Right: 340, Bottom: 240})
	p = must[*Panel](t)(NewPanel(th, host, 0, PanelStyle{Back: Light.Accent}))
	win32.SetWindowPos(p.HWND(), win32.Rect{Right: 300, Bottom: 200})
	win32.RedrawAll(host)
	return host, p
}

// While the cover is there, it shows the page as it was; afterwards the window shows what was painted below it.
func TestCoverShowsTheOldPage(t *testing.T) {
	host, p := coverPage(t)
	before, _ := guitest.Screen(host)
	c := NewCover(host)
	if c == nil {
		t.Fatal("no cover")
	}
	if at := win32.WindowRect(c.hwnd); at != win32.WindowRect(host) {
		t.Errorf("the cover is at %v, the page at %v", at, win32.WindowRect(host))
	}
	if !win32.IsWindowVisible(c.hwnd) || behind(c.hwnd) != host {
		t.Error("the cover is not seen right in front of the page")
	}
	p.SetBack(Light.Error)
	win32.RedrawAll(host)
	c.Lift()
	if win32.IsWindow(c.hwnd) {
		t.Error("the cover stays")
	}
	after, _ := guitest.Screen(host)
	win32.RedrawAll(host)
	if fresh, _ := guitest.Screen(host); !bytes.Equal(after, fresh) || bytes.Equal(after, before) {
		t.Error("the window does not show the new page")
	}
}

// The picture is that of the page, but open where Windows rounds the corners of a window.
func TestCoverPicture(t *testing.T) {
	host, _ := coverPage(t)
	c := NewCover(host)
	if c == nil {
		t.Fatal("no cover")
	}
	defer c.Lift()
	mem := c.mem
	round := Scale(win32.DpiForWindow(host)).Px(8)
	for _, p := range []struct {
		x, y int32
		want Color
	}{{0, 0, Light.Accent}, {299, 0, Light.Accent}, {150, 100, Light.Accent}, {150, 199, Light.Accent},
		{0, 199 - round, Light.Accent}, {0, 200 - round, seeThrough}, {round - 1, 199, seeThrough}, {round, 199, Light.Accent},
		{299, 199 - round, Light.Accent}, {299, 200 - round, seeThrough}, {300 - round, 199, seeThrough}, {299 - round, 199, Light.Accent}} {
		if got, _, _ := procGetPixel.Call(mem, uintptr(p.x), uintptr(p.y)); Color(got) != p.want {
			t.Errorf("%06x at (%d, %d), want %06x", got, p.x, p.y, p.want)
		}
	}
}

// Lift paints what still waits before the cover goes, or the old page would be seen once more.
func TestCoverLiftsOverAFinishedPage(t *testing.T) {
	host, p := coverPage(t)
	c := NewCover(host)
	p.SetBack(Light.Error)
	win32.InvalidateAll(host)
	painted, open := 0, 0
	win32.Subclass(p.HWND(), func(_ win32.HWND, msg uint32, _, _ uintptr, def func() uintptr) uintptr {
		if msg == win32.WM_PAINT {
			if painted++; !win32.IsWindow(c.hwnd) {
				open++
			}
		}
		return def()
	})
	c.Lift()
	if painted == 0 || open > 0 {
		t.Errorf("painted %d times, %d of them without the cover", painted, open)
	}
}

// The cover stands right in front of its window, not in front of another program's, and takes no focus.
func TestCoverStaysWithItsWindow(t *testing.T) {
	host, _ := coverPage(t)
	other, err := win32.CreateWindow(0, "STATIC", "", win32.WS_POPUP, 60, 60, 100, 100, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { win32.DestroyWindow(other) })
	show(other)
	focus := win32.Focus()
	c := NewCover(host)
	if c == nil {
		t.Fatal("no cover")
	}
	defer c.Lift()
	if b := behind(c.hwnd); b != host {
		t.Errorf("behind the cover is %x, not its window %x", b, host)
	}
	in := false
	for h := behind(other); h != 0; h = behind(h) {
		if in = h == c.hwnd; in {
			break
		}
	}
	if !in {
		t.Error("the cover hides a window that stood in front")
	}
	if win32.Focus() != focus {
		t.Error("the cover took the focus")
	}
}

func TestCoverOfNothing(t *testing.T) {
	host, _ := coverPage(t)
	win32.SetWindowPos(host, win32.Rect{Left: 40, Top: 40, Right: 40, Bottom: 240})
	if c := NewCover(host); c != nil {
		c.Lift()
		t.Error("a cover for a window without a width")
	}
	win32.SetWindowPos(host, win32.Rect{Left: 40, Top: 40, Right: 340, Bottom: 240})
	win32.ShowWindow(host, 0)
	if c := NewCover(host); c != nil {
		c.Lift()
		t.Error("a cover for a hidden window")
	}
	(*Cover)(nil).Lift()
}

// A page that changes step by step shows each step complete: Update paints what waits under the cover, which
// follows its window when that gets another size.
func TestCoverUpdate(t *testing.T) {
	host, p := coverPage(t)
	c := NewCover(host)
	if c == nil {
		t.Fatal("no cover")
	}
	defer c.Lift()
	painted := 0
	win32.Subclass(p.HWND(), func(_ win32.HWND, msg uint32, _, _ uintptr, def func() uintptr) uintptr {
		if msg == win32.WM_PAINT {
			painted++
		}
		return def()
	})
	win32.SetWindowPos(host, win32.Rect{Left: 50, Top: 40, Right: 350, Bottom: 290})
	p.SetBack(Light.Error)
	win32.InvalidateAll(host)
	painted = 0
	if c.Update(); painted == 0 {
		t.Error("what waited was not painted")
	}
	if at := win32.WindowRect(c.hwnd); at != win32.WindowRect(host) {
		t.Errorf("the cover is at %v, the window at %v", at, win32.WindowRect(host))
	}
	win32.SetWindowPos(host, win32.Rect{Left: 50, Top: 40, Right: 50, Bottom: 290})
	c.Update() // nothing to show
	(*Cover)(nil).Update()
}

// While the bar moves, its window is covered, so nobody sees the panes get their places one by one. The cover goes
// when the bar rests, is let go, or the page goes with it.
func TestSplitterCoversTheSteps(t *testing.T) {
	host, p := coverPage(t)
	split := must[*Splitter](t)(NewSplitter(p.theme, p.HWND(), Light.Surface))
	p.Adopt(split.HWND())
	win32.SetWindowPos(split.HWND(), win32.Rect{Top: 100, Right: 300, Bottom: 108})
	send := func(msg uint32, y int32) {
		win32.SendMessage(split.HWND(), msg, 0, uintptr(uint16(10))|uintptr(uint16(y))<<16)
	}
	covered := 0
	split.OnMove = func(top int32) {
		if split.cover != nil && win32.IsWindowVisible(split.cover.hwnd) && split.cover.over == host {
			covered++
		}
		win32.SetWindowPos(split.HWND(), win32.Rect{Top: top, Right: 300, Bottom: top + 8})
	}
	send(win32.WM_LBUTTONDOWN, 4)
	if split.cover != nil {
		t.Error("covered before the bar moved")
	}
	send(win32.WM_MOUSEMOVE, 14)
	first := split.cover
	send(win32.WM_MOUSEMOVE, 14)
	if covered != 2 || first == nil || split.cover != first {
		t.Fatalf("%d of 2 steps under the same cover", covered)
	}
	gone := func(when string) {
		t.Helper()
		if split.cover != nil || win32.IsWindow(first.hwnd) {
			t.Errorf("%s: the cover is still there", when)
		}
	}
	win32.SendMessage(split.HWND(), win32.WM_TIMER, splitterTimer, 0)
	gone("the bar rests")
	send(win32.WM_LBUTTONUP, 4)
	for when, end := range map[string]func(){
		"let go":                       func() { send(win32.WM_LBUTTONUP, 4) },
		"another window has the mouse": func() { win32.ReleaseCapture() },
	} {
		send(win32.WM_LBUTTONDOWN, 4)
		send(win32.WM_MOUSEMOVE, 6)
		if first = split.cover; first == nil {
			t.Fatalf("%s: no cover", when)
		}
		end()
		gone(when)
	}
	send(win32.WM_LBUTTONDOWN, 4)
	split.OnMove = func(int32) { first = split.cover; p.Clear() }
	send(win32.WM_MOUSEMOVE, 6)
	gone("the page goes while the bar moves")
}

// A window that changes its size with the bar gets it from Fit, after the panes have their places. In both
// directions the cover is as large as the window then and shows what stands in it.
func TestSplitterFitsItsWindow(t *testing.T) {
	host, p := coverPage(t)
	split := must[*Splitter](t)(NewSplitter(p.theme, p.HWND(), Light.Surface))
	text := p.Label("Space needed", TextBody, Light.Text)
	top, calls := int32(100), ""
	split.OnMove = func(to int32) {
		calls += "move "
		top = to
		win32.SetWindowPos(split.HWND(), win32.Rect{Top: top, Right: 300, Bottom: top + 8})
		win32.SetWindowPos(text, win32.Rect{Left: 20, Top: top + 10, Right: 280, Bottom: top + 30})
		win32.SetWindowPos(p.HWND(), win32.Rect{Right: 300, Bottom: 100 + top})
	}
	split.Fit = func() {
		calls += "fit "
		if win32.ClientRect(p.HWND()).Height() != 100+top {
			t.Error("the panes do not have their places yet")
		}
		if split.cover == nil {
			t.Error("not covered while the window gets its size")
		}
		win32.SetWindowPos(host, win32.Rect{Left: 40, Top: 40, Right: 340, Bottom: 140 + top})
	}
	split.OnMove(top)
	split.cover = NewCover(host)
	split.Fit()
	calls = ""
	win32.SendMessage(split.HWND(), win32.WM_LBUTTONDOWN, 0, 4<<16)
	first, painted := split.cover, 0
	win32.Subclass(text, func(_ win32.HWND, msg uint32, _, _ uintptr, def func() uintptr) uintptr {
		if msg == win32.WM_PAINT {
			painted++
		}
		return def()
	})
	for _, by := range []int32{-10, 20, 10, -10, -30, 0} {
		win32.SendMessage(split.HWND(), win32.WM_MOUSEMOVE, 0, uintptr(uint16(4+by))<<16)
		if split.cover == nil || split.cover != first {
			t.Fatalf("after %d: another cover", by)
		}
		if painted > 0 {
			t.Errorf("after %d the text was painted %d times below the cover", by, painted)
		}
		if at := win32.WindowRect(first.hwnd); at != win32.WindowRect(host) || at.Height() != 100+top {
			t.Errorf("after %d the cover is at %v, the window at %v", by, at, win32.WindowRect(host))
		}
		if n := wrongPixels(first); n > 0 {
			t.Errorf("after %d the cover differs from its window in %d pixels", by, n)
		}
		painted = 0
	}
	if want := strings.Repeat("move fit ", 6); calls != want {
		t.Errorf("called %q, want %q", calls, want)
	}
	win32.SendMessage(split.HWND(), win32.WM_LBUTTONUP, 0, 4<<16)
}

// wrongPixels paints the window and counts where the picture of c is not what it shows then. One or two levels do
// not count: Windows smooths the letters a little differently in a picture.
func wrongPixels(c *Cover) (n int) {
	win32.RedrawAll(c.over)
	r, round := win32.ClientRect(c.over), Scale(win32.DpiForWindow(c.over)).Px(8)
	px, width := guitest.Screen(c.over) // blue, green, red
	differ := func(a, b uintptr) bool { return max(a, b)-min(a, b) > 2 }
	for y := int32(0); y < r.Height(); y += 2 {
		for x := int32(0); x < r.Width(); x += 3 {
			got, _, _ := procGetPixel.Call(c.mem, uintptr(x), uintptr(y))
			if y >= r.Height()-round && (x < round || x >= r.Width()-round) {
				if Color(got) != seeThrough {
					n++
				}
				continue
			}
			at := (int(y)*width + int(x)) * 4
			if differ(got&255, uintptr(px[at+2])) || differ(got>>8&255, uintptr(px[at+1])) || differ(got>>16&255, uintptr(px[at])) {
				n++
			}
		}
	}
	return n
}

// A window whose page does not fill it, or gets its size only together with the window, is copied as a whole, also when
// it gets wider or higher than the picture.
func TestCoverStepOfAnyWindow(t *testing.T) {
	host, p := coverPage(t)
	side := must[*Panel](t)(NewPanel(p.theme, host, 0, PanelStyle{Back: Light.Error}))
	c := NewCover(host)
	if c == nil {
		t.Fatal("no cover")
	}
	defer func() { win32.InvalidateAll(host); c.Lift() }()
	for _, s := range []struct{ w, h, side int32 }{{250, 180, 0}, {360, 220, 0}, {360, 5, 0}, {300, 200, 50}, {300, 150, 50}, {360, c.room.Height() + 50, 0}, {200, 0, 0}, {200, 150, 0}} {
		c.step(p.HWND(), func() {
			win32.SetWindowPos(host, win32.Rect{Left: 40, Top: 40, Right: 40 + s.w, Bottom: 40 + s.h})
			win32.SetWindowPos(p.HWND(), win32.Rect{Left: s.side, Right: s.w, Bottom: s.h})
			win32.SetWindowPos(side.HWND(), win32.Rect{Right: s.side, Bottom: s.h})
		})
		if s.h == 0 {
			continue
		}
		if at := win32.WindowRect(c.hwnd); at != win32.WindowRect(host) || !c.holds(win32.ClientRect(host)) {
			t.Errorf("%v: the cover is at %v, its picture %v", s, at, c.room)
		}
		if s.h < 300 {
			if n := wrongPixels(c); n > 0 {
				t.Errorf("%v: %d pixels differ", s, n)
			}
		}
	}
}

// What the cover shows while a bar moves is drawn by the controls themselves. It has to look as on the screen: each
// one at its place, none that is hidden, and nothing outside what the windows around the page show.
func TestPrintLooksAsOnTheScreen(t *testing.T) {
	host, p := coverPage(t)
	th := p.theme
	win32.SetWindowPos(host, win32.Rect{Left: 40, Top: 40, Right: 640, Bottom: 560})
	win32.SetWindowPos(p.HWND(), win32.Rect{Left: 20, Top: 15, Right: 560, Bottom: 480})
	page := must[*Panel](t)(NewPanel(th, p.HWND(), 0, PanelStyle{Back: Light.Surface, Outer: Light.SurfaceAlt, Card: true}))
	win32.SetWindowPos(page.HWND(), win32.Rect{Left: 30, Top: 10, Right: 500, Bottom: 640}) // longer than p shows
	icon := must[*Icon](t)(NewIcon(th, page.HWND(), Light.Surface, TextIcon))
	icon.Set(GlyphCheck, Light.Success, Light.SuccessBack, "Done")
	bar := must[*Bar](t)(NewBar(th, page.HWND(), Light.Surface, Light.SurfaceAlt))
	bar.Set([]Segment{{0.3, Light.BarBackups}, {0.7, Light.BarOther}}, "used")
	card := must[*Panel](t)(NewPanel(th, page.HWND(), 0, PanelStyle{Back: Light.Surface, Outer: Light.Surface, Card: true}))
	inCard := must[*Bar](t)(NewBar(th, card.HWND(), Light.Surface, Light.SurfaceAlt))
	inCard.Set([]Segment{{0.4, Light.BarBackups}}, "used")
	win32.SetWindowPos(inCard.HWND(), win32.Rect{Left: 12, Top: 10, Right: 130, Bottom: 24})
	progress := must[*ProgressBar](t)(NewProgressBar(page.HWND()))
	progress.Set(0.4)
	split := must[*Splitter](t)(NewSplitter(th, page.HWND(), Light.Surface))
	expander := must[*Expander](t)(NewExpander(th, page.HWND(), Light.Surface, 9))
	expander.Set("Details", true)
	trail := must[*Trail](t)(NewTrail(th, page.HWND(), Light.Surface))
	tiles := must[*TileView](t)(NewTileView(th, page.HWND(), 10, "Pages", "Nothing here"))
	picture := must[*PictureView](t)(NewPictureView(th, page.HWND()))
	b := NewBitmap(twoColors(40, 20))
	t.Cleanup(b.Free)
	picture.Set(b, 90, "", "Holiday")
	edit := page.Edit(win32.WS_BORDER, TextBody, 1)
	win32.SetText(edit, "C:\\Restore")
	combo := page.Combo(2)
	list := page.List(3)
	hidden := page.PrimaryButton("Hidden", 4)
	disabled := page.Button("Disabled", 5)
	win32.Enable(disabled, false)
	for i, h := range []win32.HWND{
		page.Label("Space", TextSmall, Light.TextSecondary), page.Paragraph("Whole folders are restored, and every file is checked.", TextBody, Light.Text),
		page.PathLabel("M:\\RestoreSafe-test\\2-backup", TextStrong, Light.Text), page.Button("Cancel", 6), page.PrimaryButton("Start", 7), disabled, hidden,
		page.Checkbox("Verify", 8), page.Radio("Day", true, 11), page.LinkButton("Show details", 12), page.GlyphButton(GlyphCalendar, "Day", 13),
		page.CardButton(GlyphArchive, "Merge", "Several files", 14), page.Quote("A quote", TextBody, Light.Text), edit, combo, list,
		icon.HWND(), bar.HWND(), progress.HWND(), split.HWND(), expander.HWND(), trail.HWND(), tiles.HWND(), picture.HWND(), card.HWND(),
	} {
		x, y := int32(10+i%3*152), int32(8+i/3*52)
		win32.SetWindowPos(h, win32.Rect{Left: x, Top: y, Right: x + 145, Bottom: y + 46})
	}
	win32.SetWindowPos(bar.HWND(), win32.Rect{Left: 20, Top: 300, Right: 140, Bottom: 314})
	win32.ShowWindow(hidden, 0)
	win32.RedrawAll(host)
	c := NewCover(host)
	if c == nil {
		t.Fatal("no cover")
	}
	defer c.Lift()
	if n := wrongPixels(c); n > 0 {
		t.Fatalf("%d pixels of the copy differ", n)
	}
	FillRect(c.mem, win32.Rect{Left: 50, Top: 25, Right: 520, Bottom: 480}, Light.Warning)
	c.step(page.HWND(), nil)
	if n := wrongPixels(c); n > 0 {
		t.Errorf("%d pixels differ", n)
	}
	guitest.Shot(t, c.hwnd, "printed")
	guitest.Shot(t, host, "painted")
}

// A pane that was covered for a moment while the panes got their places is painted anew: Windows moves what stands
// on the screen, so a strip of the other one would stay in it.
func TestSplitterLeavesNothingBehind(t *testing.T) {
	host, p := coverPage(t)
	split := must[*Splitter](t)(NewSplitter(p.theme, p.HWND(), Light.Surface))
	text := p.Label("Space needed", TextBody, Light.Text)
	place := func(top int32) {
		win32.SetWindowPos(split.HWND(), win32.Rect{Top: top, Right: 300, Bottom: top + 8})
		win32.UpdateAll(split.HWND()) // over the text, which has its old place yet
		win32.SetWindowPos(text, win32.Rect{Top: top + 8, Right: 300, Bottom: top + 28})
	}
	place(60)
	win32.RedrawAll(host)
	split.OnMove = place
	win32.SendMessage(split.HWND(), win32.WM_LBUTTONDOWN, 0, 4<<16)
	win32.SendMessage(split.HWND(), win32.WM_MOUSEMOVE, 0, 16<<16)
	win32.SendMessage(split.HWND(), win32.WM_LBUTTONUP, 0, 4<<16)
	win32.UpdateAll(host)
	got, _ := guitest.Screen(host)
	win32.RedrawAll(host)
	if fresh, _ := guitest.Screen(host); !bytes.Equal(got, fresh) {
		t.Error("something of the old places is left")
	}
}
