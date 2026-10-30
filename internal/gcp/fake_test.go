package gcp_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/config"
	"github.com/tspotts/helium-hellbender/internal/engine"
	"github.com/tspotts/helium-hellbender/internal/gcp"
)

// fakeAPI is an in-process fake of the Compute and Resource Manager APIs.
type fakeAPI struct {
	t        *testing.T
	mu       sync.Mutex
	handlers map[string]func(w http.ResponseWriter, r *http.Request)
	requests []*http.Request
	srv      *httptest.Server
}

func newFake(t *testing.T) *fakeAPI {
	f := &fakeAPI{t: t, handlers: map[string]func(http.ResponseWriter, *http.Request){}}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.requests = append(f.requests, r)
		h := f.handlers[r.URL.Path]
		f.mu.Unlock()
		if h == nil {
			http.NotFound(w, r)
			return
		}
		h(w, r)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeAPI) handle(path string, h func(http.ResponseWriter, *http.Request)) {
	f.mu.Lock()
	f.handlers[path] = h
	f.mu.Unlock()
}

// json serves body (a string is sent verbatim) with the given status.
func (f *fakeAPI) json(path string, status int, body any) {
	f.handle(path, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if s, ok := body.(string); ok {
			w.Write([]byte(s))
			return
		}
		json.NewEncoder(w).Encode(body)
	})
}

func (f *fakeAPI) client() *gcp.Client {
	return &gcp.Client{
		HTTP:     f.srv.Client(),
		Endpoint: f.srv.URL,
		Token:    func(context.Context) (string, error) { return "test-token", nil },
		Backoff:  1, // nanosecond; keeps retry tests fast
	}
}

func instancesPath(project string) string {
	return "/compute/v1/projects/" + project + "/aggregated/instances"
}

// UNVERIFIED: guessed shape (an instance as the Compute API returns it)
func instance(name, zone, ip string) map[string]any {
	return map[string]any{
		"name": name, "status": "RUNNING",
		"zone":              "https://www.googleapis.com/compute/v1/projects/p/zones/" + zone,
		"networkInterfaces": []any{map[string]any{"networkIP": ip}},
	}
}

func zoneItems(zone string, insts ...any) map[string]any {
	return map[string]any{"zones/" + zone: map[string]any{"instances": insts}}
}

// exampleEngine is the Template engine for the Example config's gcp entry.
func exampleEngine(t *testing.T) *engine.Engine {
	t.Helper()
	src, ok := config.ExampleSource("gcp")
	if !ok {
		t.Fatal("the Example config has no gcp entry")
	}
	e, err := engine.New(src.TemplateSpec())
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// fetch runs gcp.Fetch with the Example's Templates unless opts has its own.
func fetch(t *testing.T, opts gcp.Options, c *gcp.Client) gcp.Result {
	t.Helper()
	if opts.Engine == nil {
		opts.Engine = exampleEngine(t)
	}
	return gcp.Fetch(context.Background(), "gcp", opts, c)
}
