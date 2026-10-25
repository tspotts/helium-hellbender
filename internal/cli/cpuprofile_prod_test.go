//go:build !hhprofile

package cli

import (
	"io"
	"os"
	"path/filepath"
	"testing"
)

// The shipped binary is built without the hhprofile tag, so a stray
// HH_CPUPROFILE must not make it write a file.
func TestHHCPUProfileIsIgnoredInTheShippedBinary(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cpu.pprof")
	t.Setenv("HH_CPUPROFILE", path)
	startCPUProfile(io.Discard)()
	if _, err := os.Stat(path); err == nil {
		t.Fatalf("production build wrote %s", path)
	}
}
