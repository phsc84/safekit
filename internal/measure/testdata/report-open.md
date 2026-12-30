# demo: quality report

Written by `go tool quality` from the files beside it; do not edit it. [SPEC-quality.md](../SPEC-quality.md) says what the measures and levels mean.

**Level 0 (below Clean).** The goal is level 3. Measured 2026-12-24 at `abc1234`.

## Conditions

| Level | Condition | Target | Now | State |
|---|---|---|---|---|
| 1 | Findings of gofmt | 0 | 0 | met |
| 1 | Findings of vet | 0 | 2 | **open** |
| 1 | Findings of staticcheck | 0 | 0 | met |
| 1 | Findings of govulncheck | 0 | 0 | met |
| 1 | Findings of deadcode | 0 | 0 | met |
| 1 | Findings of tests | 0 | 1 | **open** |
| 1 | Checks run before every merge | yes | CI | met |
| 2 | Functions with a complexity over 20 | 0 without a reason | 1, and 1 with a reason | **open** |
| 2 | Functions over 100 lines | 0 without a reason | 2 | **open** |
| 2 | Files over 500 lines | 0 without a reason | 1 | **open** |
| 2 | Test coverage of the program | 75 % | 75.0 %, without mac | **unknown** |
| 2 | Critical packages with 90 % coverage | all | 2 of 5, without mac | **unknown** |
| 3 | Deliberate bugs that the tests of the critical packages notice | 80 % | 80.0 %, 3 packages missing or out of date | **unknown** |
| 3 | Failures with a test, for each operation that changes files | all | 1 of 8 | **open** |
| 3 | Serious defects in the last full review | 0 | 1 (2026-03-01) | **open** |
| 4 | Full reviews in a row without a serious defect | 2 | 0 | **open** |
| 4 | Manual checklist passed | yes | no | **open** |
| 4 | Days of real use without a serious defect | 90 | 17 | **open** |

## Critical packages

Only a package's own tests count. A mutant is a deliberate bug.

| Package | Coverage | Mutants noticed | Tried |
|---|---|---|---|
| `a` | 90.0 % | 80 % | 150 of 300 |
| `b` | 95.0 % | 80 %, out of date | 10 of 10 |
| `d` | not measured | could not be measured: the tests fail without a mutant |  |
| `e` | not measured | no mutants |  |
| `f` | not measured | not measured |  |

## Above a size limit, without a reason

Measured: 2 files, 5 functions.

| Where | Value |
|---|---|
| `b/x.go g` | 21 complexity |
| `b/x.go` | 600 lines in the file |
| `b/x.go h` | 140 lines |
| `b/x.go g` | 130 lines |

Exceptions in `project.json` that are no longer needed:

- `b/x.go i` (lines)
- `b/x.go j` (complexity)

## Failure tests

| Operation | crash | disk full | drive missing | cancel |
|---|---|---|---|---|
| delete | **open**, `a TestCrash` does not exist | n/a: writes nothing | **open**, `a TestCrash` does not exist | **open**, `a TestCrash` does not exist |
| write | **open** | **open** | **open** | **open** |

## Full reviews

| Date | Review | Serious defects | Items |
|---|---|---|---|
| 2026-01-01 | first | 3 | R-1 |
| 2026-02-01 | second | 0 |  |
| 2026-03-01 | third\|again | 1 | R-2 |

## Findings of vet

- `x.go:1: a\|b`
- `x.go:2: c`

## Findings of tests

- `--- FAIL: TestX`

## Mutants no test noticed

After each of these changes all tests of the package still passed. Some change nothing that matters; the others show what a test is missing.

<details><summary>a: 1</summary>

- `x.go:1 f: not ('a')`

</details>

<details><summary>b: 2</summary>

- `y.go:1 g: a`
- `y.go:2 g: b`

</details>
