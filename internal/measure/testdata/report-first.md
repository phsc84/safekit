# demo: quality report

Written by `go tool quality` from the files beside it; do not edit it. [SPEC-quality.md](../SPEC-quality.md) says what the measures and levels mean.

**Level 0 (below Clean).** The goal is level 3. Measured  at ``.

## Conditions

| Level | Condition | Target | Now | State |
|---|---|---|---|---|
| 1 | Findings of gofmt | 0 | not measured | **unknown** |
| 1 | Findings of vet | 0 | not measured | **unknown** |
| 1 | Findings of staticcheck | 0 | not measured | **unknown** |
| 1 | Findings of govulncheck | 0 | not measured | **unknown** |
| 1 | Findings of deadcode | 0 | not measured | **unknown** |
| 1 | Findings of tests | 0 | not measured | **unknown** |
| 1 | Checks run before every merge | yes | no | **open** |
| 2 | Functions with a complexity over 20 | 0 without a reason | not measured | **unknown** |
| 2 | Functions over 100 lines | 0 without a reason | not measured | **unknown** |
| 2 | Files over 500 lines | 0 without a reason | not measured | **unknown** |
| 2 | Test coverage of the program | 75 % | not measured | **unknown** |
| 2 | Critical packages with 90 % coverage | all | not measured | **unknown** |
| 3 | Deliberate bugs that the tests of the critical packages notice | 80 % | not measured | **unknown** |
| 3 | Failures with a test, for each operation that changes files | all | no such operation, with a reason | met |
| 3 | Serious defects in the last full review | 0 | no full review yet | **open** |
| 4 | Full reviews in a row without a serious defect | 2 | 0 | **open** |
| 4 | Manual checklist passed | yes | no | **open** |
| 4 | Days of real use without a serious defect | 90 | not in use | **open** |

## Critical packages

Only a package's own tests count. A mutant is a deliberate bug.

| Package | Coverage | Mutants noticed | Tried |
|---|---|---|---|
| `a` | not measured | not measured |  |

## Above a size limit, without a reason

Measured: 0 files, 0 functions.

None.

## Failure tests

No operation changes files of the user: a library

## Full reviews

| Date | Review | Serious defects | Items |
|---|---|---|---|

## Mutants no test noticed

After each of these changes all tests of the package still passed. Some change nothing that matters; the others show what a test is missing.
