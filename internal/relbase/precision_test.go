package relbase

import (
	"testing"

	"github.com/tspotts/helium-hellbender/internal/engine"
)

// UNVERIFIED: guessed shape ({"status","data":[…]}); only the number handling
// is under test.
func TestNumbersInARowKeepTheirWrittenDigits(t *testing.T) {
	e, err := engine.New(engine.Spec{HostName: "{{ .host }}", Tile: "big={{ .big }}\nhuge={{ .huge }}"})
	if err != nil {
		t.Fatal(err)
	}
	body := []byte(`{"status":"success","data":[{"host":"db1","big":324123446719117280,"huge":12345678901234567890123}]}`)

	obs, err := parse("relbase", body, e.NewCoverage())
	if err != nil {
		t.Fatal(err)
	}
	if len(obs) != 1 {
		t.Fatalf("obs = %+v", obs)
	}
	got := map[string]string{}
	for _, r := range obs[0].Rows {
		got[r.Label] = r.Values.String()
	}
	if got["big"] != "324123446719117280" || got["huge"] != "12345678901234567890123" {
		t.Errorf("rows = %+v", obs[0].Rows)
	}
}
