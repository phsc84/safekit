//go:build windows

package win32

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"testing"
	"time"
)

// A program that loads the rich edit before anything else of Windows ends without a crash.
func TestRichEditLoadedFirstEndsCleanly(t *testing.T) {
	const child = "SAFEKIT_TEST_RICHEDIT"
	if os.Getenv(child) != "" {
		runtime.LockOSThread()
		if err := LoadRichEdit(); err != nil {
			t.Fatal(err)
		}
		if _, err := CreateWindow(0, MSFTEDIT_CLASS, "", 0, 0, 0, 100, 100, 0, 0); err != nil {
			t.Fatal(err)
		}
		return
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestRichEditLoadedFirstEndsCleanly$")
	cmd.Env = append(os.Environ(), child+"=1")
	cmd.WaitDelay = 5 * time.Second
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%.2000s", err, out)
	}
}
