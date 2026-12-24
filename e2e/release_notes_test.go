package e2e

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// noteGit is gitIn with a fixed identity and signing off, so the scratch repo
// behaves the same on every machine.
func noteGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	gitIn(t, dir, append([]string{
		"-c", "user.name=t", "-c", "user.email=t@example.invalid",
		"-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false",
	}, args...)...)
}

// TestReleaseNotesScript: the release workflow takes the release notes from an
// annotated tag's message. A lightweight tag (whose "message" git reports as
// its commit's) and a tag whose message is empty or blank must fail before
// anything is published, because the notes would be wrong or empty.
func TestReleaseNotesScript(t *testing.T) {
	script, err := filepath.Abs("../scripts/release-notes.sh")
	if err != nil {
		t.Fatal(err)
	}

	repo := t.TempDir()
	noteGit(t, repo, "init", "-q", ".")
	noteGit(t, repo, "commit", "-q", "--allow-empty", "-m", "the commit message, not release notes")
	noteGit(t, repo, "tag", "-a", "v1.0.0", "-m", "Highlights\n\n- one thing\n- another")
	noteGit(t, repo, "tag", "-a", "v1.0.1", "-m", "")
	noteGit(t, repo, "tag", "-a", "v1.0.2", "-m", "  \n\t ")
	noteGit(t, repo, "tag", "v1.0.3")

	cases := []struct {
		name, tag string
		wantOK    bool
		wantNotes string // substring of the notes file when wantOK
		wantErr   string // substring of stderr otherwise
	}{
		{"annotated with a message", "v1.0.0", true, "- another", ""},
		{"annotated with an empty message", "v1.0.1", false, "", "has no message"},
		{"annotated with a blank message", "v1.0.2", false, "", "has no message"},
		{"lightweight", "v1.0.3", false, "", "is not annotated"},
		{"missing", "v9.9.9", false, "", "is not annotated"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "release-notes.md")
			cmd := exec.Command("bash", script, c.tag, out)
			cmd.Dir = repo
			cmd.Env = cleanGitEnv()
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			err := cmd.Run()
			if c.wantOK {
				if err != nil {
					t.Fatalf("want success, got %v: %s", err, stderr.String())
				}
				b, rerr := os.ReadFile(out)
				if rerr != nil {
					t.Fatal(rerr)
				}
				if !strings.Contains(string(b), c.wantNotes) {
					t.Errorf("notes = %q, want it to contain %q", b, c.wantNotes)
				}
				if strings.Contains(string(b), "the commit message") {
					t.Errorf("notes %q contain the commit message", b)
				}
				return
			}
			if err == nil {
				t.Fatal("want failure, got success")
			}
			if !strings.Contains(stderr.String(), c.wantErr) {
				t.Errorf("stderr = %q, want it to contain %q", stderr.String(), c.wantErr)
			}
		})
	}
}

// TestReleaseWorkflowUsesTheNotesScript: release.yml must call the script that
// TestReleaseNotesScript covers, before goreleaser runs, not inline its own
// copy of the check.
func TestReleaseWorkflowUsesTheNotesScript(t *testing.T) {
	b, err := os.ReadFile("../.github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	w := string(b)
	call := strings.Index(w, "scripts/release-notes.sh")
	if call < 0 {
		t.Fatal("release.yml does not call scripts/release-notes.sh")
	}
	if gr := strings.Index(w, "goreleaser/goreleaser-action"); call > gr {
		t.Error("release.yml must read the notes before goreleaser runs")
	}
	if strings.Contains(w, "%(contents)") {
		t.Error("release.yml reads the tag message itself; use scripts/release-notes.sh")
	}
}
