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

// Run executes hh with args (excluding argv[0]) and returns the exit code.
func Run(args []string, stdout, stderr io.Writer, info buildinfo.Info) int {
	a := &app{out: stdout, err: stderr, now: time.Now}
	defer startCPUProfile(stderr)()

	var configFlag string
	var rest []string
	wantHelp := false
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
			// Which page is known once the command is: see below.
			wantHelp = true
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
	if wantHelp {
		// Help wins over a bad flag, as it always did: it is for the user who is
		// still working out the flags.
		if err != nil {
			rest = nil
		}
		return a.cmdHelp(rest, info)
	}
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
