// Package fakechef is a fake Chef Server for tests: an httptest TLS server
// that serves partial node search and verifies request signatures. It is a
// normal package but is linked into no shipped binary.
//
// The verifier is independent of the signer in internal/chef: it rebuilds the
// protocol-1.3 canonical string from the received request and shares no code
// with the signer, so a signer bug cannot cancel out in a test.
package fakechef

import (
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json/v2"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// PageSize is the fixed page size the server returns, whatever rows asks for.
const PageSize = 1000

// Config configures a Server.
type Config struct {
	Org        string
	ClientName string
	PublicKey  *rsa.PublicKey // verifies request signatures
	Now        func() time.Time
	// Certificate is the server's TLS certificate; zero means httptest's own.
	Certificate *tls.Certificate
}

// Request is one logged request.
type Request struct {
	Method   string
	Path     string
	RawQuery string
	Header   http.Header
	Body     []byte
	Status   int // status the server answered with
}

// Response is an injected reply.
type Response struct {
	Status int
	Body   string
}

// Server is a running fake Chef Server.
type Server struct {
	// URL is the server root; requests go to URL + "/organizations/<org>/...".
	URL string

	cfg    Config
	ts     *httptest.Server
	mu     sync.Mutex
	nodes  []map[string]any
	inject func(n int, r *http.Request) *Response
	delay  time.Duration
	gate   func(r *http.Request)
	log    []Request
}

// New starts a Server and stops it when the test ends.
func New(t testing.TB, cfg Config) *Server {
	t.Helper()
	s := Start(cfg)
	t.Cleanup(s.Close)
	return s
}

// Start starts a Server for a caller that is not a test (the demo server in
// scripts/demo/chef); the caller stops it with Close.
func Start(cfg Config) *Server {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	s := &Server{cfg: cfg}
	s.ts = httptest.NewUnstartedServer(http.HandlerFunc(s.serve))
	if cfg.Certificate != nil {
		s.ts.TLS = &tls.Config{Certificates: []tls.Certificate{*cfg.Certificate}}
	}
	s.ts.StartTLS()
	s.URL = s.ts.URL
	return s
}

// Close stops the server.
func (s *Server) Close() { s.ts.Close() }

// Client returns an HTTP client that trusts the server certificate.
func (s *Server) Client() *http.Client { return s.ts.Client() }

// CertPEM is the server certificate, for a Source's ssl_ca_file.
func (s *Server) CertPEM() []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.ts.Certificate().Raw})
}

// TLSConfig is a client TLS config that trusts the server certificate.
func (s *Server) TLSConfig() *tls.Config {
	pool := x509.NewCertPool()
	pool.AddCert(s.ts.Certificate())
	return &tls.Config{RootCAs: pool}
}

// SetNodes sets the node list served by search, in pages of PageSize. Each
// node is the attribute map returned as a row's data.
func (s *Server) SetNodes(nodes []map[string]any) { s.with(func() { s.nodes = nodes }) }

// SetInject sets a hook called with the 1-based request number before the
// signature check; a non-nil result is sent instead of the normal reply.
func (s *Server) SetInject(f func(n int, r *http.Request) *Response) {
	s.with(func() { s.inject = f })
}

// SetDelay delays every response.
func (s *Server) SetDelay(d time.Duration) { s.with(func() { s.delay = d }) }

// SetGate sets a hook called on every request once it has been received and
// before it is answered; it may block.
func (s *Server) SetGate(f func(r *http.Request)) { s.with(func() { s.gate = f }) }

// Requests returns a copy of the request log.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Request(nil), s.log...)
}

