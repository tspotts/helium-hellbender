package chef_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/chef"
	"github.com/tspotts/helium-hellbender/internal/chef/fakechef"
	"github.com/tspotts/helium-hellbender/internal/engine"
	"github.com/tspotts/helium-hellbender/internal/model"
)

// The tests in this file replay the recorded partial-search answers in
// e2e/testdata/chef/recorded-partial (see the README there; ticket #239) through
// Fetch: the `fields` map must build the recorded request body, and the
// recorded answer must reach the Templates as the server sent it.

// partial reads a recording: the request body we must send and the answer.
func partial(t *testing.T, name string) (request map[string][]string, answer fakechef.Response) {
	t.Helper()
	dir := filepath.Join(keyDir, "recorded-partial")
	raw, err := os.ReadFile(filepath.Join(dir, name+".request"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &request); err != nil {
		t.Fatalf("%s.request: %v", name, err)
	}
	b, err := os.ReadFile(filepath.Join(dir, name+".http"))
	if err != nil {
		t.Fatal(err)
	}
	head, body, _ := strings.Cut(string(b), "\n\n")
	code, err := strconv.Atoi(strings.TrimPrefix(strings.SplitN(head, "\n", 2)[0], "HTTP "))
	if err != nil {
		t.Fatalf("%s.http: bad status line: %v", name, err)
	}
	return request, fakechef.Response{Status: code, Body: strings.TrimSpace(body)}
}

// replay fetches from a server that answers with the recording, using a
// Source whose Templates are host_name "n" and one row labelled "v" with the
// value Template. It returns the request body sent and the Scope result.
func replay(t *testing.T, name, value string) (sent []byte, r model.ScopeResult) {
	t.Helper()
	fields, answer := partial(t, name)
	e := newFetchEnv(t)
	empty := fakechef.Response{Status: 200, Body: `{"total":0,"start":0,"rows":[]}`}
	e.srv.SetInject(func(n int, _ *http.Request) *fakechef.Response {
		if n == 1 {
			return &answer
		}
		return &empty
	})
	label := "v"
	eng, err := engine.New(engine.Spec{HostName: "n", Rows: []engine.RowSpec{{Label: &label, Value: value}}})
	if err != nil {
		t.Fatal(err)
	}
	r = fetchOne(e, chef.Options{Fields: fields, Engine: eng})
	reqs := e.srv.Requests()
	if len(reqs) == 0 {
		t.Fatal("no request reached the server")
	}
	return reqs[0].Body, r
}

func TestFieldsBuildTheRecordedRequestBody(t *testing.T) {
	for _, name := range []string{
		"two-element-string", "three-element-number", "number", "hash", "hash-nested", "list-nonempty",
		"list-of-hashes", "layer-prefix", "forced-fields", "dotted-attribute-name", "through-string",
		"through-missing", "empty-body-named-null",
	} {
		t.Run(name, func(t *testing.T) {
			want, _ := partial(t, name)
			sent, r := replay(t, name, "{{ .nosuch }}")
			mustOK(t, r)
			var got map[string][]string
			if err := json.Unmarshal(sent, &got); err != nil {
				t.Fatalf("body %s: %v", sent, err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("body = %s, want the recorded request %v", sent, want)
			}
		})
	}
}

func TestRecordedAnswersReachTheTemplatesWhole(t *testing.T) {
	for _, tc := range []struct {
		recording, value string
		want             model.Values // from the first recorded row; nil: no row
	}{
		{"two-element-string", "{{ .zone }}", model.Values{"example-137"}},
		// Numbers keep their written digits, even past int64 and float64 range.
		{"number", "{{ .id }}", model.Values{"999999999999999999"}},
		{"three-element-number", "{{ .project }}", model.Values{"999999999999"}},
		{"hash-nested", "{{ .inst.projectId }} {{ .inst.numericProjectId }}", model.Values{"example-138 999999999999"}},
		{"list-nonempty", "{{ .gce_tags }}", model.Values{"example-133", "example-134", "example-135"}},
		{"list-of-hashes", "{{ range .disks }}{{ .index }}:{{ .nvmeNamespaceIdentifier }}{{ end }}", model.Values{"0:9999999999999999999"}},
		// An empty list, null and the ERROR string are all missing: no row.
		{"list-empty", "{{ .tags }}", nil},
		{"through-list", "{{ .x }}", nil},
		{"through-string", "{{ .x }}", nil},
		{"through-string-deep", "{{ .x }}", nil},
		{"through-number", "{{ .x }}", nil},
		{"empty-body-named-null", "{{ .missing }}", nil},
		// A key that contains a dot is reachable only as one array element.
		{"dotted-attribute-name", "{{ .dotted }}", nil},
		{"dotted-attribute-name", "{{ .sa.email }}", model.Values{"example-5"}},
	} {
		t.Run(tc.recording+" "+tc.value, func(t *testing.T) {
			_, r := replay(t, tc.recording, tc.value)
			mustOK(t, r)
			if len(r.Observations) == 0 {
				t.Fatal("no Observations")
			}
			var got model.Values
			for _, row := range r.Observations[0].Rows {
				if row.Label == "v" {
					got = row.Values
				}
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("row v = %v, want %v", got, tc.want)
			}
		})
	}
}

// The server answers {} with whole nodes, a JSON array body with a 500, and
// invalid JSON with a 400: a failed Scope with the server's message.
func TestRecordedPartialErrorsFailTheScope(t *testing.T) {
	for _, tc := range []struct{ recording, want string }{
		{"body-array", "Chef server error (500): internal service error"},
		{"body-invalid-json", "Chef rejected the query: invalid JSON"},
	} {
		t.Run(tc.recording, func(t *testing.T) {
			e := newFetchEnv(t)
			answer := partialAnswerOnly(t, tc.recording)
			e.srv.SetInject(func(int, *http.Request) *fakechef.Response { return &answer })
			r := fetchOne(e, chef.Options{})
			if r.Status != model.StatusFailed || !strings.HasPrefix(r.Err, tc.want) {
				t.Errorf("status %v, err %q, want %q", r.Status, r.Err, tc.want)
			}
		})
	}
}

// partialAnswerOnly is the answer of a recording whose request is not a JSON
// object, so partial cannot decode it.
func partialAnswerOnly(t *testing.T, name string) fakechef.Response {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(keyDir, "recorded-partial", name+".http"))
	if err != nil {
		t.Fatal(err)
	}
	head, body, _ := strings.Cut(string(b), "\n\n")
	code, err := strconv.Atoi(strings.TrimPrefix(strings.SplitN(head, "\n", 2)[0], "HTTP "))
	if err != nil {
		t.Fatal(err)
	}
	return fakechef.Response{Status: code, Body: strings.TrimSpace(body)}
}
