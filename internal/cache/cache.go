// Package cache stores Observations and per-Scope status in SQLite.
package cache

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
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
CREATE TABLE IF NOT EXISTS host_members (host_id INTEGER NOT NULL, obs_id INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS host_members_obs ON host_members (obs_id);
CREATE TABLE IF NOT EXISTS obs_ips (obs_id INTEGER NOT NULL, ip TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS obs_ips_obs ON obs_ips (obs_id);
CREATE INDEX IF NOT EXISTS obs_ips_ip ON obs_ips (ip);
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

// layoutVersion changes whenever what hosts, host_members or obs_ips hold
// changes, so Hosts stored under an older layout are rebuilt once.
const layoutVersion = "v3"

// priorityKey names the materialized state: layout plus Source priority.
func (c *Cache) priorityKey() string { return layoutVersion + "|" + strings.Join(c.priority, ",") }

type queryer interface {
	QueryRow(query string, args ...any) *sql.Row
	Query(query string, args ...any) (*sql.Rows, error)
	Exec(query string, args ...any) (sql.Result, error)
}

// stored is an Observation as held in the observations table.
type stored struct {
	id  int64
	obs model.Observation
}

type idSet map[int64]bool

// rebuildHosts re-derives every merged Host from the stored Observations and
// replaces the materialized Hosts. Callers run it inside the transaction that
// changed the Observations, so readers see old or new state, never a mix.
func (c *Cache) rebuildHosts(q queryer) error {
	all, err := readStored(q)
	if err != nil {
		return err
	}
	for _, t := range []string{"hosts", "host_members", "obs_ips"} {
		if _, err := q.Exec(`DELETE FROM ` + t); err != nil {
			return err
		}
	}
	for _, o := range all {
		if err := insertLinks(q, o.id, o.obs); err != nil {
			return err
		}
	}
	if err := c.insertMerged(q, all); err != nil {
		return err
	}
	_, err = q.Exec(`INSERT INTO meta (key, value) VALUES ('priority', ?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value`, c.priorityKey())
	return err
}

// insertMerged merges the given Observations and stores the resulting Hosts
// with the ids of the Observations they were built from.
func (c *Cache) insertMerged(q queryer, from []stored) error {
	obs := make([]model.Observation, len(from))
	for i, s := range from {
		obs[i] = s.obs
	}
	for _, m := range merge.Merge(obs, c.priority) {
		b, err := json.Marshal(m.Host)
		if err != nil {
			return err
		}
		res, err := q.Exec(`INSERT INTO hosts (data) VALUES (?)`, string(b))
		if err != nil {
			return err
		}
		hostID, err := res.LastInsertId()
		if err != nil {
			return err
		}
		for _, member := range m.Members {
			if _, err := q.Exec(`INSERT INTO host_members (host_id, obs_id) VALUES (?,?)`, hostID, from[member].id); err != nil {
				return err
			}
		}
	}
	return nil
}

func insertLinks(q queryer, id int64, o model.Observation) error {
	for _, ip := range merge.LinkIPs(o) {
		if _, err := q.Exec(`INSERT INTO obs_ips (obs_id, ip) VALUES (?,?)`, id, ip); err != nil {
			return err
		}
	}
	return nil
}

// insertObservation stores one Observation and its IP links.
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
	return stored{id: id, obs: o}, insertLinks(q, id, o)
}

// removeObservations deletes the Observations with the given ids and their
// IP links. Their Hosts are fixed up by finishChange.
func removeObservations(q queryer, ids idSet) error {
	for id := range ids {
		if _, err := q.Exec(`DELETE FROM observations WHERE id=?`, id); err != nil {
			return err
		}
		if _, err := q.Exec(`DELETE FROM obs_ips WHERE obs_id=?`, id); err != nil {
			return err
		}
	}
	return nil
}

// observationIDs returns the ids of the Observations matching a WHERE clause
// over source and scope.
func observationIDs(q queryer, where string, args ...any) (idSet, error) {
	return queryIDs[int64](q, `SELECT id FROM observations WHERE `+where, args...)
}

func queryIDs[T int64 | string](q queryer, query string, args ...any) (map[T]bool, error) {
	rows, err := q.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[T]bool{}
	for rows.Next() {
		var v T
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out[v] = true
	}
	return out, rows.Err()
}

// linkedTo returns seeds and every stored Observation linked to them through
// shared IPs, directly or not, reading only the links involved.
func linkedTo(q queryer, seeds idSet) (idSet, error) {
	seen := idSet{}
	seenIP := map[string]bool{}
	var queue []int64
	for id := range seeds {
		seen[id] = true
		queue = append(queue, id)
	}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		ips, err := queryIDs[string](q, `SELECT ip FROM obs_ips WHERE obs_id=?`, id)
		if err != nil {
			return nil, err
		}
		for ip := range ips {
			if seenIP[ip] {
				continue
			}
			seenIP[ip] = true
			sharing, err := queryIDs[int64](q, `SELECT obs_id FROM obs_ips WHERE ip=?`, ip)
			if err != nil {
				return nil, err
			}
			for other := range sharing {
				if !seen[other] {
					seen[other] = true
					queue = append(queue, other)
				}
			}
		}
	}
	return seen, nil
}

