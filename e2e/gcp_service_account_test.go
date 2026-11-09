package e2e

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json/v2"
	"encoding/pem"
	"strings"
	"testing"
	"time"
)

func TestGCPSyncExchangesAServiceAccountKeyForAToken(t *testing.T) {
	t.Parallel()
	e, f := gcpCredEnv(t)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	pemKey := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	creds, err := json.Marshal(map[string]string{
		"type":           "service_account",
		"client_email":   "hh@proj-a.iam.gserviceaccount.com",
		"private_key":    pemKey,
		"private_key_id": "test-key-id",
		"token_uri":      "https://oauth2.googleapis.com/token",
	})
	if err != nil {
		t.Fatal(err)
	}
	e.extraEnv = append(e.extraEnv, "GOOGLE_APPLICATION_CREDENTIALS="+e.writeFile("sa.json", string(creds)))

	start := time.Now().Unix()
	r := e.runC("sync")
	if r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}
	contains(t, r.stdout, "gcp: ok (1 scopes, 1 hosts)")
	if !strings.Contains(strings.Join(f.requests, "\n"), "Bearer fake-adc-token /compute/v1/projects/proj-a") {
		t.Errorf("requests did not carry the exchanged token: %v", f.requests)
	}
	if len(f.tokens) != 1 {
		t.Fatalf("token requests = %d, want 1: %+v", len(f.tokens), f.tokens)
	}
	tr := f.tokens[0]
	if tr.method != "POST" || tr.path != "/token" || tr.contentType != "application/x-www-form-urlencoded" {
		t.Errorf("token request = %s %s (%s)", tr.method, tr.path, tr.contentType)
	}
	if len(tr.form) != 2 || tr.form.Get("grant_type") != "urn:ietf:params:oauth:grant-type:jwt-bearer" {
		t.Fatalf("token form = %v, want only grant_type=jwt-bearer and assertion", tr.form)
	}

	parts := strings.Split(tr.form.Get("assertion"), ".")
	if len(parts) != 3 {
		t.Fatalf("assertion = %q, want header.claims.signature", tr.form.Get("assertion"))
	}
	segment := func(s string) []byte {
		b, err := base64.RawURLEncoding.DecodeString(s)
		if err != nil {
			t.Fatalf("assertion segment %q is not unpadded base64url: %v", s, err)
		}
		return b
	}
	if got, want := string(segment(parts[0])), `{"alg":"RS256","typ":"JWT","kid":"test-key-id"}`; got != want {
		t.Errorf("JWT header = %s, want %s", got, want)
	}
	var claims struct {
		Iss   string `json:"iss"`
		Scope string `json:"scope"`
		Aud   string `json:"aud"`
		Iat   int64  `json:"iat"`
		Exp   int64  `json:"exp"`
	}
	if err := json.Unmarshal(segment(parts[1]), &claims); err != nil {
		t.Fatal(err)
	}
	if claims.Iss != "hh@proj-a.iam.gserviceaccount.com" ||
		claims.Scope != "https://www.googleapis.com/auth/cloud-platform" ||
		claims.Aud != "https://oauth2.googleapis.com/token" {
		t.Errorf("JWT claims = %+v", claims)
	}
	if claims.Iat < start-5 || claims.Iat > time.Now().Unix()+5 || claims.Exp != claims.Iat+3600 {
		t.Errorf("JWT iat/exp = %d/%d, want now and one hour later", claims.Iat, claims.Exp)
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, sum[:], segment(parts[2])); err != nil {
		t.Errorf("JWT signature does not verify against the key's public half: %v", err)
	}
}
