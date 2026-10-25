package picker

import (
	"fmt"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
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
				Attributes: map[string]model.Values{"role": {"web"}}}},
		})
	}
	return hs
}

// BenchmarkViewFrameMixed is BenchmarkViewFrame on the golden mixed fixture:
// several Sources and large tiles, whose layout dominates the frame.
func BenchmarkViewFrameMixed(b *testing.B) {
	for _, l := range goldenLayouts {
		b.Run(l.name, func(b *testing.B) {
			m := goldenModel(mixedFixture(), settings.HighlightPlasma, l.layout, 0)
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				m.Phase = i
				m.View(l.width, l.height)
			}
		})
	}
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
