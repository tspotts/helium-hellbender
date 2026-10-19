// Package cache stores Observations and per-Scope status in SQLite.
package cache

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/tspotts/helium-hellbender/internal/merge"
	"github.com/tspotts/helium-hellbender/internal/model"
)

type Cache struct {
	db       *sql.DB
	priority []string
}

// ScopeStatus is the recorded state of one Scope.
type ScopeStatus struct {
	Source      string
	Scope       string
	Status      string
	LastAttempt time.Time
	LastSuccess time.Time // zero if never succeeded
	Error       string
	HostCount   int
}

const schema = `
CREATE TABLE IF NOT EXISTS scopes (
  source TEXT NOT NULL, scope TEXT NOT NULL,
  status TEXT NOT NULL, last_attempt INTEGER NOT NULL, last_success INTEGER NOT NULL DEFAULT 0,
  error TEXT NOT NULL DEFAULT '', host_count INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (source, scope));
CREATE TABLE IF NOT EXISTS observations (
  id INTEGER PRIMARY KEY, source TEXT NOT NULL, scope TEXT NOT NULL, data TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS hosts (id INTEGER PRIMARY KEY, data TEXT NOT NULL);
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
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	return &Cache{db: db, priority: merge.DefaultPriority}, nil
}

func (c *Cache) Close() error { return c.db.Close() }

// SetPriority sets the Source priority (Source types, most preferred first)
// used to merge Hosts. Materialized Hosts built under a different priority
// are rebuilt on the next read.
func (c *Cache) SetPriority(p []string) { c.priority = p }

func (c *Cache) priorityKey() string { return strings.Join(c.priority, ",") }

type queryer interface {
	Query(query string, args ...any) (*sql.Rows, error)
	Exec(query string, args ...any) (sql.Result, error)
}

// rebuildHosts re-derives every merged Host from the stored Observations and
// replaces the materialized Hosts. Callers run it inside the transaction that
// changed the Observations, so readers see old or new state, never a mix.
func (c *Cache) rebuildHosts(q queryer) error {
	obs, err := readObservations(q)
	if err != nil {
		return err
	}
	if _, err := q.Exec(`DELETE FROM hosts`); err != nil {
		return err
	}
	for _, h := range merge.Hosts(obs, c.priority) {
		b, err := json.Marshal(h)
		if err != nil {
			return err
		}
		if _, err := q.Exec(`INSERT INTO hosts (data) VALUES (?)`, string(b)); err != nil {
			return err
		}
	}
	_, err = q.Exec(`INSERT INTO meta (key, value) VALUES ('priority', ?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value`, c.priorityKey())
	return err
}

// Hosts returns the materialized merged Hosts. Provenance Stale flags are
// not stored: they depend on the clock and are applied by the caller.
func (c *Cache) Hosts() ([]model.Host, error) {
	var have string
	err := c.db.QueryRow(`SELECT value FROM meta WHERE key='priority'`).Scan(&have)
	if err != nil && err != sql.ErrNoRows || have != c.priorityKey() {
		tx, err := c.db.Begin()
		if err != nil {
			return nil, err
		}
		defer tx.Rollback()
		if err := c.rebuildHosts(tx); err != nil {
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
	}
	rows, err := c.db.Query(`SELECT data FROM hosts ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Host
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		var h model.Host
		if err := json.Unmarshal([]byte(d), &h); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// ApplyScope records one Scope's sync outcome in a single transaction. A
// failed outcome keeps the old Observations; ok and partial replace them.
func (c *Cache) ApplyScope(source, scope, status, errMsg string, obs []model.Observation, now time.Time) error {
	return c.ApplyScopeRetaining(source, scope, status, errMsg, obs, now, nil)
}

// ApplyScopeRetaining is ApplyScope for a partial result: previously stored
// Observations of the Scope for which retain returns true survive the
// replacement (for example those in zones that did not answer).
func (c *Cache) ApplyScopeRetaining(source, scope, status, errMsg string, obs []model.Observation, now time.Time, retain func(model.Observation) bool) error {
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if status == model.StatusFailed {
		res, err := tx.Exec(`UPDATE scopes SET status=?, last_attempt=?, error=? WHERE source=? AND scope=?`,
			status, now.Unix(), errMsg, source, scope)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			if _, err := tx.Exec(`INSERT INTO scopes (source, scope, status, last_attempt, error) VALUES (?,?,?,?,?)`,
				source, scope, status, now.Unix(), errMsg); err != nil {
				return err
			}
		}
		return tx.Commit()
	}

	kept := 0
	if retain == nil {
		if _, err := tx.Exec(`DELETE FROM observations WHERE source=? AND scope=?`, source, scope); err != nil {
			return err
		}
	} else {
		n, err := deleteUnretained(tx, source, scope, retain)
		if err != nil {
			return err
		}
		kept = n
	}
	for _, o := range obs {
		b, err := json.Marshal(o)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO observations (source, scope, data) VALUES (?,?,?)`, source, scope, string(b)); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`INSERT INTO scopes (source, scope, status, last_attempt, last_success, error, host_count)
		VALUES (?,?,?,?,?,?,?)
		ON CONFLICT(source, scope) DO UPDATE SET status=excluded.status, last_attempt=excluded.last_attempt,
		  last_success=excluded.last_success, error=excluded.error, host_count=excluded.host_count`,
		source, scope, status, now.Unix(), now.Unix(), errMsg, len(obs)+kept); err != nil {
		return err
	}
	if err := c.rebuildHosts(tx); err != nil {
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
	for _, s := range scopes {
		if s.Source != source || k[s.Scope] {
			continue
		}
		if _, err := tx.Exec(`DELETE FROM observations WHERE source=? AND scope=?`, source, s.Scope); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM scopes WHERE source=? AND scope=?`, source, s.Scope); err != nil {
			return err
		}
	}
	if err := c.rebuildHosts(tx); err != nil {
		return err
	}
	return tx.Commit()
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
	for src := range gone {
		if _, err := tx.Exec(`DELETE FROM observations WHERE source=?`, src); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM scopes WHERE source=?`, src); err != nil {
			return err
		}
	}
	if err := c.rebuildHosts(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// Scopes lists every Scope's status ordered by source then scope.
func (c *Cache) Scopes() ([]ScopeStatus, error) {
	rows, err := c.db.Query(`SELECT source, scope, status, last_attempt, last_success, error, host_count FROM scopes ORDER BY source, scope`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ScopeStatus
	for rows.Next() {
		var s ScopeStatus
		var att, suc int64
		if err := rows.Scan(&s.Source, &s.Scope, &s.Status, &att, &suc, &s.Error, &s.HostCount); err != nil {
			return nil, err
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
func (c *Cache) Observations() ([]model.Observation, error) { return readObservations(c.db) }

func readObservations(q queryer) ([]model.Observation, error) {
	rows, err := q.Query(`SELECT data FROM observations ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Observation
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		var o model.Observation
		if err := json.Unmarshal([]byte(d), &o); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// deleteUnretained removes the Scope's stored Observations except those
// retain selects, and returns how many were kept.
func deleteUnretained(tx *sql.Tx, source, scope string, retain func(model.Observation) bool) (int, error) {
	rows, err := tx.Query(`SELECT id, data FROM observations WHERE source=? AND scope=?`, source, scope)
	if err != nil {
		return 0, err
	}
	var drop []int64
	kept := 0
	for rows.Next() {
		var id int64
		var d string
		if err := rows.Scan(&id, &d); err != nil {
			rows.Close()
			return 0, err
		}
		var o model.Observation
		if err := json.Unmarshal([]byte(d), &o); err != nil {
			rows.Close()
			return 0, err
		}
		if retain(o) {
			kept++
		} else {
			drop = append(drop, id)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for _, id := range drop {
		if _, err := tx.Exec(`DELETE FROM observations WHERE id=?`, id); err != nil {
			return 0, err
		}
	}
	return kept, nil
}
