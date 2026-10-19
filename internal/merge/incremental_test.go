package merge

import (
	"reflect"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
)

func TestMergeReportsMembersAsInputIndexes(t *testing.T) {
	obs := []model.Observation{
		inv("zed", addr(model.KindInternal, "10.0.0.2")),
		inv("web1.example.com", addr(model.KindInternal, "10.0.0.1")),
		chef("web1", "10.0.0.1"),
	}
	got := map[string][]int{}
	for _, m := range Merge(obs, defaultPriority) {
		got[m.Host.Name] = m.Members
	}
	want := map[string][]int{"zed": {0}, "web1.example.com": {1, 2}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("members = %v, want %v", got, want)
	}
}
