package chef

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// chefVersion is sent as X-Chef-Version, which the API docs list as required.
// The Chef SaaS front end answers an openresty 404, before authentication, to
// a request without it (a curl with and without it gave 401 and 404). The value
// is a recent Chef Infra Client version; only its presence is known to matter.
const chefVersion = "18.10.17"

// Signer signs requests for the Chef Server API, protocol version 1.3
// (RSA PKCS#1 v1.5 over SHA-256). The protocol version is not configurable.
type Signer struct {
	ClientName string
	Key        *rsa.PrivateKey
	Now        func() time.Time // injected clock; time.Now when nil
	APIVersion string           // X-Ops-Server-API-Version; "1" when empty
}

// Sign sets the Accept and X-Ops-* headers on req, and its Host to host:port
// as knife does (see requestHost). Call it again on every attempt: the
// timestamp is part of the signature. The request body, if any, is read and
// restored.
func (s Signer) Sign(req *http.Request) error {
	req.Host = requestHost(req.URL)
	body, err := readBody(req)
	if err != nil {
		return fmt.Errorf("chef: read request body: %w", err)
	}
	apiVersion := s.APIVersion
	if apiVersion == "" {
		apiVersion = "1"
	}
	now := time.Now
	if s.Now != nil {
		now = s.Now
	}
	sum := sha256.Sum256(body)
	hash := base64.StdEncoding.EncodeToString(sum[:])
	ts := now().UTC().Format("2006-01-02T15:04:05Z")

	canonical := strings.Join([]string{
		"Method:" + req.Method,
		"Path:" + canonicalPath(req.URL.Path),
		"X-Ops-Content-Hash:" + hash,
		"X-Ops-Sign:version=1.3",
		"X-Ops-Timestamp:" + ts,
		"X-Ops-UserId:" + s.ClientName,
		"X-Ops-Server-API-Version:" + apiVersion,
	}, "\n")
	digest := sha256.Sum256([]byte(canonical))
	sig, err := rsa.SignPKCS1v15(rand.Reader, s.Key, crypto.SHA256, digest[:])
	if err != nil {
		return fmt.Errorf("chef: sign request: %w", err)
	}

	h := req.Header
	h.Set("Accept", "application/json")
	h.Set("X-Chef-Version", chefVersion)
	h.Set("X-Ops-Sign", "algorithm=sha256;version=1.3;")
	h.Set("X-Ops-Userid", s.ClientName)
	h.Set("X-Ops-Timestamp", ts)
	h.Set("X-Ops-Content-Hash", hash)
	h.Set("X-Ops-Server-API-Version", apiVersion)
	enc := base64.StdEncoding.EncodeToString(sig)
	for i := 1; len(enc) > 0; i++ {
		n := min(60, len(enc))
		h.Set(fmt.Sprintf("X-Ops-Authorization-%d", i), enc[:n])
		enc = enc[n:]
	}
	return nil
}

func readBody(req *http.Request) ([]byte, error) {
	if req.Body == nil || req.Body == http.NoBody {
		return nil, nil
	}
	b, err := io.ReadAll(req.Body)
	req.Body.Close()
	if err != nil {
		return nil, err
	}
	req.Body = io.NopCloser(bytes.NewReader(b))
	req.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(b)), nil }
	return b, nil
}

// canonicalPath drops repeated slashes and a trailing slash.
func canonicalPath(p string) string {
	for strings.Contains(p, "//") {
		p = strings.ReplaceAll(p, "//", "/")
	}
	if len(p) > 1 {
		p = strings.TrimSuffix(p, "/")
	}
	if p == "" {
		p = "/"
	}
	return p
}

// ParsePrivateKey parses a PEM RSA private key, trying PKCS#1 then PKCS#8.
// Encrypted keys and non-RSA keys are rejected. Errors never contain key
// material.
func ParsePrivateKey(pemBytes []byte) (*rsa.PrivateKey, error) {
	blk, _ := pem.Decode(pemBytes)
	if blk == nil {
		return nil, errors.New("not a PEM private key")
	}
	if blk.Headers["Proc-Type"] != "" || blk.Type == "ENCRYPTED PRIVATE KEY" {
		return nil, errors.New("encrypted private keys are not supported")
	}
	if k, err := x509.ParsePKCS1PrivateKey(blk.Bytes); err == nil {
		return k, nil
	}
	k, err := x509.ParsePKCS8PrivateKey(blk.Bytes)
	if err != nil {
		return nil, errors.New("not a PKCS#1 or PKCS#8 private key")
	}
	rk, ok := k.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("private key is not an RSA key")
	}
	return rk, nil
}
