package cli

import (
	"net/netip"
	"slices"
	"strings"
)

// trimLabels is the label to show for each Host name under exec -t, in the
// order of names (ADR 0020, spec #424). A Host is shown as the shortest
// dot-separated prefix of its name that no other Host's name begins with. Two
// kinds of Host keep their whole name:
//
//   - one whose name is another's prefix, or has another Host's name as its
//     own prefix (web-01 and web-01.example.internal): no prefix separates the
//     two, and a cut of the longer name would read as if it were the shorter
//     Host. The same goes for two Hosts with one name, which the Cache can hold
//     (a short name does not link Hosts: see merge), so a label does not name
//     one Host;
//   - an IP address, which has no domain to cut off: "192.0.2.5" shown as
//     "192" would read as a different thing and collide with "192.0.2.6".
//
// An address still counts when the other Hosts are trimmed, so no label is
// another Host's whole name. The result never has two alike labels for
// different names. names is not changed.
func trimLabels(names []string) []string {
	// prefixes[i][k-1] is the first k labels of names[i], and begins[p] is how
	// many names p is a prefix of (a name is a prefix of itself, once).
	prefixes := make([][]string, len(names))
	begins := map[string]int{}
	isName := make(map[string]bool, len(names))
	for i, name := range names {
		isName[name] = true
		labels := strings.Split(name, ".")
		prefixes[i] = make([]string, len(labels))
		for k := range labels {
			p := strings.Join(labels[:k+1], ".")
			prefixes[i][k] = p
			begins[p]++
		}
	}

	shown := make([]string, len(names))
	for i, name := range names {
		shown[i] = name
		if _, err := netip.ParseAddr(name); err == nil {
			continue
		}
		if begins[name] > 1 { // another name is this one, or begins with it
			continue
		}
		// Another name is the start of this one.
		if slices.ContainsFunc(prefixes[i][:len(prefixes[i])-1], func(p string) bool { return isName[p] }) {
			continue
		}
		for _, p := range prefixes[i] {
			if begins[p] == 1 { // only this Host's name starts so
				shown[i] = p
				break
			}
		}
	}
	return shown
}

// tellApart is labels with "#k" added to each label that more than one Host has.
// (A stub: the next commit makes it do that.)
func tellApart(labels []string) []string { return slices.Clone(labels) }
