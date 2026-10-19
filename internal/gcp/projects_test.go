package gcp_test

import (
	"context"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tspotts/helium-hellbender/internal/gcp"
	"github.com/tspotts/helium-hellbender/internal/model"
)

func scopeNames(res gcp.Result) string {
	var n []string
	for _, s := range res.Scopes {
		n = append(n, s.Scope)
	}
	return strings.Join(n, ",")
}

func emptyProjects(f *fakeAPI, names ...string) {
	for _, n := range names {
		f.json(instancesPath(n), 200, map[string]any{"items": map[string]any{}})
	}
}

func TestIncludeExcludeGlobsFilterProjectIDs(t *testing.T) {
	f := newFake(t)
	emptyProjects(f, "prod-web", "prod-db", "prod-scratch", "lab-1")
	res := gcp.Fetch(context.Background(), "gcp", gcp.Options{
		Projects: []string{"prod-web", "prod-db", "prod-scratch", "lab-1"},
		Include:  []string{"prod-*"}, Exclude: []string{"*-scratch"},
	}, f.client())
	if got := scopeNames(res); got != "prod-db,prod-web" {
		t.Errorf("scopes = %s", got)
	}
}

func TestFolderEnumerationRecursesAndMergesWithExplicitProjects(t *testing.T) {
	f := newFake(t)
	f.handle("/v3/projects", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("parent") {
		case "folders/100":
			if r.URL.Query().Get("pageToken") == "" {
				w.Write([]byte(`{"projects":[{"projectId":"in-folder-1","state":"ACTIVE"}],"nextPageToken":"p2"}`))
				return
			}
			w.Write([]byte(`{"projects":[{"projectId":"in-folder-2","state":"ACTIVE"},{"projectId":"gone","state":"DELETE_REQUESTED"}]}`))
		case "folders/101":
			w.Write([]byte(`{"projects":[{"projectId":"in-subfolder","state":"ACTIVE"},{"projectId":"explicit","state":"ACTIVE"}]}`))
		case "organizations/9":
			w.Write([]byte(`{"projects":[{"projectId":"in-org","state":"ACTIVE"}]}`))
		default:
			t.Errorf("unexpected parent %q", r.URL.Query().Get("parent"))
		}
	})
	f.handle("/v3/folders", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("parent") {
		case "folders/100":
			w.Write([]byte(`{"folders":[{"name":"folders/101"}]}`))
		default:
			w.Write([]byte(`{}`))
		}
	})
	emptyProjects(f, "in-folder-1", "in-folder-2", "in-subfolder", "explicit", "in-org")

	res := gcp.Fetch(context.Background(), "gcp", gcp.Options{
		Projects: []string{"explicit"}, Folders: []string{"100"}, Organizations: []string{"9"},
	}, f.client())

	want := "explicit,in-folder-1,in-folder-2,in-org,in-subfolder"
	if got := scopeNames(res); got != want {
		t.Errorf("scopes = %s, want %s", got, want)
	}
	if !res.Authoritative {
		t.Error("enumeration succeeded; result must be authoritative")
	}
}

func TestNoEnumerationCallsWithoutFoldersOrOrganizations(t *testing.T) {
	f := newFake(t)
	emptyProjects(f, "p")
	gcp.Fetch(context.Background(), "gcp", gcp.Options{Projects: []string{"p"}}, f.client())
	for _, r := range f.requests {
		if strings.HasPrefix(r.URL.Path, "/v3/") {
			t.Errorf("unexpected enumeration request %s", r.URL)
		}
	}
}

func TestEnumerationFailureIsReportedAndMarksResultNotAuthoritative(t *testing.T) {
	f := newFake(t)
	f.json("/v3/projects", 403, forbiddenBody)
	f.json("/v3/folders", 403, forbiddenBody)
	emptyProjects(f, "explicit")

	res := gcp.Fetch(context.Background(), "gcp", gcp.Options{
		Projects: []string{"explicit"}, Folders: []string{"100"},
	}, f.client())

	if res.Authoritative {
		t.Error("want not Authoritative so the caller does not prune projects it could not enumerate")
	}
	var failed, ok bool
	for _, s := range res.Scopes {
		if s.Scope == "folders/100" && s.Status == model.StatusFailed && strings.Contains(s.Err, "no access") {
			failed = true
		}
		if s.Scope == "explicit" && s.Status == model.StatusOK {
			ok = true
		}
	}
	if !failed || !ok {
		t.Errorf("scopes = %+v", res.Scopes)
	}
}

func TestWorkerPoolBoundsConcurrency(t *testing.T) {
	f := newFake(t)
	var inflight, peak atomic.Int32
	names := []string{"a", "b", "c", "d", "e", "f"}
	for _, n := range names {
		f.handle(instancesPath(n), func(w http.ResponseWriter, r *http.Request) {
			cur := inflight.Add(1)
			for {
				p := peak.Load()
				if cur <= p || peak.CompareAndSwap(p, cur) {
					break
				}
			}
			time.Sleep(30 * time.Millisecond)
			inflight.Add(-1)
			w.Write([]byte(`{}`))
		})
	}
	res := gcp.Fetch(context.Background(), "gcp", gcp.Options{Projects: names, Workers: 2}, f.client())
	if got := scopeNames(res); got != "a,b,c,d,e,f" {
		t.Errorf("scopes = %s", got)
	}
	if p := peak.Load(); p != 2 {
		t.Errorf("peak concurrency = %d, want 2", p)
	}
}
