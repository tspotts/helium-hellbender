// Package connect resolves how to ssh to a Host: target address, user and
// port, and the resulting ssh argv. When Options.Probe is set it asks ssh
// (`ssh -G`) whether a name-specific ssh config block applies.
package connect

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/tspotts/helium-hellbender/internal/model"
)

// DefaultPreference is the address_preference default.
var DefaultPreference = []string{
	model.KindAnsibleHost, model.KindInternal, model.KindExternal, model.KindName,
}

// Options are the inputs to Resolve besides the Host.
type Options struct {
	Preference  []string  // address_preference; empty means DefaultPreference
	Addr        string    // --addr: a kind (internal|external|name|ansible_host) or a literal address
	QueryUser   string    // user@ given with the query; always wins
	Passthrough []string  // arguments after --
	Probe       ProbeFunc // ssh config probe; nil disables probing
}

// Command is a resolved ssh invocation.
type Command struct {
	Target      string
	User        string // omitted when empty
	Port        int    // omitted when 0
	UserAtHost  bool   // render the user as user@target instead of -l
	Passthrough []string
}

var kinds = map[string]bool{
	model.KindAnsibleHost: true, model.KindInternal: true,
	model.KindExternal: true, model.KindName: true,
}

// Resolve picks the target, user and port for h.
func Resolve(h model.Host, o Options) (Command, error) {
	c := Command{Passthrough: o.Passthrough}

	switch {
	case o.Addr != "" && kinds[o.Addr]:
		t, ok := addressOfKind(h, o.Addr)
		if !ok {
			return c, fmt.Errorf("host %s has no %s address", h.Name, o.Addr)
		}
		c.Target = t
	case o.Addr != "":
		c.Target = o.Addr
	default:
		pref := o.Preference
		if len(pref) == 0 {
			pref = DefaultPreference
		}
		for _, k := range pref {
			if t, ok := addressOfKind(h, k); ok {
				c.Target = t
				break
			}
		}
		if c.Target == "" {
			c.Target = h.Name
		}
	}

	ov := detectOverrides(o.Passthrough)
	var cfg sshConfigMatch
	// Probe-skip rule (spec: "--addr <ip> skips probing"). The probe exists to
	// honour a name-specific ssh config block, which only makes sense when we
	// are connecting by name: no override, or --addr name. Any other override
	// names an explicit address, so ssh config must not redirect it: a literal
	// IP skips the probe as the spec says, and so do the kinds internal,
	// external and ansible_host, since each resolves to an explicit address
	// the user asked for by name of its kind.
	if o.Probe != nil && (o.Addr == "" || o.Addr == model.KindName) {
		names := append([]string{h.Name}, h.Aliases...)
		for _, n := range names {
			m, err := probeSSHConfig(o.Probe, n, o.QueryUser, o.Passthrough)
			if err != nil {
				return c, err
			}
			if m.matched {
				cfg = m
				c.Target = n
				break
			}
		}
	}
	switch {
	case o.QueryUser != "":
		c.User, c.UserAtHost = o.QueryUser, true
	case !ov.user && !cfg.user:
		c.User = h.SSHUser
	}
	if !ov.port && !cfg.port {
		c.Port = h.SSHPort
	}
	return c, nil
}

func addressOfKind(h model.Host, kind string) (string, bool) {
	if kind == model.KindName {
		return h.Name, true
	}
	for _, a := range h.Addresses {
		if a.Kind == kind {
			return a.Value, true
		}
	}
	return "", false
}

// Argv renders the command as an ssh argv, starting with "ssh".
func (c Command) Argv() []string {
	argv := []string{"ssh"}
	if c.Port != 0 {
		argv = append(argv, "-p", strconv.Itoa(c.Port))
	}
	target := c.Target
	if c.User != "" {
		if c.UserAtHost {
			target = c.User + "@" + target
		} else {
			argv = append(argv, "-l", c.User)
		}
	}
	argv = append(argv, target)
	return append(argv, c.Passthrough...)
}

// Shell renders the argv as a copy-pasteable shell line.
func (c Command) Shell() string {
	parts := c.Argv()
	for i, p := range parts {
		parts[i] = shellQuote(p)
	}
	return strings.Join(parts, " ")
}

func shellQuote(s string) string {
	if s != "" && strings.IndexFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_./:=@%+,", r))
	}) < 0 {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

type overrides struct{ user, port bool }

// ssh options that take a value (OpenSSH).
const valueFlags = "BbcDEeFIiJLlmOoPpQRSWw"

// detectOverrides scans passthrough options (up to the first positional,
// where the remote command begins) for -l, -p, -o User= and -o Port=.
func detectOverrides(args []string) overrides {
	var ov overrides
	for i := 0; i < len(args); i++ {
		a := args[i]
		if len(a) < 2 || a[0] != '-' {
			break // remote command starts
		}
		if a == "--" {
			break
		}
		for j := 1; j < len(a); j++ {
			f := a[j]
			if !strings.ContainsRune(valueFlags, rune(f)) {
				continue // boolean flag in a cluster
			}
			val := a[j+1:]
			if val == "" && i+1 < len(args) {
				i++
				val = args[i]
			}
			switch f {
			case 'l':
				ov.user = true
			case 'p':
				ov.port = true
			case 'o':
				key := strings.FieldsFunc(val, func(r rune) bool { return r == '=' || r == ' ' || r == '\t' })
				if len(key) == 0 {
					break
				}
				switch strings.ToLower(key[0]) {
				case "user":
					ov.user = true
				case "port":
					ov.port = true
				}
			}
			break
		}
	}
	return ov
}
