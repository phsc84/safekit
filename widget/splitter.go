//go:build windows

package widget

import "github.com/phsc84/safekit/win32"

// SplitterHeight is the height of a splitter in DIPs.
const SplitterHeight = 8

// Splitter is a horizontal bar between two panes that the user drags up
// and down. While it moves, a Cover hides the steps in which the panes get
// their new places: the user sees each place complete. The panes are children of the bar's parent and draw
// themselves for WM_PRINT, as the controls of Windows and of widget do.
type Splitter struct {
	hwnd     win32.HWND
	theme    *Theme
	back     Color
	dragging bool
	grab     int32
	cover    *Cover // while the bar moves
	// OnMove receives the new top of the splitter in the parent's client
	// coordinates while it is dragged.
	OnMove func(top int32)
	// Fit gives the window the size that fits its panes, nil for one that keeps its size. It is called after OnMove,
	// which places the panes as they will be and gives the bar's parent the size it will have, also beyond the edge
	// of a window that is still to grow. So the edge and the panes move in the same picture of the monitor.
	Fit func()
}

// The cover goes when the bar has not moved for splitterRest ms: what else changes in the window is seen again,
// although the user still holds the bar.
const (
	splitterTimer = 1
	splitterRest  = 150
)

// NewSplitter creates a splitter on parent, whose background is back.
func NewSplitter(t *Theme, parent win32.HWND, back Color) (*Splitter, error) {
	s := &Splitter{theme: t, back: back}
	hwnd, err := create(s, classSplitter, parent, 0, 0, 0)
	if err != nil {
		return nil, err
	}
	s.hwnd = hwnd
	return s, nil
}

// HWND returns the splitter's window.
func (s *Splitter) HWND() win32.HWND { return s.hwnd }

func (s *Splitter) paint(hdc uintptr, r win32.Rect) {
	fill(hdc, r, s.back)
	sc := s.theme.Scale
	w := sc.Px(40)
	grip := win32.Rect{Left: r.Left + (r.Width()-w)/2, Top: r.Top + r.Height()/2 - 1, Bottom: r.Top + r.Height()/2 + 1}
	grip.Right = grip.Left + w
	fill(hdc, grip, s.theme.Palette.Lines)
}

func (s *Splitter) message(hwnd win32.HWND, msg uint32, wparam, lparam uintptr) (uintptr, bool) {
	switch msg {
	case win32.WM_SETCURSOR:
		win32.SetSizeNSCursor()
		return 1, true
	case win32.WM_LBUTTONDOWN:
		s.dragging = true
		s.grab = win32.PointParam(lparam).Y
		win32.SetCapture(hwnd)
		return 0, true
	case win32.WM_MOUSEMOVE:
		if s.dragging && s.OnMove != nil {
			pt := win32.ClientToScreen(hwnd, win32.PointParam(lparam))
			pt = win32.ScreenToClient(win32.Parent(hwnd), pt)
			s.move(pt.Y - s.grab)
		}
		return 0, true
	case win32.WM_CAPTURECHANGED: // another window took the mouse
		s.dragging = false
		s.rest()
	case win32.WM_TIMER, win32.WM_DESTROY:
		s.rest()
	case win32.WM_LBUTTONUP:
		if s.dragging {
			s.dragging = false
			s.rest()
			win32.ReleaseCapture()
		}
		return 0, true
	}
	return 0, false
}

// move tells the program the new top and shows what it made of it.
func (s *Splitter) move(top int32) {
	if s.cover == nil {
		s.cover = NewCover(win32.TopWindow(s.hwnd))
	}
	s.OnMove(top)
	if !win32.IsWindow(s.hwnd) { // OnMove has taken the page away
		return
	}
	if s.cover != nil {
		s.cover.step(win32.Parent(s.hwnd), s.Fit)
		win32.SetTimer(s.hwnd, splitterTimer, splitterRest)
		return
	}
	// The panes get their places one after the other, and Windows moves a control with what covers it at that moment.
	win32.InvalidateAll(win32.Parent(s.hwnd))
	if s.Fit != nil {
		s.Fit()
	}
}

// rest takes the cover away. Below it, nothing was painted while the bar moved.
func (s *Splitter) rest() {
	win32.KillTimer(s.hwnd, splitterTimer)
	if s.cover != nil {
		win32.InvalidateAll(s.cover.over)
		s.cover.Lift()
		s.cover = nil
	}
}
