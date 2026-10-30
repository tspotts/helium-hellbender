package config

import (
	"strings"
	"testing"
)

const invHead = "[[source]]\nname = \"a\"\ntype = \"inventory\"\npaths = [\"x\"]\n"

func TestTheExampleInventoryEntryLoadsAndHasEveryTemplate(t *testing.T) {
	cfg, err := load(t, invHead+ExampleTemplates("inventory"))
	if err != nil {
		t.Fatal(err)
	}
	s := cfg.Sources[0]
	if strings.TrimSpace(s.HostName) == "" || s.Keys == nil || s.Tile == nil {
		t.Errorf("source = %+v, want host_name, keys and tile from the Example", s)
	}
}

func TestEmptyKeysAndAnEmptyTileAreAllowed(t *testing.T) {
	if _, err := load(t, invHead+"host_name = '{{ .name }}'\nkeys = []\ntile = ''\n"); err != nil {
		t.Fatal(err)
	}
}

func TestStructuralTemplateErrorsFailAtLoad(t *testing.T) {
	ok := "host_name = '{{ .name }}'\nkeys = []\ntile = ''\n"
	cases := []struct{ name, body, want string }{
		{"no host_name", "keys = []\ntile = ''\n", "host_name"},
		{"blank host_name", "host_name = '  '\nkeys = []\ntile = ''\n", "host_name"},
		{"no keys", "host_name = '{{ .name }}'\ntile = ''\n", "keys"},
		{"no tile", "host_name = '{{ .name }}'\nkeys = []\n", "tile"},
		{"tile syntax", "host_name = 'x'\nkeys = []\ntile = 'l={{ end }}'\n", "tile"},
		{"tile not a string", "host_name = 'x'\nkeys = []\ntile = 3\n", "tile"},
		{"bad syntax", "host_name = '{{ .name '\nkeys = []\ntile = ''\n", "host_name"},
		{"unknown function", "host_name = '{{ nosuch .name }}'\nkeys = []\ntile = ''\n", "nosuch"},
		{"bad key syntax", "host_name = 'x'\nkeys = ['{{ if }}']\ntile = ''\n", "keys[0]"},
		{"source.row is gone", ok + "[[source.row]]\nlabel = \"l\"\nvalue = \"v\"\n", "row"},
		{"duplicate host_name", ok + "host_name = 'y'\n", "host_name"},
	}
	for _, c := range cases {
		_, err := load(t, invHead+c.body)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want it to mention %q", c.name, err, c.want)
		}
	}
}

func TestAMissingTemplateErrorPointsAtExampleConfig(t *testing.T) {
	_, err := load(t, invHead)
	if err == nil || !strings.Contains(err.Error(), "hh example-config") {
		t.Errorf("err = %v, want it to point at hh example-config", err)
	}
}

func TestTileIsReadAndMayBeEmpty(t *testing.T) {
	cfg, err := load(t, invHead+"host_name = 'x'\nkeys = []\ntile = '''\nl=v\n[g]\nm=w\n'''\n")
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Sources[0].Tile; got == nil || *got != "l=v\n[g]\nm=w\n" {
		t.Errorf("tile = %v", got)
	}
	cfg, err = load(t, invHead+"host_name = 'x'\nkeys = []\ntile = \"\"\n")
	if err != nil {
		t.Fatalf("an empty tile is allowed: %v", err)
	}
	if got := cfg.Sources[0].Tile; got == nil || *got != "" {
		t.Errorf("tile = %v, want the empty string", got)
	}
}

const gcpHead = "[[source]]\nname = \"g\"\ntype = \"gcp\"\nprojects = [\"p\"]\n"

func TestTheExampleGCPEntryLoadsWithItsFields(t *testing.T) {
	cfg, err := load(t, gcpHead+ExampleTemplates("gcp"))
	if err != nil {
		t.Fatal(err)
	}
	s := cfg.Sources[0]
	if strings.TrimSpace(s.HostName) == "" || s.Keys == nil || s.Tile == nil {
		t.Errorf("source = %+v, want host_name, keys and tile from the Example", s)
	}
	if len(s.GCPFields()) == 0 {
		t.Errorf("the Example gcp entry lists no fields")
	}
}

func TestGCPNeedsTemplatesAndPointsAtExampleConfig(t *testing.T) {
	_, err := load(t, gcpHead)
	if err == nil || !strings.Contains(err.Error(), "host_name") || !strings.Contains(err.Error(), "hh example-config") {
		t.Errorf("err = %v, want host_name missing, pointing at hh example-config", err)
	}
}

func TestGCPFieldsAreOptionalButMustBeAListOfNonEmptyStrings(t *testing.T) {
	ok := "host_name = '{{ .name }}'\nkeys = []\ntile = ''\n"
	if cfg, err := load(t, gcpHead+ok); err != nil || len(cfg.Sources[0].GCPFields()) != 0 {
		t.Errorf("no fields: err = %v", err)
	}
	if cfg, err := load(t, gcpHead+ok+"fields = [\"name\", \"zone\"]\n"); err != nil || len(cfg.Sources[0].GCPFields()) != 2 {
		t.Errorf("two fields: err = %v", err)
	}
	for name, body := range map[string]string{
		"a map":       "fields = { a = \"b\" }\n",
		"a string":    "fields = \"name\"\n",
		"empty entry": "fields = [\"name\", \"\"]\n",
		"non-string":  "fields = [\"name\", 3]\n",
		"empty list":  "fields = []\n",
		"duplicate":   "fields = [\"name\", \"name\"]\n",
	} {
		if _, err := load(t, gcpHead+ok+body); err == nil || !strings.Contains(err.Error(), "fields") {
			t.Errorf("%s: err = %v, want it to mention fields", name, err)
		}
	}
}

const relHead = "[[source]]\nname = \"r\"\ntype = \"relbase\"\nurl = \"https://relbase.example/mysqld\"\n"

func TestTheExampleRelbaseEntryLoadsAndHasEveryTemplate(t *testing.T) {
	cfg, err := load(t, relHead+ExampleTemplates("relbase"))
	if err != nil {
		t.Fatal(err)
	}
	s := cfg.Sources[0]
	if strings.TrimSpace(s.HostName) == "" || s.Keys == nil || s.Tile == nil {
		t.Errorf("source = %+v, want host_name, keys and tile from the Example", s)
	}
}

func TestARelbaseSourceWithoutTemplatesPointsAtExampleConfig(t *testing.T) {
	_, err := load(t, relHead)
	if err == nil || !strings.Contains(err.Error(), "hh example-config") {
		t.Errorf("err = %v, want it to point at hh example-config", err)
	}
}
