# Specification: licences of the Go modules

| | |
|---|---|
| Status | Living. New on 2026-12-26; replaces the copies of `tools/licences` in RestoreSafe, TidySafe and DeskSafe |
| Readers | Whoever changes `cmd/licences`, `internal/licences` or the build of one of the programs |

## 1. Purpose

BSD, MIT and Apache licences ask for their texts in binary distributions. The tool collects them for a release, and it makes sure that the project's own list, `THIRD_PARTY_LICENSES`, names what is really built in. It uses the Go standard library only.

## 2. Settings

`scripts/licences.json` of a project: `programs`, a list of the programs of a release. Any other field is an error, as is one named twice.

| Field | Meaning |
|---|---|
| `system` | the system the program is built for, such as `windows/amd64` |
| `package` | its `main` package, such as `./cmd/program` |

## 3. Command line

The tool runs in the root of the project.

| Requirement | |
|---|---|
| LI-1 | `go tool licences check` fails when a module that is in one of the programs isn't in `THIRD_PARTY_LICENSES`, or when one is listed that is in none. It names each. The job `static` runs this check ([SPEC-ci.md](SPEC-ci.md) 6.1). |
| LI-2 | A line of a module begins with the path of the module as in `go.mod` (`golang.org/x/sys`), without spaces before it, followed by its licence. Everything else in the list is text. |
| LI-3 | `go tool licences write FILE` writes the licence and notice files of Go itself and of every module in the programs. That includes the files in subfolders on the way to a package that is built in, or to a file embedded in one: code taken over from someone else has its licence there. A file counts by its name, which contains `LICENSE`, `LICENCE`, `COPYING`, `NOTICE` or `COPYRIGHT` (`MIT-LICENSE.txt`), and so do all texts in a folder such as `LICENSES`. All of it is written as UTF-8, also a file in UTF-16 or Latin-1; one that is no text, such as a PDF, is only named. The texts come from the module cache, so they are those of the versions built. A module of a workspace (`go.work`) counts like any other; only the project's own does not. |
| LI-4 | A module without a licence file is an error; a notice, a copyright or the licences of others (`THIRD_PARTY_LICENSES`) alone, an empty file, a source file such as `license.go`, or a file that is no text is not enough (it is written or named all the same, if there is a licence too). |
| LI-5 | Tools for development and modules only tests use are not in a program, so they don't count. |

Code of others that is not a Go module (WebAssembly modules, word lists) is the project's own matter: it is in the text of its list, and its build script adds the licence.
