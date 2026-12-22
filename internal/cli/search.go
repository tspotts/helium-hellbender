package cli

import (
	"fmt"
	"strings"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/picker"
	"github.com/tspotts/helium-hellbender/internal/search"
)

// cmdSearch runs `hh search [--json | --long] [query...]`. It prints the Names
// list unless asked for JSON or the Long listing.
func (a *app) cmdSearch(args []string) int {
	asJSON, long := false, false
	var terms []string
	for _, arg := range args {
		switch {
		case arg == "--json":
			asJSON = true
		case arg == "--long" || arg == "-l":
			long = true
		case isFlag(arg):
			return a.usage(fmt.Sprintf("search: unknown flag %q", arg))
		default:
			terms = append(terms, arg)
		}
	}
	if asJSON && long {
		return a.usage("search: --long and --json ask for different formats; use one")
	}

	// --json output stays clean of the stale warning.
	loaded, hosts, code := a.loadAndSearch(terms, !asJSON)
	if code != ExitOK {
		return code
	}
	for _, w := range queryWarnings(loaded.hosts, strings.Join(terms, " ")) {
		fmt.Fprintln(a.err, "hh: "+w)
	}

	if asJSON {
		if hosts == nil {
			hosts = []model.Host{}
		}
		if err := writeJSON(a.out, hosts); err != nil {
			return a.fail(err)
		}
	} else if len(hosts) > 0 {
		if long {
			writeTable(a.out, hosts)
		} else {
			writeNames(a.out, hosts)
		}
	}
	if len(hosts) == 0 {
		fmt.Fprintln(a.err, "hh: no match")
		return ExitNoMatch
	}
	return ExitOK
}

// loadAndSearch returns what loadAll loaded and the Hosts matching terms. It
// emits the stale warning when warn is set; Connect passes false because it
// decides later whether a picker footer replaces the warning. A non-zero code
// means the error is already reported.
func (a *app) loadAndSearch(terms []string, warn bool) (loaded loadResult, matched []model.Host, code int) {
	loaded, code = a.loadAll()
	if code != ExitOK {
		return loadResult{}, nil, code
	}
	if warn {
		a.warnStale(loaded)
	}
	return loaded, searchHosts(loaded.hosts, strings.Join(terms, " ")), ExitOK
}

// searchHosts is the one Search engine entry point, shared by `search`,
// Connect and the picker.
func searchHosts(all []model.Host, query string) []model.Host {
	return search.Run(all, search.Parse(query))
}

// queryWarnings are the messages for what is wrong with query: each double
// negation, then each Filter term key that matches nothing in hosts.
func queryWarnings(hosts []model.Host, query string) []string {
	q := search.Parse(query)
	var out []string
	for _, d := range q.DoubleNegations() {
		out = append(out, d.Message())
	}
	for _, u := range search.UnknownKeys(hosts, q) {
		out = append(out, u.Message())
	}
	return out
}

// queryHinter is the Picker's Query line hint: the first of queryWarnings.
func queryHinter(hosts []model.Host) picker.HintFunc {
	return func(query string) string {
		for _, w := range queryWarnings(hosts, query) {
			return w
		}
		return ""
	}
}

// searchCommand is the Search command for query: `hh search` and each Term,
// shell-quoted only where the shell would otherwise read it differently.
func searchCommand(query string) string {
	words := []string{"hh", "search"}
	for _, term := range strings.Fields(query) {
		words = append(words, shellQuote(term))
	}
	return strings.Join(words, " ")
}

// shellQuote is s as one shell word: unchanged when every character is plain,
// otherwise in single quotes with each ' written as '\”.
func shellQuote(s string) string {
	if s != "" && !strings.ContainsFunc(s, func(r rune) bool { return !plainShellRune(r) }) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// plainShellRune is whether r means itself in a shell word, so a Term of such
// runes needs no quotes.
func plainShellRune(r rune) bool {
	switch {
	case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		return true
	}
	return strings.ContainsRune("_@%+=:,./-", r)
}
