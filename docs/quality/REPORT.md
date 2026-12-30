# safekit: quality report

Written by `go tool quality` from the files beside it; do not edit it. [SPEC-quality.md](../SPEC-quality.md) says what the measures and levels mean.

**Level 2 (Maintainable).** The goal is level 3. Measured 2026-12-30 at `2cc61c2`.

## Conditions

| Level | Condition | Target | Now | State |
|---|---|---|---|---|
| 1 | Findings of gofmt | 0 | 0 | met |
| 1 | Findings of vet | 0 | 0 | met |
| 1 | Findings of staticcheck | 0 | 0 | met |
| 1 | Findings of govulncheck | 0 | 0 | met |
| 1 | Findings of deadcode | 0 | 0 | met |
| 1 | Findings of tests | 0 | 0 | met |
| 1 | Checks run before every merge | yes | CI (`static`, `test`, `race`) on every push, required for `main` | met |
| 2 | Functions with a complexity over 20 | 0 without a reason | 0, and 2 with a reason | met |
| 2 | Functions over 100 lines | 0 without a reason | 0, and 1 with a reason | met |
| 2 | Files over 500 lines | 0 without a reason | 0 | met |
| 2 | Test coverage of the program | 75 % | 80.6 % | met |
| 2 | Critical packages with 90 % coverage | all | 7 of 7 | met |
| 3 | Deliberate bugs that the tests of the critical packages notice | 80 % | 83.7 % | met |
| 3 | Failures with a test, for each operation that changes files | all | no such operation, with a reason | met |
| 3 | Serious defects in the last full review | 0 | 4 (2026-12-30) | **open** |
| 4 | Full reviews in a row without a serious defect | 2 | 0 | **open** |
| 4 | Manual checklist passed | yes | no | **open** |
| 4 | Days of real use without a serious defect | 90 | not in use | **open** |

## Critical packages

Only a package's own tests count. A mutant is a deliberate bug.

| Package | Coverage | Mutants noticed | Tried |
|---|---|---|---|
| `internal/check` | 98.3 % | 84 % | 124 of 124 |
| `internal/ci` | 96.7 % | 91 % | 150 of 225 |
| `internal/licences` | 94.7 % | 86 % | 81 of 81 |
| `internal/measure` | 98.4 % | 98 % | 150 of 341 |
| `internal/quality` | 92.0 % | 83 % | 150 of 363 |
| `internal/secret` | 96.3 % | 85 % | 95 of 95 |
| `widget` | 97.7 % | 80 % | 150 of 1821 |

## Above a size limit, without a reason

Measured: 100 files, 736 functions.

None.

## Failure tests

No operation changes files of the user: the toolkit reads, writes and deletes no file (TK-2 in SPEC-toolkit.md); the tools write only their own results

## Full reviews

| Date | Review | Serious defects | Items |
|---|---|---|---|
| 2026-12-30 | first full review, all code and documents | 5 | text editor changed characters; secret stayed on a busy clipboard; files with odd names not measured; failed deadcode hid findings; mutants that did not start counted as noticed |
| 2026-12-30 | second full review, all code and documents | 4 | dead functions in files for one system were not reported; functions in package variables were not measured and not changed by mutants; license.go or an empty LICENSE counted as a licence; coverage from an older state of the code was mixed in |
| 2026-12-30 | third full review, all code and documents | 4 | incomplete targets, reviews and dates were accepted and counted as good; older coverage of files for another system was still mixed in; a floor of NaN always passed; fuzz targets with other letters in their name never ran |

## Mutants no test noticed

After each of these changes all tests of the package still passed. Some change nothing that matters; the others show what a test is missing.

<details><summary>internal/check: 20</summary>

- `annotate.go:51 FirstLines: len(ls) > n with >=`
- `annotate.go:60 LastLines: len(ls) > n with >=`
- `events.go:125 testReader.testEvent: without delete(t.testOut, k)`
- `events.go:133 testReader.testEvent: without delete(t.testOut, k)`
- `events.go:146 testReader.packageEvent: without t.endLine(e.Package)`
- `events.go:167 testReader.packageOutput: e.OutputType != "frame" && !strings.HasPrefix(e.Output, "coverage: ") with ||`
- `events.go:176 testReader.endLine: without t.open[pkg] = false`
- `events.go:197 hasFailedSubtest: f.Package == pkg && strings.HasPrefix(f.Test, test+"/") with ||`
- `events.go:216 withoutFrames: strings.HasPrefix(t, "--- FAIL: ") || strings.HasPrefix(t, "--- PAS... with &&`
- `events.go:82 ReadTest: without sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)`
- `events.go:99 ReadTest: return nil for the error err (no test gets there)`
- `floors.go:25 ParseFloors: n-- for n++`
- `floors.go:35 ParseFloors: v < 0 with <=`
- `floors.go:35 ParseFloors: v > 100 with >=`
- `floors.go:44 ParseFloors: return nil for the error err (no test gets there)`
- `floors.go:81 CheckFloors: results[i].Package < results[j].Package with <=`
- `fuzz.go:37 FuzzTargets: return nil for the error sc.Err()`
- `jobs.go:87 Summary: len(r.Failed) > 0 with >=`
- `jobs.go:87 Summary: r.Status == Fail && len(r.Failed) > 0 with ||`
- `jobs.go:89 Summary: r.Status == Skip && r.Reason != "" with ||`

