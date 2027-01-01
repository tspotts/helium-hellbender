package e2e

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/config"
)

var binPath string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "hh-bin")
	if err != nil {
		panic(err)
	}
	binPath = filepath.Join(dir, "hh")
	out, err := exec.Command("go", "build", "-tags", "hhtest", "-o", binPath, "../cmd/hh").CombinedOutput()
	if err != nil {
		fmt.Fprintf(os.Stderr, "build failed: %v\n%s", err, out)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// env is an isolated hh environment: temp XDG dirs and a config file.
type env struct {
	t      *testing.T
	root   string
	config string
	// extraEnv is appended to the child environment (later entries win).
	extraEnv []string
	// sshConfig is the file of HH_SSH_CONFIG_FILES.
	sshConfig string
	// chefFakes are the fake Chef Servers started for this env.
	chefFakes []*chefFake
}

func newEnv(t *testing.T) *env {
	root := t.TempDir()
	e := &env{t: t, root: root, config: filepath.Join(root, "config.toml")}
	// The ssh config hh reads for its probes: one with a block for the test
	// Hosts, whatever ~/.ssh/config of the machine says.
	e.sshConfig = e.writeFile("ssh_config", "Host *.example.internal\n  User a\n")
	return e
}

func (e *env) writeConfig(s string) {
	e.t.Helper()
	if err := os.WriteFile(e.config, []byte(s), 0o600); err != nil {
		e.t.Fatal(err)
	}
}

// writeFile writes a file under the env root and returns its path.
func (e *env) writeFile(name, content string) string {
	e.t.Helper()
	p := filepath.Join(e.root, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		e.t.Fatal(err)
	}
	return p
}

// inventoryConfig writes a config with one inventory Source named "inv"
// over the given paths.
func (e *env) inventoryConfig(paths ...string) {
	e.t.Helper()
	q := make([]string, len(paths))
	for i, p := range paths {
		q[i] = fmt.Sprintf("%q", p)
	}
	e.writeConfig(fmt.Sprintf("[[source]]\nname = \"inv\"\ntype = \"inventory\"\npaths = [%s]\n%s", strings.Join(q, ", "), invT()))
}

type result struct {
	stdout, stderr string
	code           int
}

func (e *env) run(args ...string) result {
	e.t.Helper()
	cmd := exec.Command(binPath, args...)
	cmd.Env = []string{
		"HOME=" + e.root,
		"HH_SSH_CONFIG_FILES=" + e.sshConfig,
		"PATH=" + os.Getenv("PATH"),
		"XDG_CONFIG_HOME=" + filepath.Join(e.root, "xdg-config"),
		"XDG_CACHE_HOME=" + filepath.Join(e.root, "xdg-cache"),
		"XDG_STATE_HOME=" + filepath.Join(e.root, "xdg-state"),
	}
	cmd.Env = append(cmd.Env, e.extraEnv...)
	var so, se bytes.Buffer
	cmd.Stdout, cmd.Stderr = &so, &se
	err := cmd.Run()
	code := 0
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		code = ee.ExitCode()
	} else if err != nil {
		e.t.Fatal(err)
	}
	return result{so.String(), se.String(), code}
}

// runC runs hh with --config pointing at the env's config file.
func (e *env) runC(args ...string) result {
	e.t.Helper()
	return e.run(append([]string{"--config", e.config}, args...)...)
}

func contains(t *testing.T, got, want string) {
	t.Helper()
	if !strings.Contains(got, want) {
		t.Errorf("output missing %q:\n%s", want, got)
	}
}

func notContains(t *testing.T, got, bad string) {
	t.Helper()
	if strings.Contains(got, bad) {
		t.Errorf("output unexpectedly contains %q:\n%s", bad, got)
	}
}

func TestVersion(t *testing.T) {
	t.Parallel()
	r := newEnv(t).run("--version")
	if r.code != 0 || !strings.HasPrefix(r.stdout, "hh (helium-hellbender) ") {
		t.Fatalf("got %+v", r)
	}
	if strings.Count(r.stdout, "\n") != 1 {
		t.Errorf("--version is not one line:\n%s", r.stdout)
	}
}

