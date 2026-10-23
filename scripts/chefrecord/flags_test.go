package main

import (
	"bytes"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/chef/fakechef"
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
	if len(reqs) != 1 || reqs[0].RawQuery != "q=NOT%20fqdn:*&start=0&rows=1000" {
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
	if got := strings.TrimSpace(out.String()); got != "total = 1500 rows = 1500 distinct = 1500 requests = 2" {
		t.Errorf("output = %q", got)
	}
}

// staleIndex models the hypothesis for the short pages a real server sends:
// 2500 index entries of which every tenth is stale and dropped from a page, so
// a request for 1000 rows from start s returns the live entries among s..s+999.
func staleIndex(srv *fakechef.Server) {
	srv.SetInject(func(n int, r *http.Request) *fakechef.Response {
		start, _ := strconv.Atoi(r.URL.Query().Get("start"))
		var rows []string
		for i := start; i < start+1000 && i < 2500; i++ {
			if i%10 != 9 {
				rows = append(rows, fmt.Sprintf(`{"url":"u","data":{"name":"node%04d"}}`, i))
			}
		}
		return &fakechef.Response{Status: 200, Body: fmt.Sprintf(`{"total":2500,"start":%d,"rows":[%s]}`, start, strings.Join(rows, ","))}
	})
}

func starts(srv *fakechef.Server) []string {
	var got []string
	for _, q := range srv.Requests() {
		for _, kv := range strings.Split(q.RawQuery, "&") {
			if v, ok := strings.CutPrefix(kv, "start="); ok {
				got = append(got, v)
			}
		}
	}
	return got
}

func TestCountStepsByPageSizeByDefault(t *testing.T) {
	srv, args := fixture(t)
	staleIndex(srv)
	var out, errb bytes.Buffer
	if code := run(append(args, "-count"), noEnv, &out, &errb); code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, errb.String())
	}
	if got := strings.Join(starts(srv), ","); got != "0,1000,2000" {
		t.Errorf("starts = %s", got)
	}
	if got := strings.TrimSpace(out.String()); got != "total = 2500 rows = 2250 distinct = 2250 requests = 3" {
		t.Errorf("output = %q", got)
	}
}

func TestCountByReceivedStepsByRowsReceived(t *testing.T) {
	srv, args := fixture(t)
	staleIndex(srv)
	var out, errb bytes.Buffer
	if code := run(append(args, "-count", "-by-received"), noEnv, &out, &errb); code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, errb.String())
	}
	if got := strings.Join(starts(srv), ","); !strings.HasPrefix(got, "0,900,1800,") {
		t.Errorf("starts = %s, want 0,900,1800,...", got)
	}
	// Overlapping pages repeat rows; distinct still counts each node once.
	if got := out.String(); !strings.Contains(got, "distinct = 2250") || strings.Contains(got, "rows = 2250 ") {
		t.Errorf("output = %q", got)
	}
}
