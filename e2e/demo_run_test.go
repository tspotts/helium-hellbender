package e2e

import (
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
	root := repoRoot(t)
	work := t.TempDir()
	out := filepath.Join(work, "out")
	log := filepath.Join(work, "vhs.log")
	cmd := exec.Command(filepath.Join(root, "scripts/demo/run.sh"), "highlights")
	cmd.Dir = root
	cmd.Env = append(os.Environ(),
		"HH_DEMOS=1",
		"VHS="+filepath.Join(root, "e2e/testdata/vhsbin/vhs"),
		"DEMO_DIR="+filepath.Join(work, "scratch"),
		"DEMO_OUT_DIR="+out,
		"DEMO_STYLES="+strings.Join(galleryStyles, " "),
		"DEMO_JOBS="+jobs,
		"FAKE_VHS_LOG="+log,
		"FAKE_VHS_SLEEP=1",
	)
	cmd.Env = append(cmd.Env, extraEnv...)
	b, err := cmd.CombinedOutput()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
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
	// Reports come out in the code's style order, not in finishing order.
	list, err := exec.Command(binPath, "__highlights").Output()
	if err != nil {
		t.Fatal(err)
	}
	at := -1
	for _, l := range strings.Split(string(list), "\n") {
		name, _, _ := strings.Cut(l, " ")
		if !contains2(galleryStyles, name) {
			continue
		}
		i := strings.Index(out, "== highlight "+name+" ")
		if i < at {
			t.Errorf("report for %s is out of order:\n%s", name, out)
		}
		at = i
	}
}

func contains2(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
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

func TestGalleryFailsWhenOneStyleFailsAndStillReportsTheRest(t *testing.T) {
	t.Parallel()
	out, code, _, _ := runGallery(t, "3", "FAKE_VHS_FAIL=amber")
	if code == 0 {
		t.Fatalf("run.sh succeeded although vhs failed for amber:\n%s", out)
	}
	for _, name := range []string{"underline", "shimmer", "rainbow"} {
		contains(t, out, "== highlight "+name+" ")
	}
}
