package connect

import (
	"errors"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"strings"
)

// SystemSSHConfig is the machine-wide ssh config. It is a variable so that a
// test need not depend on the machine it runs on.
var SystemSSHConfig = "/etc/ssh/ssh_config"

// maxIncludeDepth bounds Include nesting; a deeper (or looping) config is not
// read with certainty.
const maxIncludeDepth = 16

// homeDir is the home directory ssh reads ~/.ssh/config from: the password
// file's, as ssh does, and $HOME only when that is not known.
func homeDir() (string, bool) {
	if u, err := user.Current(); err == nil && u.HomeDir != "" {
		return u.HomeDir, true
	}
	h, err := os.UserHomeDir()
	return h, err == nil
}

// SSHConfigFiles returns the files ssh reads for its configuration, the
// user's first. When the home directory is not known it lists a path that
// cannot be read, so NoNameBlocks is false.
func SSHConfigFiles() []string {
	home, ok := homeDir()
	if !ok {
		return []string{string(filepath.Separator)}
	}
	return []string{filepath.Join(home, ".ssh", "config"), SystemSSHConfig}
}

// NoNameBlocks reports whether no block of the ssh config files can be
// specific to one host name, so that the per-name ssh config probe would find
// nothing (ADR 0020). It is true only for a config of Host * blocks and
// options that are the same for every name. Host lines with any other
// pattern, Match, HostName and CanonicalizeHostname (which make every name
// differ from its hostname, so that the probe reports a match for all of
// them), an Include that is not a plain path, a file that cannot be read, and
// a passthrough that can change what ssh reads (-F, or an -o of one of those
// keywords) all give false: the probe then runs as it always did.
func NoNameBlocks(files, passthrough []string) bool {
	for _, a := range passthrough {
		l := strings.ToLower(a)
		if strings.HasPrefix(a, "-F") {
			return false
		}
		for _, k := range []string{"include", "match", "hostname", "canonicalize"} {
			if strings.Contains(l, k) {
				return false
			}
		}
	}
	for _, f := range files {
		if !noNameBlocksIn(f, filepath.Dir(f), 0) {
			return false
		}
	}
	return true
}

// noNameBlocksIn reads one file. dir is what a relative Include is joined to:
// the directory of the top-level file, as ssh uses ~/.ssh or /etc/ssh.
func noNameBlocksIn(path, dir string, depth int) bool {
	if depth > maxIncludeDepth {
		return false
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return true // ssh skips a file that is not there
	}
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}
		key, rest := line, ""
		if i := strings.IndexAny(line, " \t="); i >= 0 {
			key, rest = line[:i], strings.TrimLeft(line[i:], " \t=")
		}
		switch strings.ToLower(key) {
		case "host":
			pats := strings.Fields(rest)
			if len(pats) == 0 {
				return false
			}
			for _, p := range pats {
				if strings.Trim(p, `"`) != "*" {
					return false
				}
			}
		case "match", "hostname", "canonicalizehostname":
			return false
		case "include":
			if !noNameBlocksInInclude(rest, dir, depth) {
				return false
			}
		}
	}
	return true
}

// noNameBlocksInInclude reads the files an Include line names. A path with a
// variable, a token or a quote is not followed, so it is false.
func noNameBlocksInInclude(rest, dir string, depth int) bool {
	if strings.ContainsAny(rest, "$%\"'") {
		return false
	}
	for _, p := range strings.Fields(rest) {
		if p == "~" || strings.HasPrefix(p, "~/") {
			home, ok := homeDir()
			if !ok {
				return false
			}
			p = filepath.Join(home, strings.TrimPrefix(p, "~"))
		}
		if !filepath.IsAbs(p) {
			p = filepath.Join(dir, p)
		}
		matches, err := filepath.Glob(p)
		if err != nil {
			return false
		}
		for _, m := range matches {
			if !noNameBlocksIn(m, dir, depth+1) {
				return false
			}
		}
	}
	return true
}
