# demo: quality report

Written by `go tool quality` from the files beside it; do not edit it. [SPEC-quality.md](../SPEC-quality.md) says what the measures and levels mean.

**Level 4 (Mature).** The goal is level 3. Measured 2026-12-24 at `abc1234`.

## Conditions

| Level | Condition | Target | Now | State |
|---|---|---|---|---|
| 1 | Findings of gofmt | 0 | 0 | met |
| 1 | Findings of vet | 0 | 0 | met |
| 1 | Findings of staticcheck | 0 | 0 | met |
| 1 | Findings of govulncheck | 0 | 0 | met |
| 1 | Findings of deadcode | 0 | 0 | met |
| 1 | Findings of tests | 0 | 0 | met |
| 1 | Checks run before every merge | yes | CI | met |
| 2 | Functions with a complexity over 20 | 0 without a reason | 0, and 1 with a reason | met |
| 2 | Functions over 100 lines | 0 without a reason | 0 | met |
| 2 | Files over 500 lines | 0 without a reason | 0 | met |
| 2 | Test coverage of the program | 75 % | 75.0 % | met |
| 2 | Critical packages with 90 % coverage | all | 2 of 2 | met |
| 3 | Deliberate bugs that the tests of the critical packages notice | 80 % | 80.0 % | met |
| 3 | Failures with a test, for each operation that changes files | all | 4 of 4 | met |
| 3 | Serious defects in the last full review | 0 | 0 (2026-03-01) | met |
| 4 | Full reviews in a row without a serious defect | 2 | 2 | met |
| 4 | Manual checklist passed | yes | 2026-04-01 | met |
| 4 | Days of real use without a serious defect | 90 | 90 | met |

## Critical packages

Only a package's own tests count. A mutant is a deliberate bug.

| Package | Coverage | Mutants noticed | Tried |
|---|---|---|---|
| `a` | 90.0 % | 80 % | 150 of 300 |
| `b` | 95.0 % | 80 % | 10 of 10 |

## Above a size limit, without a reason

Measured: 2 files, 5 functions.

None.

## Failure tests

| Operation | crash | disk full | drive missing | cancel |
|---|---|---|---|---|
| delete | `a TestCrash` | n/a: writes nothing | `a TestCrash` | `a TestCrash` |

## Full reviews

| Date | Review | Serious defects | Items |
|---|---|---|---|
| 2026-01-01 | first | 3 | R-1 |
| 2026-02-01 | second | 0 |  |
| 2026-03-01 | third | 0 |  |

## Mutants no test noticed

After each of these changes all tests of the package still passed. Some change nothing that matters; the others show what a test is missing.

<details><summary>a: 1</summary>

- `x.go:1 f: not ('a')`

</details>
