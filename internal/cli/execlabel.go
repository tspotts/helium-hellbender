package cli

import (
	"net/netip"
	"slices"
	"strconv"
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

// tellApart is labels with "#k" added to each label that more than one Host
// has, k counting from 1 in the order of the Hosts, so a label in the summary,
// a heading or the header of a Joined group names one Host. (The Cache can hold
// two Hosts with one name: a short name does not link Hosts, see merge.) A label
// no other Host has is left alone, and labels is not changed.
func tellApart(labels []string) []string {
	count := map[string]int{}
	for _, l := range labels {
		count[l]++
	}
	seen := map[string]int{}
	out := make([]string, len(labels))
	for i, l := range labels {
		out[i] = l
		if count[l] > 1 {
			seen[l]++
			out[i] = l + "#" + strconv.Itoa(seen[l])
		}
	}
	return out
}
