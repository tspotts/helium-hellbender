package e2e

import "testing"

// twoProjectEnv is gcpCredEnv with two projects on two workers, so 401s can
// arrive concurrently.
func twoProjectEnv(t *testing.T) (*env, *fakeGCP) {
	t.Helper()
	e, f := gcpCredEnv(t)
	e.extraEnv = append(e.extraEnv, "GOOGLE_APPLICATION_CREDENTIALS="+e.writeFile("adc.json", adcAuthorizedUser))
	e.writeConfig(`[[source]]
name = "gcp"
type = "gcp"
projects = ["proj-a", "proj-b"]
workers = 2
` + gcpT())
	f.set("proj-b", 200, gcpItems("", map[string][]string{
		"us-c1-a": {gcpInstance("db-1", "us-c1-a", "10.1.0.1", "dev")},
	}))
	return e, f
}

func TestGCPSyncMintsOnceMoreWhenTheTokenIsRejected(t *testing.T) {
	t.Parallel()
	e, f := twoProjectEnv(t)
	f.tokenQueue = []string{"stale-token", "fresh-token"}
	f.acceptToken = "fresh-token"

	r := e.runC("sync")
	if r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}
	contains(t, r.stdout, "gcp: ok (2 scopes, 2 hosts)")
	if len(f.tokens) != 2 {
		t.Errorf("token requests = %d, want 2 (the first and one re-mint): %+v", len(f.tokens), f.tokens)
	}
}

func TestGCPSyncGivesUpWhenTheFreshTokenIsRejectedToo(t *testing.T) {
	t.Parallel()
	e, f := twoProjectEnv(t)
	f.acceptToken = "a-token-nobody-is-issued"

	r := e.runC("sync")
	if r.code != 5 {
		t.Fatalf("sync exit = %d, want 5: %+v", r.code, r)
	}
	contains(t, r.stdout, "credentials rejected (HTTP 401)")
	contains(t, r.stdout, adcLoginHint)
	if len(f.tokens) != 2 {
		t.Errorf("token requests = %d, want 2 (one re-mint per process, not per request): %+v", len(f.tokens), f.tokens)
	}
}
