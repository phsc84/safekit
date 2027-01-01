# Specification: CI runner

| | |
|---|---|
| Status | Living. Taken over from RestoreSafe on 2026-12-25 (its commit daa80e4) and made general |
| Readers | Whoever changes `cmd/ci`, `internal/ci`, `internal/check` or a project's `ci.json` |

## 1. Purpose

The checks are defined once, in one program that runs a job the same way on a PC and on a CI runner. The workflow file of a project holds only the triggers, the runners, checkout, Go setup and artifact upload. So little depends on GitHub, and a move to Gitea changes no check.

## 2. Constraints

1. **Standard library only.** Other tools are called: `go`, `gofmt`, `gcc` (race), staticcheck, govulncheck and deadcode in the versions of the project's `docs/quality/project.json`, and what the project's own steps name.
2. **No check becomes weaker.** A change that leaves one out says why.
3. **No name of a project in the code.** What differs is in its settings.

`internal/check` holds what can be tested without running a command (events of `go test -json`, floors, fuzz lists, annotations, summary); `internal/ci` runs the commands.

## 3. Settings

From `docs/quality/project.json`: `targets` (the systems the static checks run for), `tools`, `support` (packages for tests), `deadcodeAllowed`. From `scripts/ci/ci.json`, where an unknown field, a field named twice and anything behind the last brace are errors:

| Field | Meaning |
|---|---|
| `out` | folder for logs and artifacts, inside the module root and relative to it; Git must ignore it |
| `fuzztime` | time per fuzz target |
| `floors` | file of the coverage floors; without it, no floors |
| `benchmarks` | runs every benchmark once |
| `testOnly` | functions of the program that only tests call are a failure |
| `steps` | the project's own checks: `job`, `name`, `run` (program and arguments; `{out}` is the folder of the job), `desktop` (it opens windows, so on a PC the runner warns 5 s before to leave mouse and keyboard alone) |

## 4. Command line

`go tool ci [-out DIR] [-fuzztime DURATION] <job or group>...`: jobs `static`, `test`, `race`, `fuzz`, `gui`; groups `fast` (static, test) and `all` (static, test, race, fuzz).

| Requirement | |
|---|---|
| CI-1 | The runner finds the module root (`go env GOMOD`) and runs every command there. |
| CI-2 | Jobs run one after the other in the order given; a job named twice runs once. Every job runs even when an earlier one failed. |
| CI-3 | Within a job, every step runs even when an earlier one failed, unless it needs what that one did not give. |
| CI-4 | The runner sets `CGO_ENABLED` for each command: `1` for race, else `0`. |
| CI-5 | Exit code 0: every job passed or was skipped. 1: a check failed. 2: the runner could not run. |
| CI-6 | At the end, a summary: a line per job with `PASS`, `FAIL` or `SKIP`, the time and the failed steps, then the path of the logs. |
| CI-7 | `gui` is part of no group; it runs only when named. |
| CI-8 | No step changes a tracked file, except that fuzzing writes a failing input into `testdata/fuzz/`. |
| CI-9 | A job starts with an empty folder for its logs, `<out>/<job>`. With `-out`, the runner empties only a folder that it has made itself (it puts `.made-by-ci` into it); if there is another one with files, it changes nothing and ends with 2. |

## 5. Settings file of the floors

One package per line: its path relative to the module and a number; `#` starts a comment line. Any other line is an error.

## 6. Jobs

### 6.1 static

Four checks at a time; each shows its output when it has ended. For every target: `go vet`, `go build -trimpath`, staticcheck, govulncheck, deadcode. Once: `gofmt -l`, `go mod tidy -diff`. Then:

- **deadcode:** a function that is unreachable on every target its file is built for, tests included, is a failure, unless `deadcodeAllowed` matches it. With `testOnly`, so is a function that only tests call, outside `support`.
- **licences:** `licences check` ([SPEC-licences.md](SPEC-licences.md)), in a project with `scripts/licences.json`.
- **size:** `quality guard` (a function or file went above a limit since the last results).

### 6.2 test

`go test -count=1` with coverage; the console shows what `go test ./...` shows without `-v`; before the output of a test that ended the whole program stands its name. Then the floors (a package below its floor, or not measured, fails; one at exactly its floor passes), the benchmarks, and the total, which never fails.

### 6.3 race

`go test -race` with a limit of 45 minutes. Without a gcc in `PATH`, the job is skipped on a PC and fails on a CI runner.

### 6.4 fuzz

The runner lists the targets itself (`go test -list '^Fuzz'`) and fuzzes one after the other. No target found is a failure: the listing broke. So is a target whose time was over before it had tried an input, which `go test` calls a pass. A project without targets leaves the job out of its workflow.

### 6.5 gui

Only the project's own steps. Without any, the job is skipped. Before a step with `desktop`, the runner waits five seconds on a PC.

A step that calls `bash` gets the one of Git for Windows, not the one that starts Linux. Windows PowerShell starts without the `PSModulePath` of the caller, or it would miss its own modules when the runner's shell is PowerShell 7.

## 7. On a CI runner

GitHub and Gitea both set `GITHUB_ACTIONS=true`. Then:

| Requirement | |
|---|---|
| CI-20 | Each step's output is in a `::group::`. |
| CI-21 | Each failure becomes an `::error::` annotation of at most 40 lines. |
| CI-22 | At most 10 annotations per job; the last one says how many more there are. |
| CI-23 | `%`, CR and LF are escaped, in titles also `:` and `,`. |

## 8. Tests

`internal/check` is tested with recorded streams in `testdata/` (`go test ./internal/check -run TestReadTest -update` writes the expected output again), `internal/ci` with small modules it makes itself.
