# Specification: window toolkit

| | |
|---|---|
| Status | Living. Merged on 2026-12-25 from the copies in RestoreSafe, TidySafe and DeskSafe (RestoreSafe had the first one) |
| Readers | Whoever changes `win32`, `widget` or `guitest`, or uses them in a program |

## 1. Packages

| Package | Holds |
|---|---|
| `win32` | thin wrappers of the Windows functions, structures and constants that the windows need; no logic |
| `widget` | the controls and their theme: palette, sizes, fonts and glyphs, scaling, layout; `TextEditor`, an editor for plain text such as YAML with line numbers, colors for YAML and JSON, marks beside changed lines, search, undo and the position |
| `guitest` | help for tests: a thread with common controls 6 and DPI awareness, pictures of a window, the check of TK-4 |

What a page shows, and in which words, stays in the program.

## 2. Rules

| Requirement | |
|---|---|
| TK-1 | `win32` depends on the standard library, `golang.org/x/sys/windows` and `internal/secret` only, `widget` also on `win32`. |
| TK-2 | Neither reads, writes or deletes a file, opens a connection, or uses `os/exec`. Dialogs only return the path the user chose. `ShellOpen`, `ShellOpenWith`, `ShellRunAs` and `ShowInFolder` start other programs; a program that must not do that checks that it does not call them. |
| TK-3 | No name and no rule of one program is in the code. What differs between the programs is a parameter, and each program gives its value. |
| TK-4 | A Go pointer goes to Windows as `uintptr(unsafe.Pointer(p))` only in the arguments of a system call or of a function with `//go:uintptrescapes` (`SendMessage`, `PostMessage`, the COM `call`). Only then does Go keep the object alive and in place. What a structure holds as a number is pinned with `runtime.Pinner` until the call returns, as in `TaskDialog.Show`. Each program checks its own code with `guitest.PointerArguments`. |
| TK-5 | Text that a program did not write itself is shown as it is; a NUL, which would end it, as `␀`; one that Windows would cut off ends with `…` (a cell of a list has 259 characters, a label 65,535). A `Paragraph` breaks a word that is longer than its line; it and a multi-line edit field show every kind of line end, and a place with one line (a label, a button, a cell) shows `↵` for it (`OneLine`). That includes the line ends of Unicode for which Windows shows nothing (`Lines`), but not in a field where the user edits the text: it stays as it is. A function that gives `&` or markup a meaning says so in its comment: `AccessLinkButton`, `AccessLabel`, `Button`, `PrimaryButton`, `Checkbox`, `Radio`, `Link`, `MenuItem`, `TaskButton`. |
| TK-6 | Secrets are read into buffers that can be zeroed (`ReadSecret`), and are never in an error text. `ClearSecretCopy` takes the secret off the clipboard, also after another program has added a format to it, and leaves alone what was copied since. It returns an error while the secret is still there; the program tells the user. The code for it is in `internal/secret`, a critical package ([SPEC-quality.md](SPEC-quality.md) section 7); the programs call it through `win32`. |
| TK-7 | Every control works with the keyboard, has a name for screen readers, and keeps its meaning in high contrast. Text has a contrast of at least 4.5:1. |
| TK-8 | A function that no program uses goes. Deadcode in this module can't tell for `win32`, `widget`, `guitest` and `internal/secret` (which `win32` calls), so it is checked in the programs at a refactoring round: `deadcode -filter phsc84/safekit ./cmd/...` in each; what all of them report is unused. |
| TK-9 | `TextEditor` gives a text that was not changed back byte for byte, and else keeps the kind of line ends (that of most lines), the one at the end, and every character the user did not change. A BOM goes. Characters the rich edit cannot hold are shown as stand-ins (a box). Half of a character, which a paste or an input method can leave, is saved as U+FFFD. No key with Ctrl inserts a character that nobody sees (the rich edit has some: Ctrl+-, Ctrl+Shift+Space, Ctrl+I). When the text is full, the end of a paste is lost; the line below the editor says so until there is room again. It reads and saves nothing; the program does. |
| TK-10 | The colors of `TextEditor` (`EditorOptions.Syntax`: YAML, JSON or none) are no part of the text and no step of undo. Keys, texts in quotes, numbers and constants, and comments have one; what the scanner does not understand has none, and it never reports a mistake. In high contrast all text has the color of Windows. |
| TK-11 | **Find** highlights all places from the first character that is typed until the field is empty again, whatever is selected or typed meanwhile. Beside it stands how many there are ("5 found", "Not found"), or which one is selected ("2 of 5"). Three buttons clear the search (as Esc in the field does) and go to the place before and the next one. Places do not overlap; behind the last one it goes on with the first. The highlight is no part of the text and no step of undo; in high contrast it has the colors Windows uses for a selection. In a narrow window the search has a row of its own under the explanation. The position under the text is that of the caret. |
| TK-12 | The mouse wheel moves the text of `TextEditor` at once, by the number of lines set in Windows. The animation of the rich edit is not used: it runs for every notch, one after the other, and so goes on after the wheel has stopped. Turns that wait in the queue become one movement. `ScrollAtOnce` gives any other rich edit, such as the window of a log, the same behaviour. |
| TK-13 | `TextEditor` shows what has changed: "Unsaved changes" under the text, and a mark beside each changed line, wide and amber until the program calls `Saved`, then narrow and green; where lines were deleted, a mark between the lines. The marks compare the text with the one that was opened and the one that was saved last, so a line that is again as it was has none. They differ in width, not only in color, and a tip explains them. After more than 1,000 changed lines, the whole changed part is marked. |
| TK-14 | `Cover` changes nothing below it: a page looks as it does without one. It stands right in front of its own window, behind those of other programs, and takes no clicks and no focus. When it cannot be made, the page changes in front of the user. A `Splitter` uses one by itself while it moves, and takes it away when it has rested for 150 ms, so that other changes are seen although the user still holds it. A window that changes its size with the bar gets it from `Fit`, after `OnMove` has placed the panes, and right after a picture of the monitor: what takes time is done before, so the edge and the panes are seen at their new places together. While the bar moves, the panes draw themselves into the picture on the cover (`WM_PRINT`), which looks as on the screen, and the window below is painted only when the cover goes. |
| TK-15 | A size that `Fonts` remembers is the one Windows gives, for the text, the style and the width. The text itself is not kept (it can be a secret), a failed measurement is not either, and the number of sizes has a limit. |
| TK-16 | Setting a text shows the old text and then the new one, nothing in between: a label is drawn in memory and then copied to the window, as everything that `widget` draws, and Windows never draws its own look of a button first. A label looks as Windows draws it. |

## 3. Tests

The tests of `win32` and `widget` create real windows, so they need a signed-in desktop session or the service session of a CI runner. With `GUITEST_SHOTS=<folder>`, `guitest.Shot` writes pictures of the windows there.

The tests of `internal/secret` run in a window station of their own, which has its own clipboard: they never touch that of the user.
