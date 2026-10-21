package cli

import (
	_ "embed"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/tspotts/helium-hellbender/internal/cache"
	"github.com/tspotts/helium-hellbender/internal/config"
)

// The scripts list subcommands and flags themselves (ADR 0001): adding a
// subcommand or flag to usageText means adding it to both files.
var (
	//go:embed completion/hh.zsh
	zshCompletion string
	//go:embed completion/hh.bash
	bashCompletion string
)

// maxHostCandidates caps the Host names offered per TAB so it stays fast.
const maxHostCandidates = 300

// cmdCompletion runs `hh completion <zsh|bash>`: print the script to stdout.
func (a *app) cmdCompletion(args []string) int {
	if len(args) != 1 {
		return a.usage("completion: want one shell, zsh or bash")
	}
	switch args[0] {
	case "zsh":
		fmt.Fprint(a.out, zshCompletion)
	case "bash":
		fmt.Fprint(a.out, bashCompletion)
	default:
		return a.usage(fmt.Sprintf("completion: unknown shell %q (want zsh or bash)", args[0]))
	}
	return ExitOK
}

// cmdComplete runs the hidden `hh __complete words...`, where the last word
// is the one being completed. It prints Source or Host names, one per line.
// It reads only the config and the Cache: it never Syncs, never starts a
// background Sync, never warns about Stale data, and on any problem prints
// nothing and exits 0. Flags and subcommand names are the scripts' job.
func (a *app) cmdComplete(words []string) int {
	if len(words) == 0 {
		return ExitOK
	}
	cur, before := words[len(words)-1], words[:len(words)-1]
	if strings.HasPrefix(cur, "-") {
		return ExitOK
	}

	sub := ""
	for i := 0; i < len(before); i++ {
		switch w := before[i]; {
		case w == "--":
			return ExitOK
		case w == "--config" || w == "--addr":
			if i == len(before)-1 {
				return ExitOK // cur is this flag's value
			}
			i++
		case isFlag(w):
		default:
			if sub == "" {
				sub = w
			}
		}
	}

	var names []string
	switch sub {
	case "sources", "clear-cache", "completion", "__complete":
	case "sync":
		names = a.sourceNames()
	default: // first word, connect, search, or a bare Query
		names = a.hostNames()
	}

	var out []string
	for _, n := range names {
		if strings.HasPrefix(n, cur) {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	if sub != "sync" && len(out) > maxHostCandidates {
		out = out[:maxHostCandidates]
	}
	for _, n := range out {
		fmt.Fprintln(a.out, n)
	}
	return ExitOK
}

// loadConfigQuietly sets a.cfg when the config loads and leaves it nil
// otherwise, without reporting anything.
func (a *app) loadConfigQuietly(path string) {
	if cfg, err := config.Load(path); err == nil {
		a.cfg, a.cfgPath = cfg, path
	}
}

func (a *app) sourceNames() []string {
	if a.cfg == nil {
		return nil
	}
	var names []string
	for _, s := range a.cfg.Sources {
		names = append(names, s.Name)
	}
	return names
}

// hostNames returns every Host name and alias in the Cache. It does not
// create the Cache when there is none.
func (a *app) hostNames() []string {
	if a.cfg == nil {
		return nil
	}
	if _, err := os.Stat(cachePath()); err != nil {
		return nil
	}
	c, err := cache.Open(cachePath())
	if err != nil {
		return nil
	}
	defer c.Close()
	c.SetPriority(a.cfg.Settings.SourcePriority)
	hosts, err := c.Hosts()
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	var names []string
	for _, h := range hosts {
		for _, n := range append([]string{h.Name}, h.Aliases...) {
			if n != "" && !seen[n] {
				seen[n] = true
				names = append(names, n)
			}
		}
	}
	return names
}
