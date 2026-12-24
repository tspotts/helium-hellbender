package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/buildinfo"
	"github.com/tspotts/helium-hellbender/internal/config"
	"github.com/tspotts/helium-hellbender/internal/picker"
)

// pickerEnv sets up a config with an inventory Source, syncs it, and forces
// the TTY check so Connect opens the (stubbed) picker.
func pickerEnv(t *testing.T, stub func(picker.Model) (picker.Action, error)) {
	t.Helper()
	pickerEnvInv(t, "web1.example.com ansible_host=10.0.0.5\napp2.example.com ansible_host=10.0.0.6\ndb1.example.com\n", stub)
}

// pickerEnvInv is pickerEnv over an inventory file with the given contents.
func pickerEnvInv(t *testing.T, contents string, stub func(picker.Model) (picker.Action, error)) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "cache"))
	inv := filepath.Join(root, "inv.ini")
	os.WriteFile(inv, []byte(contents), 0o600)
	cfg := filepath.Join(root, "config.toml")
	os.WriteFile(cfg, []byte("[[source]]\nname = \"inv\"\ntype = \"inventory\"\npaths = [\""+inv+"\"]\n"+invT()), 0o600)
	t.Setenv("HH_CONFIG", cfg)
	var out, errb bytes.Buffer
	if code := Run([]string{"sync"}, &out, &errb, buildinfo.Collect("test", "", "", nil)); code != 0 {
		t.Fatalf("sync: %d %s", code, errb.String())
	}
	oldTTY, oldPick := isTTY, runPicker
	isTTY, runPicker = func() bool { return true }, stub
	t.Cleanup(func() { isTTY, runPicker = oldTTY, oldPick })
}

func connectWith(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := Run(args, &out, &errb, buildinfo.Collect("test", "", "", nil))
	return code, out.String(), errb.String()
}

func TestBareHhOpensPickerOverAllHosts(t *testing.T) {
	var got picker.Model
	pickerEnv(t, func(m picker.Model) (picker.Action, error) {
		got = m
		return picker.Action{Kind: picker.ActionChoose, Host: m.Matches[0]}, nil
	})
	code, out, errs := connectWith("--dry-run")
	if code != 0 {
		t.Fatalf("%d %s", code, errs)
	}
	if len(got.Matches) != 3 {
		t.Errorf("picker should open over all Hosts, got %d", len(got.Matches))
	}
	if !strings.HasPrefix(out, "ssh ") {
		t.Errorf("out %q", out)
	}
}

func TestSeveralMatchesOpenPickerWithSameResultsAsSearch(t *testing.T) {
	var got picker.Model
	pickerEnv(t, func(m picker.Model) (picker.Action, error) {
		got = m
		return picker.Action{Kind: picker.ActionCancel}, nil
	})
	code, _, _ := connectWith("example")
	if code == 0 {
		t.Errorf("cancel should not connect")
	}
	if got.Query != "example" || len(got.Matches) != 3 {
		t.Fatalf("query %q matches %d", got.Query, len(got.Matches))
	}
	_, searchOut, _ := connectWith("search", "example")
	for _, h := range got.Matches {
		if !strings.Contains(searchOut, h.Name) {
			t.Errorf("search output lacks %s", h.Name)
		}
	}
}

func TestPickerChoiceConnectsByFQDN(t *testing.T) {
	pickerEnv(t, func(m picker.Model) (picker.Action, error) {
		for _, h := range m.Matches {
			if h.Name == "web1.example.com" {
				return picker.Action{Kind: picker.ActionChoose, Host: h}, nil
			}
		}
		return picker.Action{Kind: picker.ActionCancel}, nil
	})
	code, out, errs := connectWith("--dry-run", "example")
	if code != 0 || out != "ssh web1.example.com\n" {
		t.Fatalf("%d %q %s", code, out, errs)
	}
	// an explicit --addr still wins over the FQDN default
	code, out, errs = connectWith("--dry-run", "example", "--addr", "internal")
	if code != 0 || out != "ssh 10.0.0.5\n" {
		t.Fatalf("%d %q %s", code, out, errs)
	}
}

func TestPickerCancelExitsNonZero(t *testing.T) {
	pickerEnv(t, func(m picker.Model) (picker.Action, error) {
		return picker.Action{Kind: picker.ActionCancel}, nil
	})
	code, out, errs := connectWith("--dry-run")
	if code != ExitError || out != "" || !strings.Contains(errs, "no host chosen") {
		t.Errorf("%d %q %q", code, out, errs)
	}
}

