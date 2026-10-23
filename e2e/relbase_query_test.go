package e2e

import (
	"os"
	"strings"
	"testing"
	"time"
)

// A relbase Source is narrowed in one of two places: a query key, written as
// a plain query string the way a browser shows it, or a url that already
// carries its own query string (a pasted browser URL). Either way Relbase
// receives exactly that raw query: the test asserts what we send, not only
// what we parse.
func TestRelbaseQueryIsSentAsTheRawQueryString(t *testing.T) {
	t.Parallel()
	const raw = "db_class=etsy_certs&side=A"
	cases := []struct{ name, pathAndQuery, extra string }{
		{"query key", "/mysqld", "query = \"" + raw + "\"\n"},
		// A TOML multi-line string leaves a leading space and a trailing
		// newline; they are trimmed, as Chef's query is.
		{"query with surrounding whitespace", "/mysqld", "query = \"\"\"\n  " + raw + "\n\"\"\"\n"},
		{"url with its own query string", "/mysqld?" + raw, ""},
	}
	for _, c := range cases {
		e := newEnv(t)
		f := newFakeRelbase(t, relbaseFixture)
		e.relbaseConfig(f.url(c.pathAndQuery), c.extra)

		r := e.runC("sync")
		if r.code != 0 {
			t.Errorf("%s: sync: %+v", c.name, r)
			continue
		}
		contains(t, r.stdout, "relbase: ok (1 scopes, 5 hosts)")
		want := relbaseRequest{Method: "GET", Path: "/mysqld", RawQuery: raw}
		if got := f.requests(); len(got) != 1 || got[0] != want {
			t.Errorf("%s: requests = %+v, want exactly %+v", c.name, got, want)
		}
	}
}

// Editing what is fetched makes the Scope Stale until the next Sync applies
// it, the way editing exclude_hosts or a Chef query does: first the query,
// then the url. The fake answers every path, so a url edit is one Sync can
// still satisfy, and the request after each re-Sync is the edited one.
func TestEditingRelbaseQueryOrURLMakesTheScopeStaleUntilNextSync(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFakeRelbase(t, relbaseFixture)
	e.relbaseConfig(f.url("/mysqld"), "query = \"side=A\"\n")
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}
	if _, stale, _ := e.relbaseScope(); stale {
		t.Fatal("Scope is Stale right after Sync")
	}

	edits := []struct{ name, pathAndQuery, extra, wantPath, wantQuery string }{
		{"query", "/mysqld", "query = \"side=B\"\n", "/mysqld", "side=B"},
		{"url", "/api/mysqld", "query = \"side=B\"\n", "/api/mysqld", "side=B"},
	}
	for _, ed := range edits {
		e.relbaseConfig(f.url(ed.pathAndQuery), ed.extra)
		if _, stale, _ := e.relbaseScope(); !stale {
			t.Errorf("Scope is not Stale after editing %s", ed.name)
		}
		contains(t, e.runC("search", "devdbcerts001b").stdout, "relbase (stale)")

		if r := e.runC("sync"); r.code != 0 {
			t.Fatalf("sync after editing %s: %+v", ed.name, r)
		}
		if _, stale, _ := e.relbaseScope(); stale {
			t.Errorf("Scope is still Stale after re-Sync with the edited %s", ed.name)
		}
		notContains(t, e.runC("search", "devdbcerts001b").stdout, "(stale)")
		got := f.requests()
		want := relbaseRequest{Method: "GET", Path: ed.wantPath, RawQuery: ed.wantQuery}
		if last := got[len(got)-1]; last != want {
			t.Errorf("re-Sync after editing %s sent %+v, want %+v", ed.name, last, want)
		}
	}
}

// Narrowing has one place: a query next to a url that already carries its
// own query string is a config error, so nothing is merged silently. query
// belongs to chef and relbase Sources and is rejected on inventory and gcp
// with the other foreign keys.
func TestRelbaseQueryIsValidatedAtConfigLoad(t *testing.T) {
	t.Parallel()
	cases := []struct{ name, config, want string }{
		{"query with a url that has its own query string",
			relbaseSource("https://relbase.example/mysqld?side=A") + "query = \"db_class=etsy_certs\"\n",
			`source "relbase": url "https://relbase.example/mysqld?side=A" already has a query string; set query or put it in url, not both`},
		{"query on inventory", "[[source]]\nname = \"inv\"\ntype = \"inventory\"\npaths = [\"x\"]\nquery = \"side=A\"\n", `query not valid for type "inventory"`},
		{"query on gcp", "[[source]]\nname = \"g\"\ntype = \"gcp\"\nprojects = [\"p\"]\nquery = \"side=A\"\n", `query not valid for type "gcp"`},
	}
	for _, c := range cases {
		e := newEnv(t)
		e.writeConfig(c.config)
		r := e.runC("sync")
		if r.code != 1 {
			t.Errorf("%s: exit = %d, want 1 (config error): %+v", c.name, r.code, r)
			continue
		}
		if !strings.Contains(r.stderr, c.want) {
			t.Errorf("%s: stderr = %q, want it to contain %q", c.name, r.stderr, c.want)
		}
	}

	// query on a chef Source still works, and still reaches knife.
	e := newEnv(t)
	argv := e.fakeKnife(chefFixture, 0)
	e.chefConfig("query = \"role:web\"\n")
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("chef with query: %+v", r)
	}
	b, _ := os.ReadFile(argv)
	if lines := strings.Split(string(b), "\n"); len(lines) < 3 || strings.Join(lines[:3], "|") != "search|node|role:web" {
		t.Errorf("knife argv = %q", lines)
	}
}

// stale_after on a relbase Source works as on every other type: the
// per-Source override, not the global threshold, decides when its Scope is
// Stale, and so when a background Sync fetches it again.
//
// The override is 3s, not 1s, because the Cache records a Scope's last
// successful Sync as whole seconds, truncated: a Scope reads up to a second
// older than it is, so with 1s a Sync that landed late in a wall-clock
// second made the Scope Stale a few milliseconds later (#187). The fresh
// assertions below take well under a second even on a loaded machine, so 3s
// leaves room for the truncation and the load together; the sleep then
// outlasts the override on its own, since truncation only ever makes the
// Scope older.
func TestRelbaseStaleAfterOverrideIsHonoured(t *testing.T) {
	t.Parallel()
	const override = 3 * time.Second
	e := newEnv(t)
	f := newFakeRelbase(t, relbaseFixture)
	e.writeConfig("[settings]\nstale_after = \"1h\"\n" + relbaseSource(f.url("/mysqld")) + "stale_after = \"" + override.String() + "\"\n")
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}
	if _, stale, _ := e.relbaseScope(); stale {
		t.Fatal("Scope is Stale right after Sync")
	}
	// Fresh: a background Sync leaves Relbase alone.
	e.runC("sync", "--background")
	if n := len(f.requests()); n != 1 {
		t.Errorf("background Sync of a fresh Scope: %d requests so far, want 1", n)
	}

	time.Sleep(override + 200*time.Millisecond)
	if _, stale, _ := e.relbaseScope(); !stale {
		t.Error("Scope is not Stale once older than its stale_after")
	}
	contains(t, e.runC("search", "devdbcerts001b").stdout, "relbase (stale)")
	if r := e.runC("sync", "--background"); r.code != 0 {
		t.Fatalf("background sync: %+v", r)
	}
	if n := len(f.requests()); n != 2 {
		t.Errorf("background Sync of a Stale Scope: %d requests so far, want 2", n)
	}
	if _, stale, _ := e.relbaseScope(); stale {
		t.Error("Scope is still Stale after the background Sync")
	}
}
