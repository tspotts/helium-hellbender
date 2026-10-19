//go:build sshftest

package gcp

import (
	"os"
	"strings"
)

// testEndpoint lets the end-to-end tests point the built binary at an
// in-process fake. It exists only in binaries built with -tags sshftest.
func testEndpoint() string {
	return strings.TrimRight(os.Getenv("SSHF_GCP_ENDPOINT"), "/")
}
