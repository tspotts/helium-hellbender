package e2e

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

// metaValue reads a row of the Cache's meta table, bypassing the binary.
func metaValue(t *testing.T, db *sql.DB, key string) string {
	t.Helper()
	var v string
	if err := db.QueryRow(`SELECT value FROM meta WHERE key=?`, key).Scan(&v); err != nil {
		t.Fatalf("meta %q: %v", key, err)
	}
	return v
}

// A Sync that fails while applying a Scope result must not record the
// enumeration, or later background Syncs would skip enumeration against a
// project list whose new projects never reached the Cache. The failure is a
// real SQLite trigger, so this test is intentionally coupled to the Cache
// schema (the scopes table and the meta keys); nothing ships in the binary.
func TestFailedScopeApplyLeavesTheGCPStateUnrecorded(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFakeGCP(t)
	e.gcpEnv(f)
	e.writeConfig(folderConfig("", ""))
	f.set("/v3/projects", 200, projectsBody("proj-a"))
	f.okProject("proj-a", "host-a")
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("first sync: %+v", r)
	}

	db, err := sql.Open("sqlite", "file:"+filepath.Join(e.root, "xdg-cache", "hh", "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	// A sentinel makes "unchanged" observable within one millisecond, and
	// stands in for the previous enumeration.
	if _, err := db.Exec(`UPDATE meta SET value=? WHERE key=?`, "old-state", "state:gcp"); err != nil {
		t.Fatal(err)
	}
	// Make the write of the newly discovered project's Scope fail for real.
	if _, err := db.Exec(`CREATE TRIGGER fail_new_scope BEFORE INSERT ON scopes
		WHEN NEW.scope LIKE '%proj-new%'
		BEGIN SELECT RAISE(ABORT, 'injected apply failure'); END`); err != nil {
		t.Fatal(err)
	}
	f.set("/v3/projects", 200, projectsBody("proj-a", "proj-new"))
	f.okProject("proj-new", "host-new")

	r := e.runC("sync")
	if r.code == 0 {
		t.Fatalf("sync succeeded despite the failed apply: %+v", r)
	}
	contains(t, r.stderr, "injected apply failure")
	if got := metaValue(t, db, "state:gcp"); got != "old-state" {
		t.Errorf("GCP state = %q after a failed apply, want it unchanged", got)
	}
}
