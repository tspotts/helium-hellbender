// Package model holds the domain types shared by Sources, Cache, merge and search.
package model

import (
	"encoding/json"
	"net/netip"
	"strings"
	"time"
)

// Address kinds, in the vocabulary of the address preference list.
const (
	KindAnsibleHost = "ansible_host"
	KindInternal    = "internal"
	KindExternal    = "external"
	KindName        = "name"
)

// Values are the one or more values of an Attribute. They are a JSON string
// when there is one value and a JSON array when there are several.
type Values []string

// MarshalJSON writes one value as a string and any other count as an array.
func (v Values) MarshalJSON() ([]byte, error) {
	if len(v) == 1 {
		return json.Marshal(v[0])
	}
	if len(v) == 0 {
		return []byte("[]"), nil
	}
	return json.Marshal([]string(v))
}

// UnmarshalJSON reads either a string or an array of strings.
func (v *Values) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		return nil
	}
	var one string
	if err := json.Unmarshal(b, &one); err == nil {
		*v = Values{one}
		return nil
	}
	var many []string
	if err := json.Unmarshal(b, &many); err != nil {
		return err
	}
	*v = many
	return nil
}

// String is the values joined by ", ": a single value as it is.
func (v Values) String() string { return strings.Join(v, ", ") }

// Address is one way to reach a Host: a kind (the Kind constants) and a value.
type Address struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

// ScopeFilter reports whether a Scope should be fetched; adapters skip the
// Scopes it rejects without touching the network or disk.
type ScopeFilter func(scope string) bool

// ScopeKey names one Scope: its Scope name is only unique within its Source.
type ScopeKey struct {
	Source string
	Scope  string
}

// ScopeResult is one Scope's outcome from a Source adapter.
type ScopeResult struct {
	Scope  string
	Status string // StatusOK, StatusPartial or StatusFailed
	Err    string
	// Warnings are caveats on a Scope that synced ok, such as a Template that
	// matched nothing for any Host. They show in Sync output and the log and
	// never change the Scope's status.
	Warnings     []string
	Observations []Observation
	// UnreachableZones are GCP zones the API could not answer for (partial
	// success); their previously cached Observations must be retained. Other
	// adapters leave it empty.
	UnreachableZones []string
	// Duration is how long the adapter spent fetching this Scope (its Sync
	// duration), whatever the outcome. Writing to the Cache is not included.
	Duration time.Duration
}

// Fetched is what an adapter reports for one Source: the Scopes it fetched,
// which Scopes exist (fetched or not, so a Scope that was not due still counts
// as present), and whether Exists is the Source's whole Scope set. Only an
// authoritative set lets Sync prune the Scopes absent from it.
type Fetched struct {
	Results       []ScopeResult
	Exists        []string
	Authoritative bool
}

// Progress reports a Sync under way. A Source sends one event with Planned
// set once it knows how many Scopes it will fetch, then one with Scope set
// as each finishes. Events may arrive from several goroutines.
type Progress struct {
	Source  string
	Planned int
	Scope   ScopeResult
}

// Row is one stored Tile row: the label and values a Source's row Template
// rendered, and the Row group it belongs to. The Cache keeps no raw response, so
// the rendered rows are what a tile draws and a Filter term matches.
type Row struct {
	Label  string `json:"label"`
	Values Values `json:"values"`
	Group  string `json:"group,omitempty"`
}

// AddressOfKey is the Address a Merge key stands for: a key that is an IP
// address or a dotted name, with the kind taken from the value (ADR 0007). Any
// other key links Observations but is never an Address.
func AddressOfKey(key string) (Address, bool) {
	if p, err := netip.ParseAddr(strings.Trim(key, "[]")); err == nil {
		kind := KindExternal
		if p.IsPrivate() || p.IsLoopback() || p.IsLinkLocalUnicast() {
			kind = KindInternal
		}
		return Address{Kind: kind, Value: p.String()}, true
	}
	if strings.Contains(key, ".") && !strings.ContainsAny(key, " \t/") {
		return Address{Kind: KindName, Value: key}, true
	}
	return Address{}, false
}

// Observation is one Source's record of a Host, tagged with Source and Scope.
//
// An Observation the Template engine rendered is Templated: it carries Keys
// (its Merge keys) and Rows, and Merge links it through Keys alone. The other
// Observations still come from a Source's hardcoded extraction and carry
// Attributes and Labels instead, linked by their Addresses and name; the
// extraction of each moves to Templates in turn.
type Observation struct {
	Source     string `json:"source"`
	SourceType string `json:"source_type,omitempty"` // inventory, chef, gcp or relbase; orders Source tiles in that order (merge.tileOrder)
	// SourceOrder is the position of the Source's [[source]] entry in the
	// config, earliest first, stamped by Sync. It decides whose name and
	// Address win (Source order).
	SourceOrder int               `json:"source_order,omitempty"`
	Templated   bool              `json:"templated,omitempty"`
	Keys        []string          `json:"keys,omitempty"`
	Rows        []Row             `json:"rows,omitempty"`
	Scope       string            `json:"scope"`
	Project     string            `json:"project,omitempty"` // GCP project ID; implied domain c.<project>.internal for conflict checks
	Name        string            `json:"name"`
	Addresses   []Address         `json:"addresses,omitempty"`
	Labels      []string          `json:"labels,omitempty"` // GCP instance labels; no other Source has any
	Attributes  map[string]Values `json:"attributes,omitempty"`
}

// Provenance records which Observation a Host field came from.
type Provenance struct {
	Source     string `json:"source"`
	SourceType string `json:"source_type,omitempty"`
	Scope      string `json:"scope"`
	Name       string `json:"name"`
	Stale      bool   `json:"stale"`
	// Rows and Keys are the stored rows and Merge keys of a Templated
	// Observation.
	Rows []Row    `json:"rows,omitempty"`
	Keys []string `json:"keys,omitempty"`
	// Addresses and Labels are this Source's own; the Host's are their union.
	Addresses  []Address         `json:"addresses,omitempty"`
	Labels     []string          `json:"labels,omitempty"`
	Attributes map[string]Values `json:"attributes,omitempty"`
}

// Attrs is the Source's name-and-values view for the tile and for Filter
// terms: its Attributes, with each stored Row added under its label (values of
// rows sharing a label are joined).
func (p Provenance) Attrs() map[string]Values {
	if len(p.Rows) == 0 {
		return p.Attributes
	}
	out := make(map[string]Values, len(p.Attributes)+len(p.Rows))
	for k, v := range p.Attributes {
		out[k] = v
	}
	for _, r := range p.Rows {
		out[r.Label] = append(out[r.Label], r.Values...)
	}
	return out
}

// Host is the merged view of one or more Observations.
type Host struct {
	Name        string       `json:"name"`
	Aliases     []string     `json:"aliases"`
	Addresses   []Address    `json:"addresses"`
	Labels      []string     `json:"labels"`
	Sources     []Provenance `json:"sources"`
	Unaddressed bool         `json:"unaddressed,omitempty"`
}

// PrimaryAddress is the first address, or the name when none exists.
func (h Host) PrimaryAddress() string {
	if len(h.Addresses) > 0 {
		return h.Addresses[0].Value
	}
	return h.Name
}

// ScopeStatus values.
const (
	StatusOK      = "ok"
	StatusPartial = "partial"
	StatusFailed  = "failed"
)

// Label formats one label as key=value, the only form Sources emit.
func Label(key, value string) string { return key + "=" + value }
