# Changelog

What a program that uses safekit notices, per version. Internal changes are not listed.

This project follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html): from 1.0.0 on, a change that breaks a program raises the first number.

## [Unreleased]

## [1.4.0] - 2027-01-02

### Added
- `Splitter.Fit` gives a window that grows and shrinks with its `Splitter` its size. `OnMove` then only places the panes, as they will be in the new size, and gives the parent of the bar that size.
- `win32.Print` lets a window and what is in it draw themselves into a picture, `win32.ValidateAll` takes back what waits to be painted, and `win32.InRoundRect` limits drawing to a rounded rectangle, also in such a picture.

### Changed
- While a `Splitter` moves, the panes draw themselves into the picture the user sees, and the window below it is painted only at the end. Each step takes a third less time. Panes with a drawing of their own have to answer `WM_PRINTCLIENT`, as the controls of Windows and of `widget` do.
- A `Splitter` covers its window in every step, also when the window gets smaller. A program whose `OnMove` sizes the window should do that in `Fit`; else the cover can stand over the edge for a moment.

### Fixed
- While the user dragged a `Splitter` in a window that changes its size with it, the controls followed the edge of the window one by one, which was seen as flicker. With `Fit`, the edge and the panes move together.

## [1.3.1] - 2027-01-02

### Fixed
- A label (`Label`, `Paragraph`, `PathLabel` and the others of a `Panel`) was empty for a moment each time its text was set, also to the same text, and a button showed the look of Windows. In a program that shows its progress several times per second, that was seen as flicker. Nothing has to change in a program.

## [1.3.0] - 2027-01-01

### Added
- `Pictures.SetMarks` frames parts of a page in a `PageView`, for example where a value was found. The frames follow zoom and scrolling. `Palette.Mark1` to `Mark3` are three colors for them.

### Changed
- The warning of `ci` before a step with `desktop` says what happens: the step opens windows, and mouse and keyboard should be left alone. It said that the step takes them over, which most don't.

## [1.2.0] - 2027-01-01

### Added
- `Cover.Update` shows the next complete state of a window that changes step by step.

### Fixed
- While the user dragged a `Splitter`, the panes got their new places one by one, which was seen as flicker. The bar now covers its window while it moves and shows each step complete, except in a window that gets smaller with it. Nothing has to change in a program.
- After the user had dragged a `Splitter`, a strip of a control below it could be missing until the window was painted again.
- A `Cover` was not shown when no other window stood in front of the one it covers, so the page changed in front of the user as without it.

## [1.1.0] - 2027-01-01

### Added
- `widget.Cover` keeps the old page in front of the user while a program makes a page anew, so the change is seen in one go instead of as flicker: `NewCover` before the first control goes, `Lift` at the end. `win32` has what it needs: `SetLayeredPicture`, `ShowInFrontOf`, `WaitForScreen`.

### Changed
- `Fonts.Measure` and `Fonts.MeasureWrapped` remember the sizes until `Close`, so a page whose layout asks for the same text many times is laid out faster. They keep a hash, not the text.

## [1.0.1] - 2026-12-31

### Fixed
- A page that scrolls (`Panel.SetScroll`) flickered, the more controls it had the more. It now moves as a whole, and only the strip that comes into view is painted. `OnScroll` still lays the children out; a program that repaints the whole panel there itself keeps the flicker.

## [1.0.0] - 2026-12-30

The first version at quality level 3 ([docs/quality/REPORT.md](docs/quality/REPORT.md)): the last of twelve full reviews found no serious defect.

### Changes a program has to follow
- `win32.ClearSecretCopy` returns an error instead of a bool. With an error, the secret is still on the clipboard, and the program has to tell the user. A call that ignores the result still compiles.
- `guitest.PointerArguments` also fails for `uintptr(unsafe.Pointer(...))` that is put into a variable or returned.
- `win32.Text` returns `\r\n` for every line end of a multi-line edit field, and `↵` for one in a label or button of one line.
- `out` in `ci.json` has to be a folder inside the project.
- `quality` and the other tools refuse settings and evidence with missing numbers or dates, a field named twice, or anything after the closing brace.
- The job `fuzz` fails for a target that had no time to try an input.
- `quality` reports dead functions in files for one system only. The coverage counts as unknown when a file for another system is in no profile.

