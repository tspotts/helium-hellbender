// Package cli implements the sshf command line.
package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/tspotts/helium-hellbender/internal/cache"
	"github.com/tspotts/helium-hellbender/internal/config"
	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/search"
	"github.com/tspotts/helium-hellbender/internal/syncer"
)

// Exit codes.
const (
	ExitOK      = 0
	ExitError   = 1
	ExitUsage   = 2
	ExitNoMatch = 3
	ExitMany    = 4
	ExitPartial = 5
)

type app struct {
	out, err io.Writer
	cfg      *config.Config
	cache    *cache.Cache
	now      func() time.Time

	staleScopes int // Scopes found Stale by the last loadAll
}

const usageText = `usage: sshf [--config FILE] <command>

commands:
  sync [source...]           pull Sources into the Cache
  search [--json] [query]    search the Cache (never connects)
  [connect] [query] [--addr A] [--dry-run] [-- ssh-args...]
                             connect to the matching Host

flags:
  --config FILE   config file (default ~/.config/sshf/config.toml, or $SSHF_CONFIG)
  --version       print version
`

// Run executes sshf with args (excluding argv[0]) and returns the exit code.
func Run(args []string, stdout, stderr io.Writer, version string) int {
	a := &app{out: stdout, err: stderr, now: time.Now}

	var configFlag string
	var rest []string
	for i := 0; i < len(args); i++ {
		if args[i] == "--" {
			rest = append(rest, args[i:]...)
			break
		}
		switch args[i] {
		case "--version":
			fmt.Fprintf(stdout, "sshf %s\n", version)
			return ExitOK
		case "--help", "-h":
			fmt.Fprint(stdout, usageText)
			return ExitOK
		case "--config":
			if i+1 >= len(args) {
				return a.usage("--config needs a value")
			}
			configFlag = args[i+1]
			i++
		default:
			rest = append(rest, args[i])
		}
	}

	path := config.DefaultPath(configFlag)
	cfg, err := config.Load(path)
	if errors.Is(err, config.ErrNotFound) {
		fmt.Fprintf(stderr, "sshf: no config file found at %s\nCreate one, for example:\n\n%s", path, config.Example)
		return ExitError
	}
	if err != nil {
		fmt.Fprintf(stderr, "sshf: %v\n", err)
		return ExitError
	}
	a.cfg = cfg

	if len(rest) == 0 {
		// bare sshf: the picker over all Hosts
		return a.cmdConnect(nil)
	}
	switch rest[0] {
	case "sync", "search":
		c, err := cache.Open(cachePath())
		if err != nil {
			return a.fail(err)
		}
		defer c.Close()
		c.SetPriority(cfg.Settings.SourcePriority)
		a.cache = c
		if rest[0] == "sync" {
			return a.cmdSync(rest[1:])
		}
		return a.cmdSearch(rest[1:])
	case "connect":
		return a.cmdConnect(rest[1:])
	default:
		return a.cmdConnect(rest)
	}
}

func cachePath() string {
	base := os.Getenv("XDG_CACHE_HOME")
	if base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".cache")
	}
	return filepath.Join(base, "sshf", "cache.db")
}

func (a *app) usage(msg string) int {
	fmt.Fprintf(a.err, "sshf: %s\n", msg)
	return ExitUsage
}

func (a *app) fail(err error) int {
	fmt.Fprintf(a.err, "sshf: %v\n", err)
	return ExitError
}

// cmdSync runs `sshf sync [source...]`.
func (a *app) cmdSync(names []string) int {
	known := map[string]bool{}
	for _, s := range a.cfg.Sources {
		known[s.Name] = true
	}
	for _, n := range names {
		if !known[n] {
			return a.usage(fmt.Sprintf("unknown source %q", n))
		}
	}
	reports, err := syncer.Sync(a.cfg, a.cache, names, a.now())
	if err != nil {
		return a.fail(err)
	}
	code := ExitOK
	for _, r := range reports {
		fmt.Fprintln(a.out, r.Line())
		if !r.OK() {
			code = ExitPartial
		}
	}
	return code
}

// cmdSearch runs `sshf search [--json] [query...]`.
func (a *app) cmdSearch(args []string) int {
	asJSON := false
	var terms []string
	for _, arg := range args {
		if arg == "--json" {
			asJSON = true
		} else {
			terms = append(terms, arg)
		}
	}

	hosts, code := a.loadHosts(terms)
	if code != ExitOK {
		return code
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
		fmt.Fprintln(a.err, "sshf: no match")
		return ExitNoMatch
	}
	return ExitOK
}

// loadHosts returns the Hosts matching terms. A non-zero code means the error
// is already reported.
func (a *app) loadHosts(terms []string) ([]model.Host, int) {
	_, hosts, code := a.loadAndSearch(terms)
	return hosts, code
}

// loadAndSearch returns every Host and the subset matching terms.
func (a *app) loadAndSearch(terms []string) (all, matched []model.Host, code int) {
	all, code = a.loadAll()
	if code != ExitOK {
		return nil, nil, code
	}
	return all, searchHosts(all, strings.Join(terms, " ")), ExitOK
}

// searchHosts is the one Search engine entry point, shared by `search`,
// Connect and the picker.
func searchHosts(all []model.Host, query string) []model.Host {
	return search.Run(all, search.Parse(query))
}

// loadAll syncs on first run if the Cache is empty, then returns every merged
// Host.
func (a *app) loadAll() ([]model.Host, int) {
	scopes, err := a.cache.Scopes()
	if err != nil {
		return nil, a.fail(err)
	}
	if len(scopes) == 0 {
		// First run: block on a Sync so "no match" never means "not synced".
		fmt.Fprintln(a.err, "sshf: cache is empty, syncing...")
		reports, err := syncer.Sync(a.cfg, a.cache, nil, a.now())
		if err != nil {
			return nil, a.fail(err)
		}
		for _, r := range reports {
			fmt.Fprintln(a.err, r.Line())
		}
		if scopes, err = a.cache.Scopes(); err != nil {
			return nil, a.fail(err)
		}
		synced := false
		for _, s := range scopes {
			if s.Status != model.StatusFailed {
				synced = true
			}
		}
		if !synced {
			return nil, a.fail(errors.New("nothing synced"))
		}
	}

	merged, err := a.cache.Hosts()
	if err != nil {
		return nil, a.fail(err)
	}
	stale := syncer.StaleFunc(a.cfg, scopes, a.now())
	markStale(merged, stale)
	a.staleScopes = 0
	for _, sc := range scopes {
		if stale(sc.Source, sc.Scope) {
			a.staleScopes++
		}
	}
	return merged, ExitOK
}

func writeTable(w io.Writer, hosts []model.Host) {
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tADDRESS\tENV\tSOURCES")
	for _, h := range hosts {
		var srcs []string
		for _, s := range h.Sources {
			n := s.Source
			if s.Stale {
				n += " (stale)"
			}
			srcs = append(srcs, n)
		}
		env := h.Environment
		if env == "" {
			env = "-"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", h.Name, h.PrimaryAddress(), env, strings.Join(srcs, ","))
	}
	tw.Flush()
}

// markStale flags provenance whose Scope is Stale, wherever it appears.
func markStale(hosts []model.Host, stale func(source, scope string) bool) {
	for i := range hosts {
		h := &hosts[i]
		for j := range h.Sources {
			h.Sources[j].Stale = stale(h.Sources[j].Source, h.Sources[j].Scope)
		}
		for _, vals := range h.Observed {
			for k := range vals {
				p := &vals[k].Provenance
				p.Stale = stale(p.Source, p.Scope)
			}
		}
	}
}
