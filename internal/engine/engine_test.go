package engine

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
)

// decode reads a JSON response the way a Source hands it to the engine:
// numbers keep their written digits.
func decode(t *testing.T, s string) any {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func str(s string) *string { return &s }

func render(t *testing.T, spec Spec, data string) model.Observation {
	t.Helper()
	e, err := New(spec)
	if err != nil {
		t.Fatal(err)
	}
	o, err := e.Render(decode(t, data))
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func TestRenderNameKeysAndRows(t *testing.T) {
	o := render(t, Spec{
		HostName: `{{ .name }}`,
		Keys:     []string{`{{ .ip }}`, `{{ qualified host_name }}`},
		Rows: []RowSpec{
			{Label: str("env"), Value: `{{ .env }}`},
			{Label: str("port"), Value: `{{ .port }}`},
		},
	}, `{"name":"Web1.Corp.Example.com","ip":"10.0.0.5","env":"prod","port":22022}`)
	if o.Name != "Web1.Corp.Example.com" {
		t.Errorf("name = %q", o.Name)
	}
	if want := []string{"10.0.0.5", "web1.corp.example.com"}; !reflect.DeepEqual(o.Keys, want) {
		t.Errorf("keys = %q, want %q", o.Keys, want)
	}
	want := []model.Row{{Label: "env", Values: model.Values{"prod"}}, {Label: "port", Values: model.Values{"22022"}}}
	if !reflect.DeepEqual(o.Rows, want) {
		t.Errorf("rows = %+v, want %+v", o.Rows, want)
	}
	if !o.Templated {
		t.Error("an Observation the engine renders is marked Templated, so Merge links it by its keys only")
	}
}

func TestMissingAndNullRenderEmptyAndRowsWithNoValueAreLeftOut(t *testing.T) {
	o := render(t, Spec{
		HostName: `{{ .name }}`,
		Keys:     []string{`{{ .nothing }}`, `{{ .nil }}`, `{{ qualified .name }}`},
		Rows: []RowSpec{
			{Label: str("gone"), Value: `{{ .nothing }}`},
			{Label: str("null"), Value: `{{ .nil }}`},
			{Label: str("kept"), Value: `{{ .name }}`},
		},
	}, `{"name":"web1","nil":null}`)
	if len(o.Keys) != 0 {
		t.Errorf("keys = %q, want none (a short name is not qualified)", o.Keys)
	}
	if len(o.Rows) != 1 || o.Rows[0].Label != "kept" {
		t.Errorf("rows = %+v, want only kept", o.Rows)
	}
}

func TestAListResultIsOneValuePerLineAndAKeyTemplateMayYieldSeveralKeys(t *testing.T) {
	o := render(t, Spec{
		HostName: `{{ .name }}`,
		Keys:     []string{`{{ .ips }}`},
		Rows:     []RowSpec{{Label: str("tag"), Value: `{{ .tags | sort }}`}, {Label: str("raw"), Value: `{{ .tags }}`}},
	}, `{"name":"a.example.com","ips":["10.0.0.2","10.0.0.1","10.0.0.2"],"tags":["b","A","c"]}`)
	if want := []string{"10.0.0.2", "10.0.0.1"}; !reflect.DeepEqual(o.Keys, want) {
		t.Errorf("keys = %q, want %q (repeats dropped)", o.Keys, want)
	}
	if want := (model.Values{"A", "b", "c"}); !reflect.DeepEqual(o.Rows[0].Values, want) {
		t.Errorf("sorted tags = %q, want %q (case-insensitive)", o.Rows[0].Values, want)
	}
	if want := (model.Values{"b", "A", "c"}); !reflect.DeepEqual(o.Rows[1].Values, want) {
		t.Errorf("tags as given = %q, want %q", o.Rows[1].Values, want)
	}
}

func TestSortTiesBreakByByteOrder(t *testing.T) {
	o := render(t, Spec{HostName: `x`, Rows: []RowSpec{{Label: str("l"), Value: `{{ .l | sort }}`}}}, `{"l":["b","B","a"]}`)
	if want := (model.Values{"a", "B", "b"}); !reflect.DeepEqual(o.Rows[0].Values, want) {
		t.Errorf("got %q, want %q", o.Rows[0].Values, want)
	}
}

func TestARowWithNoLabelExpandsOneRowPerKeyValueLine(t *testing.T) {
	o := render(t, Spec{
		HostName: `x`,
		Rows: []RowSpec{{Value: `{{ range sort (keys .vars) }}{{ . }}={{ index $.vars . }}
{{ end }}`}},
	}, `{"vars":{"b":"2","A":"x=y","c":""}}`)
	want := []model.Row{
		{Label: "A", Values: model.Values{"x=y"}}, // split at the first =
		{Label: "b", Values: model.Values{"2"}},
		{Label: "c", Values: model.Values{""}},
	}
	if !reflect.DeepEqual(o.Rows, want) {
		t.Errorf("rows = %+v, want %+v", o.Rows, want)
	}
}

func TestALabelIsATemplateAndOneThatRendersEmptyDropsTheRow(t *testing.T) {
	o := render(t, Spec{
		HostName: `x`,
		Rows: []RowSpec{
			{Label: str(`{{ .l }}`), Value: `v`},
			{Label: str(`{{ .none }}`), Value: `dropped`},
		},
	}, `{"l":"Machine type"}`)
	if len(o.Rows) != 1 || o.Rows[0].Label != "Machine type" {
		t.Errorf("rows = %+v", o.Rows)
	}
}

func TestRowGroupIsStoredOnTheRow(t *testing.T) {
	o := render(t, Spec{HostName: `x`, Rows: []RowSpec{{Label: str("db"), Value: `a`, Group: "database"}}}, `{}`)
	if len(o.Rows) != 1 || o.Rows[0].Group != "database" {
		t.Errorf("rows = %+v", o.Rows)
	}
}

func TestBasenameAndProjectOf(t *testing.T) {
	o := render(t, Spec{
		HostName: `{{ .zone | basename }}.{{ .zone | project_of }}`,
		Keys:     []string{`{{ basename .nothing }}{{ project_of .nothing }}`},
	}, `{"zone":"https://www.googleapis.com/compute/v1/projects/proj-a/zones/us-east1-b"}`)
	if o.Name != "us-east1-b.proj-a" {
		t.Errorf("name = %q", o.Name)
	}
	if len(o.Keys) != 0 {
		t.Errorf("keys = %q: every function takes a missing value", o.Keys)
	}
}

func TestKeysBecomeAddressesWithTheKindTakenFromTheValue(t *testing.T) {
	o := render(t, Spec{
		HostName: `x`,
		Keys:     []string{`10.0.0.1`, `203.0.113.7`, `Web1.Example.com`, `i-0abc`},
	}, `{}`)
	want := []model.Address{
		{Kind: model.KindInternal, Value: "10.0.0.1"},
		{Kind: model.KindExternal, Value: "203.0.113.7"},
		{Kind: model.KindName, Value: "web1.example.com"},
	}
	if !reflect.DeepEqual(o.Addresses, want) {
		t.Errorf("addresses = %+v, want %+v (an opaque key is never an Address)", o.Addresses, want)
	}
	if len(o.Keys) != 4 {
		t.Errorf("keys = %q: every rendered key links", o.Keys)
	}
}

func TestNewRejectsStructuralErrors(t *testing.T) {
	cases := []struct {
		name string
		spec Spec
		want string
	}{
		{"host_name syntax", Spec{HostName: `{{ .name `}, "host_name"},
		{"key syntax", Spec{HostName: `x`, Keys: []string{`{{ if }}`}}, "keys[0]"},
		{"row value syntax", Spec{HostName: `x`, Rows: []RowSpec{{Label: str("l"), Value: `{{ end }}`}}}, "row[0]"},
		{"unknown function", Spec{HostName: `x`, Keys: []string{`{{ nosuch .x }}`}}, "nosuch"},
	}
	for _, c := range cases {
		_, err := New(c.spec)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want it to mention %q", c.name, err, c.want)
		}
	}
}

// A path read through a null (a Chef result that is null) is empty, not an error.
func TestReadingThroughANullIsEmpty(t *testing.T) {
	o := render(t, Spec{
		HostName: `{{ .name }}`,
		Rows: []RowSpec{
			{Label: str("sa"), Value: `{{ .sa.email }}`},
			{Label: str("deep"), Value: `{{ .sa.a.b }}`},
			{Label: str("absent"), Value: `{{ .nothing.x }}`},
			{Label: str("kept"), Value: `{{ .name }}`},
		},
	}, `{"name":"web1","sa":null}`)
	if len(o.Rows) != 1 || o.Rows[0].Label != "kept" || o.Rows[0].Values[0] != "web1" {
		t.Errorf("rows = %+v, want only kept", o.Rows)
	}
}
