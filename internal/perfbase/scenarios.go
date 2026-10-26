package perfbase

import (
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/tspotts/helium-hellbender/internal/cache"
	"github.com/tspotts/helium-hellbender/internal/merge"
	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/picker"
	"github.com/tspotts/helium-hellbender/internal/search"
	"github.com/tspotts/helium-hellbender/internal/settings"
)

// Frame is one Picker frame over the fixture Hosts, drawn at the next Phase
// each call.
type Frame struct {
	Name string
	Draw func(i int)
}

// Frames are the Picker scenarios: idle with the default Highlight, and the
// Animated Highlights with every visible Host matching.
func Frames() []Frame {
	hs := MergedHosts(Hosts)
	var out []Frame
	for _, c := range []struct {
		name      string
		query     string
		highlight settings.Highlight
	}{
		{"picker/frame/idle", "", settings.DefaultHighlight},
		{"picker/frame/rainbow", "host", settings.HighlightRainbow},
		{"picker/frame/plasma", "host", settings.HighlightPlasma},
	} {
		m := picker.New(func(q string) []model.Host { return search.Run(hs, search.Parse(q)) }, c.query)
		m.Options.Highlight = c.highlight
		m.Options.Layout = settings.LayoutSideBySide
		out = append(out, Frame{Name: c.name, Draw: func(i int) {
			m.Phase = i
			m.View(160, 40)
		}})
	}
	return out
}

// Benchmarks are every scenario the Baseline records, by name.
func Benchmarks() map[string]func(b *testing.B) {
	bs := map[string]func(b *testing.B){}
	for _, f := range Frames() {
		bs[f.Name] = func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				f.Draw(i)
			}
		}
	}
	hs := MergedHosts(Hosts)
	bs["search/run"] = func(b *testing.B) {
		q := search.Parse("db payments")
		b.ReportAllocs()
		for b.Loop() {
			search.Run(hs, q)
		}
	}
	obs := Observations(Hosts)
	bs["merge/hosts"] = func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			merge.Hosts(obs)
		}
	}
	bs["cache/load"] = func(b *testing.B) {
		path := populatedCache(b)
		b.ReportAllocs()
		for b.Loop() {
			c, err := cache.Open(path)
			if err != nil {
				b.Fatal(err)
			}
			if _, err := c.Hosts(); err != nil {
				b.Fatal(err)
			}
			c.Close()
		}
	}
	return bs
}

// populatedCache writes the fixture Observations into a Cache file and
// returns its path.
func populatedCache(tb testing.TB) string {
	tb.Helper()
	path := filepath.Join(tb.TempDir(), "cache.db")
	c, err := cache.Open(path)
	if err != nil {
		tb.Fatal(err)
	}
	defer c.Close()
	byScope := map[[2]string][]model.Observation{}
	for _, o := range Observations(Hosts) {
		k := [2]string{o.Source, o.Scope}
		byScope[k] = append(byScope[k], o)
	}
	for k, obs := range byScope {
		res := model.ScopeResult{Scope: k[1], Status: model.StatusOK, Observations: obs}
		if err := c.ApplyScope(k[0], res, time.Unix(1_700_000_000, 0)); err != nil {
			tb.Fatal(err)
		}
	}
	return path
}

// HeapBytes is the heap a Cache of Hosts holds once loaded, after a GC.
func HeapBytes(tb testing.TB) int64 {
	tb.Helper()
	path := populatedCache(tb)
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	c, err := cache.Open(path)
	if err != nil {
		tb.Fatal(err)
	}
	hs, err := c.Hosts()
	if err != nil {
		tb.Fatal(err)
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	runtime.KeepAlive(hs)
	c.Close()
	return int64(after.HeapAlloc) - int64(before.HeapAlloc)
}
