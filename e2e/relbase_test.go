package e2e

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
)

// relbaseFixture is a recording of https://relbase.example.com/mysqld
// (anonymous GET, HTTP 200) taken 2026-10-22, trimmed from 40 rows to five:
// an enabled and a disabled A/B pair (acme_carts), a Vitess-native row
// (devdbordershard001a, keyrange -55), a row serving three databases
// (devdbfallback001b) and a row with no vitess key (devdbvoucher001a).
const relbaseFixture = `{
 "status": "success",
 "data": [
  {
   "enabled": true,
   "dbs": {
    "acme_carts_B": "acme_carts"
   },
   "side": "B",
   "user": "acmeweb-rw-dev",
   "mysql_role": "master",
   "internal_only": false,
   "binlog_format": "ROW",
   "server_uuid": "00000000-0000-0000-0000-000000000000",
   "is_nagios_clear": null,
   "host_port": "devdbcarts001b.us-central1-c.c.acme-mysql-dev.internal:3306",
   "host": "devdbcarts001b.us-central1-c.c.acme-mysql-dev.internal",
   "port": 3306,
   "db_number": 11,
   "dataset": "acme_carts",
   "db_class": "acme_carts",
   "vitess": {
    "acme_carts_B": {
     "vt_keyrange": "-",
     "platform": "acme_carts",
     "vttablet_port": 15306,
     "vttablet_grpc_port": 25306,
     "tablet_type": "master"
    }
   },
   "is_vitess_native": false,
   "zone": "us-central1-c",
   "freshness_date": 1792697053,
   "vitess_freshness_date": 1792697053,
   "vitess_tablet_types": "master",
   "legacy_enabled": true,
   "is_maint_locked": null,
   "maint_lock_msg": null,
   "repli_lag": null,
   "conn_count": null,
   "threads_connd": null,
   "threads_running": null,
   "replica_io_running": null,
   "replica_sql_running": null,
   "replica_running": null,
   "has_replica_status": null,
   "for_acmeweb": true,
   "read_only": null,
   "super_read_only": null
  },
  {
   "enabled": false,
   "dbs": {
    "acme_carts_A": "acme_carts"
   },
   "side": "A",
   "user": "acmeweb-rw-dev",
   "mysql_role": "master",
   "internal_only": false,
   "binlog_format": "ROW",
   "server_uuid": "00000000-0000-0000-0000-000000000000",
   "is_nagios_clear": null,
   "host_port": "devdbcarts001a.us-central1-a.c.acme-mysql-dev.internal:3306",
   "host": "devdbcarts001a.us-central1-a.c.acme-mysql-dev.internal",
   "port": 3306,
   "db_number": 12,
   "dataset": "acme_carts",
   "db_class": "acme_carts",
   "vitess": {
    "acme_carts_A": {
     "vt_keyrange": "-",
     "platform": "acme_carts",
     "vttablet_port": 15306,
     "vttablet_grpc_port": 25306,
     "tablet_type": "replica"
    }
   },
   "is_vitess_native": false,
   "zone": "us-central1-a",
   "freshness_date": 1792697053,
   "vitess_freshness_date": 1792697053,
   "vitess_tablet_types": "replica",
   "legacy_enabled": false,
   "is_maint_locked": null,
   "maint_lock_msg": null,
   "repli_lag": null,
   "conn_count": null,
   "threads_connd": null,
   "threads_running": null,
   "replica_io_running": null,
   "replica_sql_running": null,
   "replica_running": null,
   "has_replica_status": null,
   "for_acmeweb": true,
   "read_only": null,
   "super_read_only": null
  },
  {
   "enabled": true,
   "dbs": {
    "vitess_native__acme_order_shard__-55_A": "acme_order_shard"
   },
   "side": "A",
   "user": "acmeweb-rw-dev",
   "mysql_role": "master",
   "internal_only": false,
   "binlog_format": "ROW",
   "server_uuid": "00000000-0000-0000-0000-000000000000",
   "is_nagios_clear": null,
   "host_port": "devdbordershard001a.us-central1-a.c.acme-vitess-dev.internal:3306",
   "host": "devdbordershard001a.us-central1-a.c.acme-vitess-dev.internal",
   "port": 3306,
   "db_number": 17,
   "dataset": "acme_order_shard_-55",
   "db_class": "acme_order_shard",
   "vitess": {
    "vitess_native__acme_order_shard__-55_A": {
     "vt_keyrange": "-55",
     "platform": "acme_order_shard",
     "vttablet_port": 15306,
     "vttablet_grpc_port": 25306,
     "tablet_type": "master"
    }
   },
   "is_vitess_native": true,
   "zone": "us-central1-a",
   "freshness_date": 1792697053,
   "vitess_freshness_date": 1792697053,
   "vitess_tablet_types": "master",
   "legacy_enabled": true,
   "is_maint_locked": null,
   "maint_lock_msg": null,
   "repli_lag": null,
   "conn_count": null,
   "threads_connd": null,
   "threads_running": null,
   "replica_io_running": null,
   "replica_sql_running": null,
   "replica_running": null,
   "has_replica_status": null,
   "for_acmeweb": true,
   "read_only": null,
   "super_read_only": null
  },
  {
   "enabled": true,
   "dbs": {
    "acme_fallback_shard_001_B": "acme_fallback_shard_001",
    "acme_fallback_shard_002_B": "acme_fallback_shard_002",
    "acme_fallback_shard_003_B": "acme_fallback_shard_003"
   },
   "side": "B",
   "user": "acmeweb-rw-dev",
   "mysql_role": "master",
   "internal_only": false,
   "binlog_format": "ROW",
   "server_uuid": "00000000-0000-0000-0000-000000000000",
   "is_nagios_clear": null,
   "host_port": "devdbfallback001b.us-central1-c.c.acme-mysql-dev.internal:3306",
   "host": "devdbfallback001b.us-central1-c.c.acme-mysql-dev.internal",
   "port": 3306,
   "db_number": 13,
   "dataset": "acme_fallback_shard_001-003",
   "db_class": "acme_fallback_shard",
   "vitess": {
    "acme_fallback_shard_001_B": {
     "vt_keyrange": "-56",
     "platform": "acme_fallback_shard",
     "vttablet_port": 15306,
     "vttablet_grpc_port": 25306,
     "tablet_type": "master"
    },
    "acme_fallback_shard_002_B": {
     "vt_keyrange": "56-ab",
     "platform": "acme_fallback_shard",
     "vttablet_port": 15307,
     "vttablet_grpc_port": 25307,
     "tablet_type": "master"
    },
    "acme_fallback_shard_003_B": {
     "vt_keyrange": "ab-",
     "platform": "acme_fallback_shard",
     "vttablet_port": 15308,
     "vttablet_grpc_port": 25308,
     "tablet_type": "master"
    }
   },
   "is_vitess_native": false,
   "zone": "us-central1-c",
   "freshness_date": 1792697053,
   "vitess_freshness_date": 1792697053,
   "vitess_tablet_types": "master",
   "legacy_enabled": true,
   "is_maint_locked": null,
   "maint_lock_msg": null,
   "repli_lag": null,
   "conn_count": null,
   "threads_connd": null,
   "threads_running": null,
   "replica_io_running": null,
   "replica_sql_running": null,
   "replica_running": null,
   "has_replica_status": null,
   "for_acmeweb": true,
   "read_only": null,
   "super_read_only": null
  },
  {
   "enabled": true,
   "dbs": {
    "acme_voucher2_A": "acme_voucher"
   },
   "side": "A",
   "user": "acmeweb-rw-dev",
   "mysql_role": "master",
   "internal_only": false,
   "binlog_format": "ROW",
   "server_uuid": "00000000-0000-0000-0000-000000000000",
   "is_nagios_clear": null,
   "host_port": "devdbvoucher001a.us-central1-a.c.acme-mysql-dev.internal:3306",
   "host": "devdbvoucher001a.us-central1-a.c.acme-mysql-dev.internal",
   "port": 3306,
   "db_number": 39,
   "dataset": "acme_voucher",
   "db_class": "acme_voucher",
   "is_vitess_native": false,
   "zone": "us-central1-a",
   "freshness_date": 1779203546,
   "legacy_enabled": true,
   "is_maint_locked": null,
   "maint_lock_msg": null,
   "repli_lag": null,
   "conn_count": null,
   "threads_connd": null,
   "threads_running": null,
   "replica_io_running": null,
   "replica_sql_running": null,
   "replica_running": null,
   "has_replica_status": null,
   "for_acmeweb": true,
   "read_only": null,
   "super_read_only": null
  }
 ]
}`

