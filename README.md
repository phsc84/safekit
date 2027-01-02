# safekit

What RestoreSafe, TidySafe, DeskSafe and MountSafe have in common, in one Go module. It is made for these programs; there is no promise that it stays the same for others.

| Program | Does |
|---|---|
| `cmd/ci` | runs the checks of a project the same way on a PC and on a CI runner ([docs/SPEC-ci.md](docs/SPEC-ci.md)); how to read a result and fix a failure: [docs/GUIDE-ci.md](docs/GUIDE-ci.md) |
| `cmd/quality` | measures the quality of a project (its own `docs/SPEC-quality.md`) |
| `cmd/winres` | names the version of a build and writes its Windows resources: icon, manifest, version information ([docs/SPEC-winres.md](docs/SPEC-winres.md)) |
| `cmd/licences` | compares the list of third-party code with what is built, and writes the licence texts for a release ([docs/SPEC-licences.md](docs/SPEC-licences.md)) |

They use the Go standard library only.

| Package | Holds |
|---|---|
| `win32`, `widget` | the window toolkit: Windows functions, controls and theme ([docs/SPEC-toolkit.md](docs/SPEC-toolkit.md)) |
| `guitest` | help for tests of windows |

Not here: code that writes, moves or deletes files of the user. Each program has its own rules for that.

## Use in a project

```powershell
go get -tool github.com/phsc84/safekit/cmd/ci@v1.4.0 github.com/phsc84/safekit/cmd/quality@v1.4.0 github.com/phsc84/safekit/cmd/winres@v1.4.0 github.com/phsc84/safekit/cmd/licences@v1.4.0
go tool ci fast
go tool quality guard
```

The project needs `scripts/ci/ci.json`, `scripts/licences.json` (for a program) and the files in `docs/quality`.

## Change it

1. Branch and pull request into `main`; the checks are `go run ./cmd/ci fast`, on GitHub also `race`. GitHub merges only when `static`, `test` and `race` are green, and refuses to move or delete a `v*` tag. These rules are in `.github/rulesets`; to change one, edit the file and run `scripts\apply-rulesets.ps1`.
2. To try a change in a program before a release, add a workspace in the program's folder, which Git must not get: `go work init . ..\safekit`. Never put a `go.work` in the folder above the repositories, where it counts for all of them.
3. Release: complete the version in [CHANGELOG.md](CHANGELOG.md), write `release-notes/X.Y.Z.md` from it, and raise the version in the command above. After the merge: an annotated tag `vX.Y.Z` on `main`, and `gh release create vX.Y.Z --verify-tag --title "safekit X.Y.Z" --notes-file release-notes/X.Y.Z.md`. A published version can never be changed or used again, because Go's module proxy keeps it; a mistake gets the next number. Then update the programs: `go get -tool ...@vX.Y.Z`.

How good the code has to be, and how that is measured: [docs/SPEC-quality.md](docs/SPEC-quality.md); the current state is in [docs/quality/REPORT.md](docs/quality/REPORT.md). `go run ./cmd/quality check` measures again.

License: [GPL-3.0](LICENSE).
