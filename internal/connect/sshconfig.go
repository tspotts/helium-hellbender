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
//
// HH_SSH_CONFIG_FILES (a list of paths, as PATH is) names the files instead; it
// lets a test run hh against a config that does not depend on the machine.
func SSHConfigFiles() []string {
	if v := os.Getenv("HH_SSH_CONFIG_FILES"); v != "" {
		return filepath.SplitList(v)
	}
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
	if !passthroughKeepsConfig(passthrough) {
		return false
	}
	for _, f := range files {
		if !walkConfig(f, filepath.Dir(f), 0, noNameBlocksVisit) {
			return false
		}
	}
	return true
}

// passthroughKeepsConfig reports whether the ssh options of a run leave the
// files ssh reads, and the blocks they have, as they are: -F, or an -o of
// Include, Match, HostName or CanonicalizeHostname, can change them.
func passthroughKeepsConfig(passthrough []string) bool {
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
	return true
}

// noNameBlocksVisit is false for a line that can make a block specific to a
// name: a Host with a pattern other than *, Match, HostName, CanonicalizeHostname.
func noNameBlocksVisit(key, rest string) bool {
	switch key {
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
	}
	return true
}

// walkConfig reads one config file and the files it Includes, and calls visit
// with each line's keyword (lower case) and the rest of the line; visit false
// stops the walk. An Include that comes under a Host or Match block (other than
// Host *) is reported first, with the keyword include-in-block. The result is false too when something
// cannot be read with certainty: a file that cannot be read, an Include that
// cannot be followed, a loop or nesting that is too deep. dir is what a relative Include is joined to: the
// directory of the top-level file, as ssh uses ~/.ssh or /etc/ssh.
func walkConfig(path, dir string, depth int, visit func(key, rest string) bool) bool {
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
	inBlock := false // a Host or Match line that is not Host * came before
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}
		key, rest := line, ""
		if i := strings.IndexAny(line, " \t="); i >= 0 {
			key, rest = line[:i], strings.TrimLeft(line[i:], " \t=")
		}
		key = strings.ToLower(key)
		if key == "host" || key == "match" {
			inBlock = key == "match" || strings.TrimSpace(strings.Trim(rest, `"`)) != "*"
		}
		if key == "include" {
			// ssh reads an Include under a block only for a name the block
			// matches; that condition is not evaluated here.
			if inBlock && !visit("include-in-block", rest) {
				return false
			}
			if !walkInclude(rest, dir, depth, visit) {
				return false
			}
			continue
		}
		if !visit(key, rest) {
			return false
		}
	}
	return true
}

// walkInclude walks the files an Include line names. A path with a variable, a
// token, a quote or ~user is not followed, so it is false.
func walkInclude(rest, dir string, depth int, visit func(key, rest string) bool) bool {
	if strings.ContainsAny(rest, "$%\"'") {
		return false
	}
	for _, p := range strings.Fields(rest) {
		if strings.HasPrefix(p, "~") && p != "~" && !strings.HasPrefix(p, "~/") {
			return false // ~user is another user's home, which is not looked up here
		}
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
			if !walkConfig(m, dir, depth+1, visit) {
				return false
			}
		}
	}
	return true
}
