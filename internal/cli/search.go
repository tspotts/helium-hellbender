package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/picker"
	"github.com/tspotts/helium-hellbender/internal/search"
)

// cmdSearch runs `hh search [--json] [query...]`.
func (a *app) cmdSearch(args []string) int {
	asJSON := false
	var terms []string
	for _, arg := range args {
		if arg == "--json" {
			asJSON = true
		} else if isFlag(arg) {
			return a.usage(fmt.Sprintf("search: unknown flag %q", arg))
		} else {
			terms = append(terms, arg)
		}
	}

	// --json output stays clean of the stale warning.
	loaded, hosts, code := a.loadAndSearch(terms, !asJSON)
	if code != ExitOK {
		return code
	}
	for _, u := range search.UnknownKeys(loaded.hosts, search.Parse(strings.Join(terms, " "))) {
		fmt.Fprintln(a.err, unknownKeyMessage(u))
	}

	if asJSON {
		if hosts == nil {
			hosts = []model.Host{}
		}
		enc := json.NewEncoder(a.out)
		enc.SetIndent("", "  ")
		if err := enc.Encode(hosts); err != nil {
			return a.fail(err)
		}
	} else if len(hosts) > 0 {
		writeTable(a.out, hosts)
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

// unknownKeyHinter is the Picker's Query line hint: the first Filter term key
// of the query that matches nothing in hosts.
func unknownKeyHinter(hosts []model.Host) picker.HintFunc {
	return func(query string) string {
		for _, u := range search.UnknownKeys(hosts, search.Parse(query)) {
			return describeUnknownKey("unknown key", u)
		}
		return ""
	}
}

// unknownKeyMessage is the stderr line for a Filter term key that matches
// nothing in the Cache.
func unknownKeyMessage(u search.UnknownKey) string {
	return "hh: " + describeUnknownKey("unknown filter key", u)
}

// describeUnknownKey is what, quoting the key and the suggestion when there is one.
func describeUnknownKey(what string, u search.UnknownKey) string {
	if u.Suggestion == "" {
		return fmt.Sprintf("%s %q", what, u.Key)
	}
	return fmt.Sprintf("%s %q (did you mean %q?)", what, u.Key, u.Suggestion)
}
