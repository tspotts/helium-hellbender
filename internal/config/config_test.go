package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func load(t *testing.T, body string) (*Config, error) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return Load(p)
}

func TestSourceKeysMustBelongToSourceType(t *testing.T) {
	cases := map[string]string{
		"projects on inventory": "[[source]]\nname=\"a\"\ntype=\"inventory\"\npaths=[\"x\"]\nprojects=[\"p\"]\n",
		"paths on gcp":          "[[source]]\nname=\"a\"\ntype=\"gcp\"\nprojects=[\"p\"]\npaths=[\"x\"]\n",
		"query on inventory":    "[[source]]\nname=\"a\"\ntype=\"inventory\"\npaths=[\"x\"]\nquery=\"q\"\n",
		"workers on chef":       "[[source]]\nname=\"a\"\ntype=\"chef\"\nworkers=3\n",
	}
	for name, body := range cases {
		_, err := load(t, body)
		if err == nil || !strings.Contains(err.Error(), "not valid for type") {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestValidSourcesOfEachTypeLoad(t *testing.T) {
	_, err := load(t, "[[source]]\nname=\"i\"\ntype=\"inventory\"\npaths=[\"x\"]\nenvironment_var=\"e\"\n"+
		"[[source]]\nname=\"g\"\ntype=\"gcp\"\nprojects=[\"p\"]\nworkers=2\n"+
		"[[source]]\nname=\"c\"\ntype=\"chef\"\nknife=\"k\"\nquery=\"q\"\n")
	if err != nil {
		t.Fatal(err)
	}
}

func TestAddressPreferenceValuesAreValidated(t *testing.T) {
	if _, err := load(t, "[settings]\naddress_preference=[\"internal\",\"name\"]\n"); err != nil {
		t.Fatal(err)
	}
	_, err := load(t, "[settings]\naddress_preference=[\"internal\",\"public\"]\n")
	if err == nil || !strings.Contains(err.Error(), `"public"`) {
		t.Errorf("err = %v", err)
	}
}
