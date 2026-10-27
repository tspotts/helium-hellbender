package e2e

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// galleryStyles are two static styles (a PNG still) and two animated ones.
var galleryStyles = []string{"underline", "amber", "shimmer", "rainbow"}

// runGallery runs `scripts/demo/run.sh highlights` for galleryStyles with a
// fake vhs and DEMO_JOBS=jobs. It returns the output, the exit code, the fake
// vhs's log lines, and the directory the images went to.
func runGallery(t *testing.T, jobs string, extraEnv ...string) (string, int, []string, string) {
	t.Helper()
	out, code, log, dir := runRunSh(t, []string{"highlights"}, jobs, extraEnv...)
	return out, code, log, filepath.Join(dir, "highlight")
}

// runRunSh runs `scripts/demo/run.sh args...` with a fake vhs, DEMO_JOBS=jobs
// and DEMO_OUT_DIR in a temp dir, which it returns (tape images land in it, the
// gallery in its highlight/ subdir) beside the output, exit code and vhs log.
func runRunSh(t *testing.T, args []string, jobs string, extraEnv ...string) (string, int, []string, string) {
	t.Helper()
	return runRunShIn(t, t.TempDir(), args, jobs, extraEnv...)
}

// runRunShIn is runRunSh in a given work dir, so a second run sees the first
// one's images and stamps. The vhs log starts empty each run.
func runRunShIn(t *testing.T, work string, args []string, jobs string, extraEnv ...string) (string, int, []string, string) {
	t.Helper()
	root := repoRoot(t)
	out := filepath.Join(work, "out")
	log := filepath.Join(work, "vhs.log")
	_ = os.Remove(log)
	cmd := exec.Command(filepath.Join(root, "scripts/demo/run.sh"), args...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(),
		"HH_DEMOS=1",
		"VHS="+filepath.Join(root, "e2e/testdata/vhsbin/vhs"),
		"DEMO_DIR="+filepath.Join(work, "scratch"),
		"DEMO_OUT_DIR="+out,
		"DEMO_STAMP_DIR="+filepath.Join(work, "stamps"),
		"DEMO_STYLES="+strings.Join(galleryStyles, " "),
		"DEMO_JOBS="+jobs,
		"FAKE_VHS_LOG="+log,
		"FAKE_VHS_SLEEP=1",
		// Not built per run: a go build in every parallel run.sh shifts the
		// timing the in-flight gallery test depends on.
		"DEMO_CHEF_BIN="+demoChefBin(t),
		"DEMO_GCP_BIN="+demoFakeBin(t, "gcp"),
		"DEMO_RELBASE_BIN="+demoFakeBin(t, "relbase"),
	)
	cmd.Env = append(cmd.Env, extraEnv...)
	b, err := cmd.CombinedOutput()
	code := 0
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	lg, _ := os.ReadFile(log)
	return string(b), code, strings.Split(strings.TrimSpace(string(lg)), "\n"), out
}

// maxRunning is the most fake vhs runs the log shows at once.
func maxRunning(lines []string) int {
	n, most := 0, 0
	for _, l := range lines {
		switch {
		case strings.HasPrefix(l, "+ "):
			n++
			most = max(most, n)
		case strings.HasPrefix(l, "- "):
			n--
		}
	}
	return most
}

func TestGalleryRendersStylesInParallelUpToDemoJobs(t *testing.T) {
	t.Parallel()
	out, code, log, dir := runGallery(t, "3")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if got := maxRunning(log); got != 3 {
		t.Errorf("up to %d vhs ran at once, want 3 (DEMO_JOBS=3, 4 styles):\n%s", got, strings.Join(log, "\n"))
	}
	// vhs is given the generated tape and nothing else, and the tape types the flag.
	for _, l := range log {
		if !strings.HasPrefix(l, "+ ") {
			continue
		}
		f := strings.Fields(l)
		if f[2] != "argc=1" {
			t.Errorf("vhs got %s, want exactly one argument: %s", f[2], l)
		}
		tape, err := os.ReadFile(f[3])
		if err != nil {
			continue // the scratch dir is removed when run.sh exits
		}
		contains(t, string(tape), "--picker-highlight ")
	}
	for _, f := range []string{"underline.png", "amber.png", "shimmer.gif", "rainbow.gif"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Errorf("no image %s: %v", f, err)
		}
	}
	for _, name := range galleryStyles {
		if n := strings.Count(out, "== highlight "+name+" "); n != 1 {
			t.Errorf("%d reports for %s, want 1:\n%s", n, name, out)
		}
	}
}

func TestGalleryWithDemoJobs1RendersOneAtATime(t *testing.T) {
	t.Parallel()
	out, code, log, _ := runGallery(t, "1")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if got := maxRunning(log); got != 1 {
		t.Errorf("up to %d vhs ran at once, want 1:\n%s", got, strings.Join(log, "\n"))
	}
}