// relbaseEmptySuccess is a success with no rows, as Relbase answers a query
// that matches nothing.
// UNVERIFIED: guessed shape. The spec observed it live, but it was not
// recorded.
const relbaseEmptySuccess = `{"status":"success","data":[]}`

// relbaseRequest is what the fake Relbase records about one request: enough
// to assert what hh sent, not only what it parsed.
type relbaseRequest struct {
	Method        string
	Path          string // r.URL.Path
	RawQuery      string // r.URL.RawQuery, "" when the URL had none
	Authorization string // the Authorization header; Relbase takes no credentials
}

// fakeRelbase is an in-process stand-in for Relbase: it answers every request
// with whatever status and body are currently set and records each request.
// Tests point a relbase Source's url at it with url("/mysqld").
type fakeRelbase struct {
	mu     sync.Mutex
	status int
	body   string
	srv    *httptest.Server
	got    []relbaseRequest
}

func newFakeRelbase(t *testing.T, body string) *fakeRelbase {
	t.Helper()
	f := &fakeRelbase{status: http.StatusOK, body: body}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.got = append(f.got, relbaseRequest{r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Get("Authorization")})
		st, body := f.status, f.body
		f.mu.Unlock()
		w.WriteHeader(st)
		w.Write([]byte(body))
	}))
	t.Cleanup(f.srv.Close)
	return f
}

