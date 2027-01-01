# safekit: quality report

Written by `go tool quality` from the files beside it; do not edit it. [SPEC-quality.md](../SPEC-quality.md) says what the measures and levels mean.

**Level 3 (Proven).** The goal is level 3. Measured 2027-01-01 at `3ecbe04`.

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
| 2 | Test coverage of the program | 75 % | 83.3 % | met |
| 2 | Critical packages with 90 % coverage | all | 7 of 7 | met |
| 3 | Deliberate bugs that the tests of the critical packages notice | 80 % | 83.4 % | met |
| 3 | Failures with a test, for each operation that changes files | all | no such operation, with a reason | met |
| 3 | Serious defects in the last full review | 0 | 0 (2026-12-30) | met |
| 4 | Full reviews in a row without a serious defect | 2 | 1 | **open** |
| 4 | Manual checklist passed | yes | no | **open** |
| 4 | Days of real use without a serious defect | 90 | not in use | **open** |

## Critical packages

Only a package's own tests count. A mutant is a deliberate bug.

| Package | Coverage | Mutants noticed | Tried |
|---|---|---|---|
| `internal/check` | 98.5 % | 88 % | 140 of 140 |
| `internal/ci` | 96.6 % | 89 % | 150 of 246 |
| `internal/licences` | 96.5 % | 89 % | 132 of 132 |
| `internal/measure` | 96.8 % | 95 % | 150 of 443 |
| `internal/quality` | 91.8 % | 89 % | 150 of 422 |
| `internal/secret` | 94.7 % | 84 % | 120 of 120 |
| `widget` | 97.8 % | 78 % | 150 of 1939 |

## Above a size limit, without a reason

Measured: 104 files, 797 functions.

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
| 2026-12-30 | fifth full review, all code and documents, with experiments: other programs on the clipboard, all keys in the text editor, tests that end their program, the licences of what the programs build in | 5 | a secret stayed on the clipboard without an error after another program added a format; ci -out deleted folders the runner had not made; licences in subfolders of a module were left out; days of real use were counted for a program not in use; a test in a comment counted as one that exists |
| 2026-12-30 | sixth full review, all code and documents, with experiments: damaged settings files, all ways a test program can fail, objects that Go moves while Windows uses them | 2 | settings files were read only up to the first closing brace, and a field named twice was accepted, so recorded defects or checks could be left out; a task dialog could show or return a wrong button, as its list of buttons moved with the stack |
| 2026-12-30 | seventh full review, all code and documents, with experiments: texts at the limits of the Windows controls, files for other systems, unusual names of files and functions | 4 | a paste that did not fit into the text editor lost its end without a word; files for another system that no coverage profile has were left out of the coverage without a word; a secret with a NUL was shown without its rest; licence files such as MIT-LICENSE.txt, COPYRIGHT or those in a folder LICENSES were left out |
| 2026-12-30 | eighth full review, all code and documents, with experiments: texts of 100,000 characters in all controls, the licences of the four programs before and after the change | 3 | a label, button or quote with 65,536 characters or more was missing or empty without an error; a list showed only 259 characters of a text without a sign; text for the log window ended at a NUL |
| 2026-12-30 | ninth full review, all code and documents, with experiments: a workspace, unusual settings of Git, half characters in the text editor, a busy computer | 4 | Tab in the text editor destroyed selected lines when half of a character stood before them; the licence texts left out the other modules of a workspace; a build with files that the settings of Git hide, or in a workspace that Git ignores, was named as unchanged; a fuzz target that had no time to try an input passed |
| 2026-12-30 | tenth full review, all code and documents, with experiments and pictures: words longer than a line, line ends and tabs in every control, licence files in other encodings, long paths in a task dialog | 4 | a paragraph cut off a word longer than its line, such as a path, without a sign; most controls showed nothing for a line end or a tab, so that two words or lines read as one; the height measured for a paragraph ignored tabs, so that its last lines were not shown; licence files in UTF-16 or that are no text were written unreadable and counted as a licence |
| 2026-12-30 | eleventh full review, all code and documents, with experiments: every control character and separator of Unicode on the screen, pointers as numbers in the code of the four programs | 2 | labels, cells and other texts still showed nothing for the line ends that only Unicode knows, such as U+2028, so that two words or lines read as one; the check of pointer arguments did not see a pointer that a declaration with var or a result keeps as a number |
| 2026-12-30 | twelfth full review, all code and documents, with experiments: random input against simple models for the text editor (45,000 texts with edits, saving and undo), its search, marks and colors, the password conversion and the controls with selection and dragging; the tools on the four programs | 0 |  |

## Mutants no test noticed

After each of these changes all tests of the package still passed. Some change nothing that matters; the others show what a test is missing.

<details><summary>internal/check: 17</summary>

