// Package tlstest makes certificates for tests in which a real program talks with a made-up server at the name of a real one.
package tlstest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Site is Certificate for a server of its own process. In the folder are site.crt, site.key, and ca.crt with the authority.
func Site(t testing.TB, folder string, names ...string) {
	t.Helper()
	is := Certificate(t, filepath.Join(folder, "ca.crt"), names...)
	for name, b := range map[string]*pem.Block{
		"site.crt": {Type: "CERTIFICATE", Bytes: is.Certificate[0]},
		"site.key": {Type: "PRIVATE KEY", Bytes: must(x509.MarshalPKCS8PrivateKey(is.PrivateKey))},
	} {
		if err := os.WriteFile(filepath.Join(folder, name), pem.EncodeToMemory(b), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// Certificate makes one for these names, and writes the authority that has signed it to a file.
func Certificate(t testing.TB, authority string, names ...string) tls.Certificate {
	t.Helper()
	year := func(ca bool, serial int64) *x509.Certificate {
		return &x509.Certificate{SerialNumber: big.NewInt(serial), Subject: pkix.Name{CommonName: names[0]}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
			IsCA: ca, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign}
	}
	root, leaf := year(true, 1), year(false, 2)
	root.Subject.CommonName, leaf.DNSNames, leaf.KeyUsage = "a test of Agenity", names, x509.KeyUsageDigitalSignature
	leaf.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
	signs, key := must(ecdsa.GenerateKey(elliptic.P256(), rand.Reader)), must(ecdsa.GenerateKey(elliptic.P256(), rand.Reader))
	ca := must(x509.CreateCertificate(rand.Reader, root, root, &signs.PublicKey, signs))
	if err := os.WriteFile(authority, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ca}), 0o600); err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{must(x509.CreateCertificate(rand.Reader, leaf, root, &key.PublicKey, signs))}, PrivateKey: key}
}

func must[T any](is T, err error) T {
	if err != nil {
		panic(err)
	}
	return is
}