// set changes what the fake answers from now on.
func (f *fakeRelbase) set(status int, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status, f.body = status, body
}

// url is the fake's address with pathAndQuery appended, e.g. "/mysqld" or
// "/mysqld?db_class=acme_carts".
func (f *fakeRelbase) url(pathAndQuery string) string { return f.srv.URL + pathAndQuery }

// requests lists every request the fake has served, in arrival order.
func (f *fakeRelbase) requests() []relbaseRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]relbaseRequest{}, f.got...)
}

// relbaseConfig writes a config with one relbase Source named "relbase" at
// url, followed by extra config lines.
func (e *env) relbaseConfig(url, extra string) {
	e.t.Helper()
	e.writeConfig(relbaseSource(url, extra))
}

// relbaseHosts returns every Host the relbase Source produced, as a Search of
// the Cache reports them, by short name (the first DNS label). It does not
// Sync.
func (e *env) relbaseHosts() map[string]jsonHost {
	e.t.Helper()
	out := map[string]jsonHost{}
	for _, h := range e.searchJSON("source:relbase") {
		out[strings.SplitN(h.Name, ".", 2)[0]] = h
	}
	return out
}

// relRows is the first Source's stored rows outside any Row group, as label to
// value (a string, or a list when the row has several values).
func relRows(h jsonHost) map[string]any {
	return relGroup(h, "")
}

// relGroup is the first Source's stored rows in the Row group, as label to
// value; the group "" is the rows outside any group.
func relGroup(h jsonHost, group string) map[string]any {
	out := map[string]any{}
	for _, r := range h.Sources[0].Rows {
		if r.Group == group {
			out[r.Label] = r.Values
		}
	}
	return out
}

// relGroups is the names of the first Source's Row groups, in the order the
// tile draws them.
func relGroups(h jsonHost) []string {
	var out []string
	for _, r := range h.Sources[0].Rows {
		if r.Group != "" && !slices.Contains(out, r.Group) {
			out = append(out, r.Group)
		}
	}
	return out
}

// relRow is the single-valued row label of the first Source, empty when it is
// absent or holds several values.
func (h jsonHost) relRow(label string) string {
	s, _ := relRows(h)[label].(string)
	return s
}

