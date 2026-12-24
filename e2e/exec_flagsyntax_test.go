package e2e

import (
	"strings"
	"testing"
)

// The long flags that take a value accept it after an equals sign, as the
// Setting flags (--stale-after=1h) do; "--timeout=30s" must not be blamed on a
// Term.
func TestExecLongFlagsTakeTheirValueAfterAnEquals(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	spaced := e.runSSH(bin, nil, "exec", "web-01", "--max-jobs", "3", "--timeout", "30s", "--option", "ConnectTimeout=5", "--option", "Port=2222", "--addr", "external", "--dry-run", "--", "uname")
	want := "ssh -o BatchMode=yes -o RequestTTY=no -o RemoteCommand=none -o ConnectTimeout=5 -o Port=2222 -- 192.0.2.11 uname\n"
	if spaced.code != 0 || spaced.stdout != want {
		t.Fatalf("with the values after a space: got %+v, want stdout %q", spaced, want)
	}
	equals := e.runSSH(bin, nil, "exec", "web-01", "--max-jobs=3", "--timeout=30s", "--option=ConnectTimeout=5", "--option=Port=2222", "--addr=external", "--dry-run", "--", "uname")
	if equals != spaced {
		t.Errorf("with the values after an equals sign: got %+v, want %+v", equals, spaced)
	}
}

// Short flags combine as getopt's do: -jq is -j -q. A flag that takes a value
// ends the cluster and its value is the rest of the word or the next word, so
// -jm 2, -jm2 and -j -m 2 are one command. Each cluster must give exactly the
// result its spelled-out form gives.
func TestExecShortFlagsCombine(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	for _, c := range []struct {
		name     string
		cluster  []string
		expanded []string
	}{
		{"two switches", []string{"-jq"}, []string{"-j", "-q"}},
		{"the same two the other way round", []string{"-qj"}, []string{"-q", "-j"}},
		{"trim and quiet", []string{"-tq"}, []string{"-t", "-q"}},
		{"anonymous and quiet", []string{"-aq"}, []string{"-a", "-q"}},
		{"three switches", []string{"-tgq"}, []string{"-t", "-g", "-q"}},
		{"a value flag last, its value the next word", []string{"-qo", "StrictHostKeyChecking=accept-new"}, []string{"-q", "-o", "StrictHostKeyChecking=accept-new"}},
		{"a value flag last, its value in the word", []string{"-qoPort=2222"}, []string{"-q", "-o", "Port=2222"}},
		{"a number flag last, its value the next word", []string{"-jm", "2"}, []string{"-j", "-m", "2"}},
		{"a number flag last, its value in the word", []string{"-jm2"}, []string{"-j", "-m", "2"}},
		{"join and diff", []string{"-jd"}, []string{"-j", "--diff"}},
		{"join and one to a line", []string{"-j1"}, []string{"-j", "--one-per-line"}},
		{"diff and one to a line with join", []string{"-jd1"}, []string{"-j", "--diff", "--one-per-line"}},
		{"a digit switch before a number flag, its value in the word", []string{"-j1m2"}, []string{"-j", "--one-per-line", "-m", "2"}},
		{"a number flag's digits are its value, not -1", []string{"-jm1"}, []string{"-j", "-m", "1"}},
		{"a cluster between Terms and other flags", []string{"-tq", "--timeout", "5s"}, []string{"-t", "-q", "--timeout", "5s"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, mode := range [][]string{{"--dry-run", "--"}, {"--"}} {
				tail := append(append([]string{}, mode...), "uname", "-r")
				got := e.runSSH(bin, nil, append(append([]string{"exec", "web-01"}, c.cluster...), tail...)...)
				want := e.runSSH(bin, nil, append(append([]string{"exec", "web-01"}, c.expanded...), tail...)...)
				if got != want {
					t.Errorf("hh exec web-01 %v %v:\ngot  %+v\nwant %+v (as %v)", c.cluster, mode, got, want, c.expanded)
				}
			}
		})
	}

	// The cluster really sets the flags: -jq gives ssh -q.
	r := e.runSSH(bin, nil, "exec", "web-01", "-jq", "--dry-run", "--", "uname", "-r")
	if r.code != 0 || !strings.Contains(r.stdout, "ssh -q -o BatchMode=yes") {
		t.Errorf("-jq: got %+v, want an ssh line that starts ssh -q -o BatchMode=yes", r)
	}
}

// A word that is the value of a flag is never read as a cluster of flags. An
// option never starts with "-", so -jq after -o is a usage error that names -o:
// it is neither split into -j and -q (which would run) nor taken as an option.
func TestExecAFlagValueThatLooksLikeAClusterIsNotSplit(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")
	r := e.runSSH(bin, nil, "exec", "web-01", "-o", "-jq", "--dry-run", "--", "uname")
	if r.code != 2 || r.stdout != "" || !strings.Contains(r.stderr, `exec: -o needs a value, got "-jq"`) {
		t.Fatalf("got %+v, want a usage error for -o's value -jq", r)
	}
}

// A cluster is judged letter by letter, and runs nothing when one is wrong.
func TestExecShortFlagClusterErrors(t *testing.T) {
	t.Parallel()
	e, bin, argv := execEnv(t, "")
	for _, c := range []struct {
		name string
		args []string // after "exec web"
		want string
	}{
		{"an unknown letter is named", []string{"-jx"}, `exec: unknown flag "-x" in "-jx"`},
		{"an unknown first letter is named", []string{"-xj"}, `exec: unknown flag "-x" in "-xj"`},
		{"--group and --join stay exclusive in a cluster", []string{"-gj"}, "--group"},
		{"a number flag takes the rest of the word", []string{"-mj"}, `exec: -m needs a number of at least 1, got "j"`},
		{"a value flag last with nothing after it", []string{"-jm"}, "exec: -m needs a value"},
		{"an option flag last with nothing after it", []string{"-qo"}, "exec: -o needs a value"},
		{"a long flag is not a cluster", []string{"--jq"}, `exec: unknown flag "--jq"`},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := e.runSSH(bin, nil, append(append([]string{"exec", "web"}, c.args...), "--", "uname")...)
			if r.code != 2 || !strings.Contains(r.stderr, c.want) {
				t.Fatalf("got %+v, want exit 2 and stderr containing %q", r, c.want)
			}
			sshNotRun(t, argv)
		})
	}
}
