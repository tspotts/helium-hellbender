// Package materialize owns the derived Host tables: obs_links, host_members
// and hosts. It keeps them in step with the Observations, inside the same
// SQLite transaction that changes them, so readers see old or new state, never
// a mix.
//
// The tables live in the Cache's database. This package reads the
// observations table (id, data) and the meta key "hosts_layout", and writes
// nothing else.
package materialize

import (
	"database/sql"
	"encoding/json/v2"
	"errors"

	"github.com/tspotts/helium-hellbender/internal/jsonx"
	"github.com/tspotts/helium-hellbender/internal/merge"
	"github.com/tspotts/helium-hellbender/internal/model"
)

// Schema creates the tables this package owns. obs_links holds each
// Observation's link keys (merge.LinkKeys: IP addresses and qualified names);
// obs_ips was its name while only IPs linked, and is dropped.
const Schema = `
CREATE TABLE IF NOT EXISTS hosts (id INTEGER PRIMARY KEY, data TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS host_members (host_id INTEGER NOT NULL, obs_id INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS host_members_obs ON host_members (obs_id);
DROP TABLE IF EXISTS obs_ips;
CREATE TABLE IF NOT EXISTS obs_links (obs_id INTEGER NOT NULL, link TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS obs_links_obs ON obs_links (obs_id);
CREATE INDEX IF NOT EXISTS obs_links_link ON obs_links (link);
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

// Materializer merges stored Observations into Hosts.
type Materializer struct{}

// New returns a Materializer.
func New() *Materializer { return &Materializer{} }

// layoutVersion changes whenever what hosts, host_members or obs_links hold
// changes, so Hosts stored under an older layout are rebuilt once. v6: names
// became link keys.
const layoutVersion = "v6"

// rebuildHosts re-derives every merged Host from the stored Observations and
// replaces the materialized Hosts. Callers run it inside the transaction that
// changed the Observations, so readers see old or new state, never a mix.
func (m *Materializer) rebuildHosts(q DB) error {
	all, err := readStored(q)
	if err != nil {
		return err
	}
	for _, t := range []string{"hosts", "host_members", "obs_links"} {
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
	_, err = q.Exec(`INSERT INTO meta (key, value) VALUES ('hosts_layout', ?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value`, layoutVersion)
	return err
}

// insertMerged merges the given Observations and stores the resulting Hosts
// with the ids of the Observations they were built from.
func (m *Materializer) insertMerged(q DB, from []Stored) error {
	obs := make([]model.Observation, len(from))
	for i, s := range from {
		obs[i] = s.Obs
	}
	for _, m := range merge.Merge(obs) {
		b, err := jsonx.Marshal(m.Host)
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

// insertLinks stores the keys (IPs and qualified names) through which the
// Observation links to others.
func insertLinks(q DB, id int64, o model.Observation) error {
	for _, key := range merge.LinkKeys(o) {
		if _, err := q.Exec(`INSERT INTO obs_links (obs_id, link) VALUES (?,?)`, id, key); err != nil {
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
// shared keys, directly or not, reading only the links involved.
func linkedTo(q DB, seeds IDSet) (IDSet, error) {
	seen := IDSet{}
	seenKey := map[string]bool{}
	var queue []int64
	for id := range seeds {
		seen[id] = true
		queue = append(queue, id)
	}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		keys, err := queryIDs[string](q, `SELECT link FROM obs_links WHERE obs_id=?`, id)
		if err != nil {
			return nil, err
		}
		for key := range keys {
			if seenKey[key] {
				continue
			}
			seenKey[key] = true
			sharing, err := queryIDs[int64](q, `SELECT obs_id FROM obs_links WHERE link=?`, key)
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
	if err := q.QueryRow(`SELECT value FROM meta WHERE key='hosts_layout'`).Scan(&have); err != nil || have != layoutVersion {
		ch.full = true
	} else {
		linked, err := linkedTo(q, removed)
		if err != nil {
			return ch, err
		}
		ch.oldLinked = linked
	}
	for id := range removed {
		if _, err := q.Exec(`DELETE FROM obs_links WHERE obs_id=?`, id); err != nil {
			return ch, err
		}
	}
	return ch, nil
}

// Commit brings the materialized Hosts up to date after the edits: the added
// Observations (already in the observations table) are linked, then only
// Observations linked by shared keys to what was removed or added are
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
// were built under another layout. Provenance Stale flags are not
// stored: they depend on the clock and are applied by the caller.
func (m *Materializer) Hosts(db *sql.DB) ([]model.Host, error) {
	var have string
	err := db.QueryRow(`SELECT value FROM meta WHERE key='hosts_layout'`).Scan(&have)
	if err != nil && !errors.Is(err, sql.ErrNoRows) || have != layoutVersion {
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