func TestStaleFooterHook(t *testing.T) {
	var got picker.Model
	pickerEnv(t, func(m picker.Model) (picker.Action, error) {
		got = m
		return picker.Action{Kind: picker.ActionCancel}, nil
	})
	old := staleFooter
	staleFooter = func(*app, loadResult) string { return "stale!" }
	defer func() { staleFooter = old }()
	connectWith("--dry-run")
	if got.Footer != "stale!" {
		t.Errorf("footer %q", got.Footer)
	}
}

// fakeProbe replaces the ssh config probe and records which names were probed.
// An Exec probes several Hosts at once, so it locks; read what it returns only
// after the command has returned.
func fakeProbe(t *testing.T, matchName string) *[]string {
	t.Helper()
	var mu sync.Mutex
	var probed []string
	old, oldUntil := probeSSH, probeSSHUntil
	probeSSH = func(argv []string) ([]byte, error) {
		// UNVERIFIED: guessed shape (a short `ssh -G` output)
		// argv is ssh -G ... <name>; the name is the last non-passthrough arg.
		name := argv[len(argv)-1]
		mu.Lock()
		probed = append(probed, name)
		mu.Unlock()
		if name == matchName {
			return []byte("hostname " + name + "\nuser alice\nport 2222\n"), nil
		}
		return []byte("hostname " + name + "\n"), nil
	}
	// An Exec probes through probeSSHUntil: both hooks answer, and both are put
	// back, so that no test runs the ssh that is installed.
	fake := probeSSH
	probeSSHUntil = func(_ <-chan struct{}, argv []string) ([]byte, error) { return fake(argv) }
	t.Cleanup(func() { probeSSH, probeSSHUntil = old, oldUntil })
	return &probed
}

func TestPickerDefaultChoiceBehavesAsNoOverride(t *testing.T) {
	pickerEnv(t, func(m picker.Model) (picker.Action, error) {
		return picker.Action{Kind: picker.ActionChoose, Host: m.Matches[0]}, nil
	})
	probed := fakeProbe(t, "")
	_, _, _ = connectWith("--dry-run", "web")
	if len(*probed) == 0 {
		t.Error("default choice must probe like no override")
	}
}

// Spec #13: only connecting by name probes ssh config. No --addr and
// --addr name probe; a kind (internal|external|ansible_host) or a literal
// address (IP or hostname) skips the probe. The picker has no address choice,
// so it probes like no --addr.
func TestConnectProbesOnlyWhenConnectingByName(t *testing.T) {
	cases := []struct {
		name      string
		pick      bool     // reach Connect through the picker
		args      []string // typed forms, after the query
		wantProbe bool
		wantOut   string
	}{
		{name: "picker", pick: true, wantProbe: true, wantOut: "ssh web1.example.com\n"},
		{name: "typed no addr", wantProbe: true, wantOut: "ssh web1.example.com\n"},
		{name: "typed name", args: []string{"--addr", "name"}, wantProbe: true, wantOut: "ssh web1.example.com\n"},
		{name: "typed kind", args: []string{"--addr", "internal"}, wantProbe: false, wantOut: "ssh 10.0.0.5\n"},
		{name: "typed IP", args: []string{"--addr", "192.0.2.7"}, wantProbe: false, wantOut: "ssh 192.0.2.7\n"},
		{name: "typed hostname", args: []string{"--addr", "bastion.example.org"}, wantProbe: false, wantOut: "ssh bastion.example.org\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pickerEnv(t, func(m picker.Model) (picker.Action, error) {
				if !tc.pick {
					t.Error("picker must not open for a single match")
					return picker.Action{Kind: picker.ActionCancel}, nil
				}
				for _, h := range m.Matches {
					if h.Name == "web1.example.com" {
						return picker.Action{Kind: picker.ActionChoose, Host: h}, nil
					}
				}
				return picker.Action{Kind: picker.ActionCancel}, nil
			})
			probed := fakeProbe(t, "")
			query := "web1"
			if tc.pick {
				query = "example"
			}
			args := append([]string{"--dry-run", query}, tc.args...)
			code, out, errs := connectWith(args...)
			if code != 0 || out != tc.wantOut {
				t.Fatalf("%d %q (want %q) %s", code, out, tc.wantOut, errs)
			}
			if got := len(*probed) > 0; got != tc.wantProbe {
				t.Errorf("probe ran = %v, want %v (probed %v)", got, tc.wantProbe, *probed)
			}
		})
	}
}

