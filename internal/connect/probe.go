package connect

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os/exec"
	"sort"
	"strings"
)

// ProbeFunc runs an `ssh -G ...` argv (starting with "ssh") and returns its
// stdout. On failure the error carries ssh's own message.
type ProbeFunc func(argv []string) ([]byte, error)

// RunSSH is the real ProbeFunc: it runs ssh from PATH.
func RunSSH(argv []string) ([]byte, error) {
	path, err := exec.LookPath("ssh")
	if err != nil {
		return nil, errors.New("ssh not found in PATH")
	}
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(path, argv[1:]...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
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
	user    bool // a name-specific block sets the user
	port    bool // a name-specific block sets the port
}

// probeArgv builds `ssh -G ... target` with the same user@host and
// passthrough that Connect will use. sshf's own -l/-p are left out: they would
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
	other := "sshfprobe" + hex.EncodeToString(rnd[:])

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
	for _, k := range diffKeys(a, b) {
		m.matched = true
		switch k {
		case "user":
			m.user = true
		case "port":
			m.port = true
		}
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
