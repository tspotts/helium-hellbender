//go:build !hhprofile

package cli

import "io"

// startCPUProfile does nothing in the shipped binary: HH_CPUPROFILE cannot
// make it write a file. See cpuprofile_hhprofile.go.
func startCPUProfile(io.Writer) (stop func()) { return func() {} }
