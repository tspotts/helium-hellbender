package connect

import (
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
)

func gcpHost() model.Host {
	return model.Host{
		Name: "web1.c.proj.internal",
		Addresses: []model.Address{
			{Kind: model.KindExternal, Value: "34.1.1.1"},
			{Kind: model.KindInternal, Value: "10.1.1.1"},
		},
	}
}

func shortHost() model.Host {
	h := gcpHost()
	h.Name = "web1"
	return h
}

func TestFQDNBeatsEveryIPByDefault(t *testing.T) {
	h := gcpHost()
	h.Addresses = append(h.Addresses, model.Address{Kind: model.KindAnsibleHost, Value: "192.168.0.9"})
	c, err := Resolve(h, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(c.Argv(), " "); got != "ssh web1.c.proj.internal" {
		t.Errorf("got %q", got)
	}
}

func TestConfiguredPreferenceBeatsFQDN(t *testing.T) {
	c, _ := Resolve(gcpHost(), Options{Preference: []string{"internal"}})
	if c.Target != "10.1.1.1" {
		t.Errorf("target = %q", c.Target)
	}
}

func TestIPNameIsNotAnFQDN(t *testing.T) {
	for name, want := range map[string]bool{"web1.example.com": true, "web1": false, "10.0.0.5": false, "": false} {
		if IsFQDN(name) != want {
			t.Errorf("IsFQDN(%q) = %v", name, !want)
		}
	}
}

func TestDefaultPreferencePicksInternalBeforeExternalWithoutFQDN(t *testing.T) {
	c, err := Resolve(shortHost(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(c.Argv(), " "); got != "ssh 10.1.1.1" {
		t.Errorf("got %q", got)
	}
}

func TestAnsibleHostBeatsInternalWithoutFQDN(t *testing.T) {
	h := shortHost()
	h.Addresses = append(h.Addresses, model.Address{Kind: model.KindAnsibleHost, Value: "192.168.0.9"})
	c, _ := Resolve(h, Options{})
	if c.Target != "192.168.0.9" {
		t.Errorf("target = %q", c.Target)
	}
}

func TestCustomPreferenceAndNameFallback(t *testing.T) {
	c, _ := Resolve(gcpHost(), Options{Preference: []string{"external"}})
	if c.Target != "34.1.1.1" {
		t.Errorf("target = %q", c.Target)
	}
	c, _ = Resolve(model.Host{Name: "lonely"}, Options{})
	if c.Target != "lonely" {
		t.Errorf("fallback target = %q", c.Target)
	}
}

func TestAddrKindOverride(t *testing.T) {
	c, err := Resolve(gcpHost(), Options{Addr: "external"})
	if err != nil || c.Target != "34.1.1.1" {
		t.Errorf("got %+v, %v", c, err)
	}
	if _, err := Resolve(model.Host{Name: "x"}, Options{Addr: "internal"}); err == nil {
		t.Error("expected error for missing kind")
	}
}

// hostWithAnsibleVars is a Host whose inventory Observation carries ansible_user
// and ansible_port as Attributes.
func hostWithAnsibleVars() model.Host {
	h := shortHost()
	h.Sources = []model.Provenance{{
		Source: "inv", SourceType: "inventory",
		Attributes: map[string]model.Values{"ansible_user": {"deploy"}, "ansible_port": {"2222"}},
	}}
	return h
}

func TestArgvPassesNoUserOrPortFromAttributes(t *testing.T) {
	c, err := Resolve(hostWithAnsibleVars(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	argv := c.Argv()
	if want := []string{"ssh", "10.1.1.1"}; strings.Join(argv, " ") != strings.Join(want, " ") {
		t.Errorf("argv = %q, want %q", argv, want)
	}
	for _, a := range argv {
		if a == "-l" || a == "-p" {
			t.Errorf("argv has %s: %q", a, argv)
		}
	}
}

func TestQueryUserIsStillUserAtHost(t *testing.T) {
	c, err := Resolve(hostWithAnsibleVars(), Options{QueryUser: "alice"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"ssh", "alice@10.1.1.1"}; strings.Join(c.Argv(), " ") != strings.Join(want, " ") {
		t.Errorf("argv = %q, want %q", c.Argv(), want)
	}
}

func TestPassthroughFollowsTheTarget(t *testing.T) {
	c, _ := Resolve(hostWithAnsibleVars(), Options{Passthrough: []string{"-p", "22", "uptime"}})
	if want := "ssh 10.1.1.1 -p 22 uptime"; strings.Join(c.Argv(), " ") != want {
		t.Errorf("argv = %q, want %q", c.Argv(), want)
	}
}
