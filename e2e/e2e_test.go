package e2e

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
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
	// chefFakes are the fake Chef Servers started for this env.
	chefFakes []*chefFake
}

func newEnv(t *testing.T) *env {
	root := t.TempDir()
	return &env{t: t, root: root, config: filepath.Join(root, "config.toml")}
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
	e.writeConfig(fmt.Sprintf("[[source]]\nname = \"inv\"\ntype = \"inventory\"\npaths = [%s]\n", strings.Join(q, ", ")))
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
	if ee, ok := err.(*exec.ExitError); ok {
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
	if r.code != 0 || !strings.HasPrefix(r.stdout, "hh ") {
		t.Fatalf("got %+v", r)
	}
}

func TestNoConfigPointsToExampleConfigAndExits1WithoutWritingFiles(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	r := e.run("search", "x")
	if r.code != 1 {
		t.Fatalf("exit = %d", r.code)
	}
	contains(t, r.stderr, "no config file found at")
	contains(t, r.stderr, "hh example-config > ")
	notContains(t, r.stderr, "[[source]]")
	if _, err := os.Stat(filepath.Join(e.root, "xdg-config")); err == nil {
		t.Error("config dir was created")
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
