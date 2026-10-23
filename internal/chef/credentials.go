package chef

import (
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

// CredentialsInput is the credential-related keys of a chef [[source]],
// exactly as configured (unexpanded, possibly empty).
type CredentialsInput struct {
	ClientName string // client_name
	ClientKey  string // client_key, a path
	ServerURL  string // chef_server_url, including /organizations/<org>
	Profile    string // profile
	SSLCAFile  string // ssl_ca_file
}

// Env is the environment credential resolution reads. It is a value so tests
// need not touch the process environment.
type Env struct {
	Home            string // the user's home directory
	Profile         string // CHEF_PROFILE
	ChefHome        string // CHEF_HOME
	CredentialsFile string // CHEF_CREDENTIALS_FILE
	SSLCertFile     string // SSL_CERT_FILE
}

// EnvFromOS reads the environment variables credential resolution honours:
// CHEF_PROFILE, CHEF_HOME, CHEF_CREDENTIALS_FILE and SSL_CERT_FILE.
func EnvFromOS() Env {
	home, _ := os.UserHomeDir()
	return Env{
		Home:            home,
		Profile:         os.Getenv("CHEF_PROFILE"),
		ChefHome:        os.Getenv("CHEF_HOME"),
		CredentialsFile: os.Getenv("CHEF_CREDENTIALS_FILE"),
		SSLCertFile:     os.Getenv("SSL_CERT_FILE"),
	}
}

// Credentials is everything the signer and the HTTP client need, resolved
// before any request is made. It holds key material: never log or format it.
type Credentials struct {
	ClientName string
	Key        *rsa.PrivateKey
	ServerURL  string         // https, includes /organizations/<org>, no trailing slash
	CAFile     string         // the single CA file in effect, if any (for hints)
	CAPool     *x509.CertPool // system roots plus the chosen extra trust
}

// TLSConfig returns a verifying client TLS config: no off switch, no client
// certificate.
func (c Credentials) TLSConfig() *tls.Config {
	return &tls.Config{RootCAs: c.CAPool, MinVersion: tls.VersionTLS12}
}

// profileFields holds the fields read from a credentials profile; unknown keys
// are ignored.
type profileFields struct {
	NodeName      string
	ClientKey     string
	ServerURL     string
	SSLCAFile     string
	SSLCAPath     string
	SSLVerifyMode string
}

// ResolveCredentials turns Source keys plus the environment into Credentials.
// Errors never contain key material; an unreadable key is named by path only.
func ResolveCredentials(in CredentialsInput, env Env) (Credentials, error) {
	chefDir := env.ChefHome
	if chefDir == "" {
		chefDir = filepath.Join(env.Home, ".chef")
	}
	expand := func(p string) string { return expandPath(p, env.Home, chefDir) }

	explicit := in.ClientName != "" || in.ClientKey != "" || in.ServerURL != ""
	var name, keyPath, serverURL, caFile, caPath string
	if explicit {
		if in.Profile != "" {
			return Credentials{}, errors.New("chef source: profile cannot be combined with client_name, client_key or chef_server_url")
		}
		if missing := unset(map[string]string{"client_name": in.ClientName, "client_key": in.ClientKey, "chef_server_url": in.ServerURL}); len(missing) > 0 {
			return Credentials{}, fmt.Errorf("chef source: client_name, client_key and chef_server_url must be set together; unset: %s", strings.Join(missing, ", "))
		}
		name, keyPath, serverURL = in.ClientName, in.ClientKey, in.ServerURL
	} else {
		p, profile, file, err := loadProfile(in.Profile, env, chefDir)
		if err != nil {
			return Credentials{}, err
		}
		if missing := unset(map[string]string{"client_name": p.NodeName, "client_key": p.ClientKey, "chef_server_url": p.ServerURL}); len(missing) > 0 {
			return Credentials{}, fmt.Errorf("chef source: no credentials: unset: %s (looked for profile %q in %s)", strings.Join(missing, ", "), profile, file)
		}
		if strings.TrimPrefix(strings.ToLower(p.SSLVerifyMode), ":") == "verify_none" {
			return Credentials{}, fmt.Errorf("chef source: profile %q in %s sets ssl_verify_mode :verify_none; hh always verifies TLS (set ssl_ca_file to trust a private CA)", profile, file)
		}
		name, keyPath, serverURL = p.NodeName, p.ClientKey, p.ServerURL
		caFile, caPath = p.SSLCAFile, p.SSLCAPath
	}

	u, err := url.Parse(serverURL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return Credentials{}, fmt.Errorf("chef source: chef_server_url %q must be an https:// URL", serverURL)
	}
	serverURL = strings.TrimRight(serverURL, "/")

	key, err := readKey(expand(keyPath))
	if err != nil {
		return Credentials{}, err
	}

	if in.SSLCAFile != "" { // the Source's ssl_ca_file wins over the profile's CA
		caFile, caPath = in.SSLCAFile, ""
	}
	pool, usedFile, err := buildPool(env, chefDir, expand(caFile), expand(caPath), caFile != "", caPath != "")
	if err != nil {
		return Credentials{}, err
	}
	return Credentials{ClientName: name, Key: key, ServerURL: serverURL, CAFile: usedFile, CAPool: pool}, nil
}

func unset(m map[string]string) []string {
	var out []string
	for _, k := range []string{"client_name", "client_key", "chef_server_url"} {
		if m[k] == "" {
			out = append(out, k)
		}
	}
	return out
}

// expandPath expands a leading ~ and resolves a relative path against chefDir.
func expandPath(p, home, chefDir string) string {
	switch {
	case p == "":
		return ""
	case p == "~":
		return home
	case strings.HasPrefix(p, "~/"):
		return filepath.Join(home, p[2:])
	case filepath.IsAbs(p):
		return p
	}
	return filepath.Join(chefDir, p)
}

// loadProfile selects and reads a profile. A missing "default" yields an
// empty profile; any other missing profile is an error.
func loadProfile(want string, env Env, chefDir string) (profileFields, string, string, error) {
	file := env.CredentialsFile
	if file == "" {
		file = filepath.Join(chefDir, "credentials")
	}
	name := want
	if name == "" {
		name = env.Profile
	}
	if name == "" {
		if b, err := os.ReadFile(filepath.Join(chefDir, "context")); err == nil {
			name = strings.TrimSpace(string(b))
		}
	}
	if name == "" {
		name = "default"
	}

	notFound := func() (profileFields, string, string, error) {
		if name == "default" {
			return profileFields{}, name, file, nil
		}
		return profileFields{}, name, file, fmt.Errorf("chef source: profile %q not found in %s", name, file)
	}
	raw, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return notFound()
	}
	if err != nil {
		return profileFields{}, name, file, fmt.Errorf("chef source: cannot read credentials file %s", file)
	}
	var all map[string]map[string]any
	if _, err := toml.Decode(string(raw), &all); err != nil {
		return profileFields{}, name, file, fmt.Errorf("chef source: credentials file %s is not valid TOML", file)
	}
	tbl, ok := all[name]
	if !ok {
		return notFound()
	}
	var p profileFields
	var clientName string // client_name, preferred over node_name (Chef RFC 099)
	for k, dst := range map[string]*string{
		"node_name": &p.NodeName, "client_name": &clientName, "client_key": &p.ClientKey, "chef_server_url": &p.ServerURL,
		"ssl_ca_file": &p.SSLCAFile, "ssl_ca_path": &p.SSLCAPath, "ssl_verify_mode": &p.SSLVerifyMode,
	} {
		v, present := tbl[k]
		if !present {
			continue
		}
		s, isStr := v.(string)
		if !isStr {
			return profileFields{}, name, file, fmt.Errorf("chef source: profile %q in %s: %s must be a string", name, file, k)
		}
		*dst = s
	}
	if clientName != "" {
		p.NodeName = clientName
	}
	return p, name, file, nil
}

