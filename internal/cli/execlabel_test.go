package cli

import (
	"slices"
	"strings"
	"testing"
)

// -t shows each Host as the shortest dot-separated prefix of its name that no
// other Host in the run shares; a Host with no such prefix keeps its whole name,
// and so does an IP address. The expected labels below are worked out by hand
// from that rule, not computed.
func TestTrimLabels(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		hosts []string
		want  []string
	}{
		{
			"labels that differ at the first dot",
			[]string{"web-01.us-central1-a.example.internal", "web-02.us-central1-b.example.internal"},
			[]string{"web-01", "web-02"},
		},
		{
			"first labels alike, second labels differ",
			[]string{"web-01.example.internal", "web-01.other.internal"},
			[]string{"web-01.example", "web-01.other"},
		},
		{
			"a lone Host is its first label",
			[]string{"web-01.example.internal"},
			[]string{"web-01"},
		},
		{
			"a single label stays as it is",
			[]string{"web-01"},
			[]string{"web-01"},
		},
		{
			"three Hosts of which only two collide at the first label",
			[]string{"web-01.example.internal", "web-01.other.internal", "db-01.example.internal"},
			[]string{"web-01.example", "web-01.other", "db-01"},
		},
		{
			"the order of the names does not matter",
			[]string{"db-01.example.internal", "web-01.other.internal", "web-01.example.internal"},
			[]string{"db-01", "web-01.other", "web-01.example"},
		},
		{
			"names with different numbers of labels",
			[]string{"a.b.c.d", "a.x", "m"},
			[]string{"a.b", "a.x", "m"},
		},
		{
			"a deeper name that differs only at its last label",
			[]string{"app.eu.example.internal", "app.eu.example.test"},
			[]string{"app.eu.example.internal", "app.eu.example.test"},
		},
		{
			"one name is the prefix of another: both keep their whole names",
			[]string{"web-01", "web-01.example.internal"},
			[]string{"web-01", "web-01.example.internal"},
		},
		{
			"the longer name first makes no difference",
			[]string{"web-01.example.internal", "web-01"},
			[]string{"web-01.example.internal", "web-01"},
		},
		{
			"a prefix pair does not stop a third Host from being trimmed",
			[]string{"web-01", "web-01.example.internal", "db-01.example.internal"},
			[]string{"web-01", "web-01.example.internal", "db-01"},
		},
		{
			"a name that begins with another's first labels but is not a whole-label prefix",
			[]string{"web-1.example.internal", "web-10.example.internal"},
			[]string{"web-1", "web-10"},
		},
		{
			"an IPv4 address alone is never cut at its first dot",
			[]string{"192.0.2.5"},
			[]string{"192.0.2.5"},
		},
		{
			"two IPv4 addresses that share their first three labels",
			[]string{"192.0.2.5", "192.0.2.6"},
			[]string{"192.0.2.5", "192.0.2.6"},
		},
		{
			"an address beside a hostname",
			[]string{"192.0.2.5", "web-01.example.internal"},
			[]string{"192.0.2.5", "web-01"},
		},
		{
			"an address beside another address and a hostname",
			[]string{"192.0.2.5", "web-01.example.internal", "192.0.2.6", "web-02.example.internal"},
			[]string{"192.0.2.5", "web-01", "192.0.2.6", "web-02"},
		},
		{
			"an IPv6 address",
			[]string{"2001:db8::5", "web-01.example.internal"},
			[]string{"2001:db8::5", "web-01"},
		},
		{
			// It has dots, so a cut at the first dot would leave "::ffff:192".
			"an IPv4-mapped IPv6 address",
			[]string{"::ffff:192.0.2.5"},
			[]string{"::ffff:192.0.2.5"},
		},
		{
			"a hostname that starts like an address is trimmed like any hostname",
			[]string{"192.example.internal", "web-01.example.internal"},
			[]string{"192", "web-01"},
		},
		{
			// The Cache can hold two Hosts with one name (a short name does not link
			// Hosts), and two Hosts that look alike cannot be told apart by a prefix.
			"two Hosts with the same name",
			[]string{"web-01.example.internal", "web-01.example.internal"},
			[]string{"web-01.example.internal", "web-01.example.internal"},
		},
		{"no Hosts", nil, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			in := slices.Clone(c.hosts)
			got := trimLabels(in)
			if len(got) != len(c.want) || (len(got) > 0 && !slices.Equal(got, c.want)) {
				t.Errorf("trimLabels(%q) = %q, want %q", c.hosts, got, c.want)
			}
			if !slices.Equal(in, c.hosts) {
				t.Errorf("trimLabels changed its input: %q, was %q", in, c.hosts)
			}
		})
	}
}

// Whatever the Hosts, the labels never collide and each is a Host's own name or
// the start of it up to a dot, so the label still says which Host it is.
func TestTrimLabelsAreUniqueAndStartOfTheName(t *testing.T) {
	t.Parallel()
	for _, hosts := range [][]string{
		{"web-01.example.internal", "web-01.other.internal", "db-01.example.internal", "db-01"},
		{"a", "a.b", "a.b.c", "a.c", "b.a.c", "b.a"},
		{"192.0.2.5", "192.0.2.6", "192.0.2.5.example.internal", "192.0.2.6.example.internal", "192.example.internal"},
		{"web-01.us-central1-a.example.internal", "web-01.us-central1-b.example.internal", "web-01.us-central1-b.example.test"},
		{"x.y.z", "x.y.w", "x.v.z", "u.y.z"},
	} {
		got := trimLabels(hosts)
		if len(got) != len(hosts) {
			t.Fatalf("trimLabels(%q) gave %d labels", hosts, len(got))
		}
		seen := map[string]string{}
		for i, label := range got {
			if other, dup := seen[label]; dup {
				t.Errorf("trimLabels(%q): %q and %q are both shown as %q", hosts, other, hosts[i], label)
			}
			seen[label] = hosts[i]
			if hosts[i] != label && !strings.HasPrefix(hosts[i], label+".") {
				t.Errorf("trimLabels(%q): %q is shown as %q, which is not the start of it", hosts, hosts[i], label)
			}
		}
	}
}

// Two Hosts can have one name, and a label that names two Hosts tells the reader
// nothing in the summary or the header of a Joined group: such a label gets
// "#k", k counting from 1 in the order of the Hosts. A label no other Host has
// is left as it is.
func TestTellApart(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		labels []string
		want   []string
	}{
		{"no duplicate", []string{"web-01", "web-02"}, []string{"web-01", "web-02"}},
		{"a pair", []string{"web-01", "web-01"}, []string{"web-01#1", "web-01#2"}},
		{"a pair among others", []string{"db", "web-01", "app", "web-01"}, []string{"db", "web-01#1", "app", "web-01#2"}},
		{"three", []string{"a", "a", "a"}, []string{"a#1", "a#2", "a#3"}},
		{"two pairs", []string{"a", "b", "a", "b"}, []string{"a#1", "b#1", "a#2", "b#2"}},
		{"none", nil, []string{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			in := slices.Clone(c.labels)
			got := tellApart(in)
			if !slices.Equal(got, c.want) {
				t.Errorf("tellApart(%q) = %q, want %q", c.labels, got, c.want)
			}
			if !slices.Equal(in, c.labels) {
				t.Errorf("tellApart changed its argument: %q", in)
			}
		})
	}
}
