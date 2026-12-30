//go:build windows

package win32

import "github.com/phsc84/safekit/internal/secret"

// ErrLoneSurrogate is ReadSecret's error for text that is not valid UTF-16:
// a surrogate without its other half, which a paste or an input method can
// produce. Converting it would change or swallow a
// character, so two different texts could give the same password.
var ErrLoneSurrogate = secret.ErrLoneSurrogate

// ReadSecret returns the text of an edit control as UTF-8 bytes without
// creating Go strings, zeroes the buffers it used, and overwrites the
// control's text (see OverwriteText), so neither keeps the secret. The
// caller zeroes the returned bytes. Text with a lone surrogate returns
// ErrLoneSurrogate and no bytes; the control is cleared all the same.
func ReadSecret(hwnd HWND) ([]byte, error) { return secret.Read(hwnd) }

// HasNonASCII reports whether the text of an edit control has a character
// outside printable ASCII, one that not every keyboard layout can type.
// It reads the text into a buffer that it zeroes, as ReadSecret
// does, and leaves the control's text as it is.
func HasNonASCII(hwnd HWND) bool { return secret.HasNonASCII(hwnd) }

// OverwriteText replaces the text of a control with filler of the same
// length before clearing it, so the control's own buffer does not keep the
// previous text, and empties an edit control's undo buffer.
func OverwriteText(hwnd HWND) { secret.Overwrite(hwnd) }

// SetSecretText sets the text of hwnd to a secret given as UTF-8 bytes and
// zeroes its UTF-16 copy afterwards; the window keeps its own.
func SetSecretText(hwnd HWND, text []byte) { secret.SetText(hwnd, text) }

// CopyText puts text on the clipboard.
func CopyText(owner HWND, text string) error { return secret.CopyText(owner, text) }

// CopySecret puts a secret, given as UTF-8 bytes, on the clipboard, marked
// so that Windows keeps it out of the clipboard history and the cloud
// clipboard, and clipboard monitors leave it alone. It zeroes its UTF-16
// copy afterwards; the clipboard keeps its own. It returns the clipboard's
// sequence number with the secret on it, for ClearSecretCopy; 0 if another
// program has replaced it already, so there is nothing to clear. With an error,
// it has put nothing there.
func CopySecret(owner HWND, text []byte) (uint32, error) { return secret.Copy(owner, text) }

// ClipboardSequence returns the clipboard's sequence number, which Windows
// raises whenever its content changes.
func ClipboardSequence() uint32 { return secret.Sequence() }

// ClearSecretCopy empties the clipboard if it still holds what CopySecret
// put on it at sequence number seq; something copied since is left alone.
// While another program has the clipboard open, it tries again for a second.
// With an error, the secret is still there: the program has to tell the user.
func ClearSecretCopy(owner HWND, seq uint32) error { return secret.ClearCopy(owner, seq) }
