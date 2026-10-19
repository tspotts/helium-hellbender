//go:build !sshftest

package gcp

// testEndpoint is empty in the shipped binary: the Google API hosts cannot be
// redirected from the environment.
func testEndpoint() string { return "" }
