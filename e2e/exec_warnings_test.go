package e2e

import "testing"

// A Query that does not mean what it looks like is reported by exec as it is by
// search. It matters more here: a mistyped "!" widens the Host set quietly, and
// --yes or exec_confirm = false removes the question that would show it
// (ADR 0020). The warning goes to stderr before anything runs, and the run goes
// on as it would have.
func TestExecReportsADoubleNegationAndAnUnknownFilterKeyLikeSearch(t *testing.T) {
	t.Parallel()
	e, bin, _ := execEnv(t, "")

	r := e.runSSH(bin, nil, "exec", "!!db-01", "--dry-run", "--", "uname", "-r")
	if r.code != 0 {
		t.Fatalf("got %+v", r)
	}
	contains(t, r.stderr, "hh: double negation \"!!db-01\": use a single \"!\"\n")
	// "!!x" constrains nothing, so every Host is selected.
	contains(t, r.stdout, "web-01.example.internal")
	contains(t, r.stdout, "db-01.example.internal")

	r = e.runSSH(bin, nil, "exec", "ansible_hst:192.0.2.11", "--dry-run", "--", "uname", "-r")
	if r.code != 3 {
		t.Fatalf("got %+v, want exit 3 (no match)", r)
	}
	contains(t, r.stderr, `hh: unknown filter key "ansible_hst" (did you mean "ansible_host"?)`)
	contains(t, r.stderr, "hh: no match")
}
