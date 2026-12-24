package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Two Hosts can have one name: merge keeps them apart when their other keys do
// not link them ("Distinct Hosts can share a key"). Here two inventory files of
// one Source each list web-01, at 192.0.2.11 and 192.0.2.12.
// address_preference makes ssh get the Address, and the fake ssh prints a line
// naming the target it was given, so the Hosts print different things.
//
// It returns nothing: the fake ssh leaves no trace outside its output.
func sameNameEnv(t *testing.T) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "cache"))
	var paths []string
	for name, addr := range map[string]string{"a.ini": "192.0.2.11", "b.ini": "192.0.2.12"} {
		p := filepath.Join(root, name)
		if err := os.WriteFile(p, []byte("web-01 ansible_host="+addr+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, `"`+p+`"`)
	}
	cfg := filepath.Join(root, "config.toml")
	if err := os.WriteFile(cfg, []byte("[settings]\nprobe_ssh_config = false\naddress_preference = [\"external\"]\n"+
		"[[source]]\nname = \"inv\"\ntype = \"inventory\"\npaths = ["+strings.Join(paths, ", ")+"]\n"+invT()), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HH_CONFIG", cfg)
	if code, _, errs := connectWith("sync"); code != 0 {
		t.Fatalf("sync: %d %s", code, errs)
	}
	if code, out, errs := connectWith("search", "--json", "web-01"); code != 0 || strings.Count(out, "\"aliases\"") != 2 {
		t.Fatalf("the Cache must hold two Hosts named web-01: %d %q %q", code, out, errs)
	}

	bin := filepath.Join(root, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	// UNVERIFIED: hand-written fake, not a recording of ssh. It prints "from
	// <target>" 200 times (the word after --), so each Host writes a good deal.
	script := "#!/bin/sh\nwhile [ \"$1\" != -- ]; do shift; done\ni=0\nwhile [ $i -lt 200 ]; do echo \"from $2\"; i=$((i + 1)); done\n"
	if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
}

// Hosts that print different things are different Results, whatever they are
// called: two Hosts with one name are two groups in the Joined output, each with
// what its own Host printed. Run with -race: the Hosts' output is captured by
// two goroutines, and sharing a capture between them is a data race.
func TestExecJoinKeepsTwoHostsWithOneNameApart(t *testing.T) {
	sameNameEnv(t)
	code, out, errs := connectWith("exec", "web-01", "-j", "--", "uname")
	if code != 0 || errs != "hh: 2 Hosts, 2 succeeded\n" {
		t.Errorf("%d, stderr %q", code, errs)
	}
	want := "2 Hosts, 2 distinct Results\n" +
		"\n" +
		"  1  █████       exit 0  from 192.0.2.11 (+199 lines)\n" +
		"  1  █████       exit 0  from 192.0.2.12 (+199 lines)\n" +
		"\n" +
		"web-01#1 (1 of 2), exit 0\n" +
		strings.Repeat("  from 192.0.2.11\n", 200) +
		"\n" +
		"web-01#2 (1 of 2), exit 0\n" +
		strings.Repeat("  from 192.0.2.12\n", 200)
	if out != want {
		t.Errorf("stdout:\n%.400s\nwant:\n%.400s", out, want)
	}
}

// Group mode puts a heading where output switches Host, and two Hosts can have
// one name, so it is the Host that counts, not its label: each block holds the
// lines of one Host only, and there is more than one block.
func TestExecGroupKeepsTwoHostsWithOneNameApart(t *testing.T) {
	sameNameEnv(t)
	code, out, errs := connectWith("exec", "web-01", "-g", "--", "uname")
	if code != 0 {
		t.Fatalf("%d %q", code, errs)
	}
	headings, target := 0, ""
	for _, line := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		switch {
		case strings.HasPrefix(line, "==> web-01#") && strings.HasSuffix(line, " <=="):
			headings++
			target = ""
		case target == "":
			target = line
		case line != target:
			t.Fatalf("a block holds the lines of two Hosts: %q and %q", target, line)
		}
	}
	if headings < 2 {
		t.Errorf("%d heading(s), want one at least for each of the two Hosts", headings)
	}
}

// In line mode the label in front of a line says which of the two Hosts wrote it.
func TestExecLineModeTellsTwoHostsWithOneNameApart(t *testing.T) {
	sameNameEnv(t)
	code, out, errs := connectWith("exec", "web-01", "--", "uname")
	if code != 0 {
		t.Fatalf("%d %q", code, errs)
	}
	for _, want := range []string{"[web-01#1] from 192.0.2.1", "[web-01#2] from 192.0.2.1"} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout lacks %q: %.300s", want, out)
		}
	}
}
