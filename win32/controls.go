//go:build windows

package win32

//lint:file-ignore ST1003 names follow the Windows SDK headers, so they match the Win32 documentation

import (
	"encoding/binary"
	"fmt"
	"runtime"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/phsc84/safekit/internal/secret"
)

// Styles and messages of dialogs, edits, progress bars, and sessions.
const (
	WS_POPUP            = 0x80000000
	WS_CAPTION          = 0x00C00000
	WS_SYSMENU          = 0x00080000
	WS_EX_DLGMODALFRAME = 0x00000001

	ES_PASSWORD        = 0x20
	SS_CENTER          = 0x1
	EM_EMPTYUNDOBUFFER = 0x00CD
	ES_AUTOHSCROLL     = 0x80

	PBS_MARQUEE    = 0x08
	PBM_SETPOS     = 0x0402
	PBM_GETPOS     = 0x0408
	PBM_SETRANGE32 = 0x0406
	PBM_SETMARQUEE = 0x040A
	PROGRESS_CLASS = "msctls_progress32"
	WM_SETTEXT     = 0x000C
	EM_SETSEL      = 0x00B1
	EM_REPLACESEL  = 0x00C2
	EM_EXLIMITTEXT = 0x0435
	EM_SETTEXTMODE = 0x0459
	TM_PLAINTEXT   = 1
	WM_TIMER       = 0x0113
	// WM_DEVICECHANGE with DBT_DEVNODES_CHANGED reaches every top-level
	// window when a device is added or removed; no registration needed.
	WM_DEVICECHANGE      = 0x0219
	DBT_DEVNODES_CHANGED = 0x0007
	// WM_MOUSELEAVE is sent once after TrackMouseLeave, when the mouse
	// leaves the window.
	WM_MOUSELEAVE      = wmMouseLeave
	WM_QUERYENDSESSION = 0x0011
	WM_ENDSESSION      = 0x0016

	IDOK     = 1
	IDCANCEL = 2

	SW_HIDE = 0
	SW_SHOW = 5
)

var (
	procSetWindowLongPtrW          = user32.NewProc("SetWindowLongPtrW")
	procGetWindowLongPtrW          = user32.NewProc("GetWindowLongPtrW")
	procSetTimer                   = user32.NewProc("SetTimer")
	procKillTimer                  = user32.NewProc("KillTimer")
	procShutdownBlockReasonCreate  = user32.NewProc("ShutdownBlockReasonCreate")
	procShutdownBlockReasonDestroy = user32.NewProc("ShutdownBlockReasonDestroy")
	procSetTextColor               = gdi32.NewProc("SetTextColor")
	procTaskDialogIndirect         = comctl32.NewProc("TaskDialogIndirect")
	procIsWindowEnabled            = user32.NewProc("IsWindowEnabled")
	procSetForegroundWindow        = user32.NewProc("SetForegroundWindow")
)

// SetVisible shows or hides a control.
func SetVisible(hwnd HWND, visible bool) {
	cmd := uintptr(SW_HIDE)
	if visible {
		cmd = SW_SHOW
	}
	procShowWindow.Call(uintptr(hwnd), cmd)
}

// IsEnabled reports whether a window accepts input.
func IsEnabled(hwnd HWND) bool {
	r, _, _ := procIsWindowEnabled.Call(uintptr(hwnd))
	return r != 0
}

// SetForeground brings a window to the front.
func SetForeground(hwnd HWND) { procSetForegroundWindow.Call(uintptr(hwnd)) }

// Text returns the text of a window or control. Not for secrets: see
// ReadSecret.
func Text(hwnd HWND) string {
	buf := secret.Buffer(hwnd)
	return windows.UTF16ToString(buf)
}

// UnitText is Text for code that counts positions as the control does. Half of a character, which a paste or an
// input method can leave, becomes U+FFFD, which has one UTF-16 unit too; in the result of Text it is no valid UTF-8.
func UnitText(hwnd HWND) string { return string(utf16.Decode(secret.Buffer(hwnd))) }

// Style returns the window style of hwnd.
func Style(hwnd HWND) uint32 {
	r, _, _ := procGetWindowLongPtrW.Call(uintptr(hwnd), gwlStyle)
	return uint32(r)
}

// SetStyle replaces the window style of hwnd.
func SetStyle(hwnd HWND, style uint32) {
	procSetWindowLongPtrW.Call(uintptr(hwnd), gwlStyle, uintptr(style))
}

// SetTimer starts a timer that sends WM_TIMER with id every ms milliseconds.
func SetTimer(hwnd HWND, id uintptr, ms uint32) { procSetTimer.Call(uintptr(hwnd), id, uintptr(ms), 0) }

// KillTimer stops a timer.
func KillTimer(hwnd HWND, id uintptr) { procKillTimer.Call(uintptr(hwnd), id) }

// SetTextColor sets the text color of a device context (WM_CTLCOLORSTATIC).
func SetTextColor(hdc uintptr, color uint32) { procSetTextColor.Call(hdc, uintptr(color)) }

// BlockShutdown shows reason while Windows waits for the window before
// ending the session.
func BlockShutdown(hwnd HWND, reason string) {
	procShutdownBlockReasonCreate.Call(uintptr(hwnd), uintptr(unsafe.Pointer(UTF16(reason))))
}

