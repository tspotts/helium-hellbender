// Package cli implements the hh command line.
package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/tspotts/helium-hellbender/internal/buildinfo"
	"github.com/tspotts/helium-hellbender/internal/cache"
	"github.com/tspotts/helium-hellbender/internal/config"
	"github.com/tspotts/helium-hellbender/internal/syncer"
)

// Exit codes.
const (
	ExitOK          = 0
	ExitError       = 1
	ExitUsage       = 2
	ExitNoMatch     = 3
	ExitMany        = 4
	ExitScopeFailed = 5
	ExitExecFailed  = 6 // an Exec had a Result that was not success

	ExitInterrupted = 130
)

type app struct {
	out, err io.Writer
	cfg      *config.Config
	cfgPath  string
	// overrides are this run's Setting flags, already applied to cfg; kept to
	// pass on to a background Sync.
	overrides config.Overrides
	cache     *cache.Cache
	now       func() time.Time
	// outInk and errInk paint what hh exec prints to stdout and to stderr; the
	// zero value is plain text. cmdExec sets them for a run that prints Results.
	outInk, errInk ink
	// outWidth is the number of columns of stdout when it is a terminal, and 0
	// when it is not; cmdExec sets it with the inks. The Joined output is laid out
	// by it.
	outWidth int
}

const usageText = `usage: hh [--config FILE] <command>

commands:
  sync [source...]           pull Sources into the Cache (the detached auto-sync
                             uses an internal --background flag)
  search [--long | --json] [query]
                             print the matching FQDNs, one to a line; --long
                             adds address and Sources (never connects)
  exec [-m|--max-jobs N] [-g|--group] [-j|--join] [--one-per-line] [--diff] [-t|--trim] [-a|--anonymous] [-q|--quiet] [-o|--option key=val]... [--timeout DUR] [--dry-run] [--addr A] <terms...> -- <remote command...>
                             have ssh run the Remote command on every matching Host,
                             N at a time (default 50), and print each line it
                             prints as "[host] line", or with --group under a
                             "==> host <==" heading shown when output switches
                             Host, or with --join (not with --group) one report
                             after every Host has ended, grouping the Hosts that
                             ended alike (same exit status, stdout and stderr),
                             the largest group first, under an index with a row
                             for each; a group's Hosts are in columns on a
                             terminal and one to a line otherwise, and
                             --one-per-line keeps the list on a terminal;
                             --diff shows each group's stdout as a diff against
                             the biggest group's;
                             --trim shows each Host as the shortest dot-separated
                             prefix of its name that no other Host in the run
                             shares (an IP address stays whole); --anonymous
                             prints lines with no "[host] " (not with --group
                             or --join); --quiet runs ssh with -q, which hides
                             its warnings such as "Permanently added ... to
                             the list of known hosts" (and its error text);
                             --timeout kills a Host still running after
                             DUR (30s, 2m; off by default); --dry-run prints
                             each ssh line and runs nothing; output is coloured
                             on a terminal (NO_COLOR turns it off); short flags
                             combine (-jq is -j -q; -jm 10 is -j -m 10)
  sources [--json]           show each Source and Scope: last sync, stale, errors
  sample <source> [--count N] [--host NAME] [--scope SCOPE]
                             fetch a Source live and save a Sample of its first
                             Hosts (default 3); print each path with an example
  config check               render every Template against the saved Samples and
                             report problems (offline; exit 1 on any problem)
  clear-cache                delete the Cache (the next sync refills it)
  completion <zsh|bash>      print a shell completion script
  init <zsh|bash>            print the shell integration: F3 and F4 in the Picker
                             return to the prompt with "hh search <query>" or
                             "hh exec <query> -- " typed in
  example-config [type]      print the Example config, or with a Source type
                             (inventory, gcp, chef, relbase) one entry to append
  version                    print the build facts (with the Wordmark on a terminal)
  [connect] [query] [--addr A] [--dry-run] [-- ssh-args...]
                             connect to the matching Host

flags:
  --config FILE   config file (default ~/.config/hh/config.toml, or $HH_CONFIG)
  --version       print the one-line version

exit codes:
  0    ok
  1    error, missing or invalid config, the picker was cancelled, or exec lost its stdout
  2    usage error
  3    no match
  4    several matches and no terminal to choose on
  5    sync finished but a Scope failed
  6    exec: a Host did not succeed (the Remote command failed, it was unreachable, or it timed out)
  130  interrupted

Setting flags replace the matching [settings] key of the config file for one
run, before or after the command (see docs/configuration.md):
  --auto-sync, --no-auto-sync                 start a background Sync when a Scope is due
  --stale-after DUR, --retry-after DUR        how old data may get; backoff after a failure
  --warn-stale, --no-warn-stale               warn on a terminal about Stale data
  --address-preference KIND,...               order of internal, external, name
  --probe-ssh-config, --no-probe-ssh-config   connect by plain name when ssh config has a block
  --picker-layout NAME, --tile-flow NAME      Picker layout; how Source tiles flow
  --picker-highlight NAME                     how the Picker draws the Highlight
  --picker-autocomplete, --no-picker-autocomplete
                                              Tab completes the Filter term at the Caret
  --picker-empty-choices dim|hide|keep        how the Completion box shows Empty Choices
  --picker-selection NAME                     how the Host list draws the Selection
`

