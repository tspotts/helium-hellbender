package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// cleanGitEnv is os.Environ without GIT_* variables. `git push` runs the
// pre-push hook, and so `just check`, with GIT_DIR and GIT_INDEX_FILE set;
// leaking them would make these tests commit into the real repository.
func cleanGitEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "GIT_") {
			env = append(env, kv)
		}
	}
	return env
}

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = cleanGitEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// fakeLFS writes a git-lfs shim that appends its argv and stdin to a log and
// exits with code. The real pre-push hook that `git lfs install` writes is
// `git lfs pre-push "$@"`, which git dispatches to this binary.
func fakeLFS(t *testing.T, code string) (dir, log string) {
	t.Helper()
	dir = t.TempDir()
	log = filepath.Join(dir, "lfs.log")
	script := "#!/bin/sh\n" +
		"echo \"ARGV: $*\" >> '" + log + "'\n" +
		"while IFS= read -r l; do echo \"STDIN: $l\" >> '" + log + "'; done\n" +
		"exit " + code + "\n"
	if err := os.WriteFile(filepath.Join(dir, "git-lfs"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir, log
}

func TestDemoImagesAreLFSButMascotIsNot(t *testing.T) {
	root := repoRoot(t)
	for path, want := range map[string]string{
		"docs/assets/demo.gif":     "lfs",
		"docs/assets/demo.png":     "lfs",
		"docs/assets/mascot.svg":   "unspecified",
		"docs/demo.tape":           "unspecified",
		"docs/other/elsewhere.gif": "unspecified",
	} {
		out := gitIn(t, root, "check-attr", "filter", "--", path)
		if !strings.HasSuffix(out, ": "+want) {
			t.Errorf("%s: got %q, want filter %s", path, out, want)
		}
	}
}

// docsOnlyPush builds a repo whose second commit only touches docs/, and
// runs the repo's pre-push hook for that push with lfsDir first on PATH.
func docsOnlyPush(t *testing.T, lfsDir string) (string, error) {
	t.Helper()
	return pushOf(t, lfsDir, "topic", "docs/a.md")
}

// pushOf builds a repo whose second commit adds file, and runs the repo's
// pre-push hook for a push of branch with lfsDir first on PATH.
func pushOf(t *testing.T, lfsDir, branch, file string) (string, error) {
	t.Helper()
	repo := t.TempDir()
	gitIn(t, repo, "init", "-q")
	gitIn(t, repo, "config", "user.email", "t@example.com")
	gitIn(t, repo, "config", "user.name", "t")
	gitIn(t, repo, "commit", "-q", "--allow-empty", "-m", "base")
	base := gitIn(t, repo, "rev-parse", "HEAD")
	if err := os.MkdirAll(filepath.Dir(filepath.Join(repo, file)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, file), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, repo, "add", ".")
	gitIn(t, repo, "commit", "-q", "-m", "docs")
	head := gitIn(t, repo, "rev-parse", "HEAD")

	cmd := exec.Command(filepath.Join(repoRoot(t), "scripts", "hooks", "pre-push"), "origin", "git@example.com:o/r.git")
	cmd.Dir = repo
	cmd.Env = append(cleanGitEnv(), "PATH="+lfsDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	ref := "refs/heads/" + branch
	cmd.Stdin = strings.NewReader(ref + " " + head + " " + ref + " " + base + "\n")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestPrePushHandsDocsOnlyPushToLFSFirst(t *testing.T) {
	dir, log := fakeLFS(t, "0")
	out, err := docsOnlyPush(t, dir)
	if err != nil {
		t.Fatalf("hook failed: %v\n%s", err, out)
	}
	contains(t, out, "docs-only or prototype/*, skipping checks")
	b, _ := os.ReadFile(log)
	got := string(b)
	contains(t, got, "ARGV: pre-push origin git@example.com:o/r.git\n")
	contains(t, got, "STDIN: refs/heads/topic ")
}

func TestPrePushSkipsChecksForPrototypeBranchesWithCode(t *testing.T) {
	dir, log := fakeLFS(t, "0")
	out, err := pushOf(t, dir, "prototype/fx", "internal/x.go")
	if err != nil {
		t.Fatalf("hook failed: %v\n%s", err, out)
	}
	contains(t, out, "docs-only or prototype/*, skipping checks")
	b, _ := os.ReadFile(log)
	contains(t, string(b), "STDIN: refs/heads/prototype/fx ")
}

func TestPrePushAbortsWhenLFSUploadFails(t *testing.T) {
	dir, _ := fakeLFS(t, "1")
	out, err := docsOnlyPush(t, dir)
	if err == nil {
		t.Fatalf("hook succeeded despite LFS failure:\n%s", out)
	}
	notContains(t, out, "skipping checks")
}

func justHooks(t *testing.T, path string) (string, error) {
	t.Helper()
	repo := t.TempDir()
	gitIn(t, repo, "init", "-q")
	b, err := os.ReadFile(filepath.Join(repoRoot(t), "justfile"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "justfile"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("just", "hooks")
	cmd.Dir = repo
	cmd.Env = append(cleanGitEnv(), "PATH="+path)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), err
	}
	return string(out) + "\nhooksPath=" + gitIn(t, repo, "config", "core.hooksPath"), nil
}

func TestJustHooksFailsClearlyWithoutGitLFS(t *testing.T) {
	bin := t.TempDir()
	for _, tool := range []string{"git", "just"} {
		p, err := exec.LookPath(tool)
		if err != nil {
			t.Skip(tool + " not installed")
		}
		if err := os.Symlink(p, filepath.Join(bin, tool)); err != nil {
			t.Fatal(err)
		}
	}
	out, err := justHooks(t, bin)
	if err == nil {
		t.Fatalf("just hooks succeeded without git-lfs:\n%s", out)
	}
	contains(t, out, "git-lfs not found")
	contains(t, out, "brew install git-lfs")
}

func TestJustHooksInstallsLFSFiltersWithoutTouchingHooks(t *testing.T) {
	dir, log := fakeLFS(t, "0")
	out, err := justHooks(t, dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err != nil {
		t.Fatalf("just hooks: %v\n%s", err, out)
	}
	contains(t, out, "hooksPath=scripts/hooks")
	b, _ := os.ReadFile(log)
	// --skip-repo: LFS must not write .git/hooks/pre-push over ours.
	contains(t, string(b), "ARGV: install --local --skip-repo\n")
}
