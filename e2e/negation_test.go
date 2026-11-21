package e2e

import "testing"

const negationInventory = "[web]\nweb1.example.com ansible_user=deploy\nweb2.example.com\n[db]\ndb1.example.com ansible_user=root\n"

func syncedNegationEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t)
	e.inventoryConfig(e.writeFile("inv/hosts.ini", negationInventory))
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}
	return e
}

// A leading ! keeps the Hosts a Term would not.
func TestSearchNegatesATerm(t *testing.T) {
	t.Parallel()
	e := syncedNegationEnv(t)
	tests := []struct {
		query         string
		want, notWant []string
	}{
		{"!ansible_user:deploy", []string{"web2", "db1"}, []string{"web1"}},
		{"!ansible_user:deploy$", []string{"web2", "db1"}, []string{"web1"}},
		{"!ansible_user:dep", []string{"web2", "db1"}, []string{"web1"}},
		{"!group:db", []string{"web1", "web2"}, []string{"db1"}},
		{"!web", []string{"db1"}, []string{"web1", "web2"}},
		{"!web !db", nil, []string{"web1", "web2", "db1"}},
	}
	for _, tt := range tests {
		r := e.runC("search", tt.query)
		wantCode := 0
		if len(tt.want) == 0 {
			wantCode = 3
		}
		if r.code != wantCode {
			t.Fatalf("%s: exit = %d, want %d: %+v", tt.query, r.code, wantCode, r)
		}
		for _, w := range tt.want {
			contains(t, r.stdout, w)
		}
		for _, w := range tt.notWant {
			notContains(t, r.stdout, w)
		}
	}
}

// A value of * is any value, and !key:* finds the Hosts that have no such row.
func TestSearchFindsMissingKeysWithAnyValue(t *testing.T) {
	t.Parallel()
	e := syncedNegationEnv(t)

	r := e.runC("search", "ansible_user:*")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	contains(t, r.stdout, "web1")
	contains(t, r.stdout, "db1")
	notContains(t, r.stdout, "web2")

	r = e.runC("search", "!ansible_user:*")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	contains(t, r.stdout, "web2")
	notContains(t, r.stdout, "web1")
	notContains(t, r.stdout, "db1")

	r = e.runC("search", "!ansible_user:*", "!group:db")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	contains(t, r.stdout, "web2")

	r = e.runC("search", "!group:*")
	if r.code != 3 {
		t.Fatalf("every Host has a group, so !group:* should match none: %+v", r)
	}
}

// A ! with no term yet constrains nothing.
func TestSearchIgnoresABareNegation(t *testing.T) {
	t.Parallel()
	e := syncedNegationEnv(t)
	for _, q := range []string{"!", "!ansible_user:"} {
		r := e.runC("search", q)
		if r.code != 0 {
			t.Fatalf("%s: %+v", q, r)
		}
		contains(t, r.stdout, "web1")
		contains(t, r.stdout, "web2")
		contains(t, r.stdout, "db1")
	}
}

// Negation does not nest: "!!x" is reported and constrains nothing.
func TestSearchReportsADoubleNegation(t *testing.T) {
	t.Parallel()
	e := syncedNegationEnv(t)
	r := e.runC("search", "!!ansible_user:deploy")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	contains(t, r.stderr, "hh: double negation \"!!ansible_user:deploy\": use a single \"!\"\n")
	notContains(t, r.stderr, "unknown filter key")
	contains(t, r.stdout, "web1")
	contains(t, r.stdout, "db1")
}

// A negated typo would otherwise keep every Host without a word.
func TestSearchWarnsOfUnknownFilterKeyInANegatedTerm(t *testing.T) {
	t.Parallel()
	e := syncedNegationEnv(t)
	r := e.runC("search", "!ansible_usr:deploy")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	contains(t, r.stderr, `hh: unknown filter key "ansible_usr" (did you mean "ansible_user"?)`)
	contains(t, r.stdout, "web1")
}
