// Package secret reads passwords from controls and puts them on the clipboard
// without leaving copies in memory. Only win32 uses it, whose functions the
// programs call. It is apart from win32 because it is critical
// (docs/SPEC-quality.md section 7): a mistake here can expose a password.
package secret
