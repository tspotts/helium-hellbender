package e2e

import "testing"

const unknownKeyInventory = "[web]\nweb1.example.com ansible_user=deploy\n"

func syncedUnknownKeyEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t)
	e.inventoryConfig(e.writeFile("inv/hosts.ini", unknownKeyInventory))
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}
	return e
}

func TestSearchWarnsOfUnknownFilterKeyWithSuggestion(t *testing.T) {
	t.Parallel()
	e := syncedUnknownKeyEnv(t)
	r := e.runC("search", "ansible_usr:deploy")
	if r.code != 3 {
		t.Fatalf("exit = %d, want 3 (no match): %+v", r.code, r)
	}
	contains(t, r.stderr, `hh: unknown filter key "ansible_usr" (did you mean "ansible_user"?)`)
	contains(t, r.stderr, "hh: no match")
}

func TestSearchWarnsOfUnknownFilterKeyWithoutSuggestion(t *testing.T) {
	t.Parallel()
	e := syncedUnknownKeyEnv(t)
	r := e.runC("search", "qqqqqqqq:x")
	if r.code != 3 {
		t.Fatalf("exit = %d: %+v", r.code, r)
	}
	contains(t, r.stderr, "hh: unknown filter key \"qqqqqqqq\"\n")
	notContains(t, r.stderr, "did you mean")
}

func TestSearchDoesNotWarnOfKnownKeysOrFreeTerms(t *testing.T) {
	t.Parallel()
	e := syncedUnknownKeyEnv(t)
	for _, q := range []string{"ansible_user:deploy", "user:deploy", "name:web1", "group:web", "ansible_usr", "ansible_user:"} {
		r := e.runC("search", q)
		notContains(t, r.stderr, "unknown filter key")
	}
	if r := e.runC("search", "ansible_user:deploy"); r.code != 0 {
		t.Fatalf("known key should match: %+v", r)
	}
}

func TestSearchDoesNotWarnOnAnEmptyCache(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.inventoryConfig(e.writeFile("inv/hosts.ini", "# no hosts\n"))
	r := e.runC("search", "ansible_usr:deploy")
	notContains(t, r.stderr, "unknown filter key")
}

// The knife-era Chef keys are gone: no migration message, just the generic
// unknown-key error.
func TestRemovedChefKeysAreUnknownConfigKeys(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"knife", "config", "chef_server_root"} {
		e := newEnv(t)
		e.writeConfig("[[source]]\nname = \"chef\"\ntype = \"chef\"\n" + key + " = \"x\"\n")
		r := e.runC("sync")
		if r.code != 1 {
			t.Errorf("%s: exit = %d, want 1: %+v", key, r.code, r)
			continue
		}
		contains(t, r.stderr, "unknown config keys")
		contains(t, r.stderr, key)
		notContains(t, r.stderr, "knife.rb")
	}
}
