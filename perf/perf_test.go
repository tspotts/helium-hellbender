//go:build hhperf

// Package perf holds the Performance Baseline check: every scenario in
// perfbase is measured and held to the limits in baseline.json. It is outside
// make check because benchmarks are slow and their time is noisy; run it with
// make perf, and re-record the Baseline with make perf-update.
package perf

import (
	"flag"
	"runtime"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/perfbase"
)

var update = flag.Bool("update", false, "record the Performance Baseline from this run")

const baselinePath = "baseline.json"

func measure(t *testing.T) (map[string]perfbase.Figures, int64) {
	t.Helper()
	got := map[string]perfbase.Figures{}
	for name, fn := range perfbase.Benchmarks() {
		r := testing.Benchmark(fn)
		got[name] = perfbase.Figures{AllocsPerOp: r.AllocsPerOp(), BytesPerOp: r.AllocedBytesPerOp(), NsPerOp: r.NsPerOp()}
	}
	return got, perfbase.HeapBytes(t)
}

func TestPerformanceBaseline(t *testing.T) {
	got, heap := measure(t)
	if *update {
		f := perfbase.File{RecordedOn: runtime.GOOS + "/" + runtime.GOARCH, Scenarios: got, HeapBytes: heap}
		if err := f.Save(baselinePath); err != nil {
			t.Fatal(err)
		}
		return
	}
	base, err := perfbase.Load(baselinePath)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range base.Names() {
		rec, g := base.Scenarios[name], got[name]
		if _, ok := got[name]; !ok {
			t.Errorf("%s is in the Baseline but no longer measured (make perf-update)", name)
			continue
		}
		check := func(what string, got, rec int64, pct int) {
			if limit := perfbase.Ceiling(rec, pct); got > limit {
				t.Errorf("%s: %s %d, over the Baseline's %d + %d%% = %d", name, what, got, rec, pct, limit)
			}
		}
		check("allocs/op", g.AllocsPerOp, rec.AllocsPerOp, perfbase.AllocsMarginPct)
		check("B/op", g.BytesPerOp, rec.BytesPerOp, perfbase.BytesMarginPct)
		check("ns/op", g.NsPerOp, rec.NsPerOp, perfbase.NsMarginPct)
	}
	for name := range got {
		if _, ok := base.Scenarios[name]; !ok {
			t.Errorf("%s is measured but not in the Baseline (make perf-update)", name)
		}
	}
	if limit := perfbase.Ceiling(base.HeapBytes, perfbase.HeapMarginPct); heap > limit {
		t.Errorf("loaded Cache heap %d bytes, over the Baseline's %d + %d%% = %d", heap, base.HeapBytes, perfbase.HeapMarginPct, limit)
	}
}
