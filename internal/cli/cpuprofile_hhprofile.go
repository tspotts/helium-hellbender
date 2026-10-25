//go:build hhprofile

package cli

import (
	"fmt"
	"io"
	"os"
	"runtime/pprof"
)

// startCPUProfile writes a CPU profile of the run to the file HH_CPUPROFILE
// names, until stop is called. It exists only in binaries built with
// -tags hhprofile, so the shipped binary cannot be made to write files from
// the environment.
func startCPUProfile(stderr io.Writer) (stop func()) {
	path := os.Getenv("HH_CPUPROFILE")
	if path == "" {
		return func() {}
	}
	f, err := os.Create(path)
	if err != nil {
		fmt.Fprintf(stderr, "hh: HH_CPUPROFILE: %v\n", err)
		return func() {}
	}
	if err := pprof.StartCPUProfile(f); err != nil {
		fmt.Fprintf(stderr, "hh: HH_CPUPROFILE: %v\n", err)
		f.Close()
		return func() {}
	}
	return func() {
		pprof.StopCPUProfile()
		f.Close()
	}
}
