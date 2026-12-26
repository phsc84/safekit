// Command licences handles the licences of the Go modules that are in the
// programs of a project (docs/SPEC-licences.md). The programs are in
// scripts/licences.json:
//
//	go tool licences check                                 # compares THIRD_PARTY_LICENSES with what is built
//	go tool licences write sandbox/licenses/Go-modules.txt # writes the licence texts
package main

import (
	"fmt"
	"os"

	"github.com/phsc84/safekit/internal/licences"
)

func main() {
	if err := licences.Run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "licences:", err)
		os.Exit(1)
	}
}
