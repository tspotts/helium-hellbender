package search

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/model/modeltest"
)

// src is one Source's Observation of a Host with the given Attributes.
func src(source, typ string, attrs map[string]string) model.Provenance {
	vals := map[string]model.Values{}
	for k, v := range attrs {
		vals[k] = model.Values{v}
	}
	return model.Provenance{Source: source, SourceType: typ, Scope: "s", Rows: modeltest.AttrRows(vals)}
}

var completeHosts = []model.Host{
	{Name: "web-01", Addresses: []model.Address{{Kind: model.KindInternal, Value: "10.0.0.1"}},
		Sources: append(modeltest.LabelSources("group=web", "group=edge"), []model.Provenance{src("inv", "inventory", map[string]string{"env": "prod", "region": "us-east1", "policy_name": "web"})}...)},
	{Name: "web-02",
		Sources: append(modeltest.LabelSources("group=web"), []model.Provenance{src("inv", "inventory", map[string]string{"env": "prod", "region": "us-east4"})}...)},
	{Name: "db-01",
		Sources: append(modeltest.LabelSources("group=db"), []model.Provenance{
			src("inv", "inventory", map[string]string{"env": "prod", "region": "europe-west1"}),
			src("gcp1", "gcp", map[string]string{"env": "prod", "region": "europe-west1"})}...)},
	{Name: "dev-01",
		Sources: []model.Provenance{src("inv", "inventory", map[string]string{"env": "dev", "region": "us-east1", "rack": "r1"})}},
}

func terms(cs []Completion) []string {
	var out []string
	for _, c := range cs {
		out = append(out, c.Term)
	}
	return out
}

