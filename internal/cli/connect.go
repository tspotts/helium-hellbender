package cli

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"syscall"

	"github.com/mattn/go-isatty"

	"github.com/tspotts/helium-hellbender/internal/cache"
	"github.com/tspotts/helium-hellbender/internal/config"
	"github.com/tspotts/helium-hellbender/internal/connect"
	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/picker"
	"github.com/tspotts/helium-hellbender/internal/search"
	"github.com/tspotts/helium-hellbender/internal/syncer"
)

// Hooks so tests can drive Connect without a terminal.
var (
	isTTY = func() bool {
		return isatty.IsTerminal(os.Stdin.Fd()) && isatty.IsTerminal(os.Stderr.Fd())
	}
	runPicker = func(m picker.Model) (picker.Action, error) {
		return picker.Run(m, os.Stdin, os.Stderr)
	}
	// probeSSH runs the ssh config probe (`ssh -G`).
	probeSSH = connect.RunSSH
	// staleFooter is the picker's footer line; empty for none.
	staleFooter = func(a *app, loaded loadResult) string {
		if !a.cfg.Settings.WarnStale || loaded.staleCount == 0 {
			return ""
		}
		return fmt.Sprintf("%d scope(s) stale: results may be outdated (run hh sync)", loaded.staleCount)
	}
)

var userAtQuery = regexp.MustCompile(`^([^@\s:]+)@(\S.*)$`)

// cmdConnect runs `hh [connect] [query...] [--addr A] [--dry-run] [-- ssh-args...]`.
func (a *app) cmdConnect(args []string) int {
	var terms, passthrough []string
	var addr string
	dryRun := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--":
			passthrough = args[i+1:]
			i = len(args)
		case "--dry-run":
			dryRun = true
		case "--addr":
			if i+1 >= len(args) {
				return a.usage("--addr needs a value")
			}
			addr = args[i+1]
			i++
		default:
			if isFlag(args[i]) {
				return a.usage(fmt.Sprintf("unknown flag %q", args[i]))
			}
			terms = append(terms, args[i])
		}
	}

	// user@ prefix on the first query term names the ssh user.
	queryUser := ""
	if len(terms) > 0 {
		if m := userAtQuery.FindStringSubmatch(terms[0]); m != nil {
			queryUser, terms[0] = m[1], m[2]
		}
	}

	if a.cache == nil {
		c, err := cache.Open(cachePath())
		if err != nil {
			return a.fail(err)
		}
		defer c.Close()
		if err := syncer.PruneRemoved(a.cfg, c); err != nil {
			return a.fail(err)
		}
		a.cache = c
	}
	// The stale warning waits until we know whether a picker (with its own
	// footer) will run.
	loaded, hosts, code := a.loadAndSearch(terms, false)
	if code != ExitOK {
		return code
	}
	if len(hosts) == 0 {
		fmt.Fprintln(a.err, "hh: no match")
		return ExitNoMatch
	}

	host := hosts[0]
	pickerRan := false
	if len(hosts) > 1 {
		if !isTTY() {
			fmt.Fprintf(a.err, "hh: %d hosts match; refine the query\n", len(hosts))
			writeTable(a.out, hosts)
			return ExitMany
		}
		m := picker.New(func(q string) []model.Host { return searchHosts(loaded.hosts, q) }, strings.Join(terms, " "))
		pickerRan = true
		m.Layout = pickerLayout(a.cfg.Settings.PickerLayout)
		m.TileFlow = pickerTileFlow(a.cfg.Settings.TileFlow)
		m.Highlight = pickerHighlight(a.cfg.Settings.PickerHighlight)
		m.Footer = staleFooter(a, loaded)
		m.SetHint(unknownKeyHinter(loaded.hosts))
		if a.cfg.Settings.PickerAutocomplete {
			v := search.NewVocabulary(loaded.hosts)
			m.SetComplete(func(term, rest string) []search.Completion {
				return v.CompleteWithin(term, search.Kept(loaded.hosts, search.Parse(rest)))
			})
			m.EmptyChoices = pickerEmptyChoices(a.cfg.Settings.PickerEmptyChoices)
		}
		act, err := runPicker(m)
		if err != nil || act.Kind != picker.ActionChoose {
			fmt.Fprintln(a.err, "hh: no host chosen")
			return ExitError
		}
		host = act.Host
	}

	if !pickerRan {
		a.warnStale(loaded)
	}

	opts := connect.Options{
		Preference:  a.cfg.Settings.AddressPreference,
		Addr:        addr,
		QueryUser:   queryUser,
		Passthrough: passthrough,
	}
	if a.cfg.Settings.ProbeSSHConfig {
		opts.Probe = probeSSH
	}
	cmd, err := connect.Resolve(host, opts)
	if err != nil {
		return a.fail(err)
	}
	if dryRun {
		fmt.Fprintln(a.out, cmd.Shell())
		return ExitOK
	}
	return a.execSSH(cmd)
}

// execSSH replaces the process with ssh, so ssh's terminal handling, signals
// and exit code apply unchanged.
func (a *app) execSSH(cmd connect.Command) int {
	path, err := exec.LookPath("ssh")
	if err != nil {
		return a.fail(fmt.Errorf("ssh not found in PATH"))
	}
	a.cache.Close()
	err = syscall.Exec(path, cmd.Argv(), os.Environ())
	return a.fail(fmt.Errorf("exec ssh (tried %s): %w", cmd.Target, err))
}

// pickerLayout maps the validated picker_layout setting to the Picker's Layout;
// config.PickerLayouts lists the names in the same order as the constants.
func pickerLayout(setting string) picker.Layout {
	return picker.Layout(max(slices.Index(config.PickerLayouts, setting), 0))
}

// pickerTileFlow maps the validated tile_flow setting to the Picker's TileFlow;
// config.TileFlows lists the names in the same order as the constants.
func pickerTileFlow(setting string) picker.TileFlow {
	return picker.TileFlow(max(slices.Index(config.TileFlows, setting), 0))
}

// pickerHighlight maps the validated picker_highlight setting to the Picker's
// HighlightStyle; config.HighlightStyles lists the names in the same order as
// the constants.
func pickerHighlight(setting string) picker.HighlightStyle {
	return picker.HighlightStyle(max(slices.Index(config.HighlightStyles, setting), 0))
}

// pickerEmptyChoices maps the validated picker_empty_choices setting to the
// Picker's EmptyChoices; config.EmptyChoiceModes lists the names in the same
// order as the constants.
func pickerEmptyChoices(setting string) picker.EmptyChoices {
	return picker.EmptyChoices(max(slices.Index(config.EmptyChoiceModes, setting), 0))
}
