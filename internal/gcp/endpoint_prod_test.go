//go:build !sshftest

package gcp

import "testing"

// The shipped binary is built without the sshftest tag, so a stray
// SSHF_GCP_ENDPOINT must not redirect it to another host.
func TestNewClientIgnoresEndpointOverrideInProductionBuild(t *testing.T) {
	t.Setenv("SSHF_GCP_ENDPOINT", "http://127.0.0.1:1")
	if got := NewClient().Endpoint; got != "" {
		t.Fatalf("Endpoint = %q, want empty: production build honours SSHF_GCP_ENDPOINT", got)
	}
}
