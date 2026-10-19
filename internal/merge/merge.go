// Package merge derives Hosts from Observations.
package merge

import (
	"sort"
	"strings"

	"github.com/tspotts/helium-hellbender/internal/model"
)

// StaleFunc reports whether an Observation's Scope is Stale.
type StaleFunc func(source, scope string) bool

// Hosts derives Hosts from Observations. For now each Observation becomes
// exactly one Host; cross-Source merging arrives in a later slice.
func Hosts(obs []model.Observation, stale StaleFunc) []model.Host {
	hosts := make([]model.Host, 0, len(obs))
	for _, o := range obs {
		h := model.Host{
			Name:        strings.TrimSuffix(strings.ToLower(o.Name), "."),
			Aliases:     []string{},
			Addresses:   append([]model.Address{}, o.Addresses...),
			Labels:      append([]string{}, o.Labels...),
			Environment: o.Environment,
			OS:          o.OS,
			SSHUser:     o.SSHUser,
			SSHPort:     o.SSHPort,
			Attributes:  o.Attributes,
			Sources: []model.Provenance{{
				Source: o.Source, Scope: o.Scope, Name: o.Name,
				Stale: stale != nil && stale(o.Source, o.Scope),
			}},
		}
		hosts = append(hosts, h)
	}
	sort.SliceStable(hosts, func(i, j int) bool { return hosts[i].Name < hosts[j].Name })
	return hosts
}
