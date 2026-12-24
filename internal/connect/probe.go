package connect

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os/exec"
	"sort"
	"strings"
	"time"
)

// ProbeFunc runs an `ssh -G ...` argv (starting with "ssh") and returns its
// stdout. On failure the error carries ssh's own message.
type ProbeFunc func(argv []string) ([]byte, error)

// probeTimeout is how long RunSSH lets a probe run. `ssh -G` runs any `Match
// exec` command of the user's config, and one that hangs would otherwise hold
// up every Host that waits to be resolved.
var probeTimeout = 10 * time.Second

// RunSSH is the real ProbeFunc: it runs ssh from PATH. A probe that has not
// ended after probeTimeout is killed and is an error that says so.
func RunSSH(argv []string) ([]byte, error) { return RunSSHUntil(nil, argv) }

// errProbeStopped is what a probe that was stopped returns.
var errProbeStopped = errors.New("ssh -G stopped")

// RunSSHUntil is RunSSH, and a probe is also killed when stop is closed (nil
// never is): an Exec that is interrupted while it resolves its Hosts ends the
// probes it started.
func RunSSHUntil(stop <-chan struct{}, argv []string) ([]byte, error) {
	path, err := exec.LookPath("ssh")
	if err != nil {
		return nil, errors.New("ssh not found in PATH")
	}
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	if stop != nil {
		go func() {
			select {
			case <-stop:
				cancel()
			case <-ctx.Done():
			}
		}()
	}
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, path, argv[1:]...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	// A command that ssh started can hold the pipes open after ssh is killed;
	// Wait does not wait for it for longer than this.
	cmd.WaitDelay = time.Second
	if err := cmd.Run(); err != nil {
		select {
		case <-stop:
			return nil, errProbeStopped
		default:
		}
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("ssh -G timed out after %s", probeTimeout)
		}
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return nil, errors.New(msg)
		}
		return nil, err
	}
	return stdout.Bytes(), nil
}

// sshConfigMatch is the result of probing one name.
type sshConfigMatch struct {
	matched bool
}

// probeArgv builds `ssh -G ... target` with the same user@host and
// passthrough that Connect will use. hh's own -l/-p are left out: they would
// beat the config and hide the very blocks being detected.
func probeArgv(target, queryUser string, passthrough []string) []string {
	argv := []string{"ssh", "-G"}
	if queryUser != "" {
		target = queryUser + "@" + target
	}
	if len(passthrough) == 0 {
		argv = append(argv, "--")
	}
	argv = append(argv, target)
	return append(argv, passthrough...)
}

// probeSSHConfig diffs `ssh -G name` against `ssh -G <random unmatched name>`.
func probeSSHConfig(probe ProbeFunc, name, queryUser string, passthrough []string) (sshConfigMatch, error) {
	var rnd [6]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return sshConfigMatch{}, err
	}
	other := "hhprobe" + hex.EncodeToString(rnd[:])

	named, err := probe(probeArgv(name, queryUser, passthrough))
	if err != nil {
		return sshConfigMatch{}, fmt.Errorf("ssh config probe for %s: %w", name, err)
	}
	unmatched, err := probe(probeArgv(other, queryUser, passthrough))
	if err != nil {
		return sshConfigMatch{}, fmt.Errorf("ssh config probe: %w", err)
	}

	a, b := parseG(named), parseG(unmatched)
	var m sshConfigMatch
	if len(diffKeys(a, b)) > 0 {
		m.matched = true
	}
	if h := a["hostname"]; len(h) > 0 && !strings.EqualFold(h[0], name) {
		m.matched = true // a HostName entry
	}
	return m, nil
}

// parseG groups `ssh -G` output as keyword -> sorted values, dropping the
// host and hostname lines (which always differ with the name asked about);
// hostname is kept under its own key for the caller and excluded from diffs.
func parseG(out []byte) map[string][]string {
	m := map[string][]string{}
	for _, line := range strings.Split(string(out), "\n") {
		k, v, _ := strings.Cut(strings.TrimSpace(line), " ")
		if k == "" || k == "host" {
			continue
		}
		m[k] = append(m[k], v)
	}
	for _, v := range m {
		sort.Strings(v)
	}
	return m
}

func diffKeys(a, b map[string][]string) []string {
	seen := map[string]bool{}
	var keys []string
	for _, m := range []map[string][]string{a, b} {
		for k := range m {
			if k == "hostname" || seen[k] {
				continue
			}
			seen[k] = true
			if strings.Join(a[k], "\x00") != strings.Join(b[k], "\x00") {
				keys = append(keys, k)
			}
		}
	}
	sort.Strings(keys)
	return keys
}
