package perfbase

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"os"
	"sort"
)

// Margins over the recorded figure that still pass. Allocations and bytes are
// deterministic, so the margin is tight; time depends on the machine, so its
// margin only catches gross regressions.
const (
	AllocsMarginPct = 10
	BytesMarginPct  = 10
	HeapMarginPct   = 10
	NsMarginPct     = 100
)

// Figures is what one scenario cost per operation when the Baseline was recorded.
type Figures struct {
	AllocsPerOp int64 `json:"allocs_per_op"`
	BytesPerOp  int64 `json:"bytes_per_op"`
	NsPerOp     int64 `json:"ns_per_op"`
}

// File is the committed Performance Baseline.
type File struct {
	// RecordedOn says which machine the time figures belong to.
	RecordedOn string `json:"recorded_on"`
	// Scenarios maps a scenario name to its recorded figures.
	Scenarios map[string]Figures `json:"scenarios"`
	// HeapBytes is the heap a loaded Cache of Hosts holds, after a GC.
	HeapBytes int64 `json:"heap_bytes"`
}

// Load reads the Baseline at path.
func Load(path string) (File, error) {
	var f File
	b, err := os.ReadFile(path)
	if err != nil {
		return f, fmt.Errorf("performance baseline: %w (record it with just perf-update)", err)
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return f, fmt.Errorf("performance baseline %s: %w", path, err)
	}
	return f, nil
}

// Save writes f to path, scenarios in name order, for a reviewable diff.
func (f File) Save(path string) error {
	b, err := json.Marshal(f, jsontext.WithIndent("  "), json.Deterministic(true))
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

// Ceiling is the most a figure recorded as base may reach and still pass.
func Ceiling(base int64, marginPct int) int64 { return base + base*int64(marginPct)/100 }

// Names returns the scenario names in f, sorted.
func (f File) Names() []string {
	var ns []string
	for n := range f.Scenarios {
		ns = append(ns, n)
	}
	sort.Strings(ns)
	return ns
}
