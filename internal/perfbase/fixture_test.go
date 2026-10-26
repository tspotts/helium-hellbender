package perfbase

import "testing"

// The Baseline is only meaningful if the fixture is the size it claims.
func TestFixtureMergesToOneHostPerName(t *testing.T) {
	hs := MergedHosts(Hosts)
	if len(hs) != Hosts {
		t.Fatalf("merged %d Hosts, want %d", len(hs), Hosts)
	}
	multi := 0
	for _, h := range hs {
		if len(h.Sources) > 1 {
			multi++
		}
	}
	if multi == 0 {
		t.Fatal("no Host is in more than one Source: the merge is not exercised")
	}
}