- `annotate.go:51 FirstLines: len(ls) > n with >=`
- `annotate.go:60 LastLines: len(ls) > n with >=`
- `events.go:102 ReadTest: return nil for the error err (no test gets there)`
- `events.go:174 testReader.packageEvent: without t.endLine(e.Package)`
- `events.go:207 testReader.endLine: without t.open[pkg] = false`
- `events.go:228 hasFailedSubtest: f.Package == pkg && strings.HasPrefix(f.Test, test+"/") with ||`
- `events.go:247 withoutFrames: strings.HasPrefix(t, "--- FAIL: ") || strings.HasPrefix(t, "--- PAS... with &&`
- `events.go:85 ReadTest: without sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)`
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

<details><summary>internal/ci: 16</summary>

- `ci.go:38 Main: without fmt.Fprintln(os.Stderr, err)`
- `jobs.go:164 runner.fuzz: without r.fail("fuzz: list", "no fuzz target found")`
- `jobs.go:177 runner.fuzz: without r.setup(err) (no test gets there)`
- `jobs.go:192 runner.fuzz: without r.started(err)`
- `jobs.go:237 runner.ownSteps: s.Desktop && !r.hosted with ||`
- `jobs.go:77 runner.goTest: without r.started(err) (no test gets there)`
- `jobs.go:83 runner.goTest: without io.Copy(io.Discard, pipe)`
- `jobs.go:86 runner.goTest: without r.started(waitErr)`
- `jobs.go:93 runner.goTest: waitErr == nil && len(run.Failures) == 0 with ||`
- `runner.go:106 runner.job: without res.Duration = time.Since(start)`
- `runner.go:136 runner.newJobDir: return nil for the error err (no test gets there)`
- `runner.go:144 runner.newJobDir: return nil for the error err (no test gets there)`
- `runner.go:146 runner.newJobDir: not (err != nil)`
- `runner.go:149 runner.newJobDir: return nil for the error os.WriteFile(filepath.Join(r.jobDir, markFile), nil, 0o600)`
- `runner.go:48 newRunner: modfile == "" || modfile == os.DevNull with &&`
- `runner.go:70 newRunner: without list.Stderr = os.Stderr`

</details>

<details><summary>internal/licences: 14</summary>

- `licences.go:116 load: !ok || goos == "" with &&`
- `licences.go:116 load: !ok || goos == "" || goarch == "" with &&`
- `licences.go:126 goCommand: without c.Stderr = os.Stderr`
- `licences.go:144 modules: return nil for the error err (no test gets there)`
- `licences.go:155 modules: return nil for the error err (no test gets there)`
- `licences.go:158 modules: without slices.SortFunc(mods, func(a, b module) int { return cmp.Compare(a....`
- `licences.go:229 sorted: without slices.Sort(names)`
- `licences.go:261 texts: return nil for the error fmt.Errorf("%s: %w", m.Path, err) (no test gets there)`
- `licences.go:265 texts: i < own with <=`
- `licences.go:300 plain: i+1 < len(data) with <=`
- `licences.go:319 module.below: without slices.Sort(all)`
- `licences.go:341 module.files: return nil for the error err`
- `licences.go:344 module.files: return nil for the error err (no test gets there)`
- `licences.go:98 write: return nil for the error err (no test gets there)`

</details>

<details><summary>internal/measure: 7</summary>

- `cover.go:113 Profile.Same: not (!now[b]) (no test gets there)`
- `cover.go:117 Profile.Same: not (len(blocks) == len(now)) (no test gets there)`
- `mutate.go:289 Instrumenter.DropAt: best < 0 with <=`
- `mutate.go:90 Instrumenter.walk: without in.results = in.results[:len(in.results)-1]`
- `mutate.go:93 Instrumenter.walk: not (x.Tok != token.CONST) (no test gets there)`
- `size.go:162 funcName: without t = x.X (no test gets there)`
- `size.go:63 Size.Add: len(functions) > 0 with >=`

</details>

<details><summary>internal/quality: 17</summary>

- `check.go:159 sourceHash: return nil for the error err (no test gets there)`
- `check.go:169 sourceHash: return nil for the error err (no test gets there)`
- `check.go:195 repo.tests: return nil for the error err (no test gets there)`
- `check.go:377 repo.coverage: return nil for the error err`
- `check.go:61 repo.measure: return nil for the error err (no test gets there)`
- `mutants.go:100 repo.build: return nil for the error err (no test gets there)`
- `mutants.go:132 repo.build: return nil for the error err (no test gets there)`
- `mutants.go:191 run: return nil for the error err (no test gets there)`
- `mutants.go:211 run: not (err != nil)`
- `mutants.go:235 sandboxed: without f.Close() (no test gets there)`
- `mutants.go:240 sandboxed: return nil for the error fmt.Errorf("cannot tell whether this is a sandbox: %w", err) (no test gets there)`
- `mutants.go:273 trial.all: without limit += 3 * test.took`
- `mutants.go:281 trial.all: without errs[i] = fmt.Errorf("%s: %w", mutant.String(), err)`
- `mutants.go:402 trial.once: return nil for the error err (no test gets there)`
- `quality.go:105 update: return nil for the error err (no test gets there)`
- `quality.go:116 update: without fmt.Printf("%-4s %d %-62s %s (target: %s)\n", state, c.Level, c.Nam...`
- `unmeasured.go:32 repo.unmeasured: slices.Contains(measured, file) || slices.Contains(out, file) || me... with &&`

