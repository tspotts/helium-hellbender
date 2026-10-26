// Package perfbase holds the Performance Baseline: the fixture it is measured
// on, the scenarios measured, and the committed limits they are held to. It is
// imported only by tests and by the perf runner, never by the hh binary.
package perfbase

import (
	"fmt"

	"github.com/tspotts/helium-hellbender/internal/merge"
	"github.com/tspotts/helium-hellbender/internal/model"
)

// Hosts is the size of the fixture Cache the Baseline is measured on, as in
// the ADR 0004 measurements.
const Hosts = 600

// Observations is n Hosts' worth of Observations: every Host is in Relbase,
// every second one also in Chef and every third also in GCP, so the merge has
// real clusters to build.
func Observations(n int) []model.Observation {
	var obs []model.Observation
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("host%04d.prod.example.com", i)
		obs = append(obs, model.Observation{
			Source: "relbase", SourceType: "relbase", Scope: "prod", Name: name,
			Attributes: map[string]model.Values{
				"role":        {"db"},
				"tablet_type": {"primary"},
				"shard":       {fmt.Sprintf("payments-%02d", i%32)},
			},
		})
		if i%2 == 0 {
			obs = append(obs, model.Observation{
				Source: "chef", SourceType: "chef", Scope: "prod", Name: name,
				Addresses: []model.Address{{Kind: "ip", Value: fmt.Sprintf("10.1.%d.%d", i/250, i%250)}},
				Attributes: map[string]model.Values{
					"environment": {"production"},
					"roles":       {"base", "mysql", "monitoring"},
				},
			})
		}
		if i%3 == 0 {
			obs = append(obs, model.Observation{
				Source: "gcp", SourceType: "gcp", Scope: "proj-a", Project: "proj-a", Name: name,
				Addresses: []model.Address{{Kind: "ip", Value: fmt.Sprintf("10.2.%d.%d", i/250, i%250)}},
				Labels:    []string{"env=prod", "team=data"},
				Attributes: map[string]model.Values{
					"zone":         {"us-central1-a"},
					"machine_type": {"n2-standard-8"},
				},
			})
		}
	}
	return obs
}

// MergedHosts is the Hosts of Observations(n).
func MergedHosts(n int) []model.Host { return merge.Hosts(Observations(n)) }
