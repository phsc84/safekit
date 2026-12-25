// Package win32 is a thin wrapper over the Win32 functions, structures and constants that the windows
// of RestoreSafe, TidySafe and DeskSafe use. It contains no logic: each function calls one Windows API
// and converts its failure into an error. It depends on nothing but golang.org/x/sys/windows.
//
// A pointer goes to Windows as uintptr(unsafe.Pointer(p)) only in the arguments of a system call or of a
// function with the directive //go:uintptrescapes (docs/SPEC-toolkit.md, TK-4).
package win32
