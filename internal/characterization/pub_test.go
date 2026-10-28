package characterization

import (
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"testing"
)

// parsePub reads the PKIX public key of the throwaway Chef test key.
func parsePub(t *testing.T, pemBytes []byte) *rsa.PublicKey {
	t.Helper()
	blk, _ := pem.Decode(pemBytes)
	if blk == nil {
		t.Fatal("no PEM block in the test public key")
	}
	pub, err := x509.ParsePKIXPublicKey(blk.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	return pub.(*rsa.PublicKey)
}
