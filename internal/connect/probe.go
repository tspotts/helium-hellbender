package connect

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"sync"
	"syscall"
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
//
// A probe that times out is run once more. Under load a `Match exec` command
// such as `step ssh check-host` can stall past the limit for a moment, and the
// second run usually does not; a Host should not fail for that. Only a timeout
// is run again: a probe that fails any other way, or is stopped, is not.
func RunSSHUntil(stop <-chan struct{}, argv []string) ([]byte, error) {
	return retryOnTimeout(func() ([]byte, error) { return runSSHOnce(stop, argv) })
}

// retryOnTimeout runs a probe, and once more when it timed out.
func retryOnTimeout(run func() ([]byte, error)) ([]byte, error) {
	out, err := run()
	var te *probeTimeoutError
	if errors.As(err, &te) {
		return run()
	}
	return out, err
}

// probeTimeoutError is the error of a probe that ran out of time.
type probeTimeoutError struct{ after time.Duration }

func (e *probeTimeoutError) Error() string {
	return fmt.Sprintf("ssh -G timed out after %s", e.after)
}

func runSSHOnce(stop <-chan struct{}, argv []string) ([]byte, error) {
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
	if stop != nil {
		// A probe an Exec may stop runs in a group of its own, so that what ssh
		// started (a Match exec command) is killed with it and not left behind.
		// hh handles the terminal's Ctrl-C itself then; Connect, with no stop,
		// keeps the probe in its group so that Ctrl-C reaches it.
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	}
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
			return nil, &probeTimeoutError{probeTimeout}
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
// The unmatched half comes from base, which a run shares between its Hosts.
func probeSSHConfig(probe ProbeFunc, base *Baseline, name, queryUser string, passthrough []string) (sshConfigMatch, error) {
	named, err := probe(probeArgv(name, queryUser, passthrough))
	if err != nil {
		return sshConfigMatch{}, fmt.Errorf("ssh config probe for %s: %w", name, err)
	}
	other, unmatched, err := base.probe(probe, queryUser, passthrough)
	if err != nil {
		return sshConfigMatch{}, err
	}

	// ssh -G expands %h in many values (ControlPath, IdentityFile), so a Host *
	// block that mentions the host differs between any two names without being a
	// block of this Host's own. The outputs are parsed first, and a value that
	// both have is the same as it is (a Host * "User web" is no block of Host
	// web's own). What is left of a keyword's values has each name replaced by a
	// placeholder; keywords are never touched, so a Host named "port" or "user"
	// is no different from any other. The hostname line is read as it is.
	a, b := parseG(named), parseG(unmatched)
	var m sshConfigMatch
	if len(diffKeys(a, b, name, other)) > 0 {
		m.matched = true
	}
	if h := a["hostname"]; len(h) > 0 && !strings.EqualFold(h[0], name) {
		m.matched = true // a HostName entry
	}
	return m, nil
}

// maskName replaces each occurrence of name in a value of ssh -G output,
// whatever its case and when it stands alone (not inside a longer word), with a
// placeholder.
func maskName(value, name string) string {
	if name == "" {
		return value
	}
	re := regexp.MustCompile(`(?i)(^|[^A-Za-z0-9])` + regexp.QuoteMeta(name) + `($|[^A-Za-z0-9])`)
	// Twice: two occurrences can share the character between them.
	masked := re.ReplaceAllString(value, "${1}\x00host\x00${2}")
	return re.ReplaceAllString(masked, "${1}\x00host\x00${2}")
}

// withoutShared is a and b, each without the values the other has as many times.
func withoutShared(a, b []string) (ra, rb []string) {
	left := map[string]int{}
	for _, v := range b {
		left[v]++
	}
	for _, v := range a {
		if left[v] > 0 {
			left[v]--
		} else {
			ra = append(ra, v)
		}
	}
	left = map[string]int{}
	for _, v := range a {
		left[v]++
	}
	for _, v := range b {
		if left[v] > 0 {
			left[v]--
		} else {
			rb = append(rb, v)
		}
	}
	return ra, rb
}

// sameValues reports whether the values av of the probe of nameA and bv of the
// probe of nameB are the same once the name each probe asked about is no
// longer told apart.
func sameValues(av, bv []string, nameA, nameB string) bool {
	ra, rb := withoutShared(av, bv)
	for i := range ra {
		ra[i] = maskName(ra[i], nameA)
	}
	for i := range rb {
		rb[i] = maskName(rb[i], nameB)
	}
	sort.Strings(ra)
	sort.Strings(rb)
	return strings.Join(ra, "\x00") == strings.Join(rb, "\x00")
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

func diffKeys(a, b map[string][]string, nameA, nameB string) []string {
	seen := map[string]bool{}
	var keys []string
	for _, m := range []map[string][]string{a, b} {
		for k := range m {
			if k == "hostname" || seen[k] {
				continue
			}
			seen[k] = true
			if !sameValues(a[k], b[k], nameA, nameB) {
				keys = append(keys, k)
			}
		}
	}
	sort.Strings(keys)
	return keys
}

// Baseline shares the probe of an unmatched name across the Hosts of one run.
// That probe depends only on the user@ and the passthrough, which are the same
// for every Host of a run, so one ssh -G answers for all of them. Safe for
// concurrent use. A nil *Baseline shares nothing.
type Baseline struct {
	mu      sync.Mutex
	entries map[string]*baselineEntry
}

type baselineEntry struct {
	done chan struct{} // closed when the probe has ended
	name string        // the unmatched name that was probed
	out  []byte
	err  error
}

// NewBaseline returns an empty Baseline for one run.
func NewBaseline() *Baseline { return &Baseline{entries: map[string]*baselineEntry{}} }

// probe returns the unmatched name and the ssh -G output for it. The first
// caller for a user@ and passthrough runs the probe; the others wait for it. A
// probe that failed is dropped once its waiters have the error, so the next
// caller runs it again.
func (b *Baseline) probe(probe ProbeFunc, queryUser string, passthrough []string) (string, []byte, error) {
	if b == nil {
		return runBaseline(probe, queryUser, passthrough)
	}
	key := queryUser + "\x00" + strings.Join(passthrough, "\x00")
	b.mu.Lock()
	e, ok := b.entries[key]
	if !ok {
		e = &baselineEntry{done: make(chan struct{})}
		b.entries[key] = e
	}
	b.mu.Unlock()
	if ok {
		<-e.done
		return e.name, e.out, e.err
	}
	e.name, e.out, e.err = runBaseline(probe, queryUser, passthrough)
	if e.err != nil {
		// Keep no failure: a later Host probes again, so a timeout under load
		// does not make every Host after it unreachable.
		b.mu.Lock()
		delete(b.entries, key)
		b.mu.Unlock()
	}
	close(e.done)
	return e.name, e.out, e.err
}

// runBaseline probes a random name that no ssh config block matches.
func runBaseline(probe ProbeFunc, queryUser string, passthrough []string) (string, []byte, error) {
	var rnd [6]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return "", nil, err
	}
	other := "hhprobe" + hex.EncodeToString(rnd[:])
	out, err := probe(probeArgv(other, queryUser, passthrough))
	if err != nil {
		return "", nil, fmt.Errorf("ssh config probe: %w", err)
	}
	return other, out, nil
}
