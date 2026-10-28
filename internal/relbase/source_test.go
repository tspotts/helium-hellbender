package relbase

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tspotts/helium-hellbender/internal/engine"
	"github.com/tspotts/helium-hellbender/internal/model"
)

func testEngine(t *testing.T) *engine.Engine {
	t.Helper()
	e, err := engine.New(engine.Spec{HostName: "{{ .host }}"})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// The production timeout is 30s, too long for an end-to-end test, so the
// timeout alone is covered here with a short value and a Relbase that never
// answers. Everything else about the adapter is tested through the hh binary.
func TestFetchFailsTheScopeWhenRelbaseDoesNotAnswerInTime(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-release }))
	// Close blocks on the hanging handler, so let it go first.
	t.Cleanup(func() { close(release); srv.Close() })

	start := time.Now()
	got := Fetch("relbase", Options{URL: srv.URL + "/mysqld", Timeout: 50 * time.Millisecond}, testEngine(t))
	if took := time.Since(start); took > 5*time.Second {
		t.Fatalf("Fetch took %s, want it to give up at the timeout", took)
	}
	if len(got.Results) != 1 {
		t.Fatalf("results = %+v", got.Results)
	}
	res := got.Results[0]
	if res.Status != model.StatusFailed || len(res.Observations) != 0 {
		t.Errorf("result = %+v, want a failed Scope with no Observations", res)
	}
	if !strings.Contains(res.Err, "Timeout") && !strings.Contains(res.Err, "deadline") {
		t.Errorf("err = %q, want it to say the request timed out", res.Err)
	}
}
