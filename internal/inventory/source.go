package inventory

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/tspotts/helium-hellbender/internal/model"
)

// Fetch reads every inventory file matched by paths. Each file is a Scope;
// a missing or unreadable file fails only its own Scope. When due is set,
// files it rejects are not read; they still count as existing. Due is a
// parameter rather than part of Options because Parse shares Options and has
// no use for it.
func Fetch(source string, paths []string, opts Options, due model.ScopeFilter) model.Fetched {
	var files []string
	seen := map[string]bool{}
	add := func(p string) {
		if !seen[p] {
			seen[p] = true
			files = append(files, p)
		}
	}
	for _, p := range paths {
		p = expandHome(p)
		if !strings.ContainsAny(p, "*?[") {
			add(p)
			continue
		}
		matches, _ := filepath.Glob(p)
		sort.Strings(matches)
		for _, m := range matches {
			add(m)
		}
	}

	out := model.Fetched{Exists: files, Authoritative: true}
	for _, f := range files {
		res := model.ScopeResult{Scope: f, Status: model.StatusOK}
		if due != nil && !due(f) {
			continue
		}
		start := time.Now()
		fh, err := os.Open(f)
		if err != nil {
			res.Status, res.Err = model.StatusFailed, err.Error()
			res.Duration = time.Since(start)
			out.Results = append(out.Results, res)
			continue
		}
		obs, warns, err := Parse(fh, opts)
		fh.Close()
		res.Duration = time.Since(start)
		switch {
		case err != nil:
			res.Status, res.Err = model.StatusFailed, err.Error()
		default:
			for i := range obs {
				obs[i].Source, obs[i].Scope = source, f
			}
			res.Observations = obs
			if len(warns) > 0 {
				// Skipped lines are a warning, not a failure: the Scope stays
				// ok (not Stale) and the warning is recorded in its error.
				res.Err = fmt.Sprintf("%d line(s) skipped: %s", len(warns), warns[0])
			}
		}
		out.Results = append(out.Results, res)
	}
	return out
}

func expandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, p[1:])
		}
	}
	return p
}
