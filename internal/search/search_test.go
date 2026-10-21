package search

import (
	"reflect"
	"strings"
	"testing"
	"unicode"

	"github.com/tspotts/helium-hellbender/internal/model"
)

func obs(field, value, source string) model.Observed {
	return model.Observed{Value: value, Provenance: model.Provenance{Source: source}}
}

// fixedHosts is a fixed Host set in the shape the Merger produces.
func fixedHosts() []model.Host {
	return []model.Host{
		{
			Name: "web1.corp.example.com", Aliases: []string{"web1", "web1.example.com"},
			Addresses:   []model.Address{{Kind: model.KindAnsibleHost, Value: "34.1.1.1"}, {Kind: model.KindInternal, Value: "10.0.0.1"}},
			Labels:      []string{"chef-tag=web", "group=web", "team=web"},
			Environment: "live", OS: "ubuntu", SSHUser: "admin", SSHPort: 2222,
			Sources: []model.Provenance{
				{Source: "inv", SourceType: "inventory", Name: "web1.example.com"},
				{Source: "chef", SourceType: "chef", Name: "web1.corp.example.com", Attributes: map[string]string{"run_list": "role[web]"}},
				{Source: "gcp-p1", SourceType: "gcp", Name: "web1", Attributes: map[string]string{"zone": "us-east1-b"}},
			},
			Observed: map[string][]model.Observed{
				"environment": {obs("environment", "live", "inv"), obs("environment", "prod", "chef"), obs("environment", "production", "gcp-p1")},
				"os":          {obs("os", "ubuntu", "chef"), obs("os", "debian", "gcp-p1")},
				"ssh_user":    {obs("ssh_user", "admin", "inv"), obs("ssh_user", "svc", "gcp-p1")},
				"ssh_port":    {obs("ssh_port", "2222", "inv"), obs("ssh_port", "22", "gcp-p1")},
			},
		},
		{
			Name: "db1", Addresses: []model.Address{{Kind: model.KindInternal, Value: "10.0.0.9"}},
			Labels: []string{"group=db"}, Environment: "prod",
			Sources:  []model.Provenance{{Source: "inv", SourceType: "inventory", Name: "db1"}},
			Observed: map[string][]model.Observed{"environment": {obs("environment", "prod", "inv")}},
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
		{"web prod", []string{"web1.corp.example.com"}},        // terms are ANDed; prod is a non-winning value
		{"web db1", []string{}},                                // AND with no overlap
		{"wb1", []string{"web1.corp.example.com"}},             // fuzzy name
		{"env:live", []string{"web1.corp.example.com"}},        // winning value
		{"env:prod", []string{"db1", "web1.corp.example.com"}}, // any observed value
		{"env:production", []string{"web1.corp.example.com"}},
		{"environment:prod group:db", []string{"db1"}},
		{"os:debian", []string{"web1.corp.example.com"}},
		{"user:svc", []string{"web1.corp.example.com"}},
		{"port:22", []string{"web1.corp.example.com"}},
		{"group:web", []string{"web1.corp.example.com"}},
		{"chef-tag:web", []string{"web1.corp.example.com"}},
		{"source:gcp-p1", []string{"web1.corp.example.com"}},
		{"source:inventory", []string{"10.1.2.3", "db1", "web1.corp.example.com"}},
		{"name:web1", []string{"web1.corp.example.com"}},
		{"zone:us-east1-b", []string{"web1.corp.example.com"}},
		{"env:staging", []string{}},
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
		subseq      bool
		want        string
	}{
		{"web", "my-web1.example.com", true, "my-WEB1.example.com"},
		{"wb1", "web1.example.com", true, "WeB1.example.com"},
		{"wb1", "web1.example.com", false, "web1.example.com"},
		{"WEB ex", "web1.example.com", true, "WEB1.EXample.com"},
		{"env:prod web", "web1", true, "WEB1"},
		{"zzz", "web1", true, "web1"},
		{"", "web1", true, "web1"},
	}
	for _, c := range cases {
		if got := marked(c.text, Parse(c.query).Highlight(c.text, c.subseq)); got != c.want {
			t.Errorf("Highlight(%q, %q, %v) = %q, want %q", c.query, c.text, c.subseq, got, c.want)
		}
	}
}
