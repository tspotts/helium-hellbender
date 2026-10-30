package cli

import (
	"errors"
	"fmt"

	"github.com/tspotts/helium-hellbender/internal/engine"
	"github.com/tspotts/helium-hellbender/internal/sample"
	"github.com/tspotts/helium-hellbender/internal/syncer"
)

// cmdConfig runs `hh config <subcommand>`; check is the only one.
func (a *app) cmdConfig(args []string) int {
	if len(args) == 0 {
		return a.usage("config: want a subcommand (check)")
	}
	if args[0] != "check" {
		return a.usage(fmt.Sprintf("config: unknown subcommand %q (want check)", args[0]))
	}
	if len(args) > 1 {
		return a.usage(fmt.Sprintf("config check: unexpected argument %q", args[1]))
	}
	return a.cmdConfigCheck()
}

// cmdConfigCheck renders every Template of every Source against that Source's
// Sample and reports what is wrong. It runs offline, on the Samples only, and
// ignores Sync state. Any problem, a missing Sample included, exits 1.
func (a *app) cmdConfigCheck() int {
	problems := 0
	for _, s := range a.cfg.Sources {
		doc, err := sample.Load(samplesDir(), s.Name)
		if errors.Is(err, sample.ErrNoSample) {
			fmt.Fprintf(a.out, "%s: no Sample; run `hh sample %s` first\n", s.Name, s.Name)
			problems++
			continue
		}
		if err != nil {
			fmt.Fprintf(a.out, "%s: %v\n", s.Name, err)
			problems++
			continue
		}
		e, err := engine.New(s.TemplateSpec())
		if err != nil {
			fmt.Fprintf(a.out, "%s: %v\n", s.Name, err)
			problems++
			continue
		}
		hosts := make([]any, len(doc.Hosts))
		for i, h := range doc.Hosts {
			hosts[i] = syncer.CheckView(s, h)
		}
		found, hints := e.Check(hosts)
		for _, p := range found {
			fmt.Fprintf(a.out, "%s: %s\n", s.Name, p)
		}
		for _, h := range hints {
			fmt.Fprintf(a.out, "%s: hint: %s\n", s.Name, h)
		}
		if len(found) == 0 {
			fmt.Fprintf(a.out, "%s: ok (%d sampled %s)\n", s.Name, len(hosts), plural(len(hosts), "Host"))
		}
		problems += len(found)
	}
	if problems > 0 {
		fmt.Fprintf(a.err, "hh: config check found %d %s\n", problems, plural(problems, "problem"))
		return ExitError
	}
	return ExitOK
}