// Run executes hh with args (excluding argv[0]) and returns the exit code.
func Run(args []string, stdout, stderr io.Writer, info buildinfo.Info) int {
	a := &app{out: stdout, err: stderr, now: time.Now}
	defer startCPUProfile(stderr)()

	var configFlag string
	var rest []string
	for i := 0; i < len(args); i++ {
		if args[i] == "--" {
			// ssh passthrough, not inspected here.
			rest = append(rest, args[i:]...)
			break
		}
		switch args[i] {
		case "--version":
			fmt.Fprintln(stdout, info.Line())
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

	overrides, rest, err := config.ParseOverrides(rest)
	if err != nil {
		return a.usage(err.Error())
	}
	a.overrides = overrides

	path := config.DefaultPath(configFlag)
	if len(rest) > 0 {
		// Commands that work without a config file.
		switch rest[0] {
		case "clear-cache":
			return a.cmdClearCache(rest[1:])
		case "completion":
			return a.cmdCompletion(rest[1:])
		case "init":
			return a.cmdInit(rest[1:])
		case "example-config":
			return a.cmdExampleConfig(rest[1:])
		case "version":
			return a.cmdVersion(rest[1:], info)
		case "__highlights":
			return a.cmdHighlights()
		}
	}

	cfg, err := config.Load(path)
	// Only the default location is filled in: a path the user named that does
	// not exist is more likely a typo than a request for a new file.
	if errors.Is(err, config.ErrNotFound) && configFlag == "" && os.Getenv("HH_CONFIG") == "" {
		if err = config.WriteExample(path); err != nil {
			fmt.Fprintf(stderr, "hh: no config file found at %s, and writing one failed: %v\n", path, err)
			return ExitError
		}
		fmt.Fprintf(stderr, "hh: wrote the Example config to %s; add your Sources to it\n", path)
		cfg, err = config.Load(path)
	}
	if errors.Is(err, config.ErrNotFound) {
		fmt.Fprintf(stderr, "hh: no config file found at %s\nCreate one with: hh example-config > %s\n", path, path)
		return ExitError
	}
	if err != nil {
		fmt.Fprintf(stderr, "hh: %v\n", err)
		return ExitError
	}
	for _, w := range cfg.Warnings() {
		fmt.Fprintf(stderr, "hh: warning: %s\n", w)
	}
	overrides.Apply(&cfg.Settings)
	a.cfg = cfg
	a.cfgPath = path

	if len(rest) == 0 {
		// bare hh: the picker over all Hosts
		return a.cmdConnect(nil)
	}
	switch rest[0] {
	case "sync", "search", "sources", "exec":
		c, err := cache.Open(cachePath())
		if err != nil {
			return a.fail(err)
		}
		defer c.Close()
		if err := syncer.PruneRemoved(cfg, c); err != nil {
			return a.fail(err)
		}
		a.cache = c
		if rest[0] == "sources" {
			return a.cmdSources(rest[1:])
		}
		if rest[0] == "sync" {
			return a.cmdSync(rest[1:])
		}
		if rest[0] == "exec" {
			return a.cmdExec(rest[1:])
		}
		return a.cmdSearch(rest[1:])
	case "sample":
		return a.cmdSample(rest[1:])
	case "config":
		return a.cmdConfig(rest[1:])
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
	return filepath.Join(base, "hh", "cache.db")
}

func lockPath() string { return filepath.Join(filepath.Dir(cachePath()), "sync.lock") }

func logPath() string {
	base := os.Getenv("XDG_STATE_HOME")
	if base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(base, "hh", "sync.log")
}

// isFlag reports whether arg looks like a flag. Unknown flags are bad usage
// rather than query terms (exit 2). Everything after "--" is never inspected.
func isFlag(arg string) bool { return len(arg) > 1 && strings.HasPrefix(arg, "-") }

func (a *app) usage(msg string) int {
	fmt.Fprintf(a.err, "hh: %s\n", msg)
	return ExitUsage
}

func (a *app) fail(err error) int {
	fmt.Fprintf(a.err, "hh: %v\n", err)
	return ExitError
}
