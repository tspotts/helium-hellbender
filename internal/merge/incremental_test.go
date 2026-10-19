package merge

import (
	"fmt"
	"math/rand"
	"reflect"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
)

func TestComponentFollowsSharedIPs(t *testing.T) {
	obs := []model.Observation{
		inv("a", addr(model.KindInternal, "10.0.0.1")),
		inv("b", addr(model.KindInternal, "10.0.0.1"), addr(model.KindExternal, "8.8.8.8")),
		inv("c", addr(model.KindExternal, "8.8.8.8")),
		inv("d", addr(model.KindInternal, "10.0.0.9")),
		inv("e"),
	}
	if got := Component(obs, []int{0}); !reflect.DeepEqual(got, []int{0, 1, 2}) {
		t.Fatalf("component of a = %v, want [0 1 2]", got)
	}
	if got := Component(obs, []int{3, 4}); !reflect.DeepEqual(got, []int{3, 4}) {
		t.Fatalf("component of d and e = %v, want [3 4]", got)
	}
}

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

// randomObservations draws from small pools so names, IPs and projects collide.
func randomObservations(r *rand.Rand, n int) []model.Observation {
	var out []model.Observation
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("h%d", r.Intn(6))
		var o model.Observation
		switch r.Intn(3) {
		case 0:
			o = gcp(fmt.Sprintf("p%d", r.Intn(3)), name, "", "")
		case 1:
			o = chef(name, "")
		default:
			o = inv(name)
		}
		for k := r.Intn(3); k > 0; k-- {
			kind := model.KindInternal
			if r.Intn(3) == 0 {
				kind = model.KindExternal
			}
			o.Addresses = append(o.Addresses, addr(kind, fmt.Sprintf("10.0.0.%d", 1+r.Intn(8))))
		}
		out = append(out, o)
	}
	return out
}

// Merging each component on its own must give the Hosts of merging everything.
func TestComponentwiseMergeEqualsFullMerge(t *testing.T) {
	for seed := int64(0); seed < 300; seed++ {
		r := rand.New(rand.NewSource(seed))
		obs := randomObservations(r, 2+r.Intn(14))
		var parts []model.Host
		seen := map[int]bool{}
		for i := range obs {
			if seen[i] {
				continue
			}
			var sub []model.Observation
			for _, j := range Component(obs, []int{i}) {
				seen[j] = true
				sub = append(sub, obs[j])
			}
			parts = append(parts, Hosts(sub, defaultPriority)...)
		}
		SortHosts(parts)
		if want := Hosts(obs, defaultPriority); !reflect.DeepEqual(parts, want) {
			t.Fatalf("seed %d: componentwise merge differs from full merge\n got %+v\nwant %+v", seed, parts, want)
		}
	}
}
