// Command ci runs the checks of a project the same way on a developer's
// machine and on a CI runner (docs/SPEC-ci.md):
//
//	go tool ci fast        # static and test, before a push
//	go tool ci all         # what CI runs, except what needs the desktop
//	go tool ci gui         # the project's own checks of its window
//
// What differs between the projects is in scripts/ci/ci.json.
package main

import (
	"os"

	"github.com/phsc84/safekit/internal/ci"
)

func main() { os.Exit(ci.Main(os.Args[1:])) }