func (s *Server) with(f func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f()
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	s.mu.Lock()
	n := len(s.log) + 1
	s.log = append(s.log, Request{Method: r.Method, Path: r.URL.Path, RawQuery: r.URL.RawQuery, Header: r.Header.Clone(), Body: body})
	idx := n - 1
	inject, delay, gate, nodes := s.inject, s.delay, s.gate, s.nodes
	s.mu.Unlock()

	if gate != nil {
		gate(r)
	}
	if delay > 0 {
		time.Sleep(delay)
	}
	reply := func(status int, b string) {
		s.with(func() { s.log[idx].Status = status })
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		io.WriteString(w, b)
	}
	if inject != nil {
		if resp := inject(n, r); resp != nil {
			reply(resp.Status, resp.Body)
			return
		}
	}
	if msg := s.verify(r, body); msg != "" {
		reply(401, mustJSON(map[string]any{"error": []string{msg}}))
		return
	}
	if r.Method != "POST" || path.Clean("/"+r.URL.Path) != "/organizations/"+s.cfg.Org+"/search/node" {
		reply(404, mustJSON(map[string]any{"error": []string{"Not found: " + r.URL.Path}}))
		return
	}
	start, _ := strconv.Atoi(r.URL.Query().Get("start"))
	if start < 0 {
		start = 0
	}
	fields := requestedFields(body)
	rows := []map[string]any{}
	for i := start; i < len(nodes) && i < start+PageSize; i++ {
		// Recorded shape: rows[].url and data, total and start as numbers.
		data := nodes[i]
		if fields != nil {
			data = partial(nodes[i], fields)
		}
		rows = append(rows, map[string]any{"url": fmt.Sprintf("%s/organizations/%s/nodes/%v", s.URL, s.cfg.Org, nodes[i]["name"]), "data": data})
	}
	reply(200, mustJSON(map[string]any{"total": len(nodes), "start": start, "rows": rows}))
}

// verify returns "" for a valid request, else the 401 message.
func (s *Server) verify(r *http.Request, body []byte) string {
	fail := "Failed to authenticate as " + s.cfg.ClientName + ". Ensure that your node_name and client key are correct."
	h := r.Header
	if h.Get("X-Ops-Sign") != "algorithm=sha256;version=1.3;" || h.Get("X-Ops-Userid") != s.cfg.ClientName ||
		(h.Get("X-Ops-Server-API-Version") != "1" && h.Get("X-Ops-Server-API-Version") != "2") {
		return fail
	}
	sum := sha256.Sum256(body)
	if h.Get("X-Ops-Content-Hash") != base64.StdEncoding.EncodeToString(sum[:]) {
		return fail
	}
	ts, err := time.Parse(time.RFC3339, h.Get("X-Ops-Timestamp"))
	if err != nil {
		return fail
	}
	if d := s.cfg.Now().Sub(ts); d > 900*time.Second || d < -900*time.Second {
		// UNVERIFIED: guessed wording of the real server's clock message.
		return "Failed to authenticate as " + s.cfg.ClientName + ". Synchronize the clock on your client"
	}
	var enc strings.Builder
	for i := 1; h.Get("X-Ops-Authorization-"+strconv.Itoa(i)) != ""; i++ {
		enc.WriteString(h.Get("X-Ops-Authorization-" + strconv.Itoa(i)))
	}
	sig, err := base64.StdEncoding.DecodeString(enc.String())
	if err != nil {
		return fail
	}
	p := path.Clean("/" + r.URL.Path) // collapses repeated and trailing slashes
	canonical := "Method:" + r.Method + "\nPath:" + p +
		"\nX-Ops-Content-Hash:" + h.Get("X-Ops-Content-Hash") +
		"\nX-Ops-Sign:version=1.3" +
		"\nX-Ops-Timestamp:" + h.Get("X-Ops-Timestamp") +
		"\nX-Ops-UserId:" + h.Get("X-Ops-Userid") +
		"\nX-Ops-Server-API-Version:" + h.Get("X-Ops-Server-API-Version")
	digest := sha256.Sum256([]byte(canonical))
	if rsa.VerifyPKCS1v15(s.cfg.PublicKey, crypto.SHA256, digest[:], sig) != nil {
		return fail
	}
	return ""
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// missing is what the server answers for a path through a string or a number.
const missing = "ERROR - Attribute does not exist"

// requestedFields is the partial-search body as result names to paths, or nil
// when the body is not a non-empty object of arrays of strings: the server then
// answers whole nodes, as it does for {}.
func requestedFields(body []byte) map[string][]string {
	var f map[string][]string
	if json.Unmarshal(body, &f) != nil || len(f) == 0 {
		return nil
	}
	return f
}

// partial answers a partial search as the recordings in e2e/testdata/chef/
// recorded-partial show: each path walks the node's hashes. A path that ends at
// a missing key or goes through a list is null; one that goes through a string
// or a number is the string "ERROR - Attribute does not exist".
func partial(node map[string]any, fields map[string][]string) map[string]any {
	var tree any
	if b, err := json.Marshal(node); err == nil {
		_ = json.Unmarshal(b, &tree)
	}
	out := make(map[string]any, len(fields))
	for name, path := range fields {
		out[name] = walk(tree, path)
	}
	return out
}

func walk(v any, path []string) any {
	for _, k := range path {
		switch x := v.(type) {
		case map[string]any:
			v = x[k]
		case nil, []any:
			return nil
		default:
			return missing
		}
	}
	return v
}
