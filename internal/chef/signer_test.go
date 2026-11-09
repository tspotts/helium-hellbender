package chef_test

import (
	"bytes"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json/v2"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tspotts/helium-hellbender/internal/chef"
	"github.com/tspotts/helium-hellbender/internal/chef/fakechef"
)

const keyDir = "../../e2e/testdata/chef"

var epoch = time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)

func readKey(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(keyDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func testKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	k, err := chef.ParsePrivateKey(readKey(t, "test_client.pem"))
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func testPub(t *testing.T) *rsa.PublicKey {
	t.Helper()
	blk, _ := pem.Decode(readKey(t, "test_client.pub.pem"))
	pub, err := x509.ParsePKIXPublicKey(blk.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	return pub.(*rsa.PublicKey)
}

// newFake starts a fake Chef server whose clock is *now.
func newFake(t *testing.T, now *time.Time) *fakechef.Server {
	t.Helper()
	return fakechef.New(t, fakechef.Config{
		Org:        "acme",
		ClientName: "hh-test",
		PublicKey:  testPub(t),
		Now:        func() time.Time { return *now },
	})
}

func signedPost(t *testing.T, srv *fakechef.Server, signNow time.Time, path, body string) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequest("POST", srv.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	s := chef.Signer{ClientName: "hh-test", Key: testKey(t), Now: func() time.Time { return signNow }}
	if err := s.Sign(req); err != nil {
		t.Fatal(err)
	}
	return do(t, srv, req)
}

func do(t *testing.T, srv *fakechef.Server, req *http.Request) (*http.Response, string) {
	t.Helper()
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, string(b)
}

const searchPath = "/organizations/acme/search/node?q=*:*&start=0&rows=1000"

func TestSignedRequestVerifiesAtFakechef(t *testing.T) {
	now := epoch
	srv := newFake(t, &now)
	resp, body := signedPost(t, srv, now, searchPath, `{"name":["name"]}`)
	if resp.StatusCode != 200 {
		t.Fatalf("status %d body %s", resp.StatusCode, body)
	}
}

// knife's working request carries X-Ops-Server-API-Version: 2 (the server
// supports 0 to 2), and the version is part of the signed canonical string.
func TestSignerAPIVersionIsSentAndSigned(t *testing.T) {
	now := epoch
	srv := newFake(t, &now)
	req, err := http.NewRequest("POST", srv.URL+searchPath, strings.NewReader(`{"name":["name"]}`))
	if err != nil {
		t.Fatal(err)
	}
	s := chef.Signer{ClientName: "hh-test", Key: testKey(t), Now: func() time.Time { return now }, APIVersion: "2"}
	if err := s.Sign(req); err != nil {
		t.Fatal(err)
	}
	if got := req.Header.Get("X-Ops-Server-API-Version"); got != "2" {
		t.Errorf("X-Ops-Server-API-Version = %q, want 2", got)
	}
	if resp, body := do(t, srv, req); resp.StatusCode != 200 {
		t.Fatalf("status %d body %s", resp.StatusCode, body)
	}
}

func TestSignerSetsHeaders(t *testing.T) {
	now := epoch
	srv := newFake(t, &now)
	signedPost(t, srv, now, searchPath, `{"name":["name"]}`)
	reqs := srv.Requests()
	if len(reqs) != 1 {
		t.Fatalf("want 1 request, got %d", len(reqs))
	}
	h := reqs[0].Header
	want := map[string]string{
		"Accept": "application/json",
		// Without it the Chef SaaS front end answers an openresty 404 (the API
		// docs list the header as required); the value is a Chef Infra Client version.
		"X-Chef-Version":           "18.10.17",
		"X-Ops-Sign":               "algorithm=sha256;version=1.3;",
		"X-Ops-Userid":             "hh-test",
		"X-Ops-Timestamp":          "2026-10-23T12:00:00Z",
		"X-Ops-Server-API-Version": "1",
		// base64 SHA-256 of the body, computed independently with openssl.
		"X-Ops-Content-Hash": "MDDlo9ardMNf1Bm9/y914cxaWItW5WOvLa+2yeTjhzA=",
	}
	for k, v := range want {
		if got := h.Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
	// 2048-bit RSA gives a 256-byte signature: 344 base64 characters,
	// so 60-character chunks 1..5 and a 44-character chunk 6.
	var joined string
	for i := 1; i <= 6; i++ {
		c := h.Get(fmt.Sprintf("X-Ops-Authorization-%d", i))
		if i < 6 && len(c) != 60 {
			t.Errorf("chunk %d has %d chars, want 60", i, len(c))
		}
		joined += c
	}
	if len(joined) != 344 || h.Get("X-Ops-Authorization-7") != "" {
		t.Errorf("signature is %d chars (chunk 7 %q), want 344 in 6 chunks", len(joined), h.Get("X-Ops-Authorization-7"))
	}
}

func TestSignerKeepsBodyIntact(t *testing.T) {
	now := epoch
	srv := newFake(t, &now)
	signedPost(t, srv, now, searchPath, `{"name":["name"]}`)
	if got := string(srv.Requests()[0].Body); got != `{"name":["name"]}` {
		t.Errorf("server saw body %q", got)
	}
}

func TestSignerCanonicalisesPath(t *testing.T) {
	now := epoch
	srv := newFake(t, &now)
	resp, body := signedPost(t, srv, now, "/organizations//acme/search/node/?q=a&start=0&rows=1000", `{}`)
	if resp.StatusCode != 200 {
		t.Fatalf("status %d body %s", resp.StatusCode, body)
	}
}

func TestSignerResignsEachAttempt(t *testing.T) {
	now := epoch
	srv := newFake(t, &now)
	s := chef.Signer{ClientName: "hh-test", Key: testKey(t), Now: func() time.Time { return now }}
	for i := 0; i < 2; i++ {
		req, _ := http.NewRequest("POST", srv.URL+searchPath, bytes.NewReader([]byte(`{}`)))
		if err := s.Sign(req); err != nil {
			t.Fatal(err)
		}
		if resp, body := do(t, srv, req); resp.StatusCode != 200 {
			t.Fatalf("attempt %d: %d %s", i, resp.StatusCode, body)
		}
		now = now.Add(time.Minute)
	}
	reqs := srv.Requests()
	if reqs[0].Header.Get("X-Ops-Timestamp") == reqs[1].Header.Get("X-Ops-Timestamp") {
		t.Error("timestamp did not change between attempts")
	}
}

func TestBadSignatureGets401(t *testing.T) {
	now := epoch
	srv := newFake(t, &now)
	req, _ := http.NewRequest("POST", srv.URL+searchPath, strings.NewReader(`{}`))
	s := chef.Signer{ClientName: "hh-test", Key: testKey(t), Now: func() time.Time { return now }}
	if err := s.Sign(req); err != nil {
		t.Fatal(err)
	}
	// Tamper after signing: the path no longer matches the signed
	// canonical string.
	req.URL.Path = "/organizations/acme/search/other"
	resp, body := do(t, srv, req)
	if resp.StatusCode != 401 {
		t.Fatalf("status %d, want 401", resp.StatusCode)
	}
	var e struct {
		Error []string `json:"error"`
	}
	if err := json.Unmarshal([]byte(body), &e); err != nil || len(e.Error) != 1 ||
		!strings.Contains(e.Error[0], "Failed to authenticate as hh-test") {
		t.Errorf("401 body %q", body)
	}
}

func TestTamperedBodyGets401(t *testing.T) {
	now := epoch
	srv := newFake(t, &now)
	req, _ := http.NewRequest("POST", srv.URL+searchPath, strings.NewReader(`{}`))
	s := chef.Signer{ClientName: "hh-test", Key: testKey(t), Now: func() time.Time { return now }}
	if err := s.Sign(req); err != nil {
		t.Fatal(err)
	}
	req.Body = io.NopCloser(strings.NewReader(`{"x":1}`))
	req.ContentLength = 7
	if resp, _ := do(t, srv, req); resp.StatusCode != 401 {
		t.Fatalf("status %d, want 401", resp.StatusCode)
	}
}

func TestWrongKeyGets401(t *testing.T) {
	now := epoch
	srv := newFake(t, &now)
	other, err := chef.ParsePrivateKey(readKey(t, "test_other.pem"))
	if err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest("POST", srv.URL+searchPath, strings.NewReader(`{}`))
	s := chef.Signer{ClientName: "hh-test", Key: other, Now: func() time.Time { return now }}
	if err := s.Sign(req); err != nil {
		t.Fatal(err)
	}
	if resp, _ := do(t, srv, req); resp.StatusCode != 401 {
		t.Fatalf("status %d, want 401", resp.StatusCode)
	}
}

func TestTimestampWindow900s(t *testing.T) {
	for _, tc := range []struct {
		skew time.Duration
		want int
	}{
		{0, 200},
		{899 * time.Second, 200},
		{-899 * time.Second, 200},
		{901 * time.Second, 401},
		{-901 * time.Second, 401},
	} {
		now := epoch
		srv := newFake(t, &now)
		resp, body := signedPost(t, srv, now.Add(tc.skew), searchPath, `{}`)
		if resp.StatusCode != tc.want {
			t.Errorf("skew %v: status %d, want %d (%s)", tc.skew, resp.StatusCode, tc.want, body)
		}
		if tc.want == 401 && !strings.Contains(strings.ToLower(body), "clock") {
			t.Errorf("skew %v: 401 body %q does not mention the clock", tc.skew, body)
		}
	}
}

func TestParsePrivateKey(t *testing.T) {
	for _, name := range []string{"test_client.pem", "test_client.pkcs8.pem"} {
		if _, err := chef.ParsePrivateKey(readKey(t, name)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, name := range []string{"test_ec.pem", "test_encrypted.pem", "test_client.pub.pem"} {
		if _, err := chef.ParsePrivateKey(readKey(t, name)); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	if _, err := chef.ParsePrivateKey([]byte("not pem")); err == nil {
		t.Error("garbage: want an error")
	}
}

func TestParsePrivateKeyErrorHoldsNoKeyMaterial(t *testing.T) {
	raw := readKey(t, "test_ec.pem")
	_, err := chef.ParsePrivateKey(raw)
	if err == nil {
		t.Fatal("want an error")
	}
	blk, _ := pem.Decode(raw)
	b64 := strings.TrimSpace(strings.Split(string(raw), "\n")[1])
	if strings.Contains(err.Error(), b64[:16]) || strings.Contains(err.Error(), string(blk.Bytes[:8])) {
		t.Errorf("error leaks key material: %v", err)
	}
}

func TestFakechefPagesInThousands(t *testing.T) {
	now := epoch
	srv := newFake(t, &now)
	nodes := make([]map[string]any, 2500)
	for i := range nodes {
		nodes[i] = map[string]any{"name": fmt.Sprintf("n%d", i), "fqdn": fmt.Sprintf("n%d.example", i)}
	}
	srv.SetNodes(nodes)
	for _, tc := range []struct {
		start, rows int
	}{{0, 1000}, {1000, 1000}, {2000, 500}, {3000, 0}} {
		resp, body := signedPost(t, srv, now, fmt.Sprintf("/organizations/acme/search/node?q=*:*&start=%d&rows=1000", tc.start), `{}`)
		if resp.StatusCode != 200 {
			t.Fatalf("%d: %s", resp.StatusCode, body)
		}
		var out struct {
			Total int `json:"total"`
			Start int `json:"start"`
			Rows  []struct {
				Data map[string]any `json:"data"`
			} `json:"rows"`
		}
		if err := json.Unmarshal([]byte(body), &out); err != nil {
			t.Fatal(err)
		}
		if out.Total != 2500 || out.Start != tc.start || len(out.Rows) != tc.rows {
			t.Errorf("start %d: total %d start %d rows %d", tc.start, out.Total, out.Start, len(out.Rows))
		}
		if tc.rows > 0 && out.Rows[0].Data["name"] != fmt.Sprintf("n%d", tc.start) {
			t.Errorf("start %d: first row %v", tc.start, out.Rows[0].Data)
		}
	}
}

func TestFakechefInjectsStatusAndBody(t *testing.T) {
	now := epoch
	srv := newFake(t, &now)
	srv.SetInject(func(n int, r *http.Request) *fakechef.Response {
		if n == 2 {
			return &fakechef.Response{Status: 503, Body: `{"error":["down"]}`}
		}
		return nil
	})
	if resp, _ := signedPost(t, srv, now, searchPath, `{}`); resp.StatusCode != 200 {
		t.Fatalf("request 1: %d", resp.StatusCode)
	}
	resp, body := signedPost(t, srv, now, searchPath, `{}`)
	if resp.StatusCode != 503 || body != `{"error":["down"]}` {
		t.Errorf("request 2: %d %q", resp.StatusCode, body)
	}
	if got := srv.Requests(); len(got) != 2 || got[1].Status != 503 {
		t.Errorf("log %+v", got)
	}
}

func TestFakechefDelayAndGate(t *testing.T) {
	now := epoch
	srv := newFake(t, &now)
	srv.SetDelay(150 * time.Millisecond)
	gated := make(chan string, 4)
	srv.SetGate(func(r *http.Request) { gated <- r.URL.Path })
	start := time.Now()
	signedPost(t, srv, now, searchPath, `{}`)
	if d := time.Since(start); d < 150*time.Millisecond {
		t.Errorf("responded after %v", d)
	}
	if len(gated) != 1 {
		t.Errorf("gate called %d times", len(gated))
	}
}
