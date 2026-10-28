package picker

import (
	"fmt"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/model/modeltest"
	"github.com/tspotts/helium-hellbender/internal/search"
	"github.com/tspotts/helium-hellbender/internal/settings"
)

// benchHosts is n Relbase-like Hosts, all of whose names the query "relbase" matches.
func benchHosts(n int) []model.Host {
	var hs []model.Host
	for i := 1; i <= n; i++ {
		hs = append(hs, model.Host{
			Name: fmt.Sprintf("relbase-%03d.prod.example.com", i),
			Sources: []model.Provenance{{Source: "relbase", SourceType: "relbase", Scope: "prod",
				Rows: modeltest.AttrRows(map[string]model.Values{"role": {"web"}})}},
		})
	}
	return hs
}

// BenchmarkViewFrame is the cost of one View of a screenful of Hosts: idle
// (the default Highlight, nothing matching), and animated styles with every
// visible Host matching, each frame at the next Phase as the driver ticks.
// Run: go test ./internal/picker -run '^$' -bench ViewFrame -benchmem
func BenchmarkViewFrame(b *testing.B) {
	hs := benchHosts(30)
	for _, c := range []struct {
		name      string
		query     string
		highlight settings.Highlight
	}{
		{"idle", "", settings.DefaultHighlight},
		{"rainbow", "relbase", settings.HighlightRainbow},
		{"plasma", "relbase", settings.HighlightPlasma},
	} {
		b.Run(c.name, func(b *testing.B) {
			m := New(func(q string) []model.Host { return search.Run(hs, search.Parse(q)) }, c.query)
			m.Options.Highlight = c.highlight
			m.Options.Layout = settings.LayoutSideBySide
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				m.Phase = i
				m.View(120, 30)
			}
		})
	}
}

// denseHosts is n Hosts shaped like a real Cache (#283): long FQDNs, three
// Sources and about 16 labels and attributes each, with "dbpaymentsshard" in
// the name and in several values. The first match of them are the ones the
// Query matches; the rest are other fleets.
func denseHosts(n, match int) []model.Host {
	var hs []model.Host
	for i := 0; i < n; i++ {
		fleet := "webfrontend"
		if i < match {
			fleet = "dbpaymentsshard"
		}
		name := fmt.Sprintf("%s%03da.us-central1-a.c.etsy-vitess-prod.internal", fleet, i)
		hs = append(hs, model.Host{
			Name:    name,
			Aliases: []string{fmt.Sprintf("%s%03da", fleet, i)},
			Sources: []model.Provenance{
				{Source: "chef", SourceType: "chef", Scope: "chef",
					Addresses: []model.Address{{Kind: model.KindInternal, Value: fmt.Sprintf("10.248.%d.%d", i/250, i%250)}},
					Rows: modeltest.AttrRows(map[string]model.Values{"platform_version": {"22.04"}, "policy_group": {"stable"},
						"policy_name": {fleet}})},
				{Source: "gcp", SourceType: "gcp", Scope: "etsy-vitess-prod",
					Rows: modeltest.RowsOf(map[string]model.Values{"instance_id": {fmt.Sprint(324123446719117280 + i)},
						"machine_type": {"n2-highmem-16"}, "project": {"etsy-vitess-prod"}, "zone": {"us-central1-a"}}, "cluster="+fleet, "cost_center=syseng", "dataset="+fleet,
						"goog-terraform-provisioned=true", "keyspace=etsy_payments_shard", "lifecycle=production", "team=storage")},
				{Source: "relbase", SourceType: "relbase", Scope: "relbase",
					Rows: modeltest.GroupedRows(map[string]model.Values{"dataset": {"etsy_payments_shard_-06"},
						"db": {"vitess_native__etsy_payments_shard__-06_A"}, "db_class": {"etsy_payments_shard"},
						"enabled": {"true"}, "is_vitess_native": {"true"}, "keyrange": {"-06"}, "side": {"A"},
						"tablet_type": {"master"}, "zone": {"us-central1-a"}}, "database", "db", "keyrange", "tablet_type")},
			},
		})
	}
	return hs
}

// BenchmarkViewFrameDense is the cost of one animated View of the #283
// scenario: 600 Hosts, 120 matching, 160x40, side-by-side, plasma. The 30-Host
// BenchmarkViewFrame under-reports it: a full screen costs much more.
// Run: go test ./internal/picker -run '^$' -bench ViewFrameDense -benchmem
func BenchmarkViewFrameDense(b *testing.B) {
	hs := denseHosts(600, 120)
	m := New(func(q string) []model.Host { return search.Run(hs, search.Parse(q)) }, "dbpaymentsshard")
	m.Options.Highlight = settings.HighlightPlasma
	m.Options.Layout = settings.LayoutSideBySide
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		m.Phase = i
		m.View(160, 40)
	}
}

// BenchmarkViewFrameMixed is BenchmarkViewFrame on the mixed golden fixture:
// several Sources and large tiles, in both Layouts, so the tile layout is
// measured every frame.
// Run: go test ./internal/picker -run '^$' -bench ViewFrameMixed -benchmem
func BenchmarkViewFrameMixed(b *testing.B) {
	for _, l := range []struct {
		name          string
		query         string // "second" matches inside the selected Host's tile
		layout        settings.Layout
		width, height int
	}{
		{"side-by-side", "name:db source:gcp", settings.LayoutSideBySide, 120, 30},
		{"stacked", "name:db source:gcp", settings.LayoutStacked, 80, 24},
		{"side-by-side-matched", "second", settings.LayoutSideBySide, 120, 30},
		{"stacked-matched", "second", settings.LayoutStacked, 80, 24},
	} {
		b.Run(l.name, func(b *testing.B) {
			f := mixedFixture()
			f.query = l.query
			m := goldenModel(f, settings.HighlightPlasma, l.layout, 0)
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				m.Phase = i
				m.View(l.width, l.height)
			}
		})
	}
}
