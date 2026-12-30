# safekit: quality report

Written by `go tool quality` from the files beside it; do not edit it. [SPEC-quality.md](../SPEC-quality.md) says what the measures and levels mean.

**Level 3 (Proven).** The goal is level 3. Measured 2026-12-30 at `fe8386b`.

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
| 2 | Test coverage of the program | 75 % | 81.6 % | met |
| 2 | Critical packages with 90 % coverage | all | 7 of 7 | met |
| 3 | Deliberate bugs that the tests of the critical packages notice | 80 % | 86.1 % | met |
| 3 | Failures with a test, for each operation that changes files | all | no such operation, with a reason | met |
| 3 | Serious defects in the last full review | 0 | 0 (2026-12-30) | met |
| 4 | Full reviews in a row without a serious defect | 2 | 1 | **open** |
| 4 | Manual checklist passed | yes | no | **open** |
| 4 | Days of real use without a serious defect | 90 | not in use | **open** |

## Critical packages

Only a package's own tests count. A mutant is a deliberate bug.

| Package | Coverage | Mutants noticed | Tried |
|---|---|---|---|
| `internal/check` | 98.3 % | 84 % | 124 of 124 |
| `internal/ci` | 96.7 % | 91 % | 150 of 225 |
| `internal/licences` | 94.8 % | 87 % | 85 of 85 |
| `internal/measure` | 96.9 % | 97 % | 150 of 427 |
| `internal/quality` | 92.0 % | 80 % | 150 of 395 |
| `internal/secret` | 94.5 % | 83 % | 106 of 106 |
| `widget` | 97.8 % | 85 % | 150 of 1872 |

## Above a size limit, without a reason

Measured: 100 files, 756 functions.

None.

## Failure tests

No operation changes files of the user: the toolkit reads, writes and deletes no file (TK-2 in SPEC-toolkit.md); the tools write only their own results

## Full reviews

| Date | Review | Serious defects | Items |
|---|---|---|---|
| 2026-12-30 | first full review, all code and documents | 5 | text editor changed characters; secret stayed on a busy clipboard; files with odd names not measured; failed deadcode hid findings; mutants that did not start counted as noticed |
| 2026-12-30 | second full review, all code and documents | 4 | dead functions in files for one system were not reported; functions in package variables were not measured and not changed by mutants; license.go or an empty LICENSE counted as a licence; coverage from an older state of the code was mixed in |
| 2026-12-30 | third full review, all code and documents | 4 | incomplete targets, reviews and dates were accepted and counted as good; older coverage of files for another system was still mixed in; a floor of NaN always passed; fuzz targets with other letters in their name never ran |
| 2026-12-30 | fourth full review, all critical packages, with experiments: random edits in the text editor, all ways a test can fail, mutants in package variables | 0 |  |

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
- `floors.go:35 ParseFloors: v <= 100 with <`
- `floors.go:35 ParseFloors: v >= 0 with >`
- `floors.go:44 ParseFloors: return nil for the error err (no test gets there)`
- `floors.go:81 CheckFloors: results[i].Package < results[j].Package with <=`
- `fuzz.go:37 FuzzTargets: return nil for the error sc.Err()`
- `jobs.go:87 Summary: len(r.Failed) > 0 with >=`
- `jobs.go:87 Summary: r.Status == Fail && len(r.Failed) > 0 with ||`
- `jobs.go:89 Summary: r.Status == Skip && r.Reason != "" with ||`

</details>

<details><summary>internal/ci: 13</summary>

- `ci.go:45 Main: without fmt.Println()`
- `jobs.go:164 runner.fuzz: without r.fail("fuzz: list", "no fuzz target found")`
- `jobs.go:177 runner.fuzz: without r.setup(err) (no test gets there)`
- `jobs.go:232 runner.ownSteps: s.Desktop && !r.hosted with ||`
- `jobs.go:233 runner.ownSteps: without fmt.Printf("\nThe step %q takes over mouse and keyboard. Starting i... (no test gets there)`
- `jobs.go:234 runner.ownSteps: without time.Sleep(5 * time.Second) (no test gets there)`
- `jobs.go:77 runner.goTest: without r.started(err) (no test gets there)`
- `jobs.go:83 runner.goTest: without io.Copy(io.Discard, pipe)`
- `jobs.go:86 runner.goTest: without r.started(waitErr)`
- `runner.go:106 runner.job: without res.Duration = time.Since(start)`
- `runner.go:45 newRunner: return nil for the error fmt.Errorf("go env GOMOD: %w", err) (no test gets there)`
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

<details><summary>internal/measure: 5</summary>

- `cover.go:113 Profile.Same: not (len(blocks) == len(now)) (no test gets there)`
- `mutate.go:289 Instrumenter.DropAt: best < 0 with <=`
- `mutate.go:317 Sample: seen[k]-- for seen[k]++`
- `mutate.go:375 short: len(r) > 70 with >=`
- `size.go:149 funcName: without t = x.X (no test gets there)`

</details>

<details><summary>internal/quality: 30</summary>

