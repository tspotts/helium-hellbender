package config

import (
	"reflect"
	"strings"
	"testing"
)

const chefHead = "[[source]]\nname = \"c\"\ntype = \"chef\"\nprofile = \"prod\"\n"

// chefOK is Templates that load, to put a `fields` table after.
const chefOK = "host_name = '{{ .name }}'\nkeys = []\n"

func TestTheExampleChefEntriesLoadWithFields(t *testing.T) {
	cfg, err := load(t, chefHead+ExampleTemplates("chef"))
	if err != nil {
		t.Fatal(err)
	}
	s := cfg.Sources[0]
	if strings.TrimSpace(s.HostName) == "" || s.Keys == nil || len(s.Rows) == 0 || s.Fields == nil || len(s.Fields.Paths()) == 0 {
		t.Errorf("source = %+v, want host_name, keys, rows and fields from the Example", s)
	}
}

// A path is a string split on ".", or an array of strings used as written.
func TestChefFieldPathsAreStringsOrArrays(t *testing.T) {
	cfg, err := load(t, chefHead+chefOK+`
[source.fields]
name = "name"
zone = "gce.instance.zone"
sa = ["gce", "instance", "serviceAccounts", "builder@example-project.iam.gserviceaccount.com"]
dotted = ["gce.instance.zone"]
`)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{
		"name":   {"name"},
		"zone":   {"gce", "instance", "zone"},
		"sa":     {"gce", "instance", "serviceAccounts", "builder@example-project.iam.gserviceaccount.com"},
		"dotted": {"gce.instance.zone"},
	}
	if got := cfg.Sources[0].Fields.Paths(); !reflect.DeepEqual(got, want) {
		t.Errorf("paths = %v, want %v", got, want)
	}
}

func TestChefFieldsErrorsFailAtLoad(t *testing.T) {
	cases := []struct{ name, body, want string }{
		{"no fields", chefOK, "fields"},
		{"empty fields", chefOK + "[source.fields]\n", "fields"},
		{"empty string path", chefOK + "[source.fields]\nx = \"\"\n", "empty path"},
		{"empty array path", chefOK + "[source.fields]\nx = []\n", "empty path"},
		{"empty element in a string path", chefOK + "[source.fields]\nx = \"a..b\"\n", "empty"},
		{"empty array element", chefOK + "[source.fields]\nx = [\"a\", \"\"]\n", "empty"},
		{"non-string element", chefOK + "[source.fields]\nx = [\"a\", 1]\n", "string"},
		{"nested array", chefOK + "[source.fields]\nx = [[\"a\"]]\n", "string"},
		{"path not a string or array", chefOK + "[source.fields]\nx = 3\n", "string"},
		{"result name with a dot", chefOK + "[source.fields]\n\"a.b\" = \"name\"\n", "a.b"},
		{"result name with a dash", chefOK + "[source.fields]\n\"a-b\" = \"name\"\n", "a-b"},
		{"result name empty", chefOK + "[source.fields]\n\"\" = \"name\"\n", "result name"},
		{"no host_name", "keys = []\n[source.fields]\nx = \"name\"\n", "host_name"},
		{"fields as a list", chefOK + "fields = [\"name\"]\n", "fields"},
	}
	for _, c := range cases {
		_, err := load(t, chefHead+c.body)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want it to mention %q", c.name, err, c.want)
		}
	}
}

func TestFieldsAreNotValidOnInventory(t *testing.T) {
	_, err := load(t, invHead+chefOK+"[source.fields]\nx = \"name\"\n")
	if err == nil || !strings.Contains(err.Error(), "not valid for type") {
		t.Errorf("err = %v", err)
	}
}
