//go:build hhprofile

package cli

import (
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestHHCPUProfileWritesAProfileInAProfileBuild(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cpu.pprof")
	t.Setenv("HH_CPUPROFILE", path)
	stop := startCPUProfile(io.Discard)
	stop()
	if fi, err := os.Stat(path); err != nil || fi.Size() == 0 {
		t.Fatalf("profile %s: %v, %v", path, fi, err)
	}
}
