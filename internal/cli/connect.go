package cli

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"syscall"

	"github.com/mattn/go-isatty"

	"github.com/tspotts/helium-hellbender/internal/cache"
	"github.com/tspotts/helium-hellbender/internal/connect"
	"github.com/tspotts/helium-hellbender/internal/model"
)

var userAtQuery = regexp.MustCompile(`^([^@\s:]+)@(\S.*)$`)

// cmdConnect runs `sshf [connect] [query...] [--addr A] [--dry-run] [-- ssh-args...]`.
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
		c.SetPriority(a.cfg.Settings.SourcePriority)
		a.cache = c
	}
	hosts, code := a.loadHosts(terms)
	if code != ExitOK {
		return code
	}
	if len(hosts) == 0 {
		fmt.Fprintln(a.err, "sshf: no match")
		return ExitNoMatch
	}

	host := hosts[0]
	if len(hosts) > 1 {
		if !isatty.IsTerminal(os.Stdin.Fd()) || !isatty.IsTerminal(os.Stderr.Fd()) {
			fmt.Fprintf(a.err, "sshf: %d hosts match; refine the query\n", len(hosts))
			writeTable(a.out, hosts)
			return ExitMany
		}
		h, ok := chooseHost(os.Stdin, a.err, hosts)
		if !ok {
			fmt.Fprintln(a.err, "sshf: no host chosen")
			return ExitError
		}
		host = h
	}

	opts := connect.Options{
		Preference:  a.cfg.Settings.AddressPreference,
		Addr:        addr,
		QueryUser:   queryUser,
		Passthrough: passthrough,
	}
	if a.cfg.Settings.ProbeSSHConfig {
		opts.Probe = connect.RunSSH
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

// chooseHost is the plain numbered chooser used until the real picker lands.
func chooseHost(in io.Reader, out io.Writer, hosts []model.Host) (model.Host, bool) {
	for i, h := range hosts {
		fmt.Fprintf(out, "%3d) %s  %s\n", i+1, h.Name, h.PrimaryAddress())
	}
	fmt.Fprintf(out, "choose [1-%d]: ", len(hosts))
	line, _ := bufio.NewReader(in).ReadString('\n')
	n, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil || n < 1 || n > len(hosts) {
		return model.Host{}, false
	}
	return hosts[n-1], true
}
