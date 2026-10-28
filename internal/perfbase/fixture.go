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

// Observations is n Hosts' worth of Templated Observations: every Host is in
// Relbase, every second one also in Chef and every third also in GCP, so the
// merge has real clusters to build. Each carries its Merge keys (the name, and
// an IP address for Chef and GCP) and its stored rows, as the Template engine
// renders them.
func Observations(n int) []model.Observation {
	var obs []model.Observation
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("host%04d.prod.example.com", i)
		obs = append(obs, templated(model.Observation{
			Source: "relbase", SourceType: "relbase", Scope: "prod", Name: name,
			Rows: []model.Row{
				{Label: "role", Values: model.Values{"db"}},
				{Label: "shard", Values: model.Values{fmt.Sprintf("payments-%02d", i%32)}},
				{Label: "tablet_type", Values: model.Values{"primary"}, Group: "database"},
			},
		}, name))
		if i%2 == 0 {
			ip := fmt.Sprintf("10.1.%d.%d", i/250, i%250)
			obs = append(obs, templated(model.Observation{
				Source: "chef", SourceType: "chef", Scope: "prod", Name: name,
				Rows: []model.Row{
					{Label: "environment", Values: model.Values{"production"}},
					{Label: "roles", Values: model.Values{"base", "mysql", "monitoring"}},
				},
			}, name, ip))
		}
		if i%3 == 0 {
			ip := fmt.Sprintf("10.2.%d.%d", i/250, i%250)
			obs = append(obs, templated(model.Observation{
				Source: "gcp", SourceType: "gcp", Scope: "proj-a", Project: "proj-a", Name: name,
				Rows: []model.Row{
					{Label: "machine_type", Values: model.Values{"n2-standard-8"}},
					{Label: "zone", Values: model.Values{"us-central1-a"}},
					{Label: "env", Values: model.Values{"prod"}, Group: "labels"},
					{Label: "team", Values: model.Values{"data"}, Group: "labels"},
				},
			}, name, ip))
		}
	}
	return obs
}

// templated marks o as a Templated Observation linked by keys, with the
// Address each key stands for, as the Template engine produces it.
func templated(o model.Observation, keys ...string) model.Observation {
	o.Templated = true
	o.Keys = keys
	for _, k := range keys {
		if a, ok := model.AddressOfKey(k); ok {
			o.Addresses = append(o.Addresses, a)
		}
	}
	return o
}

// MergedHosts is the Hosts of Observations(n).
func MergedHosts(n int) []model.Host { return merge.Hosts(Observations(n)) }
