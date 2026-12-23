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
	literal := false // after "--" every argument is a term
	for _, arg := range args {
		switch {
		case literal:
			terms = append(terms, arg)
		case arg == "--":
			literal = true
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
		return a.noMatch()
	}
	return ExitOK
}

// noMatch reports that a Query matched no Host and returns the exit code for it.
func (a *app) noMatch() int {
	fmt.Fprintln(a.err, "hh: no match")
	return ExitNoMatch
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
