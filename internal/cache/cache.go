// Package cache stores Observations and per-Scope status in SQLite.
package cache

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"

	"github.com/tspotts/helium-hellbender/internal/materialize"
	"github.com/tspotts/helium-hellbender/internal/model"
)

type Cache struct {
	db    *sql.DB
	hosts *materialize.Materializer
}

// queryer is a *sql.DB or *sql.Tx.
type queryer = materialize.DB

type stored = materialize.Stored

type idSet = materialize.IDSet

// ScopeStatus is the recorded state of one Scope.
type ScopeStatus struct {
	Source      string
	Scope       string
	Status      string
	LastAttempt time.Time
	LastSuccess time.Time // zero if never succeeded
	Error       string
	HostCount   int
	// SyncDuration is how long the last attempt's fetch took; nil when unknown
	// (the Scope was last attempted before durations were recorded).
	SyncDuration *time.Duration
}

const schema = `
CREATE TABLE IF NOT EXISTS scopes (
  source TEXT NOT NULL, scope TEXT NOT NULL,
  status TEXT NOT NULL, last_attempt INTEGER NOT NULL, last_success INTEGER NOT NULL DEFAULT 0,
  error TEXT NOT NULL DEFAULT '', host_count INTEGER NOT NULL DEFAULT 0,
  last_duration_ms INTEGER,
  PRIMARY KEY (source, scope));
CREATE TABLE IF NOT EXISTS observations (
  id INTEGER PRIMARY KEY, source TEXT NOT NULL, scope TEXT NOT NULL, data TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS meta (key TEXT PRIMARY KEY, value TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS observations_scope ON observations (source, scope);
`

// Open opens (creating if needed) the cache database at path.
func Open(path string) (*Cache, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(10000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema + materialize.Schema); err != nil {
		db.Close()
		return nil, err
	}
	if err := addDurationColumn(db); err != nil {
		db.Close()
		return nil, err
	}
	if err := dropOldLayout(db); err != nil {
		db.Close()
		return nil, err
	}
	return &Cache{db: db, hosts: materialize.New()}, nil
}

// layout changes whenever what the Cache stores changes in a way that cannot be
// migrated. A Cache from another layout is emptied, so every Scope is Due and
// the next Sync refetches everything.
const layout = "v2"

// dropOldLayout empties a Cache written under another layout. A new database
// has nothing to drop and is just stamped.
func dropOldLayout(db *sql.DB) error {
	var have string
	err := db.QueryRow(`SELECT value FROM meta WHERE key='layout'`).Scan(&have)
	if err == nil && have == layout {
		return nil
	}
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, t := range []string{"scopes", "observations", "hosts", "host_members", "obs_ips", "meta"} {
		if _, err := tx.Exec(`DELETE FROM ` + t); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`INSERT INTO meta (key, value) VALUES ('layout', ?)`, layout); err != nil {
		return err
	}
	return tx.Commit()
}

func (c *Cache) Close() error { return c.db.Close() }

// Hosts returns the materialized merged Hosts. Provenance Stale flags are not
// stored: they depend on the clock and are applied by the caller.
func (c *Cache) Hosts() ([]model.Host, error) { return c.hosts.Hosts(c.db) }

