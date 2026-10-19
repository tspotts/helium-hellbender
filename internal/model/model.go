// Package model holds the domain types shared by Sources, Cache, merge and search.
package model

// Address kinds, in the vocabulary of the address preference list.
const (
	KindAnsibleHost = "ansible_host"
	KindInternal    = "internal"
	KindExternal    = "external"
	KindName        = "name"
)

type Address struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

// Observation is one Source's record of a Host, tagged with Source and Scope.
type Observation struct {
	Source      string            `json:"source"`
	Scope       string            `json:"scope"`
	Name        string            `json:"name"`
	Addresses   []Address         `json:"addresses,omitempty"`
	Labels      []string          `json:"labels,omitempty"`
	Environment string            `json:"environment,omitempty"`
	OS          string            `json:"os,omitempty"`
	SSHUser     string            `json:"ssh_user,omitempty"`
	SSHPort     int               `json:"ssh_port,omitempty"`
	Attributes  map[string]string `json:"attributes,omitempty"`
}

// Provenance records which Observation a Host field came from.
type Provenance struct {
	Source string `json:"source"`
	Scope  string `json:"scope"`
	Name   string `json:"name"`
	Stale  bool   `json:"stale"`
}

// Host is the merged view of one or more Observations.
type Host struct {
	Name        string            `json:"name"`
	Aliases     []string          `json:"aliases"`
	Addresses   []Address         `json:"addresses"`
	Labels      []string          `json:"labels"`
	Environment string            `json:"environment,omitempty"`
	OS          string            `json:"os,omitempty"`
	SSHUser     string            `json:"ssh_user,omitempty"`
	SSHPort     int               `json:"ssh_port,omitempty"`
	Attributes  map[string]string `json:"attributes,omitempty"`
	Sources     []Provenance      `json:"sources"`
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
