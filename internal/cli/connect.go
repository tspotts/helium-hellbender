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
	"github.com/tspotts/helium-hellbender/internal/connect"
	"github.com/tspotts/helium-hellbender/internal/lock"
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
	// probeSSHUntil is probeSSH for an Exec, which ends its probes when it is
	// interrupted.
	probeSSHUntil = connect.RunSSHUntil
	// sshConfigFiles lists the ssh config files an Exec reads to see whether
	// its Hosts need the ssh config probe at all.
	sshConfigFiles = connect.SSHConfigFiles
	// staleFooter is the picker's footer line; empty for none.
	staleFooter = func(a *app, loaded loadResult) string {
		if !a.cfg.Settings.WarnStale {
			return ""
		}
		return loaded.warning
	}
)

// pickerData is what the Picker takes from one read of the Cache.
func (a *app) pickerData(loaded loadResult) picker.Reloaded {
	// The Vocabulary is built on the first Tab, so a Picker that never
	// completes (or has it off until the Theme modal turns it on) pays nothing.
	var vocab *search.Vocabulary
	return picker.Reloaded{
		Search: func(q string) []model.Host { return searchHosts(loaded.hosts, q) },
		Hint:   queryHinter(loaded.hosts),
		Complete: func(term, rest string) []search.Completion {
			if vocab == nil {
				vocab = search.NewVocabulary(loaded.hosts)
			}
			return vocab.CompleteIn(term, rest)
		},
		Footer: staleFooter(a, loaded),
	}
}

var userAtQuery = regexp.MustCompile(`^([^@\s:=!]+)@(\S.*)$`)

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
			if err := connect.CheckAddr(addr); err != nil {
				return a.usage(err.Error())
			}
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
		return a.noMatch()
	}

	host := hosts[0]
	pickerRan := false
	if len(hosts) > 1 {
		if !isTTY() {
			fmt.Fprintf(a.err, "hh: %d hosts match; refine the query\n", len(hosts))
			writeNames(a.out, hosts)
			return ExitMany
		}
		data := a.pickerData(loaded)
		m := picker.New(data.Search, strings.Join(terms, " "))
		pickerRan = true
		m.Options = a.cfg.Settings.PickerOptions()
		m.Footer = data.Footer
		m.SetHint(data.Hint)
		m.SaveTheme = a.saveTheme
		m.SetComplete(data.Complete)
		m.SetAutocomplete(a.cfg.Settings.PickerAutocomplete)
		m.Sync = &picker.SyncWatch{
			Probe:   func() bool { return lock.Held(lockPath()) },
			Spawned: loaded.spawned,
			Reload: func() (picker.Reloaded, error) {
				reread, _, err := a.readCache()
				if err != nil {
					return picker.Reloaded{}, err
				}
				return a.pickerData(reread), nil
			},
		}
		act, err := runPicker(m)
		if err == nil && act.Kind == picker.ActionSearch {
			return a.handOff(searchCommandLine(act.Query))
		}
		if err == nil && act.Kind == picker.ActionExec {
			line, err := execCommandLine(act.Query)
			if err != nil {
				return a.fail(err)
			}
			return a.handOff(line)
		}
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
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, promptFileEnv+"=") })
	err = syscall.Exec(path, cmd.Argv(), env)
	return a.fail(fmt.Errorf("exec ssh (tried %s): %w", cmd.Target, err))
}
