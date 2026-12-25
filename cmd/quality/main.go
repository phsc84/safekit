// Command quality measures the quality of the code and the maturity of the
// program, and writes the level it has reached to docs/quality/REPORT.md.
// docs/SPEC-quality.md of the project says what is measured and why.
package main

import (
	"fmt"
	"os"

	"github.com/phsc84/safekit/internal/quality"
)

func main() {
	if err := quality.Run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "quality:", err)
		os.Exit(quality.ExitCode(err))
	}
}
