// Command chef is the demo environment's Chef Server: internal/chef/fakechef
// serving the generated fleet over TLS on a loopback port. scripts/demo/env.sh
// starts it and stops it by removing its directory.
//
// It writes into -dir: client.pem (a client key it generated, which only this
// server trusts), ca.pem (its generated certificate, for the Source's
// ssl_ca_file) and url (written last, once it is listening). Before every
// response it waits as many seconds as the file delay holds (the demo `hh`
// wrapper writes DEMO_CHEF_DELAY there), so a Sync is long enough to show its
// progress bar. It exits when -dir is gone.
//
// UNVERIFIED: guessed shape (the node rows imitate a partial search; see
// internal/chef/fakechef).
package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json/v2"
	"encoding/pem"
	"flag"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/tspotts/helium-hellbender/internal/chef/fakechef"
)

// Org and Client are the organization and client name the demo Source uses.
const (
	Org    = "demo"
	Client = "demo-client"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "demo chef server:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("chef", flag.ContinueOnError)
	dir := fs.String("dir", "", "state directory (required); the server exits when it is removed")
	nodes := fs.String("nodes", "", "JSON file holding the array of node attribute maps to serve")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *dir == "" || *nodes == "" {
		return fmt.Errorf("usage: chef -dir DIR -nodes NODES.json")
	}
	raw, err := os.ReadFile(*nodes)
	if err != nil {
		return err
	}
	var list []map[string]any
	if err := json.Unmarshal(raw, &list); err != nil {
		return fmt.Errorf("%s: %w", *nodes, err)
	}

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return err
	}
	cert, certPEM, err := selfSigned()
	if err != nil {
		return err
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	if err := os.WriteFile(filepath.Join(*dir, "client.pem"), keyPEM, 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(*dir, "ca.pem"), certPEM, 0o644); err != nil {
		return err
	}

	srv := fakechef.Start(fakechef.Config{Org: Org, ClientName: Client, PublicKey: &key.PublicKey, Certificate: cert})
	defer srv.Close()
	srv.SetNodes(list)
	srv.SetGate(func(*http.Request) {
		b, err := os.ReadFile(filepath.Join(*dir, "delay"))
		if err != nil {
			return
		}
		if secs, err := strconv.ParseFloat(strings.TrimSpace(string(b)), 64); err == nil && secs > 0 {
			time.Sleep(time.Duration(secs * float64(time.Second)))
		}
	})

	// url is written last, through a rename, so a reader never sees half of it.
	tmp := filepath.Join(*dir, "url.tmp")
	if err := os.WriteFile(tmp, []byte(srv.URL+"/organizations/"+Org), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, filepath.Join(*dir, "url")); err != nil {
		return err
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-stop:
			return nil
		case <-tick.C:
			if _, err := os.Stat(*dir); err != nil {
				return nil
			}
		}
	}
}

// selfSigned makes a certificate for 127.0.0.1 and its PEM.
func selfSigned() (*tls.Certificate, []byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	tpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "hh demo chef server"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1")},
		DNSNames:              []string{"localhost"},
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		return nil, nil, err
	}
	return &tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key},
		pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), nil
}