</details>

<details><summary>internal/ci: 13</summary>

- `ci.go:38 Main: without fmt.Fprintln(os.Stderr, err)`
- `jobs.go:163 runner.fuzz: without fmt.Println("no fuzz target found; the listing broke:", err)`
- `jobs.go:164 runner.fuzz: without r.fail("fuzz: list", "no fuzz target found")`
- `jobs.go:177 runner.fuzz: without r.setup(err) (no test gets there)`
- `jobs.go:192 runner.fuzz: without r.started(err)`
- `jobs.go:232 runner.ownSteps: s.Desktop && !r.hosted with ||`
- `jobs.go:233 runner.ownSteps: without fmt.Printf("\nThe step %q takes over mouse and keyboard. Starting i... (no test gets there)`
- `jobs.go:77 runner.goTest: without r.started(err) (no test gets there)`
- `jobs.go:83 runner.goTest: without io.Copy(io.Discard, pipe)`
- `jobs.go:86 runner.goTest: without r.started(waitErr)`
- `jobs.go:93 runner.goTest: waitErr == nil && len(run.Failures) == 0 with ||`
- `runner.go:48 newRunner: modfile == "" || modfile == os.DevNull with &&`
- `runner.go:88 runner.job: without r.setup(err) (no test gets there)`

</details>

<details><summary>internal/licences: 11</summary>

- `licences.go:103 load: without d.DisallowUnknownFields()`
- `licences.go:111 load: !ok || goos == "" with &&`
- `licences.go:111 load: !ok || goos == "" || goarch == "" with &&`
- `licences.go:121 goCommand: without c.Stderr = os.Stderr`
- `licences.go:144 modules: return nil for the error err (no test gets there)`
- `licences.go:147 modules: without slices.SortFunc(mods, func(a, b module) int { return cmp.Compare(a....`
- `licences.go:148 modules: not (a.Path == b.Path) (no test gets there)`
- `licences.go:202 sorted: without slices.Sort(names)`
- `licences.go:222 texts: return nil for the error err (no test gets there)`
- `licences.go:86 write: return nil for the error err (no test gets there)`
- `licences.go:91 write: return nil for the error err (no test gets there)`

</details>

<details><summary>internal/measure: 3</summary>

- `mutate.go:370 short: without s = strings.Join(strings.Fields(s), " ")`
- `size.go:103 funcName: without t = x.X (no test gets there)`
- `size.go:77 complexity: not (x.Comm != nil)`

</details>

<details><summary>internal/quality: 25</summary>

- `check.go:135 sourceHash: return nil for the error err (no test gets there)`
- `check.go:144 sourceHash: return nil for the error err (no test gets there)`
- `check.go:146 sourceHash: without fmt.Fprintf(h, "%s\n%s\n", filepath.Base(f), strings.ReplaceAll(str...`
- `check.go:276 Tool: return nil for the error err (no test gets there)`
- `check.go:285 Tool: without exe, err = exec.LookPath(filepath.Join(dir, name)) (no test gets there)`
- `check.go:299 repo.coverage: without cmd.Dir, cmd.Env = r.root, append(os.Environ(), "CGO_ENABLED=0")`
- `check.go:334 repo.coverage: without r.results.Coverage = all.Packages(r.module)`
- `check.go:35 checkAll: return nil for the error err`
- `check.go:70 repo.commit: return nil for the error err (no test gets there)`
- `mutants.go:100 repo.build: return nil for the error err (no test gets there)`
- `mutants.go:122 repo.build: return nil for the error err (no test gets there)`
- `mutants.go:128 repo.build: return nil for the error err (no test gets there)`
- `mutants.go:154 repo.build: return nil for the error err (no test gets there)`
- `mutants.go:185 run: not (src)`
- `mutants.go:190 run: without root = filepath.Dir(strings.TrimSpace(mod))`
- `mutants.go:209 run: return nil for the error err (no test gets there)`
- `mutants.go:233 sandboxed: without os.Remove(f.Name()) (no test gets there)`
- `mutants.go:236 sandboxed: not (!errors.Is(err, os.ErrPermission)) (no test gets there)`
- `mutants.go:270 trial.all: without limit += 3 * test.took`
- `mutants.go:319 trial.unchanged: return nil for the error err (no test gets there)`
- `mutants.go:332 trial.unchanged: without errs[i] = err (no test gets there)`
- `mutants.go:376 trial.once: return nil for the error err (no test gets there)`
- `mutants.go:79 prepare: return nil for the error err (no test gets there)`
- `mutants.go:93 repo.build: return nil for the error err (no test gets there)`
- `quality.go:116 update: without fmt.Printf("%-4s %d %-62s %s (target: %s)\n", state, c.Level, c.Nam...`

