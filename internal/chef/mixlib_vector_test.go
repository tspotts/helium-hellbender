package chef_test

import (
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/tspotts/helium-hellbender/internal/chef"
)

// TestSignerReproducesMixlibVector signs the request in the reference
// implementation's own spec ("should generate the correct string to sign and
// signature for version 1.3 with SHA256") and expects its exact headers. RSA
// PKCS#1 v1.5 is deterministic, so any difference is a signing bug.
//
// Recorded from mixlib-authentication, spec/mixlib/authentication/
// mixlib_authentication_spec.rb: the key (a public test key), user, body, path,
// timestamp and the expected headers are all copied from it.
func TestSignerReproducesMixlibVector(t *testing.T) {
	const pemPath = "testdata/mixlib/private.pem"
	pemBytes, err := os.ReadFile(pemPath)
	if err != nil {
		t.Fatal(err)
	}
	key, err := chef.ParsePrivateKey(pemBytes)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest("POST", "https://chef.example/organizations/clownco", strings.NewReader("Spec Body"))
	if err != nil {
		t.Fatal(err)
	}
	s := chef.Signer{
		ClientName: "spec-user",
		Key:        key,
		Now:        func() time.Time { return time.Date(2009, 1, 1, 12, 0, 0, 0, time.UTC) },
	}
	if err := s.Sign(req); err != nil {
		t.Fatal(err)
	}

	want := map[string]string{
		"X-Ops-Content-Hash":       "hDlKNZhIhgso3Fs0S0pZwJ0xyBWtR1RBaeHs1DrzOho=",
		"X-Ops-Userid":             "spec-user",
		"X-Ops-Sign":               "algorithm=sha256;version=1.3;",
		"X-Ops-Timestamp":          "2009-01-01T12:00:00Z",
		"X-Ops-Authorization-1":    "FZOmXAyOBAZQV/uw188iBljBJXOm+m8xQ/8KTGLkgGwZNcRFxk1m953XjE3W",
		"X-Ops-Authorization-2":    "VGy1dFT76KeaNWmPCNtDmprfH2na5UZFtfLIKrPv7xm80V+lzEzTd9WBwsfP",
		"X-Ops-Authorization-3":    "42dZ9N+V9I5SVfcL/lWrrlpdybfceJC5jOcP5tzfJXWUITwb6Z3Erg3DU3Uh",
		"X-Ops-Authorization-4":    "H9h9E0qWlYGqmiNCVrBnpe6Si1gU/Jl+rXlRSNbLJ4GlArAPuL976iTYJTzE",
		"X-Ops-Authorization-5":    "MmbLUIm3JRYi00Yb01IUCCKdI90vUq1HHNtlTEu93YZfQaJwRxXlGkCNwIJe",
		"X-Ops-Authorization-6":    "fy49QzaCIEu1XiOx5Jn+4GmkrZch/RrK9VzQWXgs+w==",
		"X-Ops-Server-Api-Version": "1",
	}
	for name, v := range want {
		if got := req.Header.Get(name); got != v {
			t.Errorf("%s = %q, want %q", name, got, v)
		}
	}
	if got := req.Header.Get("X-Ops-Authorization-7"); got != "" {
		t.Errorf("unexpected X-Ops-Authorization-7 = %q", got)
	}
}