// readKey reads and parses the client key. Errors name the path only.
func readKey(path string) (*rsa.PrivateKey, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("chef source: cannot read client key %s", path)
	}
	k, err := ParsePrivateKey(b)
	if err != nil {
		return nil, fmt.Errorf("chef source: client key %s: %v", path, err)
	}
	return k, nil
}

// buildPool is the system roots plus SSL_CERT_FILE plus exactly one extra
// trust source: the CA file, else the CA path, else ~/.chef/trusted_certs.
func buildPool(env Env, chefDir, caFile, caPath string, hasFile, hasPath bool) (*x509.CertPool, string, error) {
	pool, err := x509.SystemCertPool()
	if err != nil || pool == nil {
		pool = x509.NewCertPool()
	}
	if env.SSLCertFile != "" {
		if err := addPEMFile(pool, env.SSLCertFile); err != nil {
			return nil, "", err
		}
	}
	switch {
	case hasFile:
		return pool, caFile, addPEMFile(pool, caFile)
	case hasPath:
		return pool, "", addPEMDir(pool, caPath, true)
	}
	return pool, "", addPEMDir(pool, filepath.Join(chefDir, "trusted_certs"), false)
}

func addPEMFile(pool *x509.CertPool, path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("chef source: cannot read CA file %s", path)
	}
	if !pool.AppendCertsFromPEM(b) {
		return fmt.Errorf("chef source: CA file %s has no PEM certificates", path)
	}
	return nil
}

// addPEMDir adds every PEM certificate file in dir. A missing trusted_certs
// directory is fine; a missing ssl_ca_path (required) is an error.
func addPEMDir(pool *x509.CertPool, dir string, required bool) error {
	ents, err := os.ReadDir(dir)
	if err != nil {
		if !required && errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("chef source: cannot read CA directory %s", dir)
	}
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		if b, err := os.ReadFile(filepath.Join(dir, e.Name())); err == nil {
			pool.AppendCertsFromPEM(b)
		}
	}
	return nil
}
