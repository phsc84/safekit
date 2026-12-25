# Specification: window toolkit

| | |
|---|---|
| Status | Living. Merged on 2026-12-25 from the copies in RestoreSafe, TidySafe and DeskSafe (RestoreSafe had the first one) |
| Readers | Whoever changes `win32`, `widget` or `guitest`, or uses them in a program |

## 1. Packages

| Package | Holds |
|---|---|
| `win32` | thin wrappers of the Windows functions, structures and constants that the windows need; no logic |
| `widget` | the controls and their theme: palette, sizes, fonts and glyphs, scaling, layout; `TextEditor`, an editor for plain text such as YAML with search, undo and the position |
| `guitest` | help for tests: a thread with common controls 6 and DPI awareness, pictures of a window, the check of TK-4 |

What a page shows, and in which words, stays in the program.

## 2. Rules

| Requirement | |
|---|---|
| TK-1 | `win32` depends on the standard library and `golang.org/x/sys/windows` only, `widget` also on `win32`. |
| TK-2 | Neither reads, writes or deletes a file, opens a connection, or uses `os/exec`. Dialogs only return the path the user chose. `ShellOpen`, `ShellOpenWith`, `ShellRunAs` and `ShowInFolder` start other programs; a program that must not do that checks that it does not call them. |
| TK-3 | No name and no rule of one program is in the code. What differs between the programs is a parameter, and each program gives its value. |
| TK-4 | A Go pointer goes to Windows as `uintptr(unsafe.Pointer(p))` only in the arguments of a system call or of a function with `//go:uintptrescapes` (`SendMessage`, `PostMessage`, the COM `call`). Only then does Go keep the object alive and in place. Each program checks its own code with `guitest.PointerArguments`. |
| TK-5 | Text that a program did not write itself is shown as it is. A function that gives `&` or markup a meaning says so in its comment: `AccessLinkButton`, `AccessLabel`, `Button`, `Radio`. |
| TK-6 | Secrets are read into buffers that can be zeroed (`ReadSecret`), and are never in an error text. |
| TK-7 | Every control works with the keyboard, has a name for screen readers, and keeps its meaning in high contrast. Text has a contrast of at least 4.5:1. |
| TK-8 | A function that no program uses goes. Deadcode in this module can't tell, so it is checked in the programs at a refactoring round: `deadcode -filter phsc84/safekit ./cmd/...` in each; what all three report is unused. |
| TK-9 | `TextEditor` gives a text that was not changed back byte for byte, and else keeps the kind of line ends and the one at the end. It reads and saves nothing; the program does. |

## 3. Tests

The tests of `win32` and `widget` create real windows, so they need a signed-in desktop session or the service session of a CI runner. Two variables switch on what disturbs the user or writes files:

- `GUITEST_CLIPBOARD=1`: the test that empties the clipboard (`go test -run TestClearSecretCopy ./win32`)
- `GUITEST_SHOTS=<folder>`: `guitest.Shot` writes pictures of the windows there