// Piped, `hh version` prints the report and no Wordmark.
func TestVersionCommandPrintsTheBuildFactsWithoutArtWhenPiped(t *testing.T) {
	t.Parallel()
	r := newEnv(t).run("version")
	if r.code != 0 || r.stderr != "" {
		t.Fatalf("got %+v", r)
	}
	for _, want := range []string{"hh (helium-hellbender) ", "go:       go", "platform: ", "repo:     https://github.com/tspotts/helium-hellbender"} {
		contains(t, r.stdout, want)
	}
	notContains(t, r.stdout, "| |__")
	// The e2e binary is built with -tags hhtest.
	contains(t, r.stdout, "tags:     hhtest")
}

// With no config at the default path, hh writes the example config there, says
// so, and carries on with it.
func TestNoConfigAtTheDefaultPathWritesTheExampleConfig(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	r := e.run("sources")
	path := filepath.Join(e.root, "xdg-config", "hh", "config.toml")
	contains(t, r.stderr, "wrote the Example config to "+path)
	notContains(t, r.stderr, "no config file found")
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("no config written: %v", err)
	}
	if string(got) != config.Example {
		t.Error("the config written is not the example config")
	}
	if again := e.run("sources"); strings.Contains(again.stderr, "wrote the Example config") {
		t.Errorf("a second run wrote the config again: %q", again.stderr)
	}
}

// A path the user named is never created: a typo should not leave a file.
func TestNoConfigAtAChosenPathPointsToExampleConfigAndExits1WithoutWritingFiles(t *testing.T) {
	t.Parallel()
	for name, run := range map[string]func(e *env, path string) result{
		"flag": func(e *env, path string) result { return e.run("--config", path, "search", "x") },
		"HH_CONFIG": func(e *env, path string) result {
			e.extraEnv = append(e.extraEnv, "HH_CONFIG="+path)
			return e.run("search", "x")
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			path := filepath.Join(e.root, "chosen", "config.toml")
			r := run(e, path)
			if r.code != 1 {
				t.Fatalf("exit = %d", r.code)
			}
			contains(t, r.stderr, "no config file found at "+path)
			contains(t, r.stderr, "hh example-config > ")
			notContains(t, r.stderr, "[[source]]")
			for _, dir := range []string{"chosen", "xdg-config"} {
				if _, err := os.Stat(filepath.Join(e.root, dir)); err == nil {
					t.Errorf("%s was created", dir)
				}
			}
		})
	}
}

// example-config needs no config file and prints the sample the repo ships.
func TestExampleConfigPrintsTheShippedSampleToStdout(t *testing.T) {
	t.Parallel()
	want, err := os.ReadFile("../internal/config/config.example.toml")
	if err != nil {
		t.Fatal(err)
	}
	r := newEnv(t).run("example-config")
	if r.code != 0 || r.stderr != "" {
		t.Fatalf("got %+v", r)
	}
	if r.stdout != string(want) {
		t.Errorf("stdout differs from config.example.toml:\n%s", r.stdout)
	}
}

func TestExampleConfigRejectsArguments(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"example-config", "x"}, {"example-config", "--bogus"}} {
		r := newEnv(t).run(args...)
		if r.code != 2 {
			t.Errorf("%v: exit %d, want 2 (%+v)", args, r.code, r)
		}
	}
}

func TestHelpListsExampleConfig(t *testing.T) {
	t.Parallel()
	contains(t, newEnv(t).run("--help").stdout, "example-config")
}

// invT is the Example config's inventory Templates, which every inventory
// Source in these tests needs.
// exampleSource is a [[source]] entry of the Source type whose Templates are
// the Example config's, so a test never writes Templates of its own. keys is
// the entry's other keys, each line ending in a newline.
func exampleSource(name, typ, keys string) string {
	return fmt.Sprintf("[[source]]\nname = %q\ntype = %q\n%s%s", name, typ, keys, config.ExampleTemplates(typ))
}

func invT() string { return config.ExampleTemplates("inventory") }

func gcpT() string { return config.ExampleTemplates("gcp") }

// rowsOf is a Source tile's stored rows in a search --json result, as label to
// value (a string, or a list when the row has several values).
func rowsOf(src map[string]any) map[string]any {
	out := map[string]any{}
	rows, _ := src["rows"].([]any)
	for _, r := range rows {
		m := r.(map[string]any)
		out[m["label"].(string)] = m["values"]
	}
	return out
}
