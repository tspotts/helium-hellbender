package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestProbeFlagRunsOnlyThatProbe(t *testing.T) {
	srv, args := fixture(t)
	var out, errb bytes.Buffer
	if code := run(append(args, "-probe", "bad-query"), noEnv, &out, &errb); code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, errb.String())
	}
	reqs := srv.Requests()
	if len(reqs) != 1 || reqs[0].Status != 400 || !strings.Contains(reqs[0].RawQuery, "q=name") {
		t.Fatalf("requests = %+v, want the one bad-query probe", reqs)
	}
	if n := strings.Count(out.String(), "=== probe "); n != 1 {
		t.Errorf("%d probe sections, want 1", n)
	}
}

func TestUnknownProbeIsAUsageError(t *testing.T) {
	_, args := fixture(t)
	var out, errb bytes.Buffer
	if code := run(append(args, "-probe", "nope"), noEnv, &out, &errb); code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
	if !strings.Contains(errb.String(), "first-page") {
		t.Errorf("stderr does not list the probes: %s", errb.String())
	}
}

func TestQueryFlagSendsOneCustomProbe(t *testing.T) {
	srv, args := fixture(t)
	var out, errb bytes.Buffer
	if code := run(append(args, "-query", "NOT fqdn:*"), noEnv, &out, &errb); code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, errb.String())
	}
	reqs := srv.Requests()
	if len(reqs) != 1 || reqs[0].RawQuery != "q=NOT+fqdn%3A%2A&start=0&rows=1000" {
		t.Fatalf("requests = %+v", reqs)
	}
	if !strings.Contains(out.String(), "=== probe custom (q=NOT fqdn:* start=0)") {
		t.Errorf("output: %s", out.String())
	}
}

func TestCountFlagPagesAndReportsTotalAgainstRows(t *testing.T) {
	srv, args := fixture(t)
	var out, errb bytes.Buffer
	if code := run(append(args, "-count"), noEnv, &out, &errb); code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, errb.String())
	}
	reqs := srv.Requests()
	if len(reqs) != 2 || !strings.Contains(reqs[1].RawQuery, "start=1000") {
		t.Fatalf("requests = %+v, want two pages", reqs)
	}
	if got := strings.TrimSpace(out.String()); got != "total = 1500 rows = 1500" {
		t.Errorf("output = %q", got)
	}
}