- `check.go:144 sourceHash: return nil for the error err (no test gets there)`
- `check.go:156 sourceHash: return nil for the error err (no test gets there)`
- `check.go:166 sourceHash: return nil for the error err (no test gets there)`
- `check.go:194 repo.tests: return nil for the error err (no test gets there)`
- `check.go:299 Tool: return nil for the error err (no test gets there)`
- `check.go:308 Tool: without exe, err = exec.LookPath(filepath.Join(dir, name)) (no test gets there)`
- `check.go:322 repo.coverage: without cmd.Dir, cmd.Env = r.root, append(os.Environ(), "CGO_ENABLED=0")`
- `check.go:358 repo.coverage: without own = all.Files(r.module)`
- `check.go:36 checkAll: return nil for the error err`
- `check.go:370 repo.coverage: without r.results.Coverage = all.Packages(r.module)`
- `check.go:52 repo.measure: return nil for the error err (no test gets there)`
- `check.go:59 repo.measure: return nil for the error err (no test gets there)`
- `check.go:75 repo.commit: return nil for the error err (no test gets there)`
- `check.go:97 repo.goFiles: return nil for the error err (no test gets there)`
- `mutants.go:100 repo.build: return nil for the error err (no test gets there)`
- `mutants.go:125 repo.build: return nil for the error err (no test gets there)`
- `mutants.go:128 repo.build: return nil for the error err (no test gets there)`
- `mutants.go:132 repo.build: return nil for the error err (no test gets there)`
- `mutants.go:175 run: return nil for the error err (no test gets there)`
- `mutants.go:185 run: not (src)`
- `mutants.go:188 run: return nil for the error err (no test gets there)`
- `mutants.go:190 run: without root = filepath.Dir(strings.TrimSpace(mod))`
- `mutants.go:208 run: not (err != nil)`
- `mutants.go:231 sandboxed: not (err == nil) (no test gets there)`
- `mutants.go:232 sandboxed: without f.Close() (no test gets there)`
- `mutants.go:236 sandboxed: not (!errors.Is(err, os.ErrPermission)) (no test gets there)`
- `mutants.go:338 trial.unchanged: without errs[i] = err (no test gets there)`
- `mutants.go:79 prepare: return nil for the error err (no test gets there)`
- `mutants.go:93 repo.build: return nil for the error err (no test gets there)`
- `quality.go:116 update: without fmt.Printf("%-4s %d %-62s %s (target: %s)\n", state, c.Level, c.Nam...`

</details>

<details><summary>internal/secret: 18</summary>

- `clipboard_windows.go:103 ClearCopy: return nil for the error lastErr("EmptyClipboard", err) (no test gets there)`
- `clipboard_windows.go:124 open: return nil for the error lastErr("OpenClipboard", err)`
- `clipboard_windows.go:141 copyUTF16: return nil for the error lastErr("EmptyClipboard", err) (no test gets there)`
- `clipboard_windows.go:162 markSecret: return nil for the error err (no test gets there)`
- `clipboard_windows.go:169 markSecret: return nil for the error err (no test gets there)`
- `clipboard_windows.go:179 setClipboardData: return nil for the error lastErr("GlobalAlloc", err) (no test gets there)`
- `clipboard_windows.go:183 setClipboardData: without procGlobalFree.Call(h) (no test gets there)`
- `clipboard_windows.go:184 setClipboardData: return nil for the error errors.New("GlobalLock failed") (no test gets there)`
- `clipboard_windows.go:187 setClipboardData: without procGlobalUnlock.Call(h)`
- `clipboard_windows.go:189 setClipboardData: without procGlobalFree.Call(h)`
- `clipboard_windows.go:92 ClearCopy: seq == 0 || Sequence() != seq with &&`
- `text_windows.go:109 nonASCII: without runtime.KeepAlive(buf)`
- `text_windows.go:124 Overwrite: without procSendMessageW.Call(uintptr(hwnd), emEmptyUndoBuffer, 0, 0)`
- `text_windows.go:125 Overwrite: without runtime.KeepAlive(filler)`
- `text_windows.go:79 decode: without enc = [4]byte{}`
- `text_windows.go:83 decode: without runtime.KeepAlive(enc)`
- `text_windows.go:86 decode: without out[i] = 0`
- `text_windows.go:88 decode: without runtime.KeepAlive(out)`

</details>

<details><summary>widget: 23</summary>

- `bitmap.go:64 Bitmap.Draw: b.turned[q] == 0 && b.img != nil with ||`
- `button.go:124 paintButton: without win32.SelectFont(hdc, old)`
- `button.go:44 StyleButton: without win32.RedrawNow(h)`
- `editorfind.go:63 TextEditor.Search: without e.view.read()`
- `editorfind.go:70 TextEditor.Search: without e.showCount()`
- `editorview.go:167 editorView.spans: from > at with >=`
- `editorview.go:195 editorView.paint: without v.read()`
- `link.go:213 Panel.Progress: without win32.SetAccessibleName(h, name)`
- `pages.go:137 PageView.scrollTo: r.Width() <= 2*v.gap() || r.Height() <= 0 with &&`
- `pages.go:146 PageView.scrollTo: without win32.SetVScroll(v.hwnd, total, r.Height(), oy)`
- `pages.go:208 PageView.paint: free > 2*v.gap() with >=`
- `panel.go:148 Panel.Clear: without p.children = nil`
- `panel.go:203 Panel.message: c != nil && c.color != 0 with ||`
- `panel.go:253 Panel.notify: not (hdr.Code == win32.NM_RETURN) (no test gets there)`
- `sidebar.go:147 Sidebar.step: i >= 0 with >`
- `syntax.go:249 scanner.closes: x.depth > 0 with >=`
- `tilenav.go:79 tileState.move: to < 0 with <=`
- `tilenav.go:98 dropIndex: y > r.bottom with >=`
- `tiles.go:163 TileView.At: i < to with <=`
- `tiles.go:207 TileView.message: m != nil && m.Message == win32.WM_KEYDOWN with ||`
- `tiles.go:353 TileView.stopDrag: without win32.KillTimer(v.hwnd, tileTimer)`
- `tiles.go:98 TileView.Visible: h <= 0 with <`
- `tiles_paint.go:76 TileView.paintTile: w <= 0 || h <= 0 with &&`

</details>
