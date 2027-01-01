// Package connect resolves how to ssh to a Host: the target address, a user
// typed with the query, and the resulting ssh argv. When Options.Probe is set it asks ssh
// (`ssh -G`) whether a name-specific ssh config block applies.
package connect

import (
	"fmt"
	"net/netip"
	"strings"

	"github.com/tspotts/helium-hellbender/internal/model"
)

// DefaultPreference is the address_preference default for a Host without an
// FQDN; with one, Resolve connects to the FQDN unless address_preference is set.
var DefaultPreference = []string{
	model.KindInternal, model.KindExternal, model.KindName,
}

// Options are the inputs to Resolve besides the Host.
type Options struct {
	Preference  []string  // address_preference; empty means DefaultPreference
	Addr        string    // --addr: a kind (internal|external|name) or a literal address
	QueryUser   string    // user@ given with the query; always wins
	Passthrough []string  // arguments after --
	Probe       ProbeFunc // ssh config probe; nil disables probing
	Baseline    *Baseline // shares the unmatched-name probe across Hosts; nil probes it per name
	// NoNameBlocks says the ssh config has no block that can be specific to one
	// host name (see NoNameBlocks), so Resolve does not probe any name.
	NoNameBlocks bool
	// Cover says which names a `Match host ... exec` line of the ssh config
	// covers (see HostCover). Resolve does not probe a covered name: it is
	// reached by name, and OnAssumed (when set) is called. Nil probes every name.
	Cover     *HostCover
	OnAssumed func()
}

// Command is a resolved ssh invocation.
type Command struct {
	Target      string
	User        string // user@ given with the query; omitted when empty
	Passthrough []string
}

// CheckAddr rejects an --addr value that names a retired address kind. Any
// other value is a kind or a literal address.
func CheckAddr(addr string) error {
	if addr == retiredKind {
		return fmt.Errorf("--addr: unknown address kind %q (want internal, external or name)", addr)
	}
	return nil
}

// retiredKind was an address kind until ADR 0007; a literal host of that name
// is almost certainly a stale script, so it is an error.
const retiredKind = "ansible_host"

// Resolve picks the target for h. User and port are left to ssh config.
func Resolve(h model.Host, o Options) (Command, error) {
	c := Command{Passthrough: o.Passthrough}

	switch {
	case o.Addr != "" && model.ValidKind(o.Addr):
		t, ok := addressOfKind(h, o.Addr)
		if !ok {
			return c, fmt.Errorf("host %s has no %s address", h.Name, o.Addr)
		}
		c.Target = t
	case o.Addr != "":
		c.Target = o.Addr
	default:
		pref := o.Preference
		switch {
		case len(pref) == 0 && IsFQDN(h.Name):
			// No configured preference: a fully qualified name beats any IP.
			c.Target = h.Name
		default:
			if len(pref) == 0 {
				pref = DefaultPreference
			}
			for _, k := range pref {
				if t, ok := addressOfKind(h, k); ok {
					c.Target = t
					break
				}
			}
		}
		if c.Target == "" {
			c.Target = h.Name
		}
	}

	// Probe-skip rule (spec #13, stories 13 and 78): the probe exists to honour
	// a name-specific ssh config block, so it runs only when connecting by
	// name: no --addr, or --addr name. --addr internal|external
	// and --addr <literal address> (an IP or a hostname) name an explicit
	// address, and a probe match would replace it with the host name, so they
	// skip the probe. The picker's choice arrives through the same Addr.
	if o.Probe != nil && !o.NoNameBlocks && (o.Addr == "" || o.Addr == model.KindName) {
		names := append([]string{h.Name}, h.Aliases...)
		for _, n := range names {
			if o.Cover.Covers(n) {
				if o.OnAssumed != nil {
					o.OnAssumed()
				}
				c.Target = n
				break
			}
			m, err := probeSSHConfig(o.Probe, o.Baseline, n, o.QueryUser, o.Passthrough)
			if err != nil {
				return c, err
			}
			if m.matched {
				c.Target = n
				break
			}
		}
	}
	if o.QueryUser != "" {
		c.User = o.QueryUser
	}
	return c, nil
}

// IsFQDN reports whether name is a dotted host name rather than a short name
// or an IP address.
func IsFQDN(name string) bool {
	if !strings.Contains(name, ".") {
		return false
	}
	_, err := netip.ParseAddr(strings.Trim(name, "[]"))
	return err != nil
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
	target := c.Target
	if c.User != "" {
		target = c.User + "@" + target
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
	// zsh expands a word that starts with = to a command's path.
	if s != "" && s[0] != '=' && strings.IndexFunc(s, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && !strings.ContainsRune("-_./:=@%+,", r)
	}) < 0 {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
