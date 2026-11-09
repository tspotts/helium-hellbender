package gcp_test

import (
	"testing"

	"github.com/tspotts/helium-hellbender/internal/engine"
	"github.com/tspotts/helium-hellbender/internal/gcp"
)

// UNVERIFIED: guessed shape. Compute does send "id" as a string; the number
// stands in for any 19-digit value a Template may print.
func TestNumbersInAnInstanceKeepTheirWrittenDigits(t *testing.T) {
	f := newFake(t)
	f.json(instancesPath("proj-a"), 200, `{"items":{"zones/us-central1-a":{"instances":[
		{"name":"web-1","status":"RUNNING","big":324123446719117280,"huge":12345678901234567890123,"exp":1e400}]}}}`)
	e, err := engine.New(engine.Spec{HostName: "{{ .name }}", Tile: "big={{ .big }}\nhuge={{ .huge }}\nexp={{ .exp }}"})
	if err != nil {
		t.Fatal(err)
	}

	res := fetch(t, gcp.Options{Projects: []string{"proj-a"}, Engine: e}, f.client())

	if len(res.Scopes) != 1 || len(res.Scopes[0].Observations) != 1 {
		t.Fatalf("scopes = %+v", res.Scopes)
	}
	got := map[string]string{}
	for _, r := range res.Scopes[0].Observations[0].Rows {
		got[r.Label] = r.Values.String()
	}
	want := map[string]string{"big": "324123446719117280", "huge": "12345678901234567890123", "exp": "1e400"}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("row %s = %q, want %q (rows %+v)", k, got[k], v, res.Scopes[0].Observations[0].Rows)
		}
	}
}
