package gcp_test

import (
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/gcp"
	"github.com/tspotts/helium-hellbender/internal/model"
)

// UNVERIFIED: guessed shape (the three error bodies below)
const disabledAPIBody = `{"error":{"code":403,"message":"Compute Engine API has not been used in project 123 before or it is disabled. Enable it by visiting https://console.developers.google.com/apis/api/compute.googleapis.com/overview?project=123",
"errors":[{"message":"Compute Engine API has not been used in project 123 before or it is disabled.","domain":"usageLimits","reason":"accessNotConfigured","extendedHelp":"https://console.developers.google.com"}],
"status":"PERMISSION_DENIED",
"details":[{"@type":"type.googleapis.com/google.rpc.ErrorInfo","reason":"SERVICE_DISABLED","domain":"googleapis.com"}]}}`

const forbiddenBody = `{"error":{"code":403,"message":"Required 'compute.instances.list' permission for 'projects/proj-a'",
"errors":[{"message":"Required 'compute.instances.list' permission","domain":"global","reason":"forbidden"}],"status":"PERMISSION_DENIED"}}`

const rateLimitBody = `{"error":{"code":403,"message":"Quota exceeded for quota metric 'Read requests' and limit 'Read requests per minute'",
"errors":[{"message":"Quota exceeded","domain":"usageLimits","reason":"rateLimitExceeded"}],"status":"PERMISSION_DENIED"}}`

func fetchOne(t *testing.T, f *fakeAPI) model.ScopeResult {
	t.Helper()
	res := fetch(t, gcp.Options{Projects: []string{"proj-a"}}, f.client())
	return res.Scopes[0]
}

func TestDisabledAPI403FailsProjectWithEnableHint(t *testing.T) {
	f := newFake(t)
	f.json(instancesPath("proj-a"), 403, disabledAPIBody)
	sc := fetchOne(t, f)
	if sc.Status != model.StatusFailed || !strings.Contains(sc.Err, "Compute Engine API is disabled") {
		t.Errorf("%+v", sc)
	}
}

func TestPlain403IsNoAccess(t *testing.T) {
	f := newFake(t)
	f.json(instancesPath("proj-a"), 403, forbiddenBody)
	sc := fetchOne(t, f)
	if sc.Status != model.StatusFailed || !strings.Contains(sc.Err, "no access") || !strings.Contains(sc.Err, "compute.instances.list") {
		t.Errorf("%+v", sc)
	}
}

func TestRateLimit403IsRetriedNotReportedAsNoAccess(t *testing.T) {
	f := newFake(t)
	var calls atomic.Int32
	f.handle(instancesPath("proj-a"), func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) < 3 {
			w.WriteHeader(403)
			w.Write([]byte(rateLimitBody))
			return
		}
		w.Write([]byte(`{"items":{"zones/z1":{"instances":[{"name":"ok","status":"RUNNING"}]}}}`))
	})
	sc := fetchOne(t, f)
	if sc.Status != model.StatusOK || len(sc.Observations) != 1 || calls.Load() != 3 {
		t.Errorf("calls=%d %+v", calls.Load(), sc)
	}
}

func TestPersistentRateLimitFailsAsRateLimitedNotNoAccess(t *testing.T) {
	f := newFake(t)
	f.json(instancesPath("proj-a"), 403, rateLimitBody)
	sc := fetchOne(t, f)
	if sc.Status != model.StatusFailed || !strings.Contains(sc.Err, "rate limited") || strings.Contains(sc.Err, "no access") {
		t.Errorf("%+v", sc)
	}
}

func TestOtherStatusesFailWithMessage(t *testing.T) {
	f := newFake(t)
	// UNVERIFIED: guessed shape (404 body)
	f.json(instancesPath("proj-a"), 404, `{"error":{"code":404,"message":"The resource 'projects/proj-a' was not found"}}`)
	sc := fetchOne(t, f)
	if sc.Status != model.StatusFailed || !strings.Contains(sc.Err, "404") || !strings.Contains(sc.Err, "was not found") {
		t.Errorf("%+v", sc)
	}
}

func TestOneProjectFailingDoesNotAffectAnother(t *testing.T) {
	f := newFake(t)
	f.json(instancesPath("bad"), 403, forbiddenBody)
	f.json(instancesPath("good"), 200, map[string]any{"items": zoneItems("z1", instance("h", "z1", "10.0.0.1"))})
	res := fetch(t, gcp.Options{Projects: []string{"bad", "good"}}, f.client())
	if res.Scopes[0].Scope != "bad" || res.Scopes[0].Status != model.StatusFailed ||
		res.Scopes[1].Scope != "good" || res.Scopes[1].Status != model.StatusOK {
		t.Errorf("%+v", res.Scopes)
	}
}