func TestCompleteKeysByPrefixMostCommonFirstEndingInASeparator(t *testing.T) {
	v := NewVocabulary(completeHosts)
	got := v.Complete("r")
	want := []Completion{{"region:", 4}, {"rack:", 1}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestCompleteKeysAreCaseInsensitive(t *testing.T) {
	if got := terms(NewVocabulary(completeHosts).Complete("RE")); !reflect.DeepEqual(got, []string{"region:"}) {
		t.Fatalf("got %v", got)
	}
}

func TestCompleteOffersTheBuiltInKeys(t *testing.T) {
	v := NewVocabulary(completeHosts)
	for _, c := range []struct {
		term string
		want Completion
	}{
		{"nam", Completion{"name:", 4}},
		{"sour", Completion{"source:", 4}},
		{"ad", Completion{"addr:", 1}}, // only web-01 has an address
	} {
		got := v.Complete(c.term)
		if len(got) == 0 || got[0] != c.want {
			t.Errorf("%q: got %+v, want first %+v", c.term, got, c.want)
		}
	}
}

func TestCompleteKeysOfferTheStoredAttributeName(t *testing.T) {
	v := NewVocabulary(completeHosts)
	if got := terms(v.Complete("policy_")); !reflect.DeepEqual(got, []string{"policy_name:"}) {
		t.Errorf("policy_: got %v", got)
	}
	both := NewVocabulary([]model.Host{{Name: "a", Sources: []model.Provenance{{Source: "chef", SourceType: "chef",
		Rows: modeltest.AttrRows(map[string]model.Values{"policy_name": {"web"}, "policy_group": {"prod"}})}}}})
	got := terms(both.Complete("policy_"))
	slices.Sort(got)
	if !reflect.DeepEqual(got, []string{"policy_group:", "policy_name:"}) {
		t.Errorf("policy_ with both keys: got %v", got)
	}
	if got := v.Complete("chef.policy_name:"); len(got) != 0 {
		t.Errorf("the old chef.policy_name spelling completed to %v", got)
	}
}

func TestCompleteAnEmptyTermListsEveryKey(t *testing.T) {
	got := terms(NewVocabulary(completeHosts).Complete(""))
	for _, want := range []string{"env:", "region:", "group:", "policy_name:", "rack:", "name:", "source:", "addr:"} {
		found := false
		for _, g := range got {
			found = found || g == want
		}
		if !found {
			t.Errorf("missing %q in %v", want, got)
		}
	}
}

func TestCompleteValuesCountEachHostOnceAndOrderMostCommonFirst(t *testing.T) {
	got := NewVocabulary(completeHosts).Complete("env:")
	want := []Completion{{"env:prod$", 3}, {"env:dev$", 1}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestCompleteValuesPrefixMatchesComeBeforeSubstringMatches(t *testing.T) {
	v := NewVocabulary(completeHosts)
	// "east" is a substring of us-east1 and us-east4 only, most common first
	if got := terms(v.Complete("region:east")); !reflect.DeepEqual(got, []string{"region:us-east1$", "region:us-east4$"}) {
		t.Errorf("substring: got %v", got)
	}
	// europe-west1 starts with "e"; the us-east regions only contain it
	want := []string{"region:europe-west1$", "region:us-east1$", "region:us-east4$"}
	if got := terms(v.Complete("region:e")); !reflect.DeepEqual(got, want) {
		t.Errorf("prefix first: got %v, want %v", got, want)
	}
}

func TestCompleteKeepsTheKeyAsTypedAndEitherSeparator(t *testing.T) {
	v := NewVocabulary(completeHosts)
	if got := terms(v.Complete("ENV:pr")); !reflect.DeepEqual(got, []string{"ENV:prod$"}) {
		t.Errorf("case: got %v", got)
	}
	if got := terms(v.Complete("group=w")); !reflect.DeepEqual(got, []string{"group=web$"}) {
		t.Errorf("equals: got %v", got)
	}
}

func TestCompleteSkipsAValueThatIsAlreadyWhole(t *testing.T) {
	if got := NewVocabulary(completeHosts).Complete("env:prod"); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestCompleteValuesOfALabelKeyCountHostsOnceEvenWithTwoLabels(t *testing.T) {
	got := NewVocabulary(completeHosts).Complete("group:")
	want := []Completion{{"group:web$", 2}, {"group:db$", 1}, {"group:edge$", 1}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestCompleteValuesUseTheSameKeyMatchingAsSearch(t *testing.T) {
	// policy_name is matched by "policy_name" and "policy-name"
	v := NewVocabulary(completeHosts)
	for _, key := range []string{"policy_name:", "policy-name:"} {
		if got := terms(v.Complete(key)); !reflect.DeepEqual(got, []string{key + "web$"}) {
			t.Errorf("%s: got %v", key, got)
		}
	}
}

func TestCompleteSourceValuesAreSourceNamesAndTypes(t *testing.T) {
	got := terms(NewVocabulary(completeHosts).Complete("source:"))
	want := []string{"source:inv$", "source:inventory$", "source:gcp$", "source:gcp1$"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	have := map[string]bool{}
	for _, g := range got {
		have[g] = true
	}
	for _, w := range want {
		if !have[w] {
			t.Errorf("missing %q in %v", w, got)
		}
	}
}

func TestCompleteOffersNoValuesForNameOrAddr(t *testing.T) {
	v := NewVocabulary(completeHosts)
	for _, term := range []string{"name:", "addr:", "ip:", "address:"} {
		if got := v.Complete(term); len(got) != 0 {
			t.Errorf("%s: got %+v", term, got)
		}
	}
}

func TestCompleteSkipsValuesWithWhitespaceAndUnknownKeys(t *testing.T) {
	hosts := []model.Host{{Name: "a", Sources: []model.Provenance{src("s", "inventory", map[string]string{"note": "two words", "k": "ok"})}}}
	v := NewVocabulary(hosts)
	if got := v.Complete("note:"); len(got) != 0 {
		t.Errorf("whitespace value: got %+v", got)
	}
	if got := v.Complete("nokey:"); len(got) != 0 {
		t.Errorf("unknown key: got %+v", got)
	}
	if got := terms(v.Complete("k:")); !reflect.DeepEqual(got, []string{"k:ok$"}) {
		t.Errorf("got %v", got)
	}
}

func TestCompleteDoesNotOfferAKeyNoHostHas(t *testing.T) {
	if got := NewVocabulary(nil).Complete(""); len(got) != 0 {
		t.Fatalf("no Hosts: got %+v", got)
	}
	// none of completeHosts has a "color"; only web-01 has an address
	hosts := []model.Host{{Name: "a", Sources: []model.Provenance{src("s", "inventory", nil)}}}
	if got := NewVocabulary(hosts).Complete("ad"); len(got) != 0 {
		t.Fatalf("no addresses: got %+v", got)
	}
}

func TestCompleteWithinCountsOnlyKeptHostsAndOrdersByThoseCounts(t *testing.T) {
	// web-01 and dev-01 are kept: both are us-east1, nobody kept is us-east4 or europe-west1
	got := NewVocabulary(completeHosts).CompleteWithin("region:", []int{0, 3})
	want := []Completion{{"region:us-east1$", 2}, {"region:europe-west1$", 0}, {"region:us-east4$", 0}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestCompleteWithinCountsKeysOfKeptHosts(t *testing.T) {
	v := NewVocabulary(completeHosts)
	got := v.CompleteWithin("r", []int{0, 1, 2})
	want := []Completion{{"region:", 3}, {"rack:", 0}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestCompleteWithinCountsBuiltInKeysAndSourceValues(t *testing.T) {
	v := NewVocabulary(completeHosts)
	if got, want := v.CompleteWithin("so", []int{3}), []Completion{{"source:", 1}}; !reflect.DeepEqual(got, want) {
		t.Errorf("key: got %+v, want %+v", got, want)
	}
	// only web-01 is kept: it is on inv (inventory); db-01's gcp Source is not
	got := v.CompleteWithin("source:", []int{0})
	want := []Completion{{"source:inv$", 1}, {"source:inventory$", 1}, {"source:gcp$", 0}, {"source:gcp1$", 0}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("values: got %+v, want %+v", got, want)
	}
}

func TestCompleteWithinNoKeptHostsCountsEverythingZero(t *testing.T) {
	got := NewVocabulary(completeHosts).CompleteWithin("env:", []int{})
	want := []Completion{{"env:dev$", 0}, {"env:prod$", 0}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestCompleteWithinEveryHostEqualsComplete(t *testing.T) {
	v := NewVocabulary(completeHosts)
	all := []int{0, 1, 2, 3}
	for _, term := range []string{"", "e", "env:", "region:us", "source:", "group:"} {
		if got, want := v.CompleteWithin(term, all), v.Complete(term); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: got %+v, want %+v", term, got, want)
		}
	}
}

func TestKeptIsTheIndexesOfTheHostsAQueryKeeps(t *testing.T) {
	if got, want := Kept(completeHosts, Parse("env:prod")), []int{0, 1, 2}; !slices.Equal(got, want) {
		t.Errorf("env:prod: got %v, want %v", got, want)
	}
	if got, want := Kept(completeHosts, Parse("")), []int{0, 1, 2, 3}; !slices.Equal(got, want) {
		t.Errorf("empty: got %v, want %v", got, want)
	}
}

func TestCompleteInCountsHostsTheRestOfTheQueryKeeps(t *testing.T) {
	v := NewVocabulary(completeHosts)
	for _, c := range []struct {
		name, term, rest string
		want             []Completion
	}{
		{"empty rest counts every Host", "env:", "", []Completion{{"env:prod$", 3}, {"env:dev$", 1}}},
		{"rest narrows the counts", "env:", "region:us-east1", []Completion{{"env:dev$", 1}, {"env:prod$", 1}}},
		{"Empty Choice stays, counted 0", "env:", "region:us-east4", []Completion{{"env:prod$", 1}, {"env:dev$", 0}}},
		{"keys follow the rest too", "r", "region:us-east4", []Completion{{"region:", 1}, {"rack:", 0}}},
		{"rest with a built-in key", "env:", "name:web", []Completion{{"env:prod$", 2}, {"env:dev$", 0}}},
	} {
		if got := v.CompleteIn(c.term, c.rest); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

// A value Choice asks for exactly the value its count is of, so a Host whose
// value merely contains it is not kept.
func TestAValueChoiceKeepsExactlyTheHostsItCounts(t *testing.T) {
	hosts := []model.Host{
		{Name: "a", Sources: []model.Provenance{src("s", "inventory", map[string]string{"env": "prod", "price": "9$"})}},
		{Name: "b", Sources: []model.Provenance{src("s", "inventory", map[string]string{"env": "preprod", "price": "9"})}},
		// a literal "*" value is a Choice like any other, and exactly that
		{Name: "c", Sources: []model.Provenance{src("s", "inventory", map[string]string{"env": "*"})}},
	}
	v := NewVocabulary(hosts)
	for _, term := range []string{"env:", "!env:", "price:", "!price:", "source:"} {
		cs := v.Complete(term)
		if len(cs) == 0 {
			t.Fatalf("Complete(%q) offered nothing", term)
		}
		for _, c := range cs {
			if !strings.HasSuffix(c.Term, "$") {
				t.Errorf("Choice %q does not end in $", c.Term)
			}
			if got := len(Kept(hosts, Parse(c.Term))); got != c.Hosts {
				t.Errorf("Choice %q counts %d, but the Query keeps %d", c.Term, c.Hosts, got)
			}
		}
	}
	// the literal "*" is offered as env:*$, counted once, and so is its negation
	for term, want := range map[string]int{"env:*$": 1, "!env:*$": 2} {
		prefix := term[:strings.Index(term, ":")+1]
		var found bool
		for _, c := range v.Complete(prefix) {
			if c.Term == term {
				found = true
				if c.Hosts != want {
					t.Errorf("Choice %q counts %d, want %d", term, c.Hosts, want)
				}
			}
		}
		if !found {
			t.Errorf("%q is not offered: %v", term, terms(v.Complete(prefix)))
		}
	}
	// the value "9$" is still offered, with one more $, which means exactly "9$"
	var found bool
	for _, c := range v.Complete("price:") {
		if c.Term == "price:9$$" {
			found = true
			if got := Kept(hosts, Parse(c.Term)); len(got) != 1 || hosts[got[0]].Name != "a" {
				t.Errorf("price:9$$ keeps %v, want only a", got)
			}
		}
	}
	if !found {
		t.Errorf("price:9$$ is not offered: %v", terms(v.Complete("price:")))
	}
}
