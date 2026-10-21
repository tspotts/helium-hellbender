// Package materialize owns the derived Host tables: obs_ips, host_members and
// hosts. It keeps them in step with the Observations, inside the same SQLite
// transaction that changes them, so readers see old or new state, never a mix.
//
// The tables live in the Cache's database. This package reads the
// observations table (id, data) and the meta key "priority", and writes
// nothing else.
package materialize

import (
	"database/sql"
	"encoding/json"
	"strings"

	"github.com/tspotts/helium-hellbender/internal/merge"
	"github.com/tspotts/helium-hellbender/internal/model"
)

// Schema creates the tables this package owns.
const Schema = `
CREATE TABLE IF NOT EXISTS hosts (id INTEGER PRIMARY KEY, data TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS host_members (host_id INTEGER NOT NULL, obs_id INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS host_members_obs ON host_members (obs_id);
CREATE TABLE IF NOT EXISTS obs_ips (obs_id INTEGER NOT NULL, ip TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS obs_ips_obs ON obs_ips (obs_id);
CREATE INDEX IF NOT EXISTS obs_ips_ip ON obs_ips (ip);
`

// DB is a *sql.DB or *sql.Tx.
type DB interface {
	QueryRow(query string, args ...any) *sql.Row
	Query(query string, args ...any) (*sql.Rows, error)
	Exec(query string, args ...any) (sql.Result, error)
}

// Stored is an Observation as held in the observations table.
type Stored struct {
	ID  int64
	Obs model.Observation
}

// IDSet is a set of Observation ids.
type IDSet map[int64]bool

// Materializer merges stored Observations into Hosts under a Source priority.
type Materializer struct {
	priority []string
}

// New returns a Materializer merging under the given priority (Source types,
// most preferred first).
func New(priority []string) *Materializer { return &Materializer{priority: priority} }

// SetPriority changes the priority. Hosts built under a different priority
// are rebuilt on the next write or read.
func (m *Materializer) SetPriority(p []string) { m.priority = p }

// Priority returns the priority Hosts are merged under.
func (m *Materializer) Priority() []string { return m.priority }

// layoutVersion changes whenever what hosts, host_members or obs_ips hold
// changes, so Hosts stored under an older layout are rebuilt once.
const layoutVersion = "v4"

// priorityKey names the materialized state: layout plus Source priority.
func (m *Materializer) priorityKey() string {
	return layoutVersion + "|" + strings.Join(m.priority, ",")
}

// rebuildHosts re-derives every merged Host from the stored Observations and
// replaces the materialized Hosts. Callers run it inside the transaction that
// changed the Observations, so readers see old or new state, never a mix.
func (m *Materializer) rebuildHosts(q DB) error {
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
		if err := insertLinks(q, o.ID, o.Obs); err != nil {
			return err
		}
	}
	if err := m.insertMerged(q, all); err != nil {
		return err
	}
	_, err = q.Exec(`INSERT INTO meta (key, value) VALUES ('priority', ?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value`, m.priorityKey())
	return err
}

// insertMerged merges the given Observations and stores the resulting Hosts
// with the ids of the Observations they were built from.
func (m *Materializer) insertMerged(q DB, from []Stored) error {
	obs := make([]model.Observation, len(from))
	for i, s := range from {
		obs[i] = s.Obs
	}
	for _, m := range merge.Merge(obs, m.priority) {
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
			if _, err := q.Exec(`INSERT INTO host_members (host_id, obs_id) VALUES (?,?)`, hostID, from[member].ID); err != nil {
				return err
			}
		}
	}
	return nil
}

func insertLinks(q DB, id int64, o model.Observation) error {
	for _, ip := range merge.LinkIPs(o) {
		if _, err := q.Exec(`INSERT INTO obs_ips (obs_id, ip) VALUES (?,?)`, id, ip); err != nil {
			return err
		}
	}
	return nil
}

func queryIDs[T int64 | string](q DB, query string, args ...any) (map[T]bool, error) {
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
func linkedTo(q DB, seeds IDSet) (IDSet, error) {
	seen := IDSet{}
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

// Change is the state a transaction carries from before its edits to after.
type Change struct {
	full      bool  // the materialized Hosts cannot be updated in place
	oldLinked IDSet // before the edit: the removed Observations and all linked to them
	removed   IDSet
}

// Begin runs before a transaction deletes the given Observations. Anything
// linked to a removed Observation may merge differently afterwards, so its old
// links are recorded while they still exist, and then the removed
// Observations' own links are dropped. The caller deletes the observation rows
// and inserts the new ones, then calls Commit.
func (m *Materializer) Begin(q DB, removed IDSet) (Change, error) {
	ch := Change{removed: removed}
	var have string
	if err := q.QueryRow(`SELECT value FROM meta WHERE key='priority'`).Scan(&have); err != nil || have != m.priorityKey() {
		ch.full = true
	} else {
		linked, err := linkedTo(q, removed)
		if err != nil {
			return ch, err
		}
		ch.oldLinked = linked
	}
	for id := range removed {
		if _, err := q.Exec(`DELETE FROM obs_ips WHERE obs_id=?`, id); err != nil {
			return ch, err
		}
	}
	return ch, nil
}

// Commit brings the materialized Hosts up to date after the edits: the added
// Observations (already in the observations table) are linked, then only
// Observations linked by shared IPs to what was removed or added are
// re-merged, and the Hosts built from them replaced. Other Hosts stay.
func (m *Materializer) Commit(q DB, ch Change, added []Stored) error {
	if ch.full {
		return m.rebuildHosts(q)
	}
	for _, o := range added {
		if err := insertLinks(q, o.ID, o.Obs); err != nil {
			return err
		}
	}
	seeds := IDSet{}
	for id := range ch.oldLinked {
		if !ch.removed[id] {
			seeds[id] = true
		}
	}
	for _, o := range added {
		seeds[o.ID] = true
	}
	affected, err := linkedTo(q, seeds)
	if err != nil {
		return err
	}

	staleHosts := IDSet{}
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

	toMerge := make([]Stored, 0, len(affected))
	for id := range affected {
		var d string
		if err := q.QueryRow(`SELECT data FROM observations WHERE id=?`, id).Scan(&d); err != nil {
			return err
		}
		o := Stored{ID: id}
		if err := json.Unmarshal([]byte(d), &o.Obs); err != nil {
			return err
		}
		toMerge = append(toMerge, o)
	}
	return m.insertMerged(q, toMerge)
}

// Hosts returns the materialized merged Hosts, rebuilding them first when they
// were built under another priority or layout. Provenance Stale flags are not
// stored: they depend on the clock and are applied by the caller.
func (m *Materializer) Hosts(db *sql.DB) ([]model.Host, error) {
	var have string
	err := db.QueryRow(`SELECT value FROM meta WHERE key='priority'`).Scan(&have)
	if err != nil && err != sql.ErrNoRows || have != m.priorityKey() {
		tx, err := db.Begin()
		if err != nil {
			return nil, err
		}
		defer tx.Rollback()
		if err := m.rebuildHosts(tx); err != nil {
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
	}
	rows, err := db.Query(`SELECT data FROM hosts ORDER BY id`)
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

func readStored(q DB) ([]Stored, error) {
	rows, err := q.Query(`SELECT id, data FROM observations ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Stored
	for rows.Next() {
		var s Stored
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
