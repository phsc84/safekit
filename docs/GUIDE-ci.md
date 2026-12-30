# Guide: CI of RestoreSafe, TidySafe and DeskSafe

| | |
|---|---|
| Status | Living. Taken over from RestoreSafe on 2026-12-26 and made general |
| Covers | Reading a result of CI, running a job on the PC, and fixing a failure, for what the programs have in common |
| Readers | Whoever works on one of the programs. Each has a short `docs/GUIDE-ci.md` with the same sections for what is its own; what the runner must do is in [SPEC-ci.md](SPEC-ci.md) |

## 1. Overview

GitHub Actions runs the checks of `.github/workflows/ci.yml` on a fresh machine ("runner") provided by GitHub. Nothing of it runs on your computer. The runner starts empty every time, which also shows what depends on a developer's machine.

### When it runs

On every push to a branch of the repository, once per commit; for `main` that means after every merge. A pull request shows the result for its newest commit, the run of the push that brought it; opening a pull request runs nothing more. A pull request from a fork runs nothing: its commits come into a branch of the repository first.

Each job runs in parallel with the others, on its own runner. A pull request into `main` can be merged only when every job is green (`.github/rulesets/release-branch.json`).

### Running CI on the PC

Each job is one run of the shared runner, the same on your machine and on GitHub's:

```powershell
go tool ci fast        # static and test, before a push
go tool ci all         # static, test, race and fuzz
go tool ci gui         # the project's own check of the built program
go tool ci test race   # any jobs, in this order
```

In safekit itself it is `go run ./cmd/ci` instead of `go tool ci`.

It ends with a summary (`PASS`, `FAIL` or `SKIP` per job, and the steps that failed) and writes its logs to the folder that `out` in `scripts/ci/ci.json` names, one subfolder per job (`-out` changes that, `-fuzztime` the time per fuzz target). Exit code 0 when every job passed or was skipped, 1 when one failed; "exit status 2" when the runner could not run at all (no `go.mod`, a command not found, an unreadable floors file, a folder `<out>/<job>` with files that are not from the runner). Without a gcc, `race` is skipped on the PC (section 5).

Run `go tool ci fast` before a push when a red run on GitHub would cost you more time than the checks do here. GitHub checks every push anyway.

### Reading a result

- On the pull request: the list of checks at the bottom of the **Conversation** tab, or the **Checks** tab. A red check has **Details**, which opens the log of that job.
- All runs of the repository: the **Actions** tab. Each run belongs to one commit; each job shows every step with its full output.
- Each failure becomes an **annotation**, shown at the top of the run and on the pull request, so the long log is rarely needed. At most ten per job; the tenth says how many more failed.
- Some jobs upload files as **artifacts** (failing inputs, coverage). They are listed at the bottom of the run's summary page.
- In the terminal:

```powershell
gh run list --limit 5                        # the newest runs, with their ids
gh pr checks <PR number>                     # the checks of a pull request
gh run view <run id> --log-failed            # the log of the failed steps only
gh run download <run id> -n <artifact> -D sandbox\ci-<artifact>   # an artifact
```

## 2. Fixing a failure: the routine

The same steps for every job; sections 3 to 7 add what is particular to each.

1. **Find the failing step.** Open the job's log, or `gh run view <run id> --log-failed`. Read the annotation first, if there is one.
2. **Reproduce it on the PC** with `go tool ci <job>`, or with the narrower command in the job's section. A failure you can reproduce is understood once it is fixed; one you can't, isn't.
3. **Fix the cause in the code**, not the check: no skipped test, no lowered floor, no disabled staticcheck check, no longer timeout just to get green. If the check itself is wrong, fix the check, and say why in the commit message.
4. **Run the job's command again**, then push. For a pull request, the fix is a new commit on its branch; otherwise a new branch with its own pull request.
5. **Re-run without a change only for a runner fault** (the runner lost its network, GitHub reports an outage, a download failed): `gh run rerun <run id> --failed`. A test that fails only sometimes is a bug in the code or the test; re-running it until it is green hides it.

A job can turn red without a change of yours: govulncheck learns of new vulnerabilities (section 3), and the fuzzer can find an input that no run found before (section 6). Fix it like any other failure.

## 3. static: format, vet, build, analysis

