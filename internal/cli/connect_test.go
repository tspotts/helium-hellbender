package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/picker"
)

// pickerEnv sets up a config with an inventory Source, syncs it, and forces
// the TTY check so Connect opens the (stubbed) picker.
func pickerEnv(t *testing.T, stub func(picker.Model) (picker.Action, error)) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "cache"))
	inv := filepath.Join(root, "inv.ini")
	os.WriteFile(inv, []byte("web1.example.com ansible_host=10.0.0.5\nweb2.example.com ansible_host=10.0.0.6\ndb1.example.com\n"), 0o600)
	cfg := filepath.Join(root, "config.toml")
	os.WriteFile(cfg, []byte("[[source]]\nname = \"inv\"\ntype = \"inventory\"\npaths = [\""+inv+"\"]\n"), 0o600)
	t.Setenv("SSHF_CONFIG", cfg)
	var out, errb bytes.Buffer
	if code := Run([]string{"sync"}, &out, &errb, "test"); code != 0 {
		t.Fatalf("sync: %d %s", code, errb.String())
	}
	oldTTY, oldPick := isTTY, runPicker
	isTTY, runPicker = func() bool { return true }, stub
	t.Cleanup(func() { isTTY, runPicker = oldTTY, oldPick })
}

func connectWith(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := Run(args, &out, &errb, "test")
	return code, out.String(), errb.String()
}

func TestBareSshfOpensPickerOverAllHosts(t *testing.T) {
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
	code, _, _ := connectWith("web")
	if code == 0 {
		t.Errorf("cancel should not connect")
	}
	if got.Query != "web" || len(got.Matches) != 2 {
		t.Fatalf("query %q matches %d", got.Query, len(got.Matches))
	}
	_, searchOut, _ := connectWith("search", "web")
	for _, h := range got.Matches {
		if !strings.Contains(searchOut, h.Name) {
			t.Errorf("search output lacks %s", h.Name)
		}
	}
}

func TestPickerAddressChoiceFeedsConnect(t *testing.T) {
	pickerEnv(t, func(m picker.Model) (picker.Action, error) {
		for _, h := range m.Matches {
			if h.Name == "web1.example.com" {
				// as if the user pressed tab to the name address
				return picker.Action{Kind: picker.ActionChoose, Host: h, Addr: "name"}, nil
			}
		}
		return picker.Action{Kind: picker.ActionCancel}, nil
	})
	code, out, errs := connectWith("--dry-run", "example")
	if code != 0 || out != "ssh web1.example.com\n" {
		t.Fatalf("%d %q %s", code, out, errs)
	}
	// and without an override the default preference (ansible_host) applies
	pickerEnv(t, func(m picker.Model) (picker.Action, error) {
		return picker.Action{Kind: picker.ActionChoose, Host: m.Matches[0]}, nil
	})
	_, out, _ = connectWith("--dry-run", "web")
	if out != "ssh 10.0.0.5\n" {
		t.Errorf("default address: %q", out)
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
	staleFooter = func(a *app) string { return "stale!" }
	defer func() { staleFooter = old }()
	connectWith("--dry-run")
	if got.Footer != "stale!" {
		t.Errorf("footer %q", got.Footer)
	}
}

// fakeProbe replaces the ssh config probe and records which names were probed.
func fakeProbe(t *testing.T, matchName string) *[]string {
	t.Helper()
	var probed []string
	old := probeSSH
	probeSSH = func(argv []string) ([]byte, error) {
		// argv is ssh -G ... <name>; the name is the last non-passthrough arg.
		name := argv[len(argv)-1]
		probed = append(probed, name)
		if name == matchName {
			return []byte("hostname " + name + "\nuser alice\nport 2222\n"), nil
		}
		return []byte("hostname " + name + "\n"), nil
	}
	t.Cleanup(func() { probeSSH = old })
	return &probed
}

func TestPickerNameChoiceStillProbesSSHConfig(t *testing.T) {
	pickerEnv(t, func(m picker.Model) (picker.Action, error) {
		for _, h := range m.Matches {
			if h.Name == "web1.example.com" {
				m, _ = m.Update(picker.Key{Kind: picker.KeyTab}) // internal... cycle to the name option
				for m.SelectedAddr() != "name" {
					m, _ = m.Update(picker.Key{Kind: picker.KeyTab})
				}
				_, act := m.Update(picker.Key{Kind: picker.KeyEnter})
				act.Host = h
				return act, nil
			}
		}
		return picker.Action{Kind: picker.ActionCancel}, nil
	})
	probed := fakeProbe(t, "")
	code, _, errs := connectWith("--dry-run", "example")
	if code != 0 {
		t.Fatalf("%d %s", code, errs)
	}
	if len(*probed) == 0 {
		t.Error("choosing the name option must still probe ssh config")
	}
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

func TestPickerIPChoiceSkipsProbe(t *testing.T) {
	pickerEnv(t, func(m picker.Model) (picker.Action, error) {
		return picker.Action{Kind: picker.ActionChoose, Host: m.Matches[0], Addr: "10.0.0.5"}, nil
	})
	probed := fakeProbe(t, "")
	code, out, errs := connectWith("--dry-run", "web")
	if code != 0 || out != "ssh 10.0.0.5\n" {
		t.Fatalf("%d %q %s", code, out, errs)
	}
	if len(*probed) != 0 {
		t.Errorf("a concrete IP must skip the probe, probed %v", *probed)
	}
}
