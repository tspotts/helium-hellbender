//go:build hhtest

package gcp

import (
	"os"
	"strings"
)

// testEndpoint lets the end-to-end tests point the built binary at an
// in-process fake. It exists only in binaries built with -tags hhtest.
func testEndpoint() string {
	return strings.TrimRight(os.Getenv("HH_GCP_ENDPOINT"), "/")
}
