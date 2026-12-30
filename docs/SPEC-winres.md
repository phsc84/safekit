# Specification: version and Windows resources of a build

| | |
|---|---|
| Status | Living. New on 2026-12-26; replaces `goversioninfo` (RestoreSafe) and `go-winres` (DeskSafe, TidySafe) |
| Readers | Whoever changes `cmd/winres`, `internal/winres` or the build of one of the programs |

## 1. Purpose

The programs are built the same way: the version is set in one place, and the exe says the same version in its properties as in its window. The tool uses the Go standard library only, so no program depends on a small third-party tool for it.

## 2. Settings

`winres/winres.json` of a project. Every field is required, any other is an error.

| Field | Meaning |
|---|---|
| `name` | product, description of the program (Task Manager) and name in the manifest |
| `version` | `1.2.3`: raised for a release, nowhere else |
| `company`, `copyright`, `filename` | texts of the properties; `filename` is the name of the exe |
| `icon` | `.ico` file, relative to the settings; all its sizes are taken |

## 3. Command line

| Requirement | |
|---|---|
| WR-1 | `go tool winres version -release` prints the number: `2.4.0`. |
| WR-2 | `go tool winres version` names a development build: `2.4.0+dev.20261226T1010Z.5c924b2`, with the time of the commit in UTC and the commit. The number is that of the last release until the next one raises it. |
| WR-3 | With uncommitted or untracked files, or in a workspace (`go.work`), the version ends in `.modified` and has the time of the build. |
| WR-4 | `go tool winres make -version V -o FILE` writes the object file. `V` must belong to the number in the settings. |
| WR-5 | `FILE` is in the folder of the `main` package and named `rsrc_windows_amd64.syso`; `go build` links it in for that system only. Git ignores it: each build makes it anew. |
| WR-6 | The same input gives the same bytes. |

## 4. Resources

| Resource | ID | Content |
|---|---|---|
| Icon group | 1 | the icon, whose images have the IDs 1 and up |
| Version | 1 | the number as file version; the version of the build as product version |
| Manifest | 1 | the same for all programs: `asInvoker`, Windows 10 and 11, DPI awareness per monitor (v2), Common Controls 6, long paths |

A plain `go build` without the object file gives a program without a manifest, whose window can't use Common Controls 6. Use the build scripts of the project.

## 5. Tests

`internal/winres` builds a small program with the object file and lets Windows read the version, the icon and the manifest from it.
