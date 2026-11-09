package gcp

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json/v2"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const tokenHost = "https://oauth2.googleapis.com/token"

// NewClient returns a Client authenticated with the user's Application
// Default Credentials, read and exchanged in-process (ADR 0003). In binaries
// built with -tags hhtest (the end-to-end tests), HH_GCP_ENDPOINT replaces
// the API hosts and the token endpoint; see endpoint_hhtest.go.
func NewClient() *Client {
	c := &Client{
		HTTP:     &http.Client{Timeout: 60 * time.Second},
		Endpoint: testEndpoint(),
	}
	src := &tokenSource{http: c.HTTP, url: tokenHost}
	if c.Endpoint != "" {
		src.url = c.Endpoint + "/token"
	}
	c.Token = src.token
	c.Remint = src.remint
	return c
}

// tokenSource mints one access token on first use and reuses it for the
// whole Sync (tokens live about an hour). hh stores no credentials.
type tokenSource struct {
	http *http.Client
	url  string

	mu       sync.Mutex
	tok      string
	err      error
	loaded   bool
	reminted bool
}

// remint drops rejected so the next token call exchanges again, and reports
// whether it did. Only the first rejection of the current token does, and
// only once per process: concurrent requests rejected with the same token
// share one exchange, and a token rejected a second time stays rejected.
func (s *tokenSource) remint(rejected string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.reminted {
		// A concurrent request already replaced the token, or is doing so
		// now (!loaded): retry with it. If the replacement itself was
		// rejected, there is nothing left to try.
		return !s.loaded || s.tok != rejected
	}
	if !s.loaded || s.tok != rejected {
		return false
	}
	s.loaded, s.reminted = false, true
	return true
}

func (s *tokenSource) token(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.loaded {
		s.tok, s.err = s.mint(ctx)
		s.loaded = true
	}
	return s.tok, s.err
}

// credentials is the part of an ADC file hh reads.
type credentials struct {
	Type         string `json:"type"`
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
	RefreshToken string `json:"refresh_token"`

	// service_account keys
	ClientEmail  string `json:"client_email"`
	PrivateKey   string `json:"private_key"`
	PrivateKeyID string `json:"private_key_id"`
	TokenURI     string `json:"token_uri"`
}

// loginHint is appended to errors a fresh login fixes.
const loginHint = "run `gcloud auth application-default login`"

// credentialsPath is Google's lookup order, trimmed (ADR 0003): the explicit
// variable, then gcloud's well-known file, in the directory CLOUDSDK_CONFIG
// relocates. found is false when neither exists.
func credentialsPath() (path string, found bool) {
	if p := os.Getenv("GOOGLE_APPLICATION_CREDENTIALS"); p != "" {
		return p, true
	}
	dir := os.Getenv("CLOUDSDK_CONFIG")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", false
		}
		dir = filepath.Join(home, ".config", "gcloud")
	}
	p := filepath.Join(dir, "application_default_credentials.json")
	if _, err := os.Stat(p); err != nil {
		return "", false
	}
	return p, true
}

func (s *tokenSource) mint(ctx context.Context) (string, error) {
	path, found := credentialsPath()
	if !found {
		return "", fmt.Errorf("no Application Default Credentials found (set GOOGLE_APPLICATION_CREDENTIALS, or %s)", loginHint)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("reading credentials: %w", err)
	}
	var cr credentials
	if err := json.Unmarshal(raw, &cr); err != nil {
		return "", fmt.Errorf("%s is not a credentials file: %w", path, err)
	}
	switch cr.Type {
	case "authorized_user":
		return s.exchange(ctx, url.Values{
			"grant_type":    {"refresh_token"},
			"client_id":     {cr.ClientID},
			"client_secret": {cr.ClientSecret},
			"refresh_token": {cr.RefreshToken},
		})
	case "service_account":
		assertion, err := cr.assertion(time.Now())
		if err != nil {
			return "", fmt.Errorf("service account key in %s: %w", path, err)
		}
		return s.exchange(ctx, url.Values{
			"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"},
			"assertion":  {assertion},
		})
	}
	return "", fmt.Errorf("unsupported credentials type %q in %s (supported: authorized_user, service_account)", cr.Type, path)
}

// assertion is the signed JWT a service account trades for an access token:
// RS256 over base64url(header).base64url(claims), valid for one hour.
func (cr credentials) assertion(now time.Time) (string, error) {
	block, _ := pem.Decode([]byte(cr.PrivateKey))
	if block == nil {
		return "", errors.New("private_key is not PEM")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		if parsed, err = x509.ParsePKCS1PrivateKey(block.Bytes); err != nil {
			return "", fmt.Errorf("private_key is not a PKCS#8 or PKCS#1 key: %w", err)
		}
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return "", errors.New("private_key is not an RSA key")
	}
	aud := cr.TokenURI
	if aud == "" {
		aud = tokenHost
	}
	header, err := json.Marshal(struct {
		Alg string `json:"alg"`
		Typ string `json:"typ"`
		Kid string `json:"kid,omitempty"`
	}{"RS256", "JWT", cr.PrivateKeyID})
	if err != nil {
		return "", err
	}
	claims, err := json.Marshal(struct {
		Iss   string `json:"iss"`
		Scope string `json:"scope"`
		Aud   string `json:"aud"`
		Iat   int64  `json:"iat"`
		Exp   int64  `json:"exp"`
	}{cr.ClientEmail, "https://www.googleapis.com/auth/cloud-platform", aud, now.Unix(), now.Add(time.Hour).Unix()})
	if err != nil {
		return "", err
	}
	enc := base64.RawURLEncoding
	signed := enc.EncodeToString(header) + "." + enc.EncodeToString(claims)
	sum := sha256.Sum256([]byte(signed))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		return "", err
	}
	return signed + "." + enc.EncodeToString(sig), nil
}

// exchange posts a grant to the token endpoint and returns the access token.
func (s *tokenSource) exchange(ctx context.Context, form url.Values) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.url, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := s.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("token request: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	var out struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
		Description string `json:"error_description"`
	}
	if json.Unmarshal(body, &out) == nil && out.Error == "invalid_grant" {
		return "", fmt.Errorf("credentials expired or revoked (%s); %s", out.Description, loginHint)
	}
	if resp.StatusCode != http.StatusOK || json.Unmarshal(body, &out) != nil || out.AccessToken == "" {
		return "", fmt.Errorf("token request: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return out.AccessToken, nil
}