func TestGalleryFailsWhenOneStyleFailsAndStillReportsTheOnesInFlight(t *testing.T) {
	t.Parallel()
	// The animated styles (shimmer, rainbow) and underline start first; amber
	// takes the slot the first finisher frees. underline fails 3s after they
	// finish, so amber is running beside it whatever the poll timing.
	out, code, _, _ := runGallery(t, "3", "FAKE_VHS_FAIL=underline", "FAKE_VHS_FAIL_SLEEP=3")
	if code == 0 {
		t.Fatalf("run.sh succeeded although vhs failed for underline:\n%s", out)
	}
	for _, name := range []string{"underline", "amber", "shimmer"} {
		contains(t, out, "== highlight "+name+" ")
	}
}

// tapeNames are tapes the pool knows: picker_autocomplete is the longest, teaser a short one.
var tapeNames = []string{"teaser", "picker_autocomplete", "address_preference"}

// writeTapes writes a tape per name into a temp dir the way a real one starts:
// an Output line into the repo's images, which a test must never touch.
func writeTapes(t *testing.T, names ...string) []string {
	t.Helper()
	dir := t.TempDir()
	var paths []string
	for _, n := range names {
		p := filepath.Join(dir, n+".tape")
		body := "Output docs/assets/demos/" + n + ".gif\nSource scripts/demo/settings.tape\nSource scripts/demo/prelude.tape\n"
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, p)
	}
	return paths
}

// started returns the tape basenames in the order the fake vhs started them.
func started(log []string) []string {
	var names []string
	for _, l := range log {
		if strings.HasPrefix(l, "+ ") {
			names = append(names, filepath.Base(strings.Fields(l)[3]))
		}
	}
	return names
}

func TestTapesRunThroughThePoolIntoDemoOutDir(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	args := writeTapes(t, tapeNames...)
	out, code, log, dir := runRunSh(t, args, "2")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if got := maxRunning(log); got != 2 {
		t.Errorf("up to %d vhs ran at once, want 2 (DEMO_JOBS=2, 3 tapes):\n%s", got, strings.Join(log, "\n"))
	}
	for _, l := range log {
		if strings.HasPrefix(l, "+ ") && strings.Fields(l)[2] != "argc=1" {
			t.Errorf("vhs got more than the tape path: %s", l)
		}
	}
	for _, n := range tapeNames {
		if _, err := os.Stat(filepath.Join(dir, n+".gif")); err != nil {
			t.Errorf("no image for %s in DEMO_OUT_DIR: %v", n, err)
		}
		// The repo's own image is not what the fake wrote.
		if b, err := os.ReadFile(filepath.Join(root, "docs/assets/demos", n+".gif")); err == nil && string(b) == "x" {
			t.Errorf("the fake vhs wrote into the repo's docs/assets/demos/%s.gif", n)
		}
	}
}

func TestTapesAndGalleryShareOnePool(t *testing.T) {
	t.Parallel()
	args := append(writeTapes(t, tapeNames...), "highlights")
	out, code, log, _ := runRunSh(t, args, "3", "DEMO_STYLES=amber shimmer")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if got, want := len(started(log)), len(tapeNames)+2; got != want {
		t.Errorf("%d vhs runs, want %d:\n%s", got, want, strings.Join(log, "\n"))
	}
	if got := maxRunning(log); got != 3 {
		t.Errorf("up to %d vhs ran at once, want 3 across tapes and gallery:\n%s", got, strings.Join(log, "\n"))
	}
}

func TestPoolStartsTheLongestTapeFirst(t *testing.T) {
	t.Parallel()
	args := writeTapes(t, "teaser", "address_preference", "picker_autocomplete")
	out, code, log, _ := runRunSh(t, args, "1")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if got := started(log); len(got) == 0 || got[0] != "picker_autocomplete.tape" {
		t.Errorf("started %v, want picker_autocomplete.tape first", got)
	}
}

func TestEachJobGetsItsOwnCacheCopy(t *testing.T) {
	t.Parallel()
	args := writeTapes(t, tapeNames...)
	out, code, log, _ := runRunSh(t, args, "3")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	seen := map[string]bool{}
	for _, l := range log {
		if !strings.HasPrefix(l, "+ ") {
			continue
		}
		_, cache, ok := strings.Cut(l, "cache=")
		if !ok || cache == "" {
			t.Fatalf("no XDG_CACHE_HOME in %q", l)
		}
		if seen[cache] {
			t.Errorf("two jobs share XDG_CACHE_HOME %s", cache)
		}
		seen[cache] = true
	}
}

func TestPoolStopsStartingJobsAfterAFailure(t *testing.T) {
	t.Parallel()
	args := writeTapes(t, "teaser", "address_preference", "picker_autocomplete")
	out, code, log, _ := runRunSh(t, args, "1", "FAKE_VHS_FAIL_TAPE=picker_autocomplete.tape")
	if code == 0 {
		t.Fatalf("run.sh succeeded although vhs failed:\n%s", out)
	}
	if got := started(log); len(got) != 1 {
		t.Errorf("started %v after the first job failed, want only that one", got)
	}
	contains(t, out, "picker_autocomplete")
}
