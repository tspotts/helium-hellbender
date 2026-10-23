package chef

import (
	"net/url"
	"testing"
)

// knife sends Host with the port even on 443 (HOST: etsy-server.saas.chef.io:443),
// and the Chef SaaS front end answers its own openresty 404 without it.
func TestRequestHostCarriesTheDefaultPort(t *testing.T) {
	for _, c := range []struct{ url, want string }{
		{"https://chef.example.test/organizations/acme", "chef.example.test:443"},
		{"https://chef.example.test:8443/organizations/acme", "chef.example.test:8443"},
		{"https://127.0.0.1/organizations/acme", "127.0.0.1:443"},
		{"https://[::1]/organizations/acme", "[::1]:443"},
		{"https://[::1]:8443/organizations/acme", "[::1]:8443"},
	} {
		u, err := url.Parse(c.url)
		if err != nil {
			t.Fatal(err)
		}
		if got := requestHost(u); got != c.want {
			t.Errorf("requestHost(%s) = %q, want %q", c.url, got, c.want)
		}
	}
}