</details>

<details><summary>internal/secret: 14</summary>

- `clipboard_windows.go:126 markSecret: return nil for the error err (no test gets there)`
- `clipboard_windows.go:133 markSecret: return nil for the error err (no test gets there)`
- `clipboard_windows.go:143 setClipboardData: return nil for the error lastErr("GlobalAlloc", err) (no test gets there)`
- `clipboard_windows.go:147 setClipboardData: without procGlobalFree.Call(h) (no test gets there)`
- `clipboard_windows.go:148 setClipboardData: return nil for the error errors.New("GlobalLock failed") (no test gets there)`
- `clipboard_windows.go:151 setClipboardData: without procGlobalUnlock.Call(h)`
- `clipboard_windows.go:153 setClipboardData: without procGlobalFree.Call(h)`
- `text_windows.go:109 nonASCII: without runtime.KeepAlive(buf)`
- `text_windows.go:124 Overwrite: without procSendMessageW.Call(uintptr(hwnd), emEmptyUndoBuffer, 0, 0)`
- `text_windows.go:125 Overwrite: without runtime.KeepAlive(filler)`
- `text_windows.go:79 decode: without enc = [4]byte{}`
- `text_windows.go:83 decode: without runtime.KeepAlive(enc)`
- `text_windows.go:86 decode: without out[i] = 0`
- `text_windows.go:88 decode: without runtime.KeepAlive(out)`

</details>

<details><summary>widget: 30</summary>

- `bitmap.go:101 Fit: h <= 0 with <`
- `bitmap.go:105 Fit: fh > r.Height() with >=`
- `editorfind.go:112 TextEditor.placeFind: width >= s.Px(editorAboveMin) with >`
- `editorfind.go:70 TextEditor.Search: without e.showCount()`
- `editorfind.go:95 TextEditor.showCount: not (win32.Focus() == h)`
- `editorview.go:127 editorView.color: not (seen.from >= v.colored.from)`
- `editorview.go:235 editorView.paintMarks: without fill(hdc, win32.Rect{Left: r.Left, Top: top, Right: r.Right, Bottom...`
- `editorview.go:89 editorView.changed: without win32.Invalidate(v.hwnd)`
- `link.go:136 Panel.Quote: without win32.SendMessage(h, win32.EM_SETMARGINS, win32.EC_LEFTMARGIN|win32...`
- `link.go:155 Panel.PopTip: not (p.tip != 0)`
- `link.go:167 Panel.GlyphButton: without style = TextBody (no test gets there)`
- `link.go:58 buttonText: not (win32.SendMessage(h, win32.WM_QUERYUISTATE, 0, 0)&win32.UISF_HIDEAC...)`
- `pages.go:137 PageView.scrollTo: r.Width() <= 2*v.gap() with <`
- `pages.go:211 PageView.paint: to.Bottom <= 0 with <`
- `pages.go:282 PageView.message: without v.drag = nil`
- `panel.go:391 Panel.tipOf: not (c.tip != lines[0]) (no test gets there)`
- `syntax.go:129 jsonWord: c <= 'Z' with <`
- `syntax.go:249 scanner.closes: x.depth > 0 with >=`
- `syntax.go:97 scanner.literal: n <= longest with <`
- `texteditor.go:134 TextEditor.Recolor: without e.panel.SetColor(e.pos, pal.TextSecondary)`
- `texteditor.go:170 TextEditor.showState: without e.view.read()`
- `texteditor.go:177 TextEditor.showState: without win32.SetAccessibleDescription(e.field, strings.TrimPrefix(text, "●...`
- `tiles.go:152 TileView.reveal: r.Top < v.gap() with <=`
- `tiles.go:154 TileView.reveal: r.Bottom+v.gap() > view with >=`
- `tiles.go:308 TileView.message: without v.aim(at) (no test gets there)`
- `tiles.go:333 TileView.message: v.st.caret < 0 with <=`
- `tiles.go:361 TileView.endDrag: without win32.ReleaseCapture()`
- `tiles_paint.go:24 TileView.paint: not (v.target > 0)`
- `tiles_paint.go:78 TileView.paintTile: h <= 0 with <`
- `window.go:109 wndProc: not (creating != nil)`

</details>