// insertObservation stores one Observation. Its IP links are written by the
// materializer when the change commits.
func insertObservation(q queryer, source, scope string, o model.Observation) (stored, error) {
	b, err := json.Marshal(o)
	if err != nil {
		return stored{}, err
	}
	res, err := q.Exec(`INSERT INTO observations (source, scope, data) VALUES (?,?,?)`, source, scope, string(b))
	if err != nil {
		return stored{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return stored{}, err
	}
	return stored{ID: id, Obs: o}, nil
}

// observationIDs returns the ids of the Observations matching a WHERE clause
// over source and scope.
func observationIDs(q queryer, where string, args ...any) (idSet, error) {
	rows, err := q.Query(`SELECT id FROM observations WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := idSet{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// deleteObservations deletes the Observations with the given ids. Their Hosts
// are fixed up by the materializer.
func deleteObservations(q queryer, ids idSet) error {
	for id := range ids {
		if _, err := q.Exec(`DELETE FROM observations WHERE id=?`, id); err != nil {
			return err
		}
	}
	return nil
}

// addDurationColumn migrates a cache created before Sync durations were
// recorded. Its Scopes keep a NULL duration (unknown) until their next Sync.
func addDurationColumn(db *sql.DB) error {
	rows, err := db.Query(`SELECT name FROM pragma_table_info('scopes')`)
	if err != nil {
		return err
	}
	has := false
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return err
		}
		has = has || name == "last_duration_ms"
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if has {
		return nil
	}
	_, err = db.Exec(`ALTER TABLE scopes ADD COLUMN last_duration_ms INTEGER`)
	return err
}

// ApplyScope records one Scope's sync outcome in a single transaction. A
// failed outcome keeps the old Observations; ok and partial replace them.
// A partial outcome keeps the previously stored Observations in its
// UnreachableZones (the zones that did not answer).
func (c *Cache) ApplyScope(source string, res model.ScopeResult, now time.Time) error {
	scope, status, errMsg, obs := res.Scope, res.Status, res.Err, res.Observations
	retain := retention(res)
	durMS := res.Duration.Milliseconds()
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if status == model.StatusFailed {
		res, err := tx.Exec(`UPDATE scopes SET status=?, last_attempt=?, error=?, last_duration_ms=? WHERE source=? AND scope=?`,
			status, now.Unix(), errMsg, durMS, source, scope)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			if _, err := tx.Exec(`INSERT INTO scopes (source, scope, status, last_attempt, error, last_duration_ms) VALUES (?,?,?,?,?,?)`,
				source, scope, status, now.Unix(), errMsg, durMS); err != nil {
				return err
			}
		}
		return tx.Commit()
	}

	removed, err := observationIDs(tx, `source=? AND scope=?`, source, scope)
	if err != nil {
		return err
	}
	kept := 0
	if retain != nil {
		keep, err := retainedIDs(tx, source, scope, retain)
		if err != nil {
			return err
		}
		kept = len(keep)
		for id := range keep {
			delete(removed, id)
		}
	}
	ch, err := c.hosts.Begin(tx, removed)
	if err != nil {
		return err
	}
	if err := deleteObservations(tx, removed); err != nil {
		return err
	}
	var added []stored
	for _, o := range obs {
		st, err := insertObservation(tx, source, scope, o)
		if err != nil {
			return err
		}
		added = append(added, st)
	}
	if _, err := tx.Exec(`INSERT INTO scopes (source, scope, status, last_attempt, last_success, error, host_count, last_duration_ms)
		VALUES (?,?,?,?,?,?,?,?)
		ON CONFLICT(source, scope) DO UPDATE SET status=excluded.status, last_attempt=excluded.last_attempt,
		  last_success=excluded.last_success, error=excluded.error, host_count=excluded.host_count,
		  last_duration_ms=excluded.last_duration_ms`,
		source, scope, status, now.Unix(), now.Unix(), errMsg, len(obs)+kept, durMS); err != nil {
		return err
	}
	if err := c.hosts.Commit(tx, ch, added); err != nil {
		return err
	}
	return tx.Commit()
}

// PruneScopes drops every Scope of source that is not in keep.
func (c *Cache) PruneScopes(source string, keep []string) error {
	scopes, err := c.Scopes()
	if err != nil {
		return err
	}
	k := map[string]bool{}
	for _, s := range keep {
		k[s] = true
	}
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	removed := idSet{}
	for _, s := range scopes {
		if s.Source != source || k[s.Scope] {
			continue
		}
		ids, err := observationIDs(tx, `source=? AND scope=?`, source, s.Scope)
		if err != nil {
			return err
		}
		for id := range ids {
			removed[id] = true
		}
	}
	ch, err := c.hosts.Begin(tx, removed)
	if err != nil {
		return err
	}
	if err := deleteObservations(tx, removed); err != nil {
		return err
	}
	for _, s := range scopes {
		if s.Source != source || k[s.Scope] {
			continue
		}
		if _, err := tx.Exec(`DELETE FROM scopes WHERE source=? AND scope=?`, source, s.Scope); err != nil {
			return err
		}
	}
	if err := c.hosts.Commit(tx, ch, nil); err != nil {
		return err
	}
	return tx.Commit()
}

// stateKey is the meta key holding a Source's opaque adapter state.
func stateKey(source string) string { return "state:" + source }

// exclusionKey is the meta key holding the fingerprint of the Exclusion a
// Source's cached data was synced under.
func exclusionKey(source string) string { return "exclusion:" + source }

// SourceExclusion returns the Exclusion fingerprint recorded for source; empty
// when none was.
func (c *Cache) SourceExclusion(source string) (string, error) {
	var v string
	err := c.db.QueryRow(`SELECT value FROM meta WHERE key=?`, exclusionKey(source)).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// SetSourceExclusion records the Exclusion fingerprint source's data was
// synced under, replacing any earlier one. The Cache never interprets it.
func (c *Cache) SetSourceExclusion(source, fingerprint string) error {
	_, err := c.db.Exec(`INSERT INTO meta (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value`, exclusionKey(source), fingerprint)
	return err
}

// SourceState returns the opaque state an adapter recorded for source; empty
// when none was.
func (c *Cache) SourceState(source string) (string, error) {
	var v string
	err := c.db.QueryRow(`SELECT value FROM meta WHERE key=?`, stateKey(source)).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// SetSourceState records opaque adapter state for source, replacing any
// earlier state. The Cache never interprets it.
func (c *Cache) SetSourceState(source, state string) error {
	_, err := c.db.Exec(`INSERT INTO meta (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value`, stateKey(source), state)
	return err
}

// PruneSources drops every Scope and Observation of any Source not in keep.
// It writes nothing when there is nothing to drop, so read paths can call it.
func (c *Cache) PruneSources(keep []string) error {
	scopes, err := c.Scopes()
	if err != nil {
		return err
	}
	k := map[string]bool{}
	for _, s := range keep {
		k[s] = true
	}
	gone := map[string]bool{}
	for _, s := range scopes {
		if !k[s.Source] {
			gone[s.Source] = true
		}
	}
	if len(gone) == 0 {
		return nil
	}
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	removed := idSet{}
	for src := range gone {
		ids, err := observationIDs(tx, `source=?`, src)
		if err != nil {
			return err
		}
		for id := range ids {
			removed[id] = true
		}
	}
	ch, err := c.hosts.Begin(tx, removed)
	if err != nil {
		return err
	}
	if err := deleteObservations(tx, removed); err != nil {
		return err
	}
	for src := range gone {
		if _, err := tx.Exec(`DELETE FROM scopes WHERE source=?`, src); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM meta WHERE key IN (?, ?)`, stateKey(src), exclusionKey(src)); err != nil {
			return err
		}
	}
	if err := c.hosts.Commit(tx, ch, nil); err != nil {
		return err
	}
	return tx.Commit()
}

// Scopes lists every Scope's status ordered by source then scope.
func (c *Cache) Scopes() ([]ScopeStatus, error) {
	rows, err := c.db.Query(`SELECT source, scope, status, last_attempt, last_success, error, host_count, last_duration_ms FROM scopes ORDER BY source, scope`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ScopeStatus
	for rows.Next() {
		var s ScopeStatus
		var att, suc int64
		var durMS sql.NullInt64
		if err := rows.Scan(&s.Source, &s.Scope, &s.Status, &att, &suc, &s.Error, &s.HostCount, &durMS); err != nil {
			return nil, err
		}
		if durMS.Valid {
			d := time.Duration(durMS.Int64) * time.Millisecond
			s.SyncDuration = &d
		}
		s.LastAttempt = time.Unix(att, 0)
		if suc != 0 {
			s.LastSuccess = time.Unix(suc, 0)
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// Observations returns every stored Observation in insertion order.
func (c *Cache) Observations() ([]model.Observation, error) {
	all, err := readStored(c.db)
	if err != nil {
		return nil, err
	}
	var out []model.Observation
	for _, s := range all {
		out = append(out, s.Obs)
	}
	return out, nil
}

func readStored(q queryer) ([]stored, error) {
	rows, err := q.Query(`SELECT id, data FROM observations ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []stored
	for rows.Next() {
		var s stored
		var d string
		if err := rows.Scan(&s.ID, &d); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(d), &s.Obs); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// retainedIDs returns the ids of the Scope's stored Observations that retain
// selects.
func retainedIDs(q queryer, source, scope string, retain func(model.Observation) bool) (idSet, error) {
	rows, err := q.Query(`SELECT id, data FROM observations WHERE source=? AND scope=?`, source, scope)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	keep := idSet{}
	for rows.Next() {
		var id int64
		var d string
		if err := rows.Scan(&id, &d); err != nil {
			return nil, err
		}
		var o model.Observation
		if err := json.Unmarshal([]byte(d), &o); err != nil {
			return nil, err
		}
		if retain(o) {
			keep[id] = true
		}
	}
	return keep, rows.Err()
}

// retention reports which stored Observations a partial result must keep:
// those in zones that did not answer. Nil when nothing is retained.
func retention(r model.ScopeResult) func(model.Observation) bool {
	if r.Status != model.StatusPartial || len(r.UnreachableZones) == 0 {
		return nil
	}
	zones := map[string]bool{}
	for _, z := range r.UnreachableZones {
		zones[z] = true
	}
	return func(o model.Observation) bool { return zones[o.Attributes["zone"]] }
}

// HostNames returns every Host name and alias stored in the Cache at path. It
// only reads: it never creates the file, runs the schema or a migration, or
// rebuilds the materialized Hosts, so it is safe to call on every TAB. It
// returns an error when the Cache is missing or unreadable.
func HostNames(path string) ([]string, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?mode=rw&_pragma=busy_timeout(10000)")
	if err != nil {
		return nil, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	rows, err := db.Query(`SELECT data FROM hosts`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[string]bool{}
	var names []string
	add := func(n string) {
		if n != "" && !seen[n] {
			seen[n] = true
			names = append(names, n)
		}
	}
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		var h model.Host
		if err := json.Unmarshal([]byte(d), &h); err != nil {
			return nil, err
		}
		add(h.Name)
		for _, alias := range h.Aliases {
			add(alias)
		}
	}
	return names, rows.Err()
}

// Remove deletes the Cache database at path and its WAL and SHM files. It
// reports whether any of them existed.
func Remove(path string) (removed bool, err error) {
	for _, suffix := range []string{"", "-wal", "-shm"} {
		switch err := os.Remove(path + suffix); {
		case err == nil:
			removed = true
		case !errors.Is(err, os.ErrNotExist):
			return removed, err
		}
	}
	return removed, nil
}