### Added
- `Panel.Err` returns the first error of creating a control.
- `win32.Lines` and `win32.OneLine` prepare a text with unusual line ends or tabs for a place with several lines or one.
- `win32.TextLimit`, `win32.UnitText`, and the constants `EN_MAXTEXT`, `DT_EDITCONTROL`, `DT_EXPANDTABS` and `SS_EDITCONTROL`.

### Fixed
- **Secrets**
  - A secret could stay on the clipboard although `ClearSecretCopy` reported success, or could be there without the mark that keeps it out of the clipboard history.
  - `ClearSecretCopy` tries again for a second while another program has the clipboard open.
  - A secret with a NUL was shown without its rest.
- **Text editor**
  - Characters that the rich edit cannot hold were changed in the saved text.
  - A paste that did not fit lost its end without a word.
  - Tab destroyed selected lines when half of a character stood before them.
  - Some keys with Ctrl inserted characters that cannot be seen.
- **Controls**
  - A text that is too long was missing, empty or cut off without a sign; now it ends with `…`.
  - Line ends, tabs and NUL were not shown, so that two words read as one, or ended the text.
  - A paragraph cut off a word longer than its line, such as a path. The height measured for it ignored tabs.
  - A task dialog could show or return a wrong button.
  - The selection in a field was wrong beyond 65,535 characters.
  - A page view crashed on a flat page.
  - A program that loaded the rich edit first crashed when it ended, on Windows Server 2025.
  - Text on the highlight color could not be read in high contrast.
- **`ci`**
  - `ci -out` deleted folders that the runner had not made.
  - The reason was missing when a test ended its whole program, such as with `os.Exit`.
  - A floor of NaN always passed, and fuzz targets with some letters in their name never ran.
- **`quality`**
  - Files with unusual names, functions in package variables and files for another system were left out of the measurement without a word.
  - A `deadcode` that failed, and mutants whose test program did not start, counted as good results.
- **`licences`**
  - Texts in subfolders of a module, in `LICENSES`, under names such as `COPYRIGHT` or `MIT-LICENSE.txt`, and of the other modules of a workspace were left out.
  - Texts in UTF-16 or Latin-1 were written unreadable. A source file, an empty file and one that is no text counted as a licence.
- **`winres`**
  - A build with changed files that the settings of Git hide, or in a workspace that Git ignores, was named as unchanged. It is named `.modified` now.

## [0.7.1] - 2026-12-26
- `ScrollAtOnce` makes any rich edit stop with the mouse wheel.
- A second `Subclass` of a window comes before the first instead of replacing it.
- `ListFocusGroup` moves the keyboard focus of a list to the header of a group.

## [0.7.0] - 2026-12-26
- New tool `cmd/licences`: compares the list of third-party code with what is built, and writes the licence texts for a release.

## [0.6.0] - 2026-12-26
- New tool `cmd/winres`: names the version of a build and writes its icon, manifest and version information.
- A guide for the CI of all programs, [docs/GUIDE-ci.md](docs/GUIDE-ci.md).

## [0.5.1] - 2026-12-26
- The segments of a bar follow each other without a gap.

## [0.5.0] - 2026-12-26
- `TextEditor` marks changed lines and says what is not saved. Find highlights all places and has buttons.

## [0.4.0] - 2026-12-25
- `TextEditor` has line numbers, colors for YAML and JSON, and the number of the place Find is at. The mouse wheel scrolls at once.

## [0.3.0] - 2026-12-25
- New control `TextEditor`, an editor for plain text.

## [0.2.0] - 2026-12-25
- The window toolkit: `win32`, `widget` and `guitest`.

## [0.1.0] - 2026-12-25
- The CI runner `cmd/ci` and the quality measurement `cmd/quality`.