// The Picker offers Tab completion when picker_autocomplete is on (the default)
// and not when it is off.
func TestPickerCompletesOnTabUnlessPickerAutocompleteIsOff(t *testing.T) {
	for _, c := range []struct {
		name, setting string
		want          bool
	}{{"default", "", true}, {"on", "[settings]\npicker_autocomplete = true\n", true}, {"off", "[settings]\npicker_autocomplete = false\n", false}} {
		t.Run(c.name, func(t *testing.T) {
			var got picker.Model
			pickerEnv(t, func(m picker.Model) (picker.Action, error) {
				got = m
				return picker.Action{Kind: picker.ActionCancel}, nil
			})
			if c.setting != "" {
				f, err := os.OpenFile(os.Getenv("HH_CONFIG"), os.O_APPEND|os.O_WRONLY, 0o600)
				if err != nil {
					t.Fatal(err)
				}
				f.WriteString("\n" + c.setting)
				f.Close()
			}
			connectWith() // bare hh: the Picker opens on an empty Query
			hint := strings.Contains(got.View(80, 24), "tab: complete")
			opened, _ := got.Update(picker.Key{Kind: picker.KeyTab})
			boxed := strings.Contains(opened.View(80, 24), "type to narrow")
			if hint != c.want || boxed != c.want {
				t.Errorf("hint shown %v, Tab opens the box %v; want both %v", hint, boxed, c.want)
			}
		})
	}
}

// Choices count the Hosts the rest of the Query keeps, and picker_empty_choices
// decides how Choices no kept Host has are shown.
func TestPickerChoicesCountHostsTheRestOfTheQueryKeepsAndHonourPickerEmptyChoices(t *testing.T) {
	const inv = "a1 ansible_host=10.0.0.1 env=prod region=east\na2 ansible_host=10.0.0.2 env=prod region=east\n" +
		"b1 ansible_host=10.0.0.3 env=prod region=west\nc1 ansible_host=10.0.0.4 env=dev region=north\n"
	for _, c := range []struct {
		setting string
		want    []string
	}{
		{"", []string{"region:east", "region:west", "region:north"}},
		{"dim", []string{"region:east", "region:west", "region:north"}},
		{"hide", []string{"region:east", "region:west"}},
		{"keep", []string{"region:east", "region:west", "region:north"}},
	} {
		t.Run("setting="+c.setting, func(t *testing.T) {
			var got picker.Model
			pickerEnvInv(t, inv, func(m picker.Model) (picker.Action, error) {
				got = m
				return picker.Action{Kind: picker.ActionCancel}, nil
			})
			if c.setting != "" {
				f, err := os.OpenFile(os.Getenv("HH_CONFIG"), os.O_APPEND|os.O_WRONLY, 0o600)
				if err != nil {
					t.Fatal(err)
				}
				f.WriteString("\n[settings]\npicker_empty_choices = \"" + c.setting + "\"\n")
				f.Close()
			}
			connectWith("env:prod", "region:")
			m := got
			m, _ = m.Update(picker.Key{Kind: picker.KeyTab})
			view := m.View(80, 24)
			last := -1
			for _, w := range c.want {
				i := strings.Index(view, strings.TrimPrefix(w, "region:"))
				if i < last || i < 0 {
					t.Fatalf("want %v in order, view:\n%s", c.want, view)
				}
				last = i
			}
			if !strings.Contains(view, "2 hosts") {
				t.Errorf("first Choice is not counted 2 hosts:\n%s", view)
			}
			if c.setting == "hide" && strings.Contains(view, "north") {
				t.Errorf("empty Choice shown under hide:\n%s", view)
			}
			if c.setting != "hide" {
				m, _ = m.Update(picker.Key{Kind: picker.KeyShiftTab}) // wraps to the empty Choice
				if v := m.View(80, 24); !strings.Contains(v, "0 hosts") {
					t.Errorf("empty Choice is not counted 0 hosts:\n%s", v)
				}
			}
			faint := strings.Contains(view, "\x1b[2mnorth")
			if wantFaint := c.setting == "" || c.setting == "dim"; faint != wantFaint {
				t.Errorf("empty Choice faint = %v, want %v:\n%q", faint, wantFaint, view)
			}
		})
	}
}

// invT is the Example config's inventory Templates, which every inventory
// Source in these tests needs.
func invT() string { return config.ExampleTemplates("inventory") }

// ADR 0007: ansible_host is no longer an address kind, so --addr ansible_host
// is a usage error rather than a literal target.
func TestConnectRejectsAddrAnsibleHost(t *testing.T) {
	pickerEnv(t, func(picker.Model) (picker.Action, error) {
		t.Error("picker must not open")
		return picker.Action{Kind: picker.ActionCancel}, nil
	})
	code, out, errs := connectWith("--dry-run", "web1", "--addr", "ansible_host")
	if code != 2 || out != "" || !strings.Contains(errs, `--addr: unknown address kind "ansible_host" (want internal, external or name)`) {
		t.Errorf("%d %q %q", code, out, errs)
	}
}
