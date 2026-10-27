package picker_test

import (
	"testing"

	"github.com/tspotts/helium-hellbender/internal/perfbase"
)

// A Picker frame must not allocate more than the Performance Baseline allows.
// Allocations are deterministic, so this runs on every make check; the time
// and heap limits are in make perf.
func TestFrameAllocationsStayWithinThePerformanceBaseline(t *testing.T) {
	base, err := perfbase.Load("../../perf/baseline.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range perfbase.Frames() {
		t.Run(f.Name, func(t *testing.T) {
			rec, ok := base.Scenarios[f.Name]
			if !ok {
				t.Fatalf("%s is not in the Performance Baseline (make perf-update)", f.Name)
			}
			i := 0
			got := testing.AllocsPerRun(50, func() { f.Draw(i); i++ })
			if limit := float64(perfbase.Ceiling(rec.AllocsPerOp, perfbase.AllocsMarginPct)); got > limit {
				t.Errorf("%.0f allocs per frame, over the Baseline's %d + %d%% = %.0f", got, rec.AllocsPerOp, perfbase.AllocsMarginPct, limit)
			}
		})
	}
}