// change is the state a transaction carries from before its edits to after.
type change struct {
	full      bool  // the materialized Hosts cannot be updated in place
	oldLinked idSet // before the edit: the removed Observations and all linked to them
	removed   idSet
}

// startChange runs before a transaction removes Observations. Anything linked
// to a removed Observation may merge differently afterwards, so its old links
// are recorded while they still exist.
func (c *Cache) startChange(q queryer, removed idSet) (change, error) {
	ch := change{removed: removed}
	var have string
	if err := q.QueryRow(`SELECT value FROM meta WHERE key='priority'`).Scan(&have); err != nil || have != c.priorityKey() {
		ch.full = true
		return ch, nil
	}
	linked, err := linkedTo(q, removed)
	ch.oldLinked = linked
	return ch, err
}

// finishChange brings the materialized Hosts up to date after the edits:
// only Observations linked by shared IPs to what was removed or added are
// re-merged, and the Hosts built from them replaced. Other Hosts stay.
func (c *Cache) finishChange(q queryer, ch change, added []stored) error {
	if ch.full {
		return c.rebuildHosts(q)
	}
	seeds := idSet{}
	for id := range ch.oldLinked {
		if !ch.removed[id] {
			seeds[id] = true
		}
	}
	for _, o := range added {
		seeds[o.id] = true
	}
	affected, err := linkedTo(q, seeds)
	if err != nil {
		return err
	}

	staleHosts := idSet{}
	for id := range affected {
		hosts, err := queryIDs[int64](q, `SELECT host_id FROM host_members WHERE obs_id=?`, id)
		if err != nil {
			return err
		}
		for h := range hosts {
			staleHosts[h] = true
		}
	}
	for id := range ch.removed {
		hosts, err := queryIDs[int64](q, `SELECT host_id FROM host_members WHERE obs_id=?`, id)
		if err != nil {
			return err
		}
		for h := range hosts {
			staleHosts[h] = true
		}
	}
	for h := range staleHosts {
		if _, err := q.Exec(`DELETE FROM hosts WHERE id=?`, h); err != nil {
			return err
		}
		if _, err := q.Exec(`DELETE FROM host_members WHERE host_id=?`, h); err != nil {
			return err
		}
	}

	toMerge := make([]stored, 0, len(affected))
	for id := range affected {
		var d string
		if err := q.QueryRow(`SELECT data FROM observations WHERE id=?`, id).Scan(&d); err != nil {
			return err
		}
		o := stored{id: id}
		if err := json.Unmarshal([]byte(d), &o.obs); err != nil {
			return err
		}
		toMerge = append(toMerge, o)
	}
	return c.insertMerged(q, toMerge)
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
	if err := rows.Err(); err != nil {
		return nil, err
	}
	merge.SortHosts(out) // incremental rebuilds store Hosts out of order
	return out, nil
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
	ch, err := c.startChange(tx, removed)
	if err != nil {
		return err
	}
	if err := removeObservations(tx, removed); err != nil {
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
	if _, err := tx.Exec(`INSERT INTO scopes (source, scope, status, last_attempt, last_success, error, host_count)
		VALUES (?,?,?,?,?,?,?)
		ON CONFLICT(source, scope) DO UPDATE SET status=excluded.status, last_attempt=excluded.last_attempt,
		  last_success=excluded.last_success, error=excluded.error, host_count=excluded.host_count`,
		source, scope, status, now.Unix(), now.Unix(), errMsg, len(obs)+kept); err != nil {
		return err
	}
	if err := c.finishChange(tx, ch, added); err != nil {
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
	ch, err := c.startChange(tx, removed)
	if err != nil {
		return err
	}
	if err := removeObservations(tx, removed); err != nil {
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
	if err := c.finishChange(tx, ch, nil); err != nil {
		return err
	}
	return tx.Commit()
}

// enumeratedKey is the meta key holding when a Source's projects were last
// enumerated in full, in Unix milliseconds. (Whole seconds would age the
// timestamp by up to a second; a value written in seconds by an older build
// reads as long ago and costs one extra enumeration.)
func enumeratedKey(source string) string { return "enumerated:" + source }

// EnumeratedAt returns when source's GCP folders and organizations were last
// enumerated successfully; zero when never (or before this was recorded).
func (c *Cache) EnumeratedAt(source string) (time.Time, error) {
	var v int64
	err := c.db.QueryRow(`SELECT CAST(value AS INTEGER) FROM meta WHERE key=?`, enumeratedKey(source)).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, err
	}
	return time.UnixMilli(v), nil
}

// enumeratedConfigKey is the meta key holding the hash of the discovery config
// in force when a Source was last enumerated.
func enumeratedConfigKey(source string) string { return "enumerated-config:" + source }

// EnumeratedConfig returns the discovery-config hash recorded with the last
// enumeration of source; empty when none was recorded.
func (c *Cache) EnumeratedConfig(source string) (string, error) {
	var v string
	err := c.db.QueryRow(`SELECT value FROM meta WHERE key=?`, enumeratedConfigKey(source)).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// SetEnumeratedAt records a successful enumeration of source at t, made under
// the discovery config with the given hash. Both are written together.
func (c *Cache) SetEnumeratedAt(source string, t time.Time, configHash string) error {
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, kv := range [][2]string{
		{enumeratedKey(source), strconv.FormatInt(t.UnixMilli(), 10)},
		{enumeratedConfigKey(source), configHash},
	} {
		if _, err := tx.Exec(`INSERT INTO meta (key, value) VALUES (?, ?)
			ON CONFLICT(key) DO UPDATE SET value=excluded.value`, kv[0], kv[1]); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// stateKey is the meta key holding a Source's opaque adapter state.
func stateKey(source string) string { return "state:" + source }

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
	ch, err := c.startChange(tx, removed)
	if err != nil {
		return err
	}
	if err := removeObservations(tx, removed); err != nil {
		return err
	}
	for src := range gone {
		if _, err := tx.Exec(`DELETE FROM scopes WHERE source=?`, src); err != nil {
			return err
		}
		for _, k := range []string{enumeratedKey(src), enumeratedConfigKey(src), stateKey(src)} {
			if _, err := tx.Exec(`DELETE FROM meta WHERE key=?`, k); err != nil {
				return err
			}
		}
	}
	if err := c.finishChange(tx, ch, nil); err != nil {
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
func (c *Cache) Observations() ([]model.Observation, error) {
	all, err := readStored(c.db)
	if err != nil {
		return nil, err
	}
	var out []model.Observation
	for _, s := range all {
		out = append(out, s.obs)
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
		if err := rows.Scan(&s.id, &d); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(d), &s.obs); err != nil {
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
