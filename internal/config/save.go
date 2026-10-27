package config

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/tspotts/helium-hellbender/internal/settings"
)

// WriteExample creates the config at path from Example, and its directory if
// needed. It never replaces a file that is there.
func WriteExample(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, werr := f.WriteString(Example)
	return errors.Join(werr, f.Close())
}

var settingsHeader = regexp.MustCompile(`^\s*\[settings\]\s*(#.*)?$`)

// SetSettings writes changes into the [settings] table of the config at path.
// It edits the file's text, so comments and every other key stay as they were:
// an active `key = value` line gets the new value (and keeps its trailing
// comment), else the first commented-out `#key = value` line becomes the
// setting, else the line is added to the table, which is added to the top of a
// file that has none. The result must Load, else the file is left as it was.
// A symlinked config is written through the link.
func SetSettings(path string, changes []settings.Change) error {
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	info, err := os.Stat(target)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(target)
	if err != nil {
		return err
	}
	lines := strings.Split(string(data), "\n")
	for _, c := range changes {
		lines = setLine(lines, c)
	}

	tmp, err := os.CreateTemp(filepath.Dir(target), ".hh-config-*.toml")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // a no-op once the rename has moved it
	_, werr := tmp.WriteString(strings.Join(lines, "\n"))
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr, os.Chmod(tmp.Name(), info.Mode().Perm())); err != nil {
		return err
	}
	if _, err := Load(tmp.Name()); err != nil {
		return errors.New(strings.ReplaceAll(err.Error(), tmp.Name(), path))
	}
	return os.Rename(tmp.Name(), target)
}

// setLine returns lines with c written into the [settings] table.
func setLine(lines []string, c settings.Change) []string {
	header := -1
	for i, l := range lines {
		if settingsHeader.MatchString(l) {
			header = i
			break
		}
	}
	if header < 0 {
		return append([]string{"[settings]", c.Key + " = " + c.Value, ""}, lines...)
	}
	end := len(lines)
	for i := header + 1; i < len(lines); i++ {
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "[") {
			end = i
			break
		}
	}

	key := regexp.QuoteMeta(c.Key)
	active := regexp.MustCompile(`^(\s*` + key + `\s*=\s*)("[^"]*"|[^\s#]+)`)
	for i := header + 1; i < end; i++ {
		if m := active.FindStringSubmatchIndex(lines[i]); m != nil {
			lines[i] = lines[i][:m[3]] + c.Value + lines[i][m[1]:]
			return lines
		}
	}
	commented := regexp.MustCompile(`^\s*#\s*` + key + `\s*=`)
	for i := header + 1; i < end; i++ {
		if commented.MatchString(lines[i]) {
			lines[i] = c.Key + " = " + c.Value
			return lines
		}
	}

	// After the table's last line that is neither blank nor a comment, so the
	// comment that introduces the next table stays with it.
	at := header
	for i := header + 1; i < end; i++ {
		if t := strings.TrimSpace(lines[i]); t != "" && !strings.HasPrefix(t, "#") {
			at = i
		}
	}
	return append(lines[:at+1], append([]string{c.Key + " = " + c.Value}, lines[at+1:]...)...)
}
