package search

import (
	"reflect"
	"strings"
	"testing"
	"unicode"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/model/modeltest"
)

// fixedHosts is a fixed Host set in the shape the Merger produces.
func fixedHosts() []model.Host {
	return []model.Host{
		{
			Name: "web1.corp.example.com", Aliases: []string{"web1", "web1.example.com"},
			Addresses: []model.Address{{Kind: model.KindExternal, Value: "34.1.1.1"}, {Kind: model.KindInternal, Value: "10.0.0.1"}},
			Sources: append(modeltest.LabelSources("chef-tag=web", "group=web", "team=web"), []model.Provenance{
				{Source: "inv", SourceType: "inventory", Name: "web1.example.com",
					Rows: modeltest.AttrRows(map[string]model.Values{"environment": {"live"}, "ansible_user": {"admin"}, "ansible_port": {"2222"}})},
				{Source: "chef", SourceType: "chef", Name: "web1.corp.example.com",
					Rows: modeltest.AttrRows(map[string]model.Values{"run_list": {"role[web]"}, "chef.environment": {"prod"}, "chef.platform": {"ubuntu"}})},
				{Source: "gcp-p1", SourceType: "gcp", Name: "web1", Rows: modeltest.AttrRows(map[string]model.Values{"zone": {"us-east1-b"}})},
			}...),
		},
		{
			Name: "db1", Addresses: []model.Address{{Kind: model.KindInternal, Value: "10.0.0.9"}},
			Sources: append(modeltest.LabelSources("group=db"), []model.Provenance{{Source: "inv", SourceType: "inventory", Name: "db1",
				Rows: modeltest.AttrRows(map[string]model.Values{"environment": {"prod"}})}}...),
		},
		{Name: "10.1.2.3", Addresses: []model.Address{{Kind: model.KindName, Value: "10.1.2.3"}},
			Sources: []model.Provenance{{Source: "inv", SourceType: "inventory", Name: "10.1.2.3"}}},
	}
}

func names(hs []model.Host) []string {
	out := []string{}
	for _, h := range hs {
		out = append(out, h.Name)
	}
	return out
}

