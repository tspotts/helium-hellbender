package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/chef"
)

// The variants exist to bisect a front end that answers 404 to a request knife
// gets a 200 for: knife sends X-Ops-Server-API-Version 2 and no User-Agent.
func TestAPIVersionAndNoUserAgentFlags(t *testing.T) {
	srv, args := fixture(t)
	var out, errb bytes.Buffer
	if code := run(append(args, "-query", "name:x*", "-api-version", "2", "-no-user-agent"), noEnv, &out, &errb); code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, errb.String())
	}
	reqs := srv.Requests()
	if len(reqs) != 1 || reqs[0].Status != 200 {
		t.Fatalf("requests = %+v", reqs)
	}
	if v := reqs[0].Header.Get("X-Ops-Server-API-Version"); v != "2" {
		t.Errorf("API version = %q, want 2", v)
	}
	if _, ok := reqs[0].Header["User-Agent"]; ok {
		t.Errorf("User-Agent was sent: %q", reqs[0].Header.Get("User-Agent"))
	}
}

func TestDefaultsKeepAPIVersion1AndGoUserAgent(t *testing.T) {
	srv, args := fixture(t)
	var out, errb bytes.Buffer
	if code := run(append(args, "-query", "name:x*"), noEnv, &out, &errb); code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, errb.String())
	}
	reqs := srv.Requests()
	if len(reqs) != 1 || reqs[0].Header.Get("X-Ops-Server-API-Version") != "1" || reqs[0].Header.Get("User-Agent") == "" {
		t.Fatalf("requests = %+v", reqs)
	}
}

func TestBodyAndRowsFlagsReplaceTheSearchBodyAndPageSize(t *testing.T) {
	srv, args := fixture(t)
	var out, errb bytes.Buffer
	body := `{"zone":["gce","instance","zone"]}`
	if code := run(append(args, "-query", "*:*", "-body", body, "-rows", "3"), noEnv, &out, &errb); code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, errb.String())
	}
	reqs := srv.Requests()
	if len(reqs) != 1 || string(reqs[0].Body) != body || !strings.HasSuffix(reqs[0].RawQuery, "rows=3") {
		t.Fatalf("requests = %+v, want body %s and rows=3", reqs, body)
	}
}

func TestBodyDefaultsToSearchBody(t *testing.T) {
	srv, args := fixture(t)
	var out, errb bytes.Buffer
	if code := run(append(args, "-query", "*:*"), noEnv, &out, &errb); code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, errb.String())
	}
	if got := string(srv.Requests()[0].Body); got != chef.SearchBody {
		t.Errorf("body = %s, want chef.SearchBody", got)
	}
}
