package connect

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
)

// writeFiles writes name -> content under a new directory and returns it.
func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// The per-name probe is skipped only when no block of the config can be
// specific to one name. Anything that might be one, or that cannot be read
// with certainty, says "probe".
func TestNoNameBlocks(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		pass  []string
		want  bool
	}{
		{"no file", nil, nil, true},
		{"empty", map[string]string{"config": ""}, nil, true},
		{"Host * only", map[string]string{"config": "Host *\n  User me\n  ServerAliveInterval 30\n"}, nil, true},
		{"quoted star, any case", map[string]string{"config": "HOST \"*\"\n  user me\n"}, nil, true},
		{"commented block", map[string]string{"config": "# Host web\nHost *\n  User me # Match all\n"}, nil, true},
		{"global options", map[string]string{"config": "User me\nHost *\n  Port 22\n"}, nil, true},

		{"Host name", map[string]string{"config": "Host web\n  User a\n"}, nil, false},
		{"Host pattern", map[string]string{"config": "Host *.example.com\n  User a\n"}, nil, false},
		{"Host star and not", map[string]string{"config": "Host * !web\n"}, nil, false},
		{"Host lower case", map[string]string{"config": "host web\n"}, nil, false},
		{"Match all", map[string]string{"config": "Match all\n"}, nil, false},
		{"Match host", map[string]string{"config": "Match host web\n  User a\n"}, nil, false},
		{"Match exec", map[string]string{"config": "Match exec \"true\"\n"}, nil, false},
		{"HostName in Host *", map[string]string{"config": "Host *\n  HostName foo\n"}, nil, false},
		{"CanonicalizeHostname", map[string]string{"config": "Host *\n  CanonicalizeHostname yes\n"}, nil, false},
		{"HostName with =", map[string]string{"config": "Host *\n  Hostname=foo\n"}, nil, false},

		{"Include of a generic file", map[string]string{"config": "Include extra\nHost *\n", "extra": "Host *\n  User me\n"}, nil, true},
		{"Include of a file with a block", map[string]string{"config": "Include extra\n", "extra": "Host web\n"}, nil, false},
		{"Include glob", map[string]string{"config": "Include conf.d/*\n", "conf.d/a": "Host *\n", "conf.d/b": "Host web\n"}, nil, false},
		{"Include glob, generic", map[string]string{"config": "Include conf.d/*\n", "conf.d/a": "Host *\n"}, nil, true},
		{"Include that matches nothing", map[string]string{"config": "Include nothing/*\n"}, nil, true},
		{"Include with an environment variable", map[string]string{"config": "Include ${HOME}/x\n"}, nil, false},
		{"Include with a token", map[string]string{"config": "Include %d/x\n"}, nil, false},
		{"Include loop", map[string]string{"config": "Include config\n"}, nil, false},

		{"-F", map[string]string{"config": "Host *\n"}, []string{"-F", "other"}, false},
		{"-F joined", map[string]string{"config": "Host *\n"}, []string{"-Fother"}, false},
		{"-o Include", map[string]string{"config": "Host *\n"}, []string{"-o", "Include=x"}, false},
		{"-o HostName", map[string]string{"config": "Host *\n"}, []string{"-o", "HostName=x"}, false},
		{"-o Match", map[string]string{"config": "Host *\n"}, []string{"-oMatch=all"}, false},
		{"-o User", map[string]string{"config": "Host *\n"}, []string{"-o", "User=admin"}, true},
	}
	for _, c := range cases {
		dir := writeFiles(t, c.files)
		if got := NoNameBlocks([]string{filepath.Join(dir, "config")}, c.pass); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
	// A file that cannot be read (a directory) is not "no blocks".
	if NoNameBlocks([]string{t.TempDir()}, nil) {
		t.Error("an unreadable config: got true, want false")
	}
	// Every file is checked, not only the first.
	dir := writeFiles(t, map[string]string{"a": "Host *\n", "b": "Host web\n"})
	if NoNameBlocks([]string{filepath.Join(dir, "a"), filepath.Join(dir, "b")}, nil) {
		t.Error("a block in the second file: got true, want false")
	}
}

// With no block that can be specific to a name, Resolve runs no probe at all,
// and the Host is reached as address_preference says.
func TestResolveSkipsTheProbesWhenNoNameBlocks(t *testing.T) {
	var n atomic.Int32
	probe := func(argv []string) ([]byte, error) {
		n.Add(1)
		return []byte("hostname " + argv[len(argv)-1] + "\n"), nil
	}
	h := model.Host{Name: "web", Aliases: []string{"w"}, Addresses: []model.Address{{Kind: model.KindInternal, Value: "10.0.0.1"}}}
	c, err := Resolve(h, Options{Probe: probe, Baseline: NewBaseline(), NoNameBlocks: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := n.Load(); got != 0 {
		t.Errorf("made %d probes, want 0", got)
	}
	if c.Target != "10.0.0.1" {
		t.Errorf("target %q, want 10.0.0.1", c.Target)
	}
}

// ssh expands ~user in an Include to that user's home; hh does not, so it
// cannot know what such an Include holds. Both readers of the config must
// treat it as unreadable: the probe stays on and nothing is covered.
func TestIncludeOfAnotherUsersHomeIsNotFollowed(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"config": "Include ~alice/.ssh/hosts\nHost *\n  User me\n",
	})
	if NoNameBlocks([]string{dir + "/config"}, nil) {
		t.Error("NoNameBlocks is true for an Include of ~alice, which may hold a name-specific block")
	}
	dir = writeFiles(t, map[string]string{
		"config": "Include ~alice/.ssh/hosts\nMatch host *.internal exec x\n",
	})
	if c := NewHostCover([]string{dir + "/config"}, nil); c != nil {
		t.Error("NewHostCover read a config with an Include of ~alice")
	}
}