| Step | Fails when | Narrower, to fix it |
|---|---|---|
| gofmt | a file is not formatted | `gofmt -l .` lists the files; `gofmt -w .` formats them |
| tidy | `go.mod` or `go.sum` is not what `go mod tidy` makes of them | the step prints the difference; `go mod tidy` fixes it, then commit both files |
| vet | vet reports a finding | `go vet ./internal/<package>` |
| build | the code does not build with `CGO_ENABLED=0 -trimpath` | `go build ./...` |
| staticcheck | staticcheck reports a finding | the step prints file and line |
| govulncheck | the code calls a function with a known vulnerability | the step prints the call path |
| deadcode | a function has no caller; with `testOnly` in `ci.json` also when only tests call it | the step prints the functions |
| licences | `THIRD_PARTY_LICENSES` misses a Go module that is built in, or names one that isn't | correct the list; `go tool licences check` compares |
| size | a function or file went above a limit of the project's `docs/SPEC-quality.md` section 3, or one that already was got worse | `go tool quality guard` lists them |

The steps from vet to deadcode run for every system in `targets` of `docs/quality/project.json`. The versions of staticcheck, govulncheck and deadcode are in `tools` there (`go tool` means that `go.mod` pins them); there is nothing to install.

- **staticcheck.** Each finding names its check (e.g. `SA4006`); [staticcheck.dev/docs/checks](https://staticcheck.dev/docs/checks) explains it. Fix the code. The checks that are turned off, and why, are in the project's `staticcheck.conf`, if it has one; turning off another one is a change of the project's rules and needs its reason there. An ignored error that is meant to be ignored gets a `//nolint:errcheck // <why>` comment.
- **govulncheck.** The report names the vulnerability (`GO-2026-…`), the module, the version that fixes it, and the call path to the vulnerable function.
  - In the standard library: update Go to the fixed version (section 8).
  - In a module: `go get <module>@<fixed version>`, then `go mod tidy`.
  - Without a fixed version yet: avoid the vulnerable call if the code can, or wait for the fix; the job stays red until then.
- **deadcode.** Delete the function, or give it its caller: a function and its first caller go in the same commit. A helper that only tests need goes into a `_test.go` file, or into a package for tests that `support` in `project.json` names.

## 4. test: tests and coverage

| Step | Fails when |
|---|---|
| go test | a test fails, or a package does not build |
| floors | a package falls below its coverage floor, or is not measured; only with `floors` in `ci.json` |
| benchmarks | a benchmark fails; only with `benchmarks` in `ci.json` |
| total | never; prints the total coverage |

The console shows what `go test ./...` without `-v` shows. `go test` also runs every input saved under `testdata/fuzz/` (section 6). The coverage is in `test\cover.out` below the output folder.

**A failing test.** The annotation shows the failing test and its lines. Run it alone, with its output:

```powershell
go test -count=1 -v -run '^TestName$' ./internal/<package>
```

`-count=1` stops Go from using a cached result. A test that passes on the PC but fails on GitHub depends on something of your machine: a path, a file that exists only there, the time zone, the speed, a device. The runner has none of that; the test must not need it.

**Coverage floors.** A floor is the minimum coverage of a package, in % of statements, one line per package in the file that `floors` names. Coverage counts only the package's own tests.

- **Below its floor:** a change added code without tests, or removed tests. Add tests for the new code. To see which lines are not covered: `go test -coverprofile=c.out ./internal/<package>`, then `go tool cover -html=c.out`.
- **Not measured:** the package was renamed, moved or deleted. Change its line in the same commit.
- A floor is raised when a package's coverage has risen for good. It is never lowered just to let a change through; a lower floor needs a reason in the plan.

**A failing benchmark** is a broken benchmark, not a slow one: CI runs each once and compares no numbers. Run it alone with `go test -run '^$' -bench '^BenchmarkName$' -benchtime 1x ./internal/<package>`.

**Comparing benchmarks** makes sense only on one machine, before and after a change:

```powershell
go test -count=10 -run '^$' -bench . ./internal/<package> > old.txt
# make the change, then the same command into new.txt
go run golang.org/x/perf/cmd/benchstat@latest old.txt new.txt
```

## 5. race: race detector

`go test -race ./...` with cgo and the runner's gcc, with a timeout of 45 minutes. It fails when a test fails, or when two goroutines access the same data without synchronisation and one of them writes ("data race").

**On the PC** it needs a MinGW-w64 gcc in `PATH` (e.g. from [winlibs.com](https://winlibs.com/)). Without one, the runner skips the job; push and let GitHub run it. There, a missing gcc fails the job. One test with the race detector:

```powershell
$env:CGO_ENABLED = "1"
go test -count=1 -race -run '^TestName$' ./internal/<package>
Remove-Item Env:CGO_ENABLED
```

**Reading a race report.** The annotation shows `WARNING: DATA RACE` with two stack traces: the access that found the race, and the earlier access by another goroutine, each with the line. Below them, where each goroutine was started. The data both access is the bug.

- Fix it by synchronising the access (a `sync.Mutex`, a channel, `sync/atomic`), or by not sharing the data. Not by removing the test, `t.Parallel()`, or the goroutine.
- A race is found only when both accesses happen in a run, so a race can show once and not again. It is still a race; the report has the two lines.
- A test that fails under `-race` but not without it, without a race report, is usually too slow: the race detector makes code several times slower. A test that waits a fixed time should wait for the event instead.

## 6. fuzz: fuzzing

Fuzzing tests a parser with random inputs. Starting from the seed inputs of a target (`func FuzzX(f *testing.F)`), the fuzzer changes bytes, cuts and repeats parts, thousands of times per second, and fails when it finds an input that breaks the target's property: a panic, a hang, or a check of the target (e.g. "decoding what was encoded gives the same").

`go tool ci fuzz` finds every target by itself and fuzzes each for the time in `fuzztime` of `ci.json`; it fails when it finds none, since that means the listing broke. "tried no input" means that the time was over before the fuzzer had started: give it more with `-fuzztime`. A new parser of untrusted bytes gets a target in the same commit.

**On the PC:**

```powershell
go tool ci -fuzztime 10s fuzz                                         # every target, 10 s each
go test -run '^$' -fuzz '^FuzzName$' -fuzztime 5m ./internal/<package>   # one target, longer
```

**When a target fails:**

1. **Find the target and the input.** The log shows `== FuzzName (<package>)` before the target, then the failure, and `Failing input written to testdata/fuzz/FuzzName/<name>`; the summary lists the input too.
2. **Get the input.** It is in the `fuzz-failures` artifact: `gh run download <run id> -n fuzz-failures -D sandbox\fuzz-failures`. Copy the file into the package's `testdata/fuzz/FuzzName/`.
3. **Reproduce it.** `go test -run '^FuzzName/<name>$' ./internal/<package>` runs only that input and fails like CI.
4. **Fix the parser**: it returns an error for the input instead of panicking, hanging, or reading past its data. If the target's property was wrong instead, fix the target.
5. **Check.** The command of step 3 passes; fuzz the target a few minutes longer on the PC, as one bug often hides another.
6. **Commit the fix and the input together.** The input stays in `testdata/fuzz/`, and `go test` runs it from then on as a regression test.

A failure without a saved input (the fuzzer reports that its process hung or ran out of memory) is reproduced by fuzzing that target on the PC until it fails; Go then saves the input.

## 7. gui: the built program

Every step of this job is the project's own; its `docs/GUIDE-ci.md` says what it does and how to find the cause of a failure. What holds for all:

- The job builds the program with its Windows resources and starts it. A missing `rsrc_windows_amd64.syso` (the manifest) means an error instead of the window; the build scripts make it.
- A step that waits too long on the runner but not on the PC has become slower in the code; find out why before raising the timeout.

## 8. Maintenance

- **Actions.** The workflows use GitHub's own actions (`actions/checkout`, `actions/setup-go`, `actions/upload-artifact`) at a major version (`@v7`). Dependabot reports a new one; read its release notes before you merge it.
- **Go version.** CI takes it from `go.mod` (`go-version-file`), the only place to change it: `go mod edit -go=<version>`, then `go get -u ./...`, `go get -u tool` and `go mod tidy`.
- **Names.** The name of a job is its key in `ci.yml` (`static`, `test`, `race`, `fuzz`, `gui`), the same as the argument of `go tool ci` and the same in all programs. A job has no `name:`. A file in `scripts/ci/` that one job reads starts with the name of the job.
- **The runner.** A change is made in safekit and gets a version. The programs take it with `go get github.com/phsc84/safekit@<version>` and `go mod tidy`; its programs `ci`, `quality`, `winres` and `licences` come from the same version.
- **A new job.** Give it a name as above. Add it to the runner, or as a step in `ci.json` to an existing job, to `ci.yml`, to the project's `docs/GUIDE-ci.md`, and its name to the required checks in `.github/rulesets/release-branch.json`. Then run `scripts\apply-rulesets.ps1`. The name there must be the job's key exactly: otherwise GitHub waits for a check that never comes, and nothing can be merged.