func TestRelbaseSourceSyncsMysqldIntoHosts(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFakeRelbase(t, relbaseFixture)
	e.relbaseConfig(f.url("/mysqld"), "")

	r := e.runC("sync")
	if r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}
	contains(t, r.stdout, "relbase: ok (1 scopes, 5 hosts)")
	// What we send: one anonymous GET of exactly the configured endpoint.
	want := []relbaseRequest{{Method: "GET", Path: "/mysqld"}}
	if got := f.requests(); len(got) != 1 || got[0] != want[0] {
		t.Errorf("requests = %+v, want %+v", got, want)
	}

	hs := e.relbaseHosts()
	if len(hs) != 5 {
		t.Fatalf("hosts = %+v", hs)
	}

	// An enabled legacy row: the name is the FQDN, its one Address is that
	// name, and its Attributes are the six single values the adapter keeps plus
	// one Row group for the database, headed by its key in dbs and holding db,
	// tablet_type, keyrange and vttablet_port: mysql_role, db_number and port are
	// not among them, and neither is vitess_tablet_types, which tablet_type
	// carries. Only GCP has Labels, so no Relbase Host has any.
	h := hs["devdbcarts001b"]
	if h.Name != certsB {
		t.Errorf("name = %q, want %q", h.Name, certsB)
	}
	if len(h.Addresses) != 1 || h.Addresses[0].Kind != "name" || h.Addresses[0].Value != certsB {
		t.Errorf("addresses = %+v, want one name Address %q", h.Addresses, certsB)
	}
	if len(h.Sources) != 1 {
		t.Fatalf("sources = %+v", h.Sources)
	}
	wantRows := map[string]any{
		"enabled": "true", "side": "B", "db_class": "acme_carts",
		"dataset": "acme_carts", "zone": "us-central1-c", "is_vitess_native": "false",
	}
	if got := relRows(h); !reflect.DeepEqual(got, wantRows) {
		t.Errorf("rows = %v, want exactly %v", got, wantRows)
	}
	wantGroup := map[string]any{"db": "acme_carts", "keyrange": "-", "tablet_type": "master/primary", "supergrep": "acme_carts.-.primary", "vttablet_port": "15306"}
	if got := relGroup(h, "acme_carts_B"); !reflect.DeepEqual(got, wantGroup) {
		t.Errorf("acme_carts_B group = %v, want exactly %v", got, wantGroup)
	}
	for name, h := range hs {
		if len(h.Labels) != 0 || len(h.Sources[0].Labels) != 0 {
			t.Errorf("%s labels = %v / %v, want none: only GCP has Labels", name, h.Labels, h.Sources[0].Labels)
		}
	}

	// The disabled side of the same database is its own Host.
	h = hs["devdbcarts001a"]
	if h.relRow("enabled") != "false" || h.relRow("side") != "A" || h.relRow("vitess_tablet_types") != "" {
		t.Errorf("disabled row rows = %v", relRows(h))
	}
	if g := relGroup(h, "acme_carts_A"); g["db"] != "acme_carts" || g["tablet_type"] != "replica" {
		t.Errorf("disabled row group = %v", g)
	}

	// Vitess-native row: the heading is the key in dbs, db the name it maps to.
	h = hs["devdbordershard001a"]
	if h.relRow("is_vitess_native") != "true" || h.relRow("dataset") != "acme_order_shard_-55" || h.relRow("db_number") != "" {
		t.Errorf("vitess-native rows = %v", relRows(h))
	}
	wantGroup = map[string]any{"db": "acme_order_shard", "keyrange": "-55", "tablet_type": "master/primary", "supergrep": "acme_order_shard.-55.primary", "vttablet_port": "15306"}
	if got := relGroup(h, "vitess_native__acme_order_shard__-55_A"); !reflect.DeepEqual(got, wantGroup) {
		t.Errorf("vitess-native group = %v, want exactly %v", got, wantGroup)
	}

	// Three databases on one host: one Row group each, in key order, with its
	// own keyrange and vttablet_port, and none of them in the flat rows.
	h = hs["devdbfallback001b"]
	if got, want := relGroups(h), []string{"acme_fallback_shard_001_B", "acme_fallback_shard_002_B", "acme_fallback_shard_003_B"}; !slices.Equal(got, want) {
		t.Errorf("three-database groups = %v, want %v", got, want)
	}
	wantGroup = map[string]any{"db": "acme_fallback_shard_002", "keyrange": "56-ab", "tablet_type": "master/primary", "supergrep": "acme_fallback_shard.56-ab.primary", "vttablet_port": "15307"}
	if got := relGroup(h, "acme_fallback_shard_002_B"); !reflect.DeepEqual(got, wantGroup) {
		t.Errorf("three-database group 002 = %v, want exactly %v", got, wantGroup)
	}
	if _, ok := relRows(h)["db"]; ok {
		t.Errorf("three-database rows = %v, want db only inside the groups", relRows(h))
	}
	if h.relRow("dataset") != "acme_fallback_shard_001-003" {
		t.Errorf("three-database dataset = %q", h.relRow("dataset"))
	}

	// No vitess key: the Host is still there, with a group that holds the db and
	// no keyrange, tablet_type or vttablet_port row.
	h = hs["devdbvoucher001a"]
	if got, want := relGroup(h, "acme_voucher2_A"), map[string]any{"db": "acme_voucher"}; !reflect.DeepEqual(got, want) {
		t.Errorf("no-vitess group = %v, want exactly %v", got, want)
	}
	if h.relRow("db_class") != "acme_voucher" || h.relRow("vitess_tablet_types") != "" {
		t.Errorf("no-vitess rows = %v", relRows(h))
	}

	// Filter terms reach the rows, including those inside a Row group, and a
	// label that repeats in several groups matches any of them.
	for q, n := range map[string]int{"db_class:acme_carts": 2, "enabled:true": 4, "tablet_type=master": 3, "side:A": 3, "keyrange:56-ab": 1, "db:acme_fallback_shard_002": 1} {
		if got := len(e.searchJSON(q)); got != n {
			t.Errorf("search %q matched %d Hosts, want %d", q, got, n)
		}
	}
}