// UnblockShutdown removes the reason set by BlockShutdown.
func UnblockShutdown(hwnd HWND) { procShutdownBlockReasonDestroy.Call(uintptr(hwnd)) }

// Task dialog icons and flags.
const (
	TD_WARNING_ICON     = 0xFFFF
	TD_ERROR_ICON       = 0xFFFE
	TD_INFORMATION_ICON = 0xFFFD

	tdfAllowCancellation     = 0x0008
	tdfUseCommandLinks       = 0x0010
	tdfPositionRelativeToWnd = 0x1000
)

// TaskButton is a custom task dialog button; & marks its access key.
type TaskButton struct {
	ID   int32
	Text string
}

// TaskDialog describes a task dialog.
type TaskDialog struct {
	Title       string
	Instruction string // main instruction (large text)
	Content     string
	Icon        uintptr // TD_*_ICON or 0
	Buttons     []TaskButton
	Default     int32
	// Radios are radio buttons; the chosen ID is returned.
	Radios       []TaskButton
	DefaultRadio int32
	// CommandLinks shows the buttons as large command links.
	CommandLinks bool
}

// Show shows the dialog modal to owner and returns the ID of the button and
// the radio button chosen. Closing it with Esc or the close button returns
// IDCANCEL.
func (d TaskDialog) Show(owner HWND) (button, radio int32, err error) {
	var pin runtime.Pinner
	defer pin.Unpin()
	cfg := d.config(owner, &pin)
	hr, _, _ := procTaskDialogIndirect.Call(uintptr(unsafe.Pointer(&cfg[0])), uintptr(unsafe.Pointer(&button)), uintptr(unsafe.Pointer(&radio)), 0)
	if hr != 0 {
		return 0, 0, fmt.Errorf("TaskDialogIndirect failed: 0x%08X", uint32(hr))
	}
	return button, radio, nil
}

// config returns the TASKDIALOGCONFIG. It and TASKDIALOG_BUTTON are declared
// with 1-byte packing, so they are laid out by hand (x64: 160 and 12 bytes).
//
// The pointers in it are plain numbers for Go. pin keeps what they point to
// alive and in place: runtime.KeepAlive is not enough, as Go puts a small slice
// on the stack, which moves when it grows.
func (d TaskDialog) config(owner HWND, pin *runtime.Pinner) []byte {
	str := func(s string) uint64 {
		if s == "" {
			return 0
		}
		u := &utf16Of(Lines(s))[0]
		pin.Pin(u)
		return uint64(uintptr(unsafe.Pointer(u)))
	}
	buttonArray := func(buttons []TaskButton) uint64 {
		if len(buttons) == 0 {
			return 0
		}
		b := make([]byte, 12*len(buttons))
		pin.Pin(&b[0])
		for i, btn := range buttons {
			binary.LittleEndian.PutUint32(b[12*i:], uint32(btn.ID))
			binary.LittleEndian.PutUint64(b[12*i+4:], str(btn.Text))
		}
		return uint64(uintptr(unsafe.Pointer(&b[0])))
	}
	flags := uint32(tdfAllowCancellation | tdfPositionRelativeToWnd)
	if d.CommandLinks {
		flags |= tdfUseCommandLinks
	}

	cfg := make([]byte, 160)
	le := binary.LittleEndian
	le.PutUint32(cfg[0:], 160)
	le.PutUint64(cfg[4:], uint64(owner))
	le.PutUint64(cfg[12:], uint64(ModuleHandle()))
	le.PutUint32(cfg[20:], flags)
	le.PutUint32(cfg[24:], 0) // common buttons
	le.PutUint64(cfg[28:], str(d.Title))
	le.PutUint64(cfg[36:], uint64(d.Icon))
	le.PutUint64(cfg[44:], str(d.Instruction))
	le.PutUint64(cfg[52:], str(d.Content))
	le.PutUint32(cfg[60:], uint32(len(d.Buttons)))
	le.PutUint64(cfg[64:], buttonArray(d.Buttons))
	le.PutUint32(cfg[72:], uint32(d.Default))
	le.PutUint32(cfg[76:], uint32(len(d.Radios)))
	le.PutUint64(cfg[80:], buttonArray(d.Radios))
	le.PutUint32(cfg[88:], uint32(d.DefaultRadio))
	// Verification text, expanded information, footer, callback: unused.
	return cfg
}

// gwlStyle is GWL_STYLE (-16) as the unsigned index GetWindowLongPtrW takes.
const gwlStyle = ^uintptr(15)

var procGetWindowRect = user32.NewProc("GetWindowRect")

// WindowRect returns the screen rectangle of hwnd.
func WindowRect(hwnd HWND) Rect {
	var r Rect
	procGetWindowRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&r)))
	return r
}

// gwlpID is GWLP_ID, the control ID of a child window.
const gwlpID = ^uintptr(11) // -12

// SetControlID gives a child window the control ID id, which is also its
// UI Automation AutomationId.
func SetControlID(hwnd HWND, id uint16) {
	procSetWindowLongPtrW.Call(uintptr(hwnd), gwlpID, uintptr(id))
}
