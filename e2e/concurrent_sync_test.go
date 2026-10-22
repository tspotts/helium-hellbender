package e2e

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// rendezvousKnife writes a knife that marks itself started, then waits for
// peer's marker before printing an empty result. It exits 1 if peer never
// starts, which is what happens when Sources are fetched one after another.
func (e *env) rendezvousKnife(name, peer string) string {
	e.t.Helper()
	dir := filepath.Join(e.root, "rendezvous")
	os.MkdirAll(dir, 0o755)
	script := fmt.Sprintf(`#!/bin/sh
touch %[1]q
i=0
while [ ! -e %[2]q ] && [ $i -lt 100 ]; do sleep 0.05; i=$((i+1)); done
[ -e %[2]q ] || { echo 'peer knife never started' >&2; exit 1; }
# UNVERIFIED: guessed shape (empty knife result)
echo '{"rows":[]}'
`, filepath.Join(dir, name+".started"), filepath.Join(dir, peer+".started"))
	path := filepath.Join(e.root, name+"-knife")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		e.t.Fatal(err)
	}
	return path
}

func TestSyncFetchesSourcesConcurrently(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a, b := e.rendezvousKnife("a", "b"), e.rendezvousKnife("b", "a")
	e.writeConfig(fmt.Sprintf(`[[source]]
name = "chef-a"
type = "chef_search"
knife = %q

[[source]]
name = "chef-b"
type = "chef_search"
knife = %q
`, a, b))

	r := e.runC("sync")
	if r.code != 0 {
		t.Fatalf("sync failed, so the Sources were not fetched concurrently: %+v", r)
	}
	lines := strings.Split(strings.TrimSpace(r.stdout), "\n")
	if len(lines) != 2 || !strings.HasPrefix(lines[0], "chef-a: ok") || !strings.HasPrefix(lines[1], "chef-b: ok") {
		t.Errorf("reports must follow config order, got %q", r.stdout)
	}
}
