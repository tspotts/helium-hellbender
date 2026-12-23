package cli

import (
	"slices"
	"testing"
)

// Under -t the question lists the trimmed labels, and ssh is still run for each
// Host's whole name. The question needs a terminal, so this goes through the
// isTTY hook (see exec_confirm_test.go); the other places a label is shown are
// tested through the binary in e2e/exec_trim_test.go.
func TestExecPromptListsTrimmedLabelsAndRunsTheWholeNames(t *testing.T) {
	const inv = "web-01.us-central1-a.example.internal ansible_host=192.0.2.11\n" +
		"web-02.us-central1-b.example.internal ansible_host=192.0.2.12\n"
	for _, flag := range []string{"-t", "--trim"} {
		t.Run(flag, func(t *testing.T) {
			runs := execPromptEnv(t, inv, "y\n")
			code, out, errs := connectWith("exec", "web", flag, "--", "uname", "-r")
			if code != 0 || out != "" {
				t.Fatalf("%d %q %q", code, out, errs)
			}
			want := "Remote command: uname -r\n" +
				"2 Hosts:\n" +
				"  web-01\n" +
				"  web-02\n" +
				"Run on 2 Hosts? [y/N] " +
				"hh: 2 Hosts, 2 succeeded\n"
			if errs != want {
				t.Errorf("stderr:\n%q\nwant:\n%q", errs, want)
			}
			wantRuns := []string{
				sshArgv("web-01.us-central1-a.example.internal", "uname", "-r"),
				sshArgv("web-02.us-central1-b.example.internal", "uname", "-r"),
			}
			if got := runs(); !slices.Equal(got, wantRuns) {
				t.Errorf("ssh ran with\n%q\nwant\n%q", got, wantRuns)
			}
		})
	}
}
