package search

import (
	"slices"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
)

// rowHost is a Host whose one Source stored the given rows, as a Templated
// Observation does.
func rowHost(name string, rows ...model.Row) model.Host {
	return model.Host{Name: name, Sources: []model.Provenance{{Source: "s", SourceType: "inventory", Name: name, Rows: rows}}}
}

func row(label string, values ...string) model.Row { return model.Row{Label: label, Values: values} }

func keptBy(hosts []model.Host, query string) []string { return names(Run(hosts, Parse(query))) }

func TestAFilterKeyIsTheRowLabelWithCaseFoldedAndWhitespaceColonEqualsUnderscored(t *testing.T) {
	hosts := []model.Host{
		rowHost("a", row("Machine type", "n2-standard-8")),
		rowHost("b", row("Machine type", "e2-small")),
		rowHost("c", row("a:b=c d", "x")),
	}
	for _, q := range []string{"machine_type:n2", "Machine_Type=n2", "machine-type:n2", "type:n2"} {
		if got := keptBy(hosts, q); !slices.Equal(got, []string{"a"}) {
			t.Errorf("%q kept %v, want [a]", q, got)
		}
	}
	if got := keptBy(hosts, "a_b_c_d:x"); !slices.Equal(got, []string{"c"}) {
		t.Errorf("a_b_c_d:x kept %v, want [c]", got)
	}
}

func TestAFilterTermMatchesARowIfAnyOneValueMatches(t *testing.T) {
	hosts := []model.Host{rowHost("a", row("roles", "web", "db")), rowHost("b", row("roles", "cache"))}
	if got := keptBy(hosts, "roles:db$"); !slices.Equal(got, []string{"a"}) {
		t.Errorf("roles:db$ kept %v, want [a]", got)
	}
	// a value never spans the ", " the tile joins with
	if got := keptBy(hosts, "roles:web,"); len(got) != 0 {
		t.Errorf("roles:web, kept %v, want none", got)
	}
}

func TestTheSameLabelOnTwoRowsOrTwoSourcesGivesTheUnionOfValues(t *testing.T) {
	h := model.Host{Name: "h", Sources: []model.Provenance{
		{Source: "s1", Rows: []model.Row{row("env", "prod"), row("env", "blue")}},
		{Source: "s2", Rows: []model.Row{row("Env", "eu")}},
	}}
	for _, v := range []string{"prod", "blue", "eu"} {
		if got := keptBy([]model.Host{h}, "env:"+v+"$"); !slices.Equal(got, []string{"h"}) {
			t.Errorf("env:%s$ kept %v, want [h]", v, got)
		}
	}
}

func TestABuiltInKeyWinsOverARowLabelButAFreeTermStillFindsTheRow(t *testing.T) {
	hosts := []model.Host{rowHost("plain", row("name", "zzz"), row("Source", "qqq"))}
	if got := keptBy(hosts, "name:zzz"); len(got) != 0 {
		t.Errorf("name:zzz kept %v: the Built-in key must win", got)
	}
	if got := keptBy(hosts, "source:qqq"); len(got) != 0 {
		t.Errorf("source:qqq kept %v: the Built-in key must win", got)
	}
	if got := keptBy(hosts, "zzz"); !slices.Equal(got, []string{"plain"}) {
		t.Errorf("Free term zzz kept %v, want [plain]", got)
	}
	v := NewVocabulary(hosts)
	if got := terms(v.Complete("name:")); len(got) != 0 {
		t.Errorf("Choices for name: %v, want none", got)
	}
}

func TestAFreeTermSearchesEachValueAsLabelEqualsValueNeverTheJoinedText(t *testing.T) {
	hosts := []model.Host{rowHost("h", row("xx", "foo", "bar"))}
	if got := keptBy(hosts, "bar"); !slices.Equal(got, []string{"h"}) {
		t.Errorf("bar kept %v, want [h]", got)
	}
	if got := keptBy(hosts, "foo,"); len(got) != 0 {
		t.Errorf("foo, kept %v, want none", got)
	}
}

func TestHighlightOfARowNeverStraddlesTheJoiner(t *testing.T) {
	f := RowField("xx", []string{"foo", "bar"})
	text := "foo, bar"
	cases := []struct{ query, want string }{
		{"xx:o,", "foo, bar"},     // would straddle: nothing marked
		{"xx:foo$", "[foo], bar"}, // exact is per value, not the joined text
		{"xx:bar$", "foo, [bar]"},
		{"xx:o", "f[o]o, bar"},
		{"o,", "foo, bar"}, // a Free term does not cross it either
		{"bar", "foo, [bar]"},
	}
	for _, c := range cases {
		if got := marked(text, Parse(c.query).Highlight(text, f)); got != c.want {
			t.Errorf("%q marks %q, want %q", c.query, got, c.want)
		}
	}
}

func TestAFilterTermHighlightsOnlyTheRowItsKeyNames(t *testing.T) {
	q := Parse("machine_type:n2")
	if got := marked("n2-standard", q.Highlight("n2-standard", RowField("Machine type", []string{"n2-standard"}))); got != "[n2]-standard" {
		t.Errorf("got %q", got)
	}
	if got := marked("n2-standard", q.Highlight("n2-standard", RowField("zone", []string{"n2-standard"}))); got != "n2-standard" {
		t.Errorf("got %q", got)
	}
	if got := marked("n2", q.Highlight("n2", AttributeField("Machine type"))); got != "[n2]" {
		t.Errorf("AttributeField of a row label: got %q", got)
	}
}

func TestChoicesOfARowAreItsUnderscoreKeyAndEachValueWithItsOwnHostCount(t *testing.T) {
	hosts := []model.Host{
		rowHost("a", row("Machine type", "x", "y")),
		rowHost("b", row("Machine type", "x")),
	}
	v := NewVocabulary(hosts)
	if got := terms(v.Complete("mach")); !slices.Equal(got, []string{"machine_type:"}) {
		t.Errorf("keys %v", got)
	}
	cs := v.Complete("machine_type:")
	if len(cs) != 2 || cs[0] != (Completion{"machine_type:x", 2}) || cs[1] != (Completion{"machine_type:y", 1}) {
		t.Errorf("values %v", cs)
	}
}

func TestAnUnknownKeyIsNotReportedForARowLabelInItsUnderscoreForm(t *testing.T) {
	hosts := []model.Host{rowHost("a", row("Machine type", "x"))}
	if got := UnknownKeys(hosts, Parse("machine_type:x")); len(got) != 0 {
		t.Errorf("unknown %v", got)
	}
	got := UnknownKeys(hosts, Parse("machine_typ:x"))
	if len(got) != 1 || got[0].Suggestion != "machine_type" {
		t.Errorf("unknown %v, want a suggestion of machine_type", got)
	}
}

func TestShadowedByBuiltinReportsLabelsThatNormaliseToABuiltInKey(t *testing.T) {
	for label, want := range map[string]bool{"name": true, "Source": true, "IP": true, "address": true, "addr": true, "zone": false, "Machine type": false} {
		if got := ShadowedByBuiltin(label); got != want {
			t.Errorf("ShadowedByBuiltin(%q) = %v, want %v", label, got, want)
		}
	}
}