</details>

<details><summary>internal/secret: 19</summary>

- `clipboard_windows.go:129 ClearCopy: seq == 0 || !holds(owner, seq) with &&`
- `clipboard_windows.go:140 ClearCopy: return nil for the error lastErr("EmptyClipboard", err) (no test gets there)`
- `clipboard_windows.go:161 open: return nil for the error lastErr("OpenClipboard", err)`
- `clipboard_windows.go:178 copyUTF16: return nil for the error lastErr("EmptyClipboard", err) (no test gets there)`
- `clipboard_windows.go:202 markSecret: return nil for the error err (no test gets there)`
- `clipboard_windows.go:212 registerFormat: return nil for the error err (no test gets there)`
- `clipboard_windows.go:216 registerFormat: return nil for the error lastErr("RegisterClipboardFormat", err)`
- `clipboard_windows.go:225 setClipboardData: return nil for the error lastErr("GlobalAlloc", err) (no test gets there)`
- `clipboard_windows.go:229 setClipboardData: without procGlobalFree.Call(h) (no test gets there)`
- `clipboard_windows.go:230 setClipboardData: return nil for the error errors.New("GlobalLock failed") (no test gets there)`
- `clipboard_windows.go:233 setClipboardData: without procGlobalUnlock.Call(h)`
- `clipboard_windows.go:235 setClipboardData: without procGlobalFree.Call(h)`
- `text_windows.go:109 nonASCII: without runtime.KeepAlive(buf)`
- `text_windows.go:124 Overwrite: without procSendMessageW.Call(uintptr(hwnd), emEmptyUndoBuffer, 0, 0)`
- `text_windows.go:125 Overwrite: without runtime.KeepAlive(filler)`
- `text_windows.go:79 decode: without enc = [4]byte{}`
- `text_windows.go:83 decode: without runtime.KeepAlive(enc)`
- `text_windows.go:86 decode: without out[i] = 0`
- `text_windows.go:88 decode: without runtime.KeepAlive(out)`

</details>

<details><summary>widget: 33</summary>

- `bitmap.go:101 Fit: r.Width() <= 0 with <`
- `bitmap.go:64 Bitmap.Draw: b.turned[q] == 0 && b.img != nil with ||`
- `editorchange.go:142 wayBack: i > 0 with >=`
- `editorchange.go:142 wayBack: j > 0 with >=`
- `editorfind.go:44 TextEditor.findCommand: not (code == win32.EN_CHANGE)`
- `editorfind.go:70 TextEditor.Search: without e.showCount()`
- `editorview.go:106 editorView.changed: without win32.Invalidate(v.hwnd)`
- `editorview.go:144 editorView.color: seen.from >= v.colored.from with >`
- `editorview.go:170 editorView.spans: v.tokens[t].to > to with >=`
- `editorview.go:184 editorView.spans: not (from > at)`
- `fonts.go:57 NewFonts: without lf.Weight = weightSemibold`
- `link.go:213 Panel.Progress: without win32.SetAccessibleName(h, name)`
- `link.go:58 buttonText: not (win32.SendMessage(h, win32.WM_QUERYUISTATE, 0, 0)&win32.UISF_HIDEAC...)`
- `pages.go:148 PageView.scrollTo: without win32.Invalidate(v.hwnd)`
- `pages.go:305 PageView.key: without v.scrollBy(line, 0)`
- `panel.go:166 Panel.Restyle: without win32.SetFont(c.hwnd, p.theme.Fonts.Get(c.style))`
- `panel.go:194 Panel.backBrush: not (p.brush == 0)`
- `panel.go:248 Panel.message: not (p.brush != 0)`
- `panel.go:349 Panel.scrollBy: without p.ScrollTo(win32.VScrollTrack(p.hwnd)) (no test gets there)`
- `panel.go:365 Panel.Tip: not (text != "")`
- `splitter.go:49 Splitter.message: without win32.SetSizeNSCursor() (no test gets there)`
- `syntax.go:299 scanner.block: end > from with >=`
- `texteditor.go:100 NewTextEditor: e.findCommand(id, code) || code != win32.EN_CHANGE || e.setting || ... with &&`
- `texteditor.go:228 TextEditor.GoTo: without win32.SetFocus(e.field)`
- `tiles.go:155 TileView.reveal: r.Bottom+v.gap() > view with >=`
- `tiles.go:207 TileView.message: m != nil && m.Message == win32.WM_KEYDOWN with ||`
- `tiles.go:224 TileView.message: without s.sel = map[int]bool{}`
- `tiles.go:348 TileView.aim: without win32.Invalidate(v.hwnd)`
- `tiles_paint.go:20 TileView.paint: v.drag && v.target >= 0 with ||`
- `trail.go:181 ProgressBar.Set: without win32.SendMessage(p.hwnd, win32.PBM_SETMARQUEE, 1, 30)`
- `wheel.go:32 wheel.turn: without per = max(len(lines)-1, 1) (no test gets there)`
- `window.go:126 wndProc: without delete(controls, hwnd)`
- `window.go:97 create: without creating = c`

</details>