func TestSearchOverFixedHosts(t *testing.T) {
	tests := []struct {
		query string
		want  []string
	}{
		{"", []string{"10.1.2.3", "db1", "web1.corp.example.com"}},
		{"web", []string{"web1.corp.example.com"}},
		{"web1.example.com", []string{"web1.corp.example.com"}}, // alias
		{"34.1.1.1", []string{"web1.corp.example.com"}},         // address
		{"team=web", []string{"web1.corp.example.com"}},         // label
		{"role[web]", []string{"web1.corp.example.com"}},        // raw per-Source attribute
		{"us-east1-b", []string{"web1.corp.example.com"}},       // attribute of a lower-priority Source
		{"10.1.2.3", []string{"10.1.2.3"}},
		{"web prod", []string{"web1.corp.example.com"}}, // terms are ANDed; prod is an Attribute value
		{"web db1", []string{}},                         // AND with no overlap
		{"wb1", []string{"web1.corp.example.com"}},      // fuzzy name
		{"environment:live", []string{"web1.corp.example.com"}},
		{"environment:prod", []string{"db1", "web1.corp.example.com"}}, // chef.environment ends with environment
		{"chef.environment:prod", []string{"web1.corp.example.com"}},
		{"environment:prod group:db", []string{"db1"}},
		{"ansible_user:admin", []string{"web1.corp.example.com"}},
		{"ansible_port:2222", []string{"web1.corp.example.com"}},
		{"env:prod", []string{}}, // the env shorthand is gone
		{"group:web", []string{"web1.corp.example.com"}},
		{"chef-tag:web", []string{"web1.corp.example.com"}},
		{"source:gcp-p1", []string{"web1.corp.example.com"}},
		{"source:inventory", []string{"10.1.2.3", "db1", "web1.corp.example.com"}},
		{"name:web1", []string{"web1.corp.example.com"}},
		{"zone:us-east1-b", []string{"web1.corp.example.com"}},
		{"environment:staging", []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			got := names(Run(fixedHosts(), Parse(tt.query)))
			if len(got) == 0 && len(tt.want) == 0 {
				return
			}
			if !reflect.DeepEqual(sorted(got), tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func sorted(s []string) []string {
	out := append([]string{}, s...)
	for i := range out {
		for j := i + 1; j < len(out); j++ {
			if out[j] < out[i] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

// marked upper-cases the marked runes, so a want of "env=PROD" says which runes
// are marked and that the text keeps its own case everywhere else.
func marked(text string, marks []bool) string {
	var b strings.Builder
	for i, r := range []rune(text) {
		if marks[i] {
			b.WriteRune(unicode.ToUpper(r))
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func TestHighlight(t *testing.T) {
	cases := []struct {
		query, text string
		field       Field
		want        string
	}{
		{"web", "my-web1.example.com", NameField, "my-WEB1.example.com"},
		{"wb1", "web1.example.com", NameField, "WeB1.example.com"},
		// Only a Host name is matched as a subsequence.
		{"wb1", "web1.example.com", AddrField, "web1.example.com"},
		{"wb1", "web1", SourceField, "web1"},
		{"wb1", "web1", AttributeField("chef.name"), "web1"},
		{"WEB ex", "web1.example.com", NameField, "WEB1.EXample.com"},
		{"env:prod web", "web1", NameField, "WEB1"},
		{"zzz", "web1", NameField, "web1"},
		{"", "web1", NameField, "web1"},
	}
	for _, c := range cases {
		if got := marked(c.text, Parse(c.query).Highlight(c.text, c.field)); got != c.want {
			t.Errorf("Highlight(%q, %q, %v) = %q, want %q", c.query, c.text, c.field, got, c.want)
		}
	}
}

func TestSubsequenceMatchesMultibyteNames(t *testing.T) {
	hosts := []model.Host{{Name: "café-münchen"}, {Name: "東京-サーバー"}, {Name: "ã©"}}
	for _, tt := range []struct {
		query string
		want  []string
	}{
		{"cfé", []string{"café-münchen"}},
		{"mnc", []string{"café-münchen"}},
		{"東サ", []string{"東京-サーバー"}},
		{"京バ", []string{"東京-サーバー"}},
		{"CAFÉ", []string{"café-münchen"}},
		{"ÜN", []string{"café-münchen"}},
		// é is the bytes C3 A9; ã© holds C3 ... A9 but no é.
		{"é", []string{"café-münchen"}},
	} {
		if got := names(Run(hosts, Parse(tt.query))); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("Run(%q) = %v, want %v", tt.query, got, tt.want)
		}
	}
}

// A subsequence match is scored by the runes it spans, so a tighter span
// ranks first however many bytes those runes take.
func TestSubsequenceSpanCountsRunes(t *testing.T) {
	// "ab" spans 5 runes in aéééb and 6 in axxxxb, but 8 bytes against 6.
	hosts := []model.Host{{Name: "axxxxb"}, {Name: "aéééb"}}
	if got := names(Run(hosts, Parse("ab"))); !reflect.DeepEqual(got, []string{"aéééb", "axxxxb"}) {
		t.Fatalf("got %v", got)
	}
}

// Highlight marks the characters the subsequence match used, rune for rune.
func TestHighlightAgreesWithMultibyteMatch(t *testing.T) {
	for _, c := range []struct{ query, text, want string }{
		{"cfé", "café-münchen", "CaFÉ-münchen"},
		{"ÜN", "café-münchen", "café-mÜNchen"},
		{"mnc", "café-münchen", "café-MüNChen"},
		{"é", "ã©", "ã©"},
	} {
		if got := marked(c.text, Parse(c.query).Highlight(c.text, NameField)); got != c.want {
			t.Errorf("Highlight(%q, %q) = %q, want %q", c.query, c.text, got, c.want)
		}
	}
}

func filterHosts() []model.Host {
	return []model.Host{
		{
			Name: "counter1.example.com", Sources: append(modeltest.LabelSources("chef-policy=countercache", "policy=a:b"), []model.Provenance{{Source: "chef", SourceType: "chef", Name: "counter1",
				Rows: modeltest.AttrRows(map[string]model.Values{"chef.policy_name": {"countercache"}, "url": {"http://x=y"}})}}...),
		},
		{
			Name: "pre1", Sources: []model.Provenance{{Source: "inv", SourceType: "inventory", Name: "pre1",
				Rows: modeltest.AttrRows(map[string]model.Values{"environment": {"preprod"}})}},
		},
		{
			Name: "prod1", Sources: []model.Provenance{{Source: "inv", SourceType: "inventory", Name: "prod1",
				Rows: modeltest.AttrRows(map[string]model.Values{"environment": {"prod"}})}},
		},
		{
			Name: "bar", Sources: []model.Provenance{{Source: "chef", SourceType: "chef", Name: "bar",
				Rows: modeltest.AttrRows(map[string]model.Values{"chef.name": {"foo"}})}},
		},
		{Name: "web", Aliases: []string{"web-alias"}},
		{Name: "web1"},
	}
}

func TestFilterTerms(t *testing.T) {
	for _, tt := range []struct {
		query string
		want  []string
	}{
		{"policy-name=countercache", []string{"counter1.example.com"}},
		{"policy_name:countercache", []string{"counter1.example.com"}},
		{"chef.policy_name:countercache", []string{"counter1.example.com"}},
		{"chef-policy:counter", []string{"counter1.example.com"}}, // substring of a label value
		{"policy_name:COUNTER", []string{"counter1.example.com"}},
		{"policy:a:b", []string{"counter1.example.com"}},
		{"policy=a:b", []string{"counter1.example.com"}},     // splits at =
		{"url:http://x=y", []string{"counter1.example.com"}}, // splits at :
		{"environment:prod", []string{"pre1", "prod1"}},      // open-ended keys match substrings
		{"environment:prod$", []string{"prod1"}},             // $ forces exact
		{"name:web$", []string{"web"}},                       // exact on name
		{"name:web-alias$", []string{"web"}},                 // exact on an alias
		{"name:web", []string{"web", "web1"}},                // substring on name
		{"name:foo", []string{}},                             // the built-in wins over chef.name
		{"chef.name:foo", []string{"bar"}},
		{"source:chef", []string{"bar", "counter1.example.com"}},
		{"source:che", []string{"bar", "counter1.example.com"}}, // a substring, like any key
		{"source:che$", []string{}},
		{"source:chef$", []string{"bar", "counter1.example.com"}},
		{"source:CHEF", []string{"bar", "counter1.example.com"}},
		{"olicy_name:countercache", []string{}}, // a suffix is whole dot-separated segments
	} {
		got := sorted(names(Run(filterHosts(), Parse(tt.query))))
		if !reflect.DeepEqual(got, tt.want) && (len(got) != 0 || len(tt.want) != 0) {
			t.Errorf("Run(%q) = %v, want %v", tt.query, got, tt.want)
		}
	}
}

// A Term with no separator or an empty field is a Free term.
func TestMalformedFilterTermsAreFree(t *testing.T) {
	hosts := []model.Host{{Name: "a=b"}, {Name: ":y"}, {Name: "web$"}}
	for _, tt := range []struct{ query, want string }{
		{"=b", "a=b"}, {":y", ":y"}, {"web$", "web$"},
	} {
		got := names(Run(hosts, Parse(tt.query)))
		if len(got) == 1 && got[0] == tt.want {
			continue
		}
		t.Errorf("Run(%q) = %v, want [%s]", tt.query, got, tt.want)
	}
}

func TestParseDropsTermsWithNoValue(t *testing.T) {
	for _, q := range []string{"env:", "group=", "env:$"} {
		if got := Parse(q); len(got.filters) != 0 || len(got.terms) != 0 {
			t.Errorf("Parse(%q) = %+v, want no filters and no Free terms", q, got)
		}
	}
}

// A Term with a field but no value yet constrains nothing.
func TestEmptyValueTermsConstrainNothing(t *testing.T) {
	hosts := []model.Host{{Name: "web1"}, {Name: "db1"}, {Name: "x:"}}
	all := []string{"db1", "web1", "x:"}
	for _, tt := range []struct {
		query string
		want  []string
	}{
		{"env:", all},
		{"group=", all},
		{"env:$", all},
		{"name:$", all},
		{"env: web", []string{"web1"}},
		{"web env:", []string{"web1"}},
	} {
		if got := sorted(names(Run(hosts, Parse(tt.query)))); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("Run(%q) = %v, want %v", tt.query, got, tt.want)
		}
	}
}

func typoHosts() []model.Host {
	return []model.Host{
		{Name: "web1", Aliases: []string{"frontend"}},
		{Name: "db1", Sources: append(modeltest.LabelSources("team=webs", "tier=backend"), []model.Provenance{{Source: "inv", Name: "db1", Rows: modeltest.AttrRows(map[string]model.Values{"role": {"webs"}})}}...)},
	}
}

func TestTypoToleranceOnNamesAndAliases(t *testing.T) {
	for _, tt := range []struct {
		query string
		want  []string
	}{
		{"wbe1", []string{"web1"}},         // adjacent transposition
		{"wex1", []string{"web1"}},         // substitution
		{"wweb1", []string{"web1"}},        // insertion
		{"fronted", []string{"web1"}},      // a dropped letter in the alias frontend
		{"fxxnt", []string{}},              // two edits away
		{"wbes", []string{}},               // labels and attributes get no typo tolerance
		{"tema", []string{}},               // label key, no tolerance
		{"wbe", []string{}},                // under 4 characters: no tolerance
		{"wbe1 fronted", []string{"web1"}}, // every Term is still ANDed
		{"wbe1 db1", []string{}},
	} {
		got := names(Run(typoHosts(), Parse(tt.query)))
		if !reflect.DeepEqual(got, tt.want) && (len(got) != 0 || len(tt.want) != 0) {
			t.Errorf("Run(%q) = %v, want %v", tt.query, got, tt.want)
		}
	}
}

// Tiers, best first: name or alias substring, name or alias subsequence,
// metadata substring. Name breaks ties within a tier. A typo is the last tier
// but only shows when nothing ranks higher (TestTypoOnlyWhenNothingElseMatches).
func TestRankingTiers(t *testing.T) {
	hosts := []model.Host{
		{Name: "b-label", Sources: modeltest.LabelSources("team=paym")},
		{Name: "p-a-y-m2"},
		{Name: "z-alias", Aliases: []string{"paym-x"}},
		{Name: "xpaymx"},
		{Name: "unrelated"},
	}
	want := []string{"xpaymx", "z-alias", "p-a-y-m2", "b-label"}
	if got := names(Run(hosts, Parse("paym"))); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// A one-edit near-miss is a fallback: it shows only when no Host matches the
// Query without a typo, so one real dbshard2155a is not buried under every
// other numbered shard.
func TestTypoOnlyWhenNothingElseMatches(t *testing.T) {
	shard := func(n string) model.Host {
		return model.Host{Name: "dbshard" + n + "a.internal",
			Sources: []model.Provenance{{Source: "relbase", Rows: modeltest.AttrRows(map[string]model.Values{"tablet_type": {"master"}})}}}
	}
	hosts := []model.Host{shard("2055"), shard("2155"), shard("2175")}
	for _, tt := range []struct {
		query string
		want  []string
	}{
		{"dbshard2155", []string{"dbshard2155a.internal"}},
		{"dbshard2155 master", []string{"dbshard2155a.internal"}},
		{"dbshard2255", []string{"dbshard2055a.internal", "dbshard2155a.internal"}}, // no exact host: the one-edit near-misses stay
	} {
		q := Parse(tt.query)
		if got := names(Run(hosts, q)); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("Run(%q) = %v, want %v", tt.query, got, tt.want)
		}
		if got := len(Kept(hosts, q)); got != len(tt.want) {
			t.Errorf("Kept(%q) keeps %d Hosts, want %d (the Match count and Choice counts must agree with Run)", tt.query, got, len(tt.want))
		}
	}
}

// With several Terms, a Host ranks by its worst Term.
func TestRankingUsesWorstTerm(t *testing.T) {
	hosts := []model.Host{
		{Name: "a-host", Sources: modeltest.LabelSources("team=blue")},
		{Name: "z-host"},
	}
	hosts[1].Aliases = []string{"blue-alias"}
	if got := names(Run(hosts, Parse("host blue"))); !reflect.DeepEqual(got, []string{"z-host", "a-host"}) {
		t.Fatalf("got %v", got)
	}
}

func unknown(hosts []model.Host, query string) []UnknownKey {
	return UnknownKeys(hosts, Parse(query))
}

func TestUnknownKeys(t *testing.T) {
	hosts := filterHosts()
	for _, tt := range []struct {
		query string
		want  []UnknownKey
	}{
		{"name:web source:chef addr:1 address:1 ip:1", nil},     // built-in keys
		{"chef-policy:x policy:x", nil},                         // label keys
		{"url:x environment:x", nil},                            // attribute keys
		{"policy-name:x policy_name:x chef.policy_name:x", nil}, // normalized and suffix
		{"policy-nmae:x", []UnknownKey{{Key: "policy-nmae", Suggestion: "policy_name"}}},
		{"chef-polcy:x", []UnknownKey{{Key: "chef-polcy", Suggestion: "chef-policy"}}},
		{"nmae:x", []UnknownKey{{Key: "nmae", Suggestion: "name"}}},
		{"zzzzzzzz:x", []UnknownKey{{Key: "zzzzzzzz"}}},                                                                    // nothing close
		{"policy-nmae:x policy-nmae=y zzz:1", []UnknownKey{{Key: "policy-nmae", Suggestion: "policy_name"}, {Key: "zzz"}}}, // each once, in order
		// Free terms and half-typed Filter terms have no key to check.
		{"chef-po", nil},
		{"chef-policy:", nil},
		{"chef-po:", nil},
		{"enx:", nil},
		{"enx:$", nil},
		{"web", nil},
		{"chef-po:c", []UnknownKey{{Key: "chef-po", Suggestion: "chef-policy"}}}, // separator plus one character
	} {
		got := unknown(hosts, tt.query)
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("UnknownKeys(%q) = %+v, want %+v", tt.query, got, tt.want)
		}
	}
}

// UnknownKey.Message is the one wording of an unknown Filter term key; the cli
// prints it on stderr and in the Picker hint.
func TestUnknownKeyMessage(t *testing.T) {
	hosts := filterHosts()
	for _, tt := range []struct {
		query string
		want  []string
	}{
		{"zzzzzzzz:x", []string{`unknown filter key "zzzzzzzz"`}},
		{"policy-nmae:x", []string{`unknown filter key "policy-nmae" (did you mean "policy_name"?)`}},
		{"nmae:x", []string{`unknown filter key "nmae" (did you mean "name"?)`}},
		// Known keys have no message: a Built-in key, an Attribute key, a Label key.
		{"name:web source:chef addr:1 environment:x chef-policy:x", nil},
	} {
		var got []string
		for _, u := range unknown(hosts, tt.query) {
			got = append(got, u.Message())
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("messages for %q = %q, want %q", tt.query, got, tt.want)
		}
	}
}

func TestUnknownKeysIgnoresAnEmptyCache(t *testing.T) {
	if got := unknown(nil, "policy-nmae:x"); got != nil {
		t.Fatalf("got %+v", got)
	}
}

func TestHighlightFilterTerms(t *testing.T) {
	cases := []struct {
		name, query string
		field       Field
		text        string
		want        string
	}{
		{"attribute key matches whole segments", "environment:prod", AttributeField("chef.environment"), "production", "PRODuction"},
		{"a partial segment is not the key", "env:prod", AttributeField("chef.environment"), "production", "production"},
		{"dotted suffix key", "chef-policy:counter", AttributeField("chef.chef_policy"), "web-counter-v2", "web-COUNTER-v2"},
		{"other key marks nothing", "environment:prod", AttributeField("chef.policy"), "production", "production"},
		{"value only", "env:prod", AttributeField("env"), "prod-east", "PROD-east"},
		{"key never marked", "env:env", AttributeField("env"), "prod", "prod"},
		{"another key", "env:prod", AttributeField("team"), "prod", "prod"},
		{"case preserved", "env:prod", AttributeField("Env"), "Prod-East", "PROD-East"},
		{"name key marks the name", "name:web", NameField, "my-web1", "my-WEB1"},
		{"name key skips an attribute called name", "name:web", AttributeField("name"), "web", "web"},
		{"addr alias", "ip:exam", AddrField, "db.example.com", "db.EXAMple.com"},
		{"source key marks the source", "source:gcp", SourceField, "gcp", "GCP"},
		{"source matches a substring", "source:gc", SourceField, "gcp", "GCp"},
		{"source$ needs the whole value", "source:gc$", SourceField, "gcp", "gcp"},
		{"exact marks the whole value", "env:prod$", AttributeField("env"), "prod", "PROD"},
		{"exact needs the whole value", "env:prod$", AttributeField("env"), "prod-east", "prod-east"},
		{"multibyte offsets", "ñk:é", AttributeField("ñk"), "aéa", "aÉa"},
		{"free term unchanged", "web", NameField, "my-web1", "my-WEB1"},
	}
	for _, c := range cases {
		if got := marked(c.text, Parse(c.query).Highlight(c.text, c.field)); got != c.want {
			t.Errorf("%s: Highlight(%q, %q) = %q, want %q", c.name, c.query, c.text, got, c.want)
		}
	}
}

// sepHosts have Labels whose values contain the other separator.
func sepHosts() []model.Host {
	return []model.Host{
		{Name: "h-eq", Sources: modeltest.LabelSources("a=b:c", "group=web")},
		{Name: "h-colon", Sources: modeltest.LabelSources("a=b=c", "group=db")},
		{Name: "h-url", Sources: []model.Provenance{{Source: "inv", Name: "h-url",
			Rows: modeltest.AttrRows(map[string]model.Values{"url": {"http://x"}})}}},
		{Name: "h-key", Sources: modeltest.LabelSources("b=c")}, // would match if a:b=c split at the =
	}
}

// The first separator of a Term splits key from value, whichever it is.
func TestFilterTermSplitsAtTheFirstSeparator(t *testing.T) {
	for _, tt := range []struct {
		term, key, value string
		hosts            []string
	}{
		{"url:http://x", "url", "http://x", []string{"h-url"}},
		{"a=b:c", "a", "b:c", []string{"h-eq"}},
		{"a:b=c", "a", "b=c", []string{"h-colon"}},
	} {
		if key, _, value, ok := SplitTerm(tt.term); !ok || key != tt.key || value != tt.value {
			t.Errorf("SplitTerm(%q) = %q, %q, %v; want %q, %q", tt.term, key, value, ok, tt.key, tt.value)
		}
		if got := sorted(names(Run(sepHosts(), Parse(tt.term)))); !reflect.DeepEqual(got, tt.hosts) {
			t.Errorf("Run(%q) = %v, want %v", tt.term, got, tt.hosts)
		}
		// Highlight reads the value the way Search does.
		q := Parse(tt.term)
		if got := marked(tt.value, q.Highlight(tt.value, AttributeField(tt.key))); got != strings.ToUpper(tt.value) {
			t.Errorf("Highlight(%q) on the value = %q, want %q", tt.term, got, strings.ToUpper(tt.value))
		}
		// UnknownKeys checks the key Search uses, not text after a later separator.
		if got := UnknownKeys(sepHosts(), q); got != nil {
			t.Errorf("UnknownKeys(%q) = %+v, want none", tt.term, got)
		}
	}
}

// Highlight and UnknownKeys see the key a Filter term has, not a later separator.
func TestHighlightAndUnknownKeysAgreeWithSearchOnTheKey(t *testing.T) {
	// "a" is a Label key, but "a:b" and "b" are not keys.
	if got := marked("b:c", Parse("a=b:c").Highlight("b:c", AttributeField("a"))); got != "B:C" {
		t.Errorf("Highlight label = %q, want B:C", got)
	}
	if got := marked("c", Parse("a:b=c").Highlight("c", AttributeField("b"))); got != "c" {
		t.Errorf("Highlight of another key = %q, want it unmarked", got)
	}
	if got := UnknownKeys(sepHosts(), Parse("zz=a:b")); !reflect.DeepEqual(got, []UnknownKey{{Key: "zz"}}) {
		t.Errorf("UnknownKeys(zz=a:b) = %+v, want key zz", got)
	}
	if got := UnknownKeys(sepHosts(), Parse("b:a=c")); got != nil {
		t.Errorf("UnknownKeys(b:a=c) = %+v, want none (b is a Label key)", got)
	}
}

func TestEqualsAndColonAreInterchangeable(t *testing.T) {
	for _, pair := range [][2]string{{"group=web", "group:web"}, {"a=b:c", "a:b:c"}, {"url=http://x", "url:http://x"}} {
		eq := Run(sepHosts(), Parse(pair[0]))
		colon := Run(sepHosts(), Parse(pair[1]))
		if len(eq) == 0 || !reflect.DeepEqual(names(eq), names(colon)) {
			t.Errorf("%q matched %v, %q matched %v; want the same, non-empty", pair[0], names(eq), pair[1], names(colon))
		}
		if !reflect.DeepEqual(UnknownKeys(sepHosts(), Parse(pair[0])), UnknownKeys(sepHosts(), Parse(pair[1]))) {
			t.Errorf("UnknownKeys differ for %q and %q", pair[0], pair[1])
		}
	}
}

func TestUnknownKeysSuggestsTheUnprefixedChefKeyForTheOldSpelling(t *testing.T) {
	hosts := []model.Host{{Name: "a", Sources: []model.Provenance{{Source: "chef", SourceType: "chef",
		Rows: modeltest.AttrRows(map[string]model.Values{"policy_name": {"web"}})}}}}
	if got := Run(hosts, Parse("chef.policy_name:web")); len(got) != 0 {
		t.Errorf("chef.policy_name:web matched %d Hosts", len(got))
	}
	want := []UnknownKey{{Key: "chef.policy_name", Suggestion: "policy_name"}}
	if got := UnknownKeys(hosts, Parse("chef.policy_name:web")); !reflect.DeepEqual(got, want) {
		t.Errorf("UnknownKeys = %+v, want %+v", got, want)
	}
}

func TestFilterTermMatchesAnyValueOfAMultiValuedAttribute(t *testing.T) {
	hosts := []model.Host{
		{Name: "db1", Sources: []model.Provenance{{Source: "relbase", Rows: modeltest.AttrRows(map[string]model.Values{"db": {"orders", "users"}})}}},
		{Name: "db2", Sources: []model.Provenance{{Source: "relbase", Rows: modeltest.AttrRows(map[string]model.Values{"db": {"carts"}})}}},
	}
	for q, want := range map[string][]string{"db:users": {"db1"}, "db:orders": {"db1"}, "db=carts": {"db2"}, "db:nope": {}} {
		if got := names(Run(hosts, Parse(q))); !reflect.DeepEqual(got, want) {
			t.Errorf("%q matched %v, want %v", q, got, want)
		}
	}
	if got := NewVocabulary(hosts).Complete("db:"); len(got) != 3 {
		t.Errorf("db: offers %+v, want carts, orders and users", got)
	}
}
