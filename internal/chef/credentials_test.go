package chef_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/chef"
	"github.com/tspotts/helium-hellbender/internal/chef/fakechef"
)

const srvURL = "https://chef.example.com/organizations/acme"

// home is a fake user home with a ~/.chef directory holding the test key.
type home struct {
	dir  string // fake $HOME
	chef string // $HOME/.chef
}

func newHome(t *testing.T) home {
	t.Helper()
	h := home{dir: t.TempDir()}
	h.chef = filepath.Join(h.dir, ".chef")
	if err := os.MkdirAll(h.chef, 0o700); err != nil {
		t.Fatal(err)
	}
	h.write(t, ".chef/client.pem", string(readKey(t, "test_client.pem")))
	return h
}

func (h home) write(t *testing.T, rel, content string) string {
	t.Helper()
	p := filepath.Join(h.dir, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func (h home) env() chef.Env { return chef.Env{Home: h.dir} }

func (h home) creds(t *testing.T, body string) {
	t.Helper()
	h.write(t, ".chef/credentials", body)
}

const defaultProfile = `
[default]
node_name = "alice"
client_key = "client.pem"
chef_server_url = "` + srvURL + `"
`

func mustResolve(t *testing.T, in chef.CredentialsInput, env chef.Env) chef.Credentials {
	t.Helper()
	c, err := chef.ResolveCredentials(in, env)
	if err != nil {
		t.Fatalf("ResolveCredentials: %v", err)
	}
	return c
}

func mustFail(t *testing.T, in chef.CredentialsInput, env chef.Env, want ...string) error {
	t.Helper()
	_, err := chef.ResolveCredentials(in, env)
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, w := range want {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("error %q lacks %q", err, w)
		}
	}
	return err
}

func TestExplicitModeYieldsNameKeyURL(t *testing.T) {
	h := newHome(t)
	c := mustResolve(t, chef.CredentialsInput{ClientName: "bob", ClientKey: "client.pem", ServerURL: srvURL + "/"}, h.env())
	if c.ClientName != "bob" || c.ServerURL != srvURL || c.Key == nil {
		t.Fatalf("got %+v", c)
	}
}

func TestExplicitModeNeverReadsCredentialsFile(t *testing.T) {
	h := newHome(t)
	h.creds(t, "this is [not toml")
	mustResolve(t, chef.CredentialsInput{ClientName: "bob", ClientKey: "client.pem", ServerURL: srvURL}, h.env())
}

func TestExplicitModeNeedsAllThree(t *testing.T) {
	h := newHome(t)
	h.creds(t, defaultProfile)
	mustFail(t, chef.CredentialsInput{ClientName: "bob"}, h.env(), "client_key", "chef_server_url")
	mustFail(t, chef.CredentialsInput{ClientKey: "client.pem", ServerURL: srvURL}, h.env(), "client_name")
}

func TestProfileWithExplicitKeyIsConfigError(t *testing.T) {
	h := newHome(t)
	mustFail(t, chef.CredentialsInput{Profile: "p", ClientName: "bob", ClientKey: "client.pem", ServerURL: srvURL}, h.env(), "profile")
}

func TestProfileModeReadsDefault(t *testing.T) {
	h := newHome(t)
	h.creds(t, defaultProfile)
	c := mustResolve(t, chef.CredentialsInput{}, h.env())
	if c.ClientName != "alice" || c.ServerURL != srvURL || c.Key == nil {
		t.Fatalf("got %+v", c)
	}
}

// Knife writes node_name, but the profile in the wild (and the Source key)
// is client_name; both must work, and node_name wins when both are present.
func TestProfileAcceptsClientNameAsWellAsNodeName(t *testing.T) {
	h := newHome(t)
	h.creds(t, "[default]\nclient_name = \"carol\"\nclient_key = \"client.pem\"\nchef_server_url = \""+srvURL+"\"\n")
	if c := mustResolve(t, chef.CredentialsInput{}, h.env()); c.ClientName != "carol" {
		t.Fatalf("client_name profile: got %q", c.ClientName)
	}
	h.creds(t, "[default]\nnode_name = \"alice\"\nclient_name = \"carol\"\nclient_key = \"client.pem\"\nchef_server_url = \""+srvURL+"\"\n")
	if c := mustResolve(t, chef.CredentialsInput{}, h.env()); c.ClientName != "alice" {
		t.Fatalf("both set: got %q, want node_name to win", c.ClientName)
	}
}

func TestProfileIgnoresUnknownKeys(t *testing.T) {
	h := newHome(t)
	h.creds(t, defaultProfile+"chef_server_root = \"https://x/\"\nwhatever = 3\n")
	mustResolve(t, chef.CredentialsInput{}, h.env())
}

func TestProfileSelectionOrder(t *testing.T) {
	h := newHome(t)
	prof := func(name, node string) string {
		return "[" + name + "]\nnode_name = \"" + node + "\"\nclient_key = \"client.pem\"\nchef_server_url = \"" + srvURL + "\"\n"
	}
	h.creds(t, prof("default", "from-default")+prof("ctx", "from-context")+prof("envp", "from-env")+prof("keyp", "from-key"))
	name := func(in chef.CredentialsInput, env chef.Env) string { return mustResolve(t, in, env).ClientName }

	if got := name(chef.CredentialsInput{}, h.env()); got != "from-default" {
		t.Errorf("default: %s", got)
	}
	h.write(t, ".chef/context", "ctx\n")
	if got := name(chef.CredentialsInput{}, h.env()); got != "from-context" {
		t.Errorf("context: %s", got)
	}
	env := h.env()
	env.Profile = "envp"
	if got := name(chef.CredentialsInput{}, env); got != "from-env" {
		t.Errorf("CHEF_PROFILE: %s", got)
	}
	if got := name(chef.CredentialsInput{Profile: "keyp"}, env); got != "from-key" {
		t.Errorf("profile key: %s", got)
	}
}

func TestMissingDefaultProfileIsIgnoredOthersAreErrors(t *testing.T) {
	h := newHome(t)
	h.creds(t, "[other]\nnode_name = \"x\"\n")
	// default missing: ignored, so the error is about unset keys, not a missing profile.
	err := mustFail(t, chef.CredentialsInput{}, h.env(), "client_name", "client_key", "chef_server_url", "default")
	if strings.Contains(err.Error(), "not found") {
		t.Errorf("default should be ignored: %v", err)
	}
	mustFail(t, chef.CredentialsInput{Profile: "nope"}, h.env(), "nope", "not found", filepath.Join(h.chef, "credentials"))
}

func TestMissingCredentialsFileListsWhereLooked(t *testing.T) {
	h := newHome(t)
	mustFail(t, chef.CredentialsInput{}, h.env(), "client_name", "client_key", "chef_server_url", "default", filepath.Join(h.chef, "credentials"))
	mustFail(t, chef.CredentialsInput{Profile: "p"}, h.env(), "p", filepath.Join(h.chef, "credentials"))
}

func TestProfileMissingFieldsListed(t *testing.T) {
	h := newHome(t)
	h.creds(t, "[default]\nnode_name = \"alice\"\n")
	mustFail(t, chef.CredentialsInput{}, h.env(), "client_key", "chef_server_url", "default")
}

func TestCredentialsFileLocation(t *testing.T) {
	h := newHome(t)
	other := h.write(t, "elsewhere/creds.toml", strings.Replace(defaultProfile, "alice", "from-file-env", 1))
	env := h.env()
	env.CredentialsFile = other
	env.ChefHome = filepath.Join(h.dir, "chefhome")
	// CHEF_CREDENTIALS_FILE wins over CHEF_HOME; a relative key resolves against CHEF_HOME.
	h.write(t, "chefhome/client.pem", string(readKey(t, "test_client.pem")))
	if got := mustResolve(t, chef.CredentialsInput{}, env).ClientName; got != "from-file-env" {
		t.Errorf("CHEF_CREDENTIALS_FILE: %s", got)
	}
	env.CredentialsFile = ""
	h.write(t, "chefhome/credentials", strings.Replace(defaultProfile, "alice", "from-chef-home", 1))
	if got := mustResolve(t, chef.CredentialsInput{}, env).ClientName; got != "from-chef-home" {
		t.Errorf("CHEF_HOME: %s", got)
	}
}

func TestClientKeyPathRules(t *testing.T) {
	h := newHome(t)
	abs := h.write(t, "keys/abs.pem", string(readKey(t, "test_client.pem")))
	for name, key := range map[string]string{
		"relative to ~/.chef": "client.pem",
		"absolute":            abs,
		"tilde":               "~/keys/abs.pem",
	} {
		t.Run(name, func(t *testing.T) {
			mustResolve(t, chef.CredentialsInput{ClientName: "bob", ClientKey: key, ServerURL: srvURL}, h.env())
		})
	}
	t.Run("relative in profile", func(t *testing.T) {
		h.creds(t, defaultProfile)
		mustResolve(t, chef.CredentialsInput{}, h.env())
	})
	t.Run("tilde in profile", func(t *testing.T) {
		h.creds(t, strings.Replace(defaultProfile, "client.pem", "~/keys/abs.pem", 1))
		mustResolve(t, chef.CredentialsInput{}, h.env())
	})
}

func TestKeyFormats(t *testing.T) {
	h := newHome(t)
	in := chef.CredentialsInput{ClientName: "bob", ClientKey: "k.pem", ServerURL: srvURL}
	for _, f := range []string{"test_client.pem", "test_client.pkcs8.pem"} {
		h.write(t, ".chef/k.pem", string(readKey(t, f)))
		mustResolve(t, in, h.env())
	}
	for _, f := range []string{"test_ec.pem", "test_encrypted.pem"} {
		h.write(t, ".chef/k.pem", string(readKey(t, f)))
		mustFail(t, in, h.env(), "k.pem")
	}
}

func TestKeyErrorsNameThePathOnlyNeverMaterial(t *testing.T) {
	h := newHome(t)
	in := chef.CredentialsInput{ClientName: "bob", ClientKey: "missing.pem", ServerURL: srvURL}
	mustFail(t, in, h.env(), filepath.Join(h.chef, "missing.pem"))

	secret := string(readKey(t, "test_client.pem"))
	body := strings.SplitN(secret, "\n", 3)[1] // a line of base64 key material
	for _, content := range []string{secret[:len(secret)/2], "garbage " + body, string(readKey(t, "test_encrypted.pem"))} {
		h.write(t, ".chef/bad.pem", content)
		in.ClientKey = "bad.pem"
		err := mustFail(t, in, h.env(), filepath.Join(h.chef, "bad.pem"))
		if strings.Contains(err.Error(), body) || strings.Contains(err.Error(), "PRIVATE KEY") {
			t.Errorf("error leaks key material: %v", err)
		}
	}
}

func TestServerURLMustBeHTTPS(t *testing.T) {
	h := newHome(t)
	for _, u := range []string{"http://chef.example.com/organizations/acme", "chef.example.com/organizations/acme", "ftp://x/y", "https://"} {
		mustFail(t, chef.CredentialsInput{ClientName: "b", ClientKey: "client.pem", ServerURL: u}, h.env(), "https://")
	}
	h.creds(t, strings.Replace(defaultProfile, "https://", "http://", 1))
	mustFail(t, chef.CredentialsInput{}, h.env(), "https://")
}

func TestVerifyNoneRejected(t *testing.T) {
	h := newHome(t)
	for _, v := range []string{":verify_none", "verify_none"} {
		h.creds(t, defaultProfile+"ssl_verify_mode = \""+v+"\"\n")
		mustFail(t, chef.CredentialsInput{}, h.env(), "verify_none")
	}
	h.creds(t, defaultProfile+"ssl_verify_mode = \":verify_peer\"\n")
	mustResolve(t, chef.CredentialsInput{}, h.env())
}

// reaches reports whether the credentials' TLS trust accepts the fake server.
func reaches(t *testing.T, c chef.Credentials, s *fakechef.Server) bool {
	t.Helper()
	hc := &http.Client{Transport: &http.Transport{TLSClientConfig: c.TLSConfig()}}
	resp, err := hc.Get(s.URL + "/")
	if err != nil {
		return false
	}
	resp.Body.Close()
	return true
}

func newServer(t *testing.T) *fakechef.Server {
	return fakechef.New(t, fakechef.Config{Org: "acme", ClientName: "bob"})
}

func TestTLSSystemRootsOnlyRejectsPrivateCA(t *testing.T) {
	h := newHome(t)
	s := newServer(t)
	c := mustResolve(t, chef.CredentialsInput{ClientName: "bob", ClientKey: "client.pem", ServerURL: srvURL}, h.env())
	if reaches(t, c, s) {
		t.Fatal("private CA must not be trusted by default")
	}
	if c.CAFile != "" {
		t.Errorf("CAFile = %q", c.CAFile)
	}
}

func TestTLSSourceSSLCAFile(t *testing.T) {
	h := newHome(t)
	s := newServer(t)
	ca := h.write(t, "ca.pem", string(s.CertPEM()))
	c := mustResolve(t, chef.CredentialsInput{ClientName: "bob", ClientKey: "client.pem", ServerURL: srvURL, SSLCAFile: ca}, h.env())
	if !reaches(t, c, s) || c.CAFile != ca {
		t.Fatalf("CAFile %q, reaches=%v", c.CAFile, reaches(t, c, s))
	}
	t.Run("tilde path", func(t *testing.T) {
		mustResolve(t, chef.CredentialsInput{ClientName: "bob", ClientKey: "client.pem", ServerURL: srvURL, SSLCAFile: "~/ca.pem"}, h.env())
	})
	t.Run("unreadable or not PEM", func(t *testing.T) {
		mustFail(t, chef.CredentialsInput{ClientName: "bob", ClientKey: "client.pem", ServerURL: srvURL, SSLCAFile: filepath.Join(h.dir, "nope.pem")}, h.env(), "nope.pem")
		bad := h.write(t, "bad.pem", "not a cert")
		mustFail(t, chef.CredentialsInput{ClientName: "bob", ClientKey: "client.pem", ServerURL: srvURL, SSLCAFile: bad}, h.env(), "bad.pem")
	})
}

func TestTLSProfileCA(t *testing.T) {
	h := newHome(t)
	s := newServer(t)
	ca := h.write(t, ".chef/ca.pem", string(s.CertPEM()))
	h.creds(t, defaultProfile+"ssl_ca_file = \"ca.pem\"\n")
	c := mustResolve(t, chef.CredentialsInput{}, h.env())
	if !reaches(t, c, s) || c.CAFile != ca {
		t.Fatalf("CAFile %q", c.CAFile)
	}

	dir := h.write(t, "cadir/server.pem", string(s.CertPEM()))
	h.creds(t, defaultProfile+"ssl_ca_path = \""+filepath.Dir(dir)+"\"\n")
	if c := mustResolve(t, chef.CredentialsInput{}, h.env()); !reaches(t, c, s) {
		t.Error("ssl_ca_path not trusted")
	}
}

func TestTLSSourceCAWinsOverProfileCA(t *testing.T) {
	h := newHome(t)
	s := newServer(t)
	h.write(t, ".chef/profile-ca.pem", string(s.CertPEM()))
	h.creds(t, defaultProfile+"ssl_ca_file = \"profile-ca.pem\"\n")
	src := h.write(t, "src-ca.pem", string(s.CertPEM()))
	c := mustResolve(t, chef.CredentialsInput{SSLCAFile: src}, h.env())
	if !reaches(t, c, s) {
		t.Error("source ssl_ca_file not trusted")
	}
	if c.CAFile != src { // httptest servers share one certificate, so assert the file chosen
		t.Errorf("CAFile = %q, want the Source's %q", c.CAFile, src)
	}
}

func TestTLSTrustedCertsDir(t *testing.T) {
	h := newHome(t)
	s := newServer(t)
	h.write(t, ".chef/trusted_certs/chef.crt", string(s.CertPEM()))
	c := mustResolve(t, chef.CredentialsInput{ClientName: "bob", ClientKey: "client.pem", ServerURL: srvURL}, h.env())
	if !reaches(t, c, s) {
		t.Error("trusted_certs not trusted")
	}
}

func TestTLSSSLCertFileEnv(t *testing.T) {
	h := newHome(t)
	s := newServer(t)
	env := h.env()
	env.SSLCertFile = h.write(t, "bundle.pem", string(s.CertPEM()))
	c := mustResolve(t, chef.CredentialsInput{ClientName: "bob", ClientKey: "client.pem", ServerURL: srvURL}, env)
	if !reaches(t, c, s) {
		t.Error("SSL_CERT_FILE not trusted")
	}
}

func TestTLSConfigEnforcesVerification(t *testing.T) {
	h := newHome(t)
	c := mustResolve(t, chef.CredentialsInput{ClientName: "bob", ClientKey: "client.pem", ServerURL: srvURL}, h.env())
	if cfg := c.TLSConfig(); cfg.InsecureSkipVerify || len(cfg.Certificates) != 0 {
		t.Fatalf("unsafe TLS config: %+v", cfg)
	}
}

func TestEnvFromOS(t *testing.T) {
	t.Setenv("CHEF_PROFILE", "p")
	t.Setenv("CHEF_HOME", "/h")
	t.Setenv("CHEF_CREDENTIALS_FILE", "/c")
	t.Setenv("SSL_CERT_FILE", "/s")
	t.Setenv("HOME", "/u")
	e := chef.EnvFromOS()
	if e.Profile != "p" || e.ChefHome != "/h" || e.CredentialsFile != "/c" || e.SSLCertFile != "/s" || e.Home != "/u" {
		t.Fatalf("%+v", e)
	}
}