// The url must be the complete /mysqld endpoint: other Relbase endpoints
// return other shapes, so a bare base URL or a trailing slash fails at config
// load, before any Sync, and the error names the .../mysqld form.
func TestRelbaseURLIsValidatedAtConfigLoad(t *testing.T) {
	t.Parallel()
	cases := []struct{ name, config, want string }{
		{"missing", "[[source]]\nname = \"relbase\"\ntype = \"relbase\"\n", `source "relbase": url is required`},
		{"relative", relbaseSource("relbase.example/mysqld"), "absolute http(s)"},
		{"non-http", relbaseSource("ftp://relbase.example/mysqld"), "absolute http(s)"},
		{"bare base URL", relbaseSource("https://relbase.example"), ".../mysqld"},
		{"another endpoint", relbaseSource("https://relbase.example/acmeweb"), ".../mysqld"},
		{"trailing slash", relbaseSource("https://relbase.example/mysqld/"), ".../mysqld"},
		{"url on inventory", "[[source]]\nname = \"inv\"\ntype = \"inventory\"\npaths = [\"x\"]\nurl = \"https://relbase.example/mysqld\"\n", `url not valid for type "inventory"`},
		{"url on gcp", "[[source]]\nname = \"g\"\ntype = \"gcp\"\nprojects = [\"p\"]\nurl = \"https://relbase.example/mysqld\"\n", `url not valid for type "gcp"`},
		{"url on chef", "[[source]]\nname = \"c\"\ntype = \"chef\"\nurl = \"https://relbase.example/mysqld\"\n", `url not valid for type "chef"`},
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

	// The path rule ignores a query string and accepts /mysqld under a prefix.
	e := newEnv(t)
	f := newFakeRelbase(t, relbaseFixture)
	e.relbaseConfig(f.url("/api/mysqld?db_class=acme_carts"), "")
	if r := e.runC("sync"); r.code != 0 {
		t.Errorf("url with a prefix and a query string: %+v", r)
	}
}

// relbaseScope is the relbase Source's one Scope as `hh sources --json`
// reports it.
func (e *env) relbaseScope() (status string, stale bool, hosts int) {
	e.t.Helper()
	r := e.runC("sources", "--json")
	if r.code != 0 {
		e.t.Fatalf("sources: %+v", r)
	}
	var srcs []struct {
		Name   string `json:"name"`
		Scopes []struct {
			Status string `json:"status"`
			Stale  bool   `json:"stale"`
			Hosts  int    `json:"hosts"`
		} `json:"scopes"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &srcs); err != nil {
		e.t.Fatalf("%v\n%s", err, r.stdout)
	}
	for _, s := range srcs {
		if s.Name == "relbase" && len(s.Scopes) == 1 {
			return s.Scopes[0].Status, s.Scopes[0].Stale, s.Scopes[0].Hosts
		}
	}
	e.t.Fatalf("no relbase Scope in %s", r.stdout)
	return "", false, 0
}

// Failure is all-or-nothing: whatever goes wrong, the Scope fails, the Hosts
// from the last good Sync stay in the Cache and the Scope is Stale.
func TestRelbaseFailuresKeepCachedHostsAndMarkTheScopeStale(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		status int
		body   string
		want   string // in the hh sync error line
	}{
		// A success-shaped body behind a non-2xx status pins the rule that the
		// HTTP status fails the Scope on its own.
		{"non-2xx status", 503, relbaseEmptySuccess, "503"},
		// UNVERIFIED: guessed shape; no error body was recorded.
		{"status other than success", 200, `{"status":"error","data":[]}`, `"error"`},
		{"unparseable body", 200, `{"status":"success","data":[`, "parse"},
	}
	for _, c := range cases {
		e := newEnv(t)
		f := newFakeRelbase(t, relbaseFixture)
		e.relbaseConfig(f.url("/mysqld"), "")
		if r := e.runC("sync"); r.code != 0 {
			t.Fatalf("%s: first sync: %+v", c.name, r)
		}

		f.set(c.status, c.body)
		r := e.runC("sync")
		if r.code != 5 {
			t.Errorf("%s: exit = %d, want 5: %+v", c.name, r.code, r)
		}
		contains(t, r.stdout, "relbase: failed (1 scopes, 0 hosts)")
		contains(t, r.stdout, c.want)

		r = e.runC("search", "--long", "devdbcarts001b")
		contains(t, r.stdout, certsB)
		contains(t, r.stdout, "relbase (stale)")
		if status, stale, hosts := e.relbaseScope(); status != "failed" || !stale || hosts != 5 {
			t.Errorf("%s: scope = %s stale=%v hosts=%d, want failed, stale, 5 cached hosts", c.name, status, stale, hosts)
		}
	}
}

// relbaseFixtureWithout is the fixture with the rows whose host starts with
// prefix removed, as Relbase would answer after those hosts left it.
func relbaseFixtureWithout(t *testing.T, prefix string) string {
	t.Helper()
	var doc struct {
		Status string           `json:"status"`
		Data   []jsontext.Value `json:"data"`
	}
	if err := json.Unmarshal([]byte(relbaseFixture), &doc); err != nil {
		t.Fatal(err)
	}
	var kept []jsontext.Value
	for _, raw := range doc.Data {
		var r struct {
			Host string `json:"host"`
		}
		if err := json.Unmarshal(raw, &r); err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(r.Host, prefix) {
			kept = append(kept, raw)
		}
	}
	doc.Data = kept
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The row set is authoritative: Sync reflects what Relbase says now, so a
// host that left Relbase is gone and a success with no rows empties the Scope.
func TestRelbaseSyncPrunesHostsRelbaseNoLongerLists(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFakeRelbase(t, relbaseFixture)
	e.relbaseConfig(f.url("/mysqld"), "")
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("first sync: %+v", r)
	}

	f.set(200, relbaseFixtureWithout(t, "devdbvoucher001a"))
	r := e.runC("sync")
	if r.code != 0 {
		t.Fatalf("second sync: %+v", r)
	}
	contains(t, r.stdout, "relbase: ok (1 scopes, 4 hosts)")
	hs := e.relbaseHosts()
	if _, gone := hs["devdbvoucher001a"]; gone || len(hs) != 4 {
		t.Errorf("hosts after the row left Relbase = %v", slices.Sorted(maps.Keys(hs)))
	}

	f.set(200, relbaseEmptySuccess)
	r = e.runC("sync")
	if r.code != 0 {
		t.Fatalf("empty sync: %+v", r)
	}
	contains(t, r.stdout, "relbase: ok (1 scopes, 0 hosts)")
	if r := e.runC("search", "devdbcarts001b"); r.code != 3 || strings.Contains(r.stdout, "devdbcarts001b") {
		t.Errorf("search after an empty success: %+v, want no match (exit 3)", r)
	}
	if status, stale, hosts := e.relbaseScope(); status != "ok" || stale || hosts != 0 {
		t.Errorf("scope = %s stale=%v hosts=%d, want ok, fresh, 0 hosts", status, stale, hosts)
	}
}

func TestRelbaseExcludeHostsDropsRowsByName(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFakeRelbase(t, relbaseFixture)
	e.relbaseConfig(f.url("/mysqld"), "exclude_hosts = [\"^devdbcarts\"]\n")
	r := e.runC("sync")
	if r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}
	contains(t, r.stdout, "relbase: ok (1 scopes, 3 hosts, 2 excluded)")
	hs := e.relbaseHosts()
	if got := slices.Sorted(maps.Keys(hs)); strings.Join(got, " ") != "devdbfallback001b devdbordershard001a devdbvoucher001a" {
		t.Errorf("hosts = %v", got)
	}
}
