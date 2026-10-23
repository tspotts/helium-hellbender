package chef_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/chef"
	"github.com/tspotts/helium-hellbender/internal/chef/fakechef"
	"github.com/tspotts/helium-hellbender/internal/model"
)

// The tests in this file replay sanitised recordings of a real Chef Server
// (e2e/testdata/chef/recorded, see the README there) through Fetch.

// recorded reads a recording: a status line ("HTTP 200"), headers, a blank
// line and the body.
func recorded(t *testing.T, name string) fakechef.Response {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(keyDir, "recorded", name+".http"))
	if err != nil {
		t.Fatal(err)
	}
	head, body, ok := strings.Cut(string(b), "\n\n")
	if !ok {
		t.Fatalf("%s: no blank line between headers and body", name)
	}
	code, err := strconv.Atoi(strings.TrimPrefix(strings.SplitN(head, "\n", 2)[0], "HTTP "))
	if err != nil {
		t.Fatalf("%s: bad status line: %v", name, err)
	}
	return fakechef.Response{Status: code, Body: strings.TrimSpace(body)}
}

// serveRecorded answers every request with the named recording, except that
// requests after the first get the empty-result recording.
func serveRecorded(t *testing.T, e fetchEnv, first string) {
	t.Helper()
	a, empty := recorded(t, first), recorded(t, "empty-result")
	e.srv.SetInject(func(n int, _ *http.Request) *fakechef.Response {
		if n == 1 {
			return &a
		}
		return &empty
	})
}

func TestRecordedFirstPageBecomesObservations(t *testing.T) {
	e := newFetchEnv(t)
	serveRecorded(t, e, "first-page")
	r := fetchOne(e, chef.Options{})
	mustOK(t, r)

	if len(r.Observations) != 5 {
		t.Fatalf("observations = %d, want 5", len(r.Observations))
	}
	full, noAddr, bare := r.Observations[0], r.Observations[3], r.Observations[4]
	if full.Name != "node-001.example.internal" || len(full.Addresses) != 1 || full.Addresses[0].Value != "192.0.2.1" ||
		full.Attributes["platform_version"].String() != "22.04" || full.Attributes["policy_name"].String() != "policy-1" {
		t.Errorf("full row = %+v", full)
	}
	// ipaddress and platform_version are null on about a fifth of real nodes.
	if len(noAddr.Addresses) != 0 || noAddr.Attributes["platform_version"].String() != "" {
		t.Errorf("row with null address = %+v", noAddr)
	}
	if len(bare.Addresses) != 0 || bare.Attributes["policy_name"].String() != "" || bare.Attributes["policy_group"].String() != "" {
		t.Errorf("row with every attribute null = %+v", bare)
	}
}

// A real page carried fewer rows than the rows=1000 asked for (703 of 8977
// matches). The next page still starts at the next multiple of 1000, which is
// how knife pages and what the server's start offset is measured in.
func TestRecordedShortPageStillAdvancesByPageSize(t *testing.T) {
	e := newFetchEnv(t)
	serveRecorded(t, e, "first-page")
	mustOK(t, fetchOne(e, chef.Options{}))

	reqs := e.srv.Requests()
	if len(reqs) != 2 || !strings.Contains(reqs[1].RawQuery, "start=1000") {
		t.Fatalf("requests = %+v", reqs)
	}
}

func TestRecordedEmptyResultIsAnEmptyScope(t *testing.T) {
	e := newFetchEnv(t)
	serveRecorded(t, e, "empty-result")
	r := fetchOne(e, chef.Options{})
	mustOK(t, r)
	if len(r.Observations) != 0 {
		t.Errorf("observations = %d, want 0", len(r.Observations))
	}
}

func TestRecordedErrorLines(t *testing.T) {
	for _, tc := range []struct{ name, want string }{
		{"bad-query", "Chef rejected the query: invalid search query: 'name:['"},
		{"percent-query", "Chef rejected the query: invalid search query: 'name:a%b'"},
		{"wrong-org", "organization 'no-such-org' does not exist; check chef_server_url"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newFetchEnv(t)
			serveRecorded(t, e, tc.name)
			r := fetchOne(e, chef.Options{})
			if r.Status == model.StatusOK || r.Err != tc.want {
				t.Errorf("status %v, err %q, want %q", r.Status, r.Err, tc.want)
			}
		})
	}
}
