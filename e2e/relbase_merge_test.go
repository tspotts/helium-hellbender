package e2e

import (
	"os"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/config"
)

// The B side of the dev etsy_certs database, as GCP's internal DNS and
// Relbase's host column both name it, and its A side, which only Relbase
// reports in these tests.
const (
	certsA   = "devdbcerts001a.us-central1-a.c.etsy-mysql-dev.internal"
	certsB   = "devdbcerts001b.us-central1-c.c.etsy-mysql-dev.internal"
	certsBIP = "10.248.0.5"
)

// chefCertsB is chefFixture's dbfailover001a node shape with the certs B
// host's name and IP in it.
// UNVERIFIED: guessed shape (a hand-written variant of a recording).
func chefCertsB() map[string]any {
	return map[string]any{"name": certsB, "fqdn": nil, "ipaddress": certsBIP, "platform": nil, "chef_environment": "stable", "run_list": []string{"recipe[base_init::default]", "recipe[hostgroup_devdbcerts::default]"}, "tags": []string{}, "policy_name": "devdbcerts", "policy_group": "stable"}
}

// gcpCertsB points the env at a fake GCP whose etsy-mysql-dev project runs the
// certs B instance (so GCP names it certsB) and returns its [[source]] block.
func (e *env) gcpCertsB() string {
	e.t.Helper()
	f := newFakeGCP(e.t)
	e.gcpEnv(f)
	f.set("etsy-mysql-dev", 200, gcpItems("", map[string][]string{
		"us-central1-c": {gcpInstanceIn("etsy-mysql-dev", "devdbcerts001b", "us-central1-c", certsBIP, "dev")},
	}))
	return "[[source]]\nname = \"gcp\"\ntype = \"gcp\"\nprojects = [\"etsy-mysql-dev\"]\n" + gcpT()
}

// relbaseSource is a relbase [[source]] block at url: extra config lines, then
// the Example's Relbase Templates, which must come last (they end in rows).
func relbaseSource(url string, extra ...string) string {
	return "[[source]]\nname = \"relbase\"\ntype = \"relbase\"\nurl = \"" + url + "\"\n" +
		strings.Join(extra, "") + config.ExampleTemplates("relbase")
}

func inventorySource(path string) string {
	return "[[source]]\nname = \"inv\"\ntype = \"inventory\"\npaths = [\"" + path + "\"]\n" + invT()
}

// tiles is the Host's Source tiles as "type/source", in order.
func (h jsonHost) tiles() string {
	var out []string
	for _, s := range h.Sources {
		out = append(out, s.SourceType+"/"+s.Source)
	}
	return strings.Join(out, " ")
}

// GCP names a database Host by its internal DNS FQDN; Relbase registers it
// under the same name and knows no IP. They are one Host, named by that FQDN,
// and a Chef Observation of that name joins it.
func TestGCPRelbaseAndChefObservationsOfOneFQDNAreOneHost(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	gcp := e.gcpCertsB()
	f := newFakeRelbase(t, relbaseFixture)
	e.fakeChef(chefCertsB())
	e.writeConfig(gcp + e.chefSource("") + relbaseSource(f.url("/mysqld")))
	r := e.runC("sync")
	if r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}
	contains(t, r.stdout, "gcp: ok (1 scopes, 1 hosts)")
	contains(t, r.stdout, "chef: ok (1 scopes, 1 hosts)")
	contains(t, r.stdout, "relbase: ok (1 scopes, 5 hosts)")

	// The FQDN: its short name is one edit from the A side's, so as a Free
	// term it would match both.
	hs := e.searchJSON(certsB)
	if len(hs) != 1 {
		t.Fatalf("want one Host for %s, got %+v", certsB, hs)
	}
	h := hs[0]
	if h.Name != certsB || strings.Join(h.Aliases, ",") != "devdbcerts001b" {
		t.Errorf("name/aliases = %q %v", h.Name, h.Aliases)
	}
	if got := h.tiles(); got != "chef/chef gcp/gcp relbase/relbase" {
		t.Errorf("tiles = %q", got)
	}
	for _, s := range h.Sources {
		if s.Name != certsB {
			t.Errorf("%s observed the Host as %q", s.Source, s.Name)
		}
	}
	// GCP's IP and the registered name are both addresses of the one Host.
	if h.Unaddressed || len(h.Addresses) != 2 || h.Addresses[0].Kind != "internal" || h.Addresses[0].Value != certsBIP ||
		h.Addresses[1].Kind != "name" || h.Addresses[1].Value != certsB {
		t.Errorf("addresses = %+v, unaddressed = %v", h.Addresses, h.Unaddressed)
	}
	// The table shows one row for it.
	rows := 0
	for _, l := range strings.Split(e.runC("search", certsB).stdout, "\n") {
		if strings.HasPrefix(l, certsB) {
			rows++
		}
	}
	if rows != 1 {
		t.Errorf("table rows for %s = %d, want 1", certsB, rows)
	}
}

