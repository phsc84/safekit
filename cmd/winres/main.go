// Command winres gives a build its version and its Windows resources: icon,
// manifest and version information (docs/SPEC-winres.md). Both come from
// winres/winres.json of the project:
//
//	go tool winres version            # 2.4.0+dev.20261226T1010Z.5c924b2
//	go tool winres version -release   # 2.4.0
//	go tool winres make -version 2.4.0 -o cmd/program/rsrc_windows_amd64.syso
package main

import (
	"fmt"
	"os"

	"github.com/phsc84/safekit/internal/winres"
)

func main() {
	if err := winres.Run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "winres:", err)
		os.Exit(1)
	}
}
