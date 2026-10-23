package e2e

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/tspotts/helium-hellbender/internal/chef/fakechef"
)

// rendezvous holds each fake's first response until the other has received a
// request, and answers 500 if the peer never does: which is what happens when
// Sources are fetched one after another.
func rendezvous(a, b *chefFake) {
	started := map[*chefFake]chan struct{}{a: make(chan struct{}), b: make(chan struct{})}
	hold := func(self, peer *chefFake) {
		self.SetInject(func(n int, r *http.Request) *fakechef.Response {
			if n == 1 {
				close(started[self])
				select {
				case <-started[peer]:
				case <-time.After(5 * time.Second):
					return &fakechef.Response{Status: 500, Body: `{"error":["peer never received a request"]}`}
				}
			}
			return nil
		})
	}
	hold(a, b)
	hold(b, a)
}

func TestSyncFetchesSourcesConcurrently(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a, b := e.newChefFake(nil), e.newChefFake(nil)
	rendezvous(a, b)
	e.writeConfig(chefSourceOn("chef-a", a, "") + "\n" + chefSourceOn("chef-b", b, ""))

	r := e.runC("sync")
	if r.code != 0 {
		t.Fatalf("sync failed, so the Sources were not fetched concurrently: %+v", r)
	}
	lines := strings.Split(strings.TrimSpace(r.stdout), "\n")
	if len(lines) != 2 || !strings.HasPrefix(lines[0], "chef-a: ok") || !strings.HasPrefix(lines[1], "chef-b: ok") {
		t.Errorf("reports must follow config order, got %q", r.stdout)
	}
}