// Source tiles sort inventory, chef, gcp, relbase, however the Sources are
// configured.
func TestSourceTilesSortInventoryChefGCPRelbase(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	gcp := e.gcpCertsB()
	f := newFakeRelbase(t, relbaseFixture)
	e.fakeChef(chefCertsB())
	inv := e.writeFile("inv.ini", certsB+" ansible_host="+certsBIP+"\n")
	// Configured in the reverse of tile order, so the order can only come from
	// the Source types.
	e.writeConfig(relbaseSource(f.url("/mysqld")) + gcp + e.chefSource("") + inventorySource(inv))
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}

	hs := e.searchJSON(certsB)
	if len(hs) != 1 {
		t.Fatalf("want one Host for %s, got %+v", certsB, hs)
	}
	if got := hs[0].tiles(); got != "inventory/inv chef/chef gcp/gcp relbase/relbase" {
		t.Errorf("tiles = %q", got)
	}
}

// The A and B sides of a database have different FQDNs, so nothing links them.
// The A side, which only Relbase reports here, is addressed by its registered
// name, and Connect sends that name to ssh.
func TestRelbaseABSidesAreTwoHostsAndARelbaseOnlyHostConnectsByFQDN(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	gcp := e.gcpCertsB()
	f := newFakeRelbase(t, relbaseFixture)
	e.writeConfig(gcp + relbaseSource(f.url("/mysqld")))
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}

	// The database's Relbase Attribute finds both sides, the merged one too.
	hs := e.searchJSON("db_class:etsy_certs")
	if len(hs) != 2 || hs[0].Name != certsA || hs[1].Name != certsB {
		t.Fatalf("want the A and B sides as two Hosts, got %+v", hs)
	}
	a, b := hs[0], hs[1]
	if a.Unaddressed || len(a.Addresses) != 1 || a.Addresses[0].Kind != "name" || a.Addresses[0].Value != certsA {
		t.Errorf("A side: addresses = %+v, unaddressed = %v", a.Addresses, a.Unaddressed)
	}
	if a.tiles() != "relbase/relbase" || b.tiles() != "gcp/gcp relbase/relbase" {
		t.Errorf("tiles: A = %q, B = %q", a.tiles(), b.tiles())
	}

	bin, argv := e.fakeSSH()
	r := e.runSSH(bin, nil, "--dry-run", certsA)
	if r.code != 0 || r.stdout != "ssh "+certsA+"\n" {
		t.Errorf("dry run: %+v", r)
	}
	if r := e.runSSH(bin, nil, "connect", certsA); r.code != 0 {
		t.Fatalf("connect: %+v", r)
	}
	got, err := os.ReadFile(argv)
	if err != nil {
		t.Fatal(err)
	}
	if want := certsA; strings.TrimSpace(string(got)) != want {
		t.Errorf("ssh argv = %q, want %q", got, want)
	}
}
