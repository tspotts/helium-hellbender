package connect

import (
	"slices"
	"strings"
	"testing"
)

// The argv ExecArgv builds is what the real ssh reads: `ssh -G` prints the
// configuration it would use for that command line, without connecting. The
// fake ssh of the e2e tests only records argv, so this is the one place that
// checks ssh's own reading of the options, their order and the --.
func TestExecArgvIsReadByRealSSH(t *testing.T) {
	probe := scratchSSH(t, "") // an empty ssh config, so only the argv decides
	const target = "web-01.example.internal"

	for _, c := range []struct {
		name    string
		user    string
		quiet   bool
		options []string
		remote  []string
		want    map[string]string // keyword to the one value ssh -G must report ("A|B": either name of it)
		not     map[string]string // keyword to a value ssh -G must not report
	}{
		{
			name:   "hh's defaults",
			remote: []string{"uname", "-r"},
			want:   map[string]string{"batchmode": "yes", "connecttimeout": "10", "hostname": target},
		},
		{
			name:   "without quiet ssh keeps its default log level",
			remote: []string{"uname", "-r"},
			want:   map[string]string{"loglevel": "INFO"},
		},
		{
			name:   "quiet is ssh's -q: log level QUIET, and hh's defaults stay",
			quiet:  true,
			remote: []string{"uname", "-r"},
			want:   map[string]string{"loglevel": "QUIET|SILENT", "batchmode": "yes", "connecttimeout": "10", "hostname": target},
		},
		{
			name:    "quiet beside the user's options",
			quiet:   true,
			options: []string{"ConnectTimeout=5"},
			remote:  []string{"uname", "-r"},
			want:    map[string]string{"loglevel": "QUIET|SILENT", "connecttimeout": "5"},
		},
		{
			name:    "the user's ConnectTimeout replaces hh's",
			options: []string{"ConnectTimeout=5"},
			remote:  []string{"uname", "-r"},
			want:    map[string]string{"batchmode": "yes", "connecttimeout": "5"},
		},
		{
			name:    "the key is matched whatever its case",
			options: []string{"connecttimeout=5"},
			remote:  []string{"uname", "-r"},
			want:    map[string]string{"connecttimeout": "5"},
		},
		{
			name:    "the user's BatchMode replaces hh's",
			options: []string{"BatchMode=no"},
			remote:  []string{"uname", "-r"},
			want:    map[string]string{"batchmode": "no", "connecttimeout": "10"},
		},
		{
			name:    "another option is read beside hh's two",
			options: []string{"StrictHostKeyChecking=accept-new"},
			remote:  []string{"uname", "-r"},
			want:    map[string]string{"batchmode": "yes", "connecttimeout": "10", "stricthostkeychecking": "accept-new"},
		},
		{
			name:   "user@ is the login",
			user:   "ops",
			remote: []string{"uname", "-r"},
			want:   map[string]string{"user": "ops", "hostname": target},
		},
		{
			// Without the -- before the target, ssh reads options that come
			// after it: `ssh -G host -o Port=2222` reports port 2222.
			name:   "a Remote command that starts with a dash is not an ssh option",
			remote: []string{"-p", "2222", "-o", "Port=2223", "-l", "root"},
			want:   map[string]string{"port": "22", "hostname": target},
			not:    map[string]string{"user": "root"},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			argv := ExecArgv(Command{Target: target, User: c.user}, c.quiet, c.options, c.remote)
			out, err := probe(slices.Insert(argv, 1, "-G"))
			if err != nil {
				t.Fatalf("ssh -G %q: %v", argv[1:], err)
			}
			got := parseG(out)
			for k, v := range c.want {
				// One level has two names: ssh -G on macOS (OpenSSH 10.5) prints
				// QUIET for -q, and on the Ubuntu runner of CI it prints SILENT
				// (seen in the CI log of PR 437).
				if len(got[k]) != 1 || !slices.Contains(strings.Split(v, "|"), got[k][0]) {
					t.Errorf("ssh -G %q reports %s %q, want %q", argv[1:], k, got[k], v)
				}
			}
			for k, v := range c.not {
				if slices.Contains(got[k], v) {
					t.Errorf("ssh -G %q reports %s %q, which the argv does not ask for", argv[1:], k, v)
				}
			}
		})
	}
}

// zsh expands a word that starts with = to the path of the command it names, so
// a dry run line that leaves `=ls` bare would run a different argv when pasted.
func TestShellLineQuotesAWordThatStartsWithEquals(t *testing.T) {
	got := ShellLine([]string{"echo", "=ls", "a=b"})
	if want := "echo '=ls' a=b"; got != want {
		t.Errorf("ShellLine = %q, want %q", got, want)
	}
}
