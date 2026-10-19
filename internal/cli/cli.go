// Package cli implements the sshf command line.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/mattn/go-isatty"
	"github.com/tspotts/helium-hellbender/internal/cache"
	"github.com/tspotts/helium-hellbender/internal/config"
	"github.com/tspotts/helium-hellbender/internal/lock"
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

	ExitInterrupted = 130
)

type app struct {
	out, err io.Writer
	cfg      *config.Config
	cfgPath  string
	// quietStale suppresses the stale warning (set for --json output).
	quietStale bool
	cache      *cache.Cache
	now        func() time.Time

	deferStale  bool // caller emits the stale warning itself (Connect)
	staleScopes int  // Scopes found Stale by the last loadAll
	// lastScopes/lastStale let callers emit the stderr stale warning once
	// they know no picker (with its own footer) will run.
	lastScopes []cache.ScopeStatus
	lastStale  func(source, scope string) bool
}

const usageText = `usage: sshf [--config FILE] <command>

commands:
  sync [source...]           pull Sources into the Cache (the detached auto-sync
                             uses an internal --background flag)
  search [--json] [query]    search the Cache (never connects)
  sources [--json]           show each Source and Scope: last sync, stale, errors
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
	a.cfgPath = path

	if len(rest) == 0 {
		// bare sshf: the picker over all Hosts
		return a.cmdConnect(nil)
	}
	switch rest[0] {
	case "sync", "search", "sources":
		c, err := cache.Open(cachePath())
		if err != nil {
			return a.fail(err)
		}
		defer c.Close()
		c.SetPriority(cfg.Settings.SourcePriority)
		a.cache = c
		if rest[0] == "sources" {
			return a.cmdSources(rest[1:])
		}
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

func lockPath() string { return filepath.Join(filepath.Dir(cachePath()), "sync.lock") }

func logPath() string {
	base := os.Getenv("XDG_STATE_HOME")
	if base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(base, "sshf", "sync.log")
}

// isFlag reports whether arg looks like a flag. Unknown flags are bad usage
// rather than query terms (exit 2). Everything after "--" is never inspected.
func isFlag(arg string) bool { return len(arg) > 1 && strings.HasPrefix(arg, "-") }

func (a *app) usage(msg string) int {
	fmt.Fprintf(a.err, "sshf: %s\n", msg)
	return ExitUsage
}

func (a *app) fail(err error) int {
	fmt.Fprintf(a.err, "sshf: %v\n", err)
	return ExitError
}

// cmdSync runs `sshf sync [--background] [source...]`. --background is the
// detached auto-sync: it exits silently if another sync holds the lock, only
// refreshes Stale Scopes that are not backed off, and logs to the state dir.
func (a *app) cmdSync(args []string) int {
	background := false
	var names []string
	for _, arg := range args {
		if arg == "--background" {
			background = true
		} else if isFlag(arg) {
			return a.usage(fmt.Sprintf("sync: unknown flag %q", arg))
		} else {
			names = append(names, arg)
		}
	}
	known := map[string]bool{}
	for _, s := range a.cfg.Sources {
		known[s.Name] = true
	}
	for _, n := range names {
		if !known[n] {
			return a.usage(fmt.Sprintf("unknown source %q", n))
		}
	}

	if background {
		l, ok, err := lock.TryAcquire(lockPath())
		if err != nil {
			return a.fail(err)
		}
		if !ok {
			return ExitOK
		}
		defer l.Release()
		if err := os.MkdirAll(filepath.Dir(logPath()), 0o755); err == nil {
			if logf, err := os.Create(logPath()); err == nil {
				defer logf.Close()
				a.out, a.err = logf, logf
			}
		}
		reports, err := syncer.SyncDue(a.cfg, a.cache, a.now())
		if err != nil {
			return a.fail(err)
		}
		return a.printReports(a.out, reports)
	}

	l, waited, code := a.acquireForeground()
	if l == nil {
		return code
	}
	defer l.Release()
	if waited {
		// The sync we waited for has just refreshed the Cache.
		return ExitOK
	}
	reports, err := syncer.Sync(a.cfg, a.cache, names, a.now())
	if err != nil {
		return a.fail(err)
	}
	return a.printReports(a.out, reports)
}

func (a *app) printReports(w io.Writer, reports []syncer.Report) int {
	code := ExitOK
	for _, r := range reports {
		fmt.Fprintln(w, r.Line())
		if !r.OK() {
			code = ExitPartial
		}
	}
	return code
}

// acquireForeground takes the sync lock, waiting (and saying so) if another
// sync holds it. Ctrl-C while waiting returns a nil lock and exit code 130.
func (a *app) acquireForeground() (l *lock.Lock, waited bool, code int) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	l, waited, err := lock.Acquire(ctx, lockPath(), func() {
		fmt.Fprintln(a.err, "sshf: background sync in progress, waiting...")
	})
	switch {
	case errors.Is(err, context.Canceled):
		return nil, waited, ExitInterrupted
	case err != nil:
		return nil, waited, a.fail(err)
	}
	return l, waited, ExitOK
}

// cmdSearch runs `sshf search [--json] [query...]`.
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

	a.quietStale = asJSON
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
	if !a.deferStale && !a.quietStale {
		a.warnLoadedStale()
	}
	return all, searchHosts(all, strings.Join(terms, " ")), ExitOK
}

// warnLoadedStale emits the stderr stale warning for the last loadAll.
func (a *app) warnLoadedStale() {
	if a.lastStale != nil {
		a.warnStale(a.lastScopes, a.lastStale)
	}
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
		// Wait for a running sync first; it may fill the Cache for us.
		l, _, code := a.acquireForeground()
		if l == nil {
			return nil, code
		}
		defer l.Release()
		if scopes, err = a.cache.Scopes(); err != nil {
			return nil, a.fail(err)
		}
	}
	if len(scopes) == 0 {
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
	if a.cfg.Settings.AutoSync && syncer.Due(a.cfg, scopes, a.now()) {
		a.spawnBackgroundSync()
	}
	markStale(merged, stale)
	a.staleScopes = 0
	for _, sc := range scopes {
		if stale(sc.Source, sc.Scope) {
			a.staleScopes++
		}
	}
	a.lastScopes, a.lastStale = scopes, stale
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

// spawnBackgroundSync starts a detached `sshf sync --background`. It is
// best-effort and never waits: the caller answers from the current Cache.
func (a *app) spawnBackgroundSync() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	cmd := exec.Command(exe, "--config", a.cfgPath, "sync", "--background")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if cmd.Start() == nil {
		cmd.Process.Release()
	}
}

// isTerminal reports whether w is a terminal; a variable so tests can fake it.
var isTerminal = func(w io.Writer) bool {
	f, ok := w.(*os.File)
	return ok && isatty.IsTerminal(f.Fd())
}

// warnStale prints the one-line stale warning: stderr TTY only, never with
// --json (callers skip it), and silenced by warn_stale = false.
func (a *app) warnStale(scopes []cache.ScopeStatus, stale func(source, scope string) bool) {
	if !a.cfg.Settings.WarnStale || !isTerminal(a.err) {
		return
	}
	n := 0
	for _, s := range scopes {
		if stale(s.Source, s.Scope) {
			n++
		}
	}
	if n > 0 {
		fmt.Fprintf(a.err, "sshf: warning: %d scope(s) stale, results may be outdated (run `sshf sources` for details)\n", n)
	}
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
