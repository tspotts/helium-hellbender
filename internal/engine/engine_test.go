package engine

import (
	"reflect"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/jsonx"
	"github.com/tspotts/helium-hellbender/internal/model"
)

// decode reads a JSON response the way a Source hands it to the engine:
// numbers keep their written digits.
func decode(t *testing.T, s string) any {
	t.Helper()
	var v any
	if err := jsonx.UnmarshalRead(strings.NewReader(s), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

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
		Tile:     "env={{ .env }}\nport={{ .port }}",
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
}

func TestMissingAndNullRenderEmptyAndRowsWithNoValueAreLeftOut(t *testing.T) {
	o := render(t, Spec{
		HostName: `{{ .name }}`,
		Keys:     []string{`{{ .nothing }}`, `{{ .nil }}`, `{{ qualified .name }}`},
		Tile:     "gone={{ .nothing }}\nnull={{ .nil }}\nkept={{ .name }}",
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
		Tile:     "{{ range .tags | sort }}tag={{ . }}\n{{ end }}{{ range .tags }}raw={{ . }}\n{{ end }}",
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
	o := render(t, Spec{HostName: `x`, Tile: "{{ range .l | sort }}l={{ . }}\n{{ end }}"}, `{"l":["b","B","a"]}`)
	if want := (model.Values{"a", "B", "b"}); !reflect.DeepEqual(o.Rows[0].Values, want) {
		t.Errorf("got %q, want %q", o.Rows[0].Values, want)
	}
}

func TestARangeOverAMapGivesOneRowPerKeyValueLine(t *testing.T) {
	o := render(t, Spec{
		HostName: `x`,
		Tile: `{{ range $k, $v := .vars }}{{ $k }}={{ $v }}
{{ end }}`,
	}, `{"vars":{"b":"2","A":"x=y","c":""}}`)
	want := []model.Row{
		{Label: "A", Values: model.Values{"x=y"}}, // split at the first =
		{Label: "b", Values: model.Values{"2"}},
	}
	if !reflect.DeepEqual(o.Rows, want) {
		t.Errorf("rows = %+v, want %+v", o.Rows, want)
	}
}

// A tile line is label=value. A line with no "=" names no label, a line with
// an empty label has none, and a line with an empty value has nothing to show,
// so all three are dropped. Blank lines go, and each part is trimmed.
func TestATileLineWithoutALabelAndAValueIsDropped(t *testing.T) {
	o := render(t, Spec{
		HostName: `x`,
		Tile:     "stray\n=v\n\n   \n k = 1 \nempty=\n  two  =  a = b  ",
	}, `{}`)
	want := []model.Row{
		{Label: "k", Values: model.Values{"1"}},
		{Label: "two", Values: model.Values{"a = b"}},
	}
	if !reflect.DeepEqual(o.Rows, want) {
		t.Errorf("rows = %+v, want %+v", o.Rows, want)
	}
}

func TestTheSameLabelOnSeveralLinesIsOneRowInOrderOfFirstOccurrence(t *testing.T) {
	o := render(t, Spec{HostName: `x`, Tile: "b=1\na=1\nb=2\nb=3\na=2"}, `{}`)
	want := []model.Row{
		{Label: "b", Values: model.Values{"1", "2", "3"}},
		{Label: "a", Values: model.Values{"1", "2"}},
	}
	if !reflect.DeepEqual(o.Rows, want) {
		t.Errorf("rows = %+v, want %+v", o.Rows, want)
	}
}

func TestAHeadingLineOpensARowGroupUntilTheNextHeading(t *testing.T) {
	o := render(t, Spec{HostName: `x`, Tile: "top=1\n[database]\ndb=a\ndb=b\nzone=z\n[empty]\n[labels]\nenv=prod\n"}, `{}`)
	want := []model.Row{
		{Label: "top", Values: model.Values{"1"}},
		{Label: "db", Values: model.Values{"a", "b"}, Group: "database"},
		{Label: "zone", Values: model.Values{"z"}, Group: "database"},
		{Label: "env", Values: model.Values{"prod"}, Group: "labels"},
	}
	if !reflect.DeepEqual(o.Rows, want) {
		t.Errorf("rows = %+v, want %+v (a heading with no rows is omitted)", o.Rows, want)
	}
}

// A bracketed line that has an "=" is a row, not a heading: "[a]=1" labels "[a]".
func TestABracketedLineWithAnEqualsIsARow(t *testing.T) {
	o := render(t, Spec{HostName: `x`, Tile: "[a]=1"}, `{}`)
	want := []model.Row{{Label: "[a]", Values: model.Values{"1"}}}
	if !reflect.DeepEqual(o.Rows, want) {
		t.Errorf("rows = %+v, want %+v", o.Rows, want)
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
		{"tile syntax", Spec{HostName: `x`, Tile: `l={{ end }}`}, "tile"},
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
		Tile:     "sa={{ .sa.email }}\ndeep={{ .sa.a.b }}\nabsent={{ .nothing.x }}\nkept={{ .name }}",
	}, `{"name":"web1","sa":null}`)
	if len(o.Rows) != 1 || o.Rows[0].Label != "kept" || o.Rows[0].Values[0] != "web1" {
		t.Errorf("rows = %+v, want only kept", o.Rows)
	}
}

// Story 22: every function accepts a missing value, the builtins that read a
// container too (index, slice, len), so one absent field never fails a Scope.
func TestBuiltinsAcceptAMissingValue(t *testing.T) {
	for _, tc := range []struct{ name, tmpl, data, want string }{
		{"index of absent map", `{{ index .labels "k" }}`, `{}`, ""},
		{"index of null", `{{ index .labels "k" }}`, `{"labels":null}`, ""},
		{"index of nested absent", `{{ index .a.b "k" }}`, `{"a":null}`, ""},
		{"index two keys", `{{ index .a "x" "y" }}`, `{"a":{}}`, ""},
		{"index of absent list", `{{ index .l 0 }}`, `{}`, ""},
		{"index out of range", `{{ index .l 5 }}`, `{"l":["a"]}`, ""},
		{"index present", `{{ index .m "k" }}`, `{"m":{"k":"v"}}`, "v"},
		{"index list present", `{{ index .l 1 }}`, `{"l":["a","b"]}`, "b"},
		{"slice of absent", `{{ slice .s 1 }}`, `{}`, ""},
		{"slice string present", `{{ slice .s 1 3 }}`, `{"s":"abcd"}`, "bc"},
		{"slice out of range", `{{ slice .s 9 }}`, `{"s":"abcd"}`, ""},
		{"len of absent", `{{ len .m }}`, `{}`, "0"},
		{"len present", `{{ len .m }}`, `{"m":{"a":1,"b":2}}`, "2"},
		{"len of list", `{{ len .l }}`, `{"l":["a","b","c"]}`, "3"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := render(t, Spec{HostName: `h`, Tile: "r=" + tc.tmpl}, tc.data)
			got := ""
			if len(o.Rows) > 0 {
				got = strings.Join(o.Rows[0].Values, ",")
			}
			if got != tc.want {
				t.Errorf("%s = %q, want %q", tc.tmpl, got, tc.want)
			}
		})
	}
}

// A variable declared in one top-level action is not visible to the next when a
// null forces the tile to render a node at a time; that node is empty, and the
// other lines still show.
func TestAVariableAcrossNodesDoesNotTurnANullIntoAnError(t *testing.T) {
	o := render(t, Spec{
		HostName: `x`,
		Tile:     "{{ $s := .sa }}email={{ $s.email }}\nkept=yes",
	}, `{"sa":null}`)
	if len(o.Rows) != 1 || o.Rows[0].Label != "kept" {
		t.Errorf("rows = %+v, want only kept", o.Rows)
	}
}
