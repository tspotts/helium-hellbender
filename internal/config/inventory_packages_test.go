package config

import (
	"strings"
	"testing"
)

// inventory_packages (#413, ADR 0016) turns on the GCP Software inventory.
func TestInventoryPackagesIsOptionalAndMustBeAListOfGoodGlobs(t *testing.T) {
	ok := "host_name = '{{ .name }}'\nkeys = []\ntile = ''\n"
	cfg, err := load(t, gcpHead+ok)
	if err != nil || cfg.Sources[0].InventoryPackages != nil {
		t.Fatalf("unset: err = %v, packages = %v", err, cfg.Sources[0].InventoryPackages)
	}
	cfg, err = load(t, gcpHead+"inventory_packages = [\"mysql*\", \"openssl\"]\n"+ok)
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Sources[0].InventoryPackages; len(got) != 2 || got[0] != "mysql*" || got[1] != "openssl" {
		t.Errorf("packages = %v", got)
	}

	for _, c := range []struct{ name, line, want string }{
		{"empty list", "inventory_packages = []\n", "must not be empty"},
		{"blank glob", "inventory_packages = [\"  \"]\n", "non-empty glob"},
		{"bad glob", "inventory_packages = [\"[a\"]\n", "bad glob"},
		{"not a list", "inventory_packages = \"mysql*\"\n", "inventory_packages"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := load(t, gcpHead+c.line+ok)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("err = %v, want it to say %q", err, c.want)
			}
		})
	}
}

func TestInventoryPackagesIsOnlyValidOnGCP(t *testing.T) {
	_, err := load(t, invHead+"inventory_packages = [\"mysql*\"]\n"+ExampleTemplates("inventory"))
	if err == nil || !strings.Contains(err.Error(), "inventory_packages") {
		t.Errorf("err = %v, want inventory_packages named as not valid on an inventory Source", err)
	}
}
