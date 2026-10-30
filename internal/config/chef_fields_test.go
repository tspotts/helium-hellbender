package config

import (
	"reflect"
	"strings"
	"testing"
)

const chefHead = "[[source]]\nname = \"c\"\ntype = \"chef\"\nprofile = \"prod\"\n"

// chefOK is Templates that load, to put a `fields` table after.
const chefOK = "host_name = '{{ .name }}'\nkeys = []\ntile = ''\n"

func TestTheExampleChefEntriesLoadWithFields(t *testing.T) {
	cfg, err := load(t, chefHead+ExampleTemplates("chef"))
	if err != nil {
		t.Fatal(err)
	}
	s := cfg.Sources[0]
	if strings.TrimSpace(s.HostName) == "" || s.Keys == nil || s.Tile == nil || len(s.ChefFields()) == 0 {
		t.Errorf("source = %+v, want host_name, keys, tile and fields from the Example", s)
	}
}

// A path is a string split on "."; its result name is the path with "." written "_".
func TestChefFieldPathsAreNamedByTheirUnderscoredPath(t *testing.T) {
	cfg, err := load(t, chefHead+chefOK+`fields = ["name", "gce.instance.zone"]`+"\n")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{
		"name":              {"name"},
		"gce_instance_zone": {"gce", "instance", "zone"},
	}
	if got := cfg.Sources[0].ChefFields(); !reflect.DeepEqual(got, want) {
		t.Errorf("paths = %v, want %v", got, want)
	}
}

func TestChefFieldsErrorsFailAtLoad(t *testing.T) {
	cases := []struct{ name, body, want string }{
		{"no fields", chefOK, "fields"},
		{"empty fields", chefOK + "fields = []\n", "fields"},
		{"empty string path", chefOK + "fields = [\"\"]\n", "empty path"},
		{"empty element in a path", chefOK + "fields = [\"a..b\"]\n", "empty"},
		{"non-string entry", chefOK + "fields = [\"a\", 1]\n", "string"},
		{"array path", chefOK + "fields = [[\"a\", \"b\"]]\n", "string"},
		{"name with a dash", chefOK + "fields = [\"a-b\"]\n", "a-b"},
		{"name starting with a digit", chefOK + "fields = [\"1a\"]\n", "1a"},
		{"two paths with one name", chefOK + "fields = [\"a.b\", \"a_b\"]\n", "both give the result name"},
		{"the same path twice", chefOK + "fields = [\"a\", \"a\"]\n", "both give the result name"},
		{"the old table", chefOK + "[source.fields]\nx = \"name\"\n", "fields"},
		{"no host_name", "keys = []\ntile = ''\nfields = [\"name\"]\n", "host_name"},
	}
	for _, c := range cases {
		_, err := load(t, chefHead+c.body)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want it to mention %q", c.name, err, c.want)
		}
	}
}

func TestFieldsAreNotValidOnInventory(t *testing.T) {
	_, err := load(t, invHead+chefOK+"fields = [\"name\"]\n")
	if err == nil || !strings.Contains(err.Error(), "not valid for type") {
		t.Errorf("err = %v", err)
	}
}
