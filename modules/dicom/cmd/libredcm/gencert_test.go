package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Verifies: DCM-SRS-042
func TestGenCert(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tls")
	if err := genCert(dir, "pacs.clinic.local, 192.168.1.50", "", false); err != nil {
		t.Fatal(err)
	}
	pair, err := tls.LoadX509KeyPair(filepath.Join(dir, "tls.crt"), filepath.Join(dir, "tls.key"))
	if err != nil {
		t.Fatal(err)
	}
	c, _ := x509.ParseCertificate(pair.Certificate[0])
	if err := c.VerifyHostname("pacs.clinic.local"); err != nil {
		t.Error(err)
	}
	if err := c.VerifyHostname("192.168.1.50"); err != nil {
		t.Error(err)
	}
	if fi, _ := os.Stat(filepath.Join(dir, "tls.key")); fi.Mode().Perm() != 0o600 {
		t.Errorf("key mode %v, want 0600", fi.Mode().Perm())
	}
	before, _ := os.ReadFile(filepath.Join(dir, "tls.crt"))
	_ = genCert(dir, "", "", false) // kept
	after, _ := os.ReadFile(filepath.Join(dir, "tls.crt"))
	if string(before) != string(after) {
		t.Error("existing certificate replaced without force")
	}
	_ = genCert(dir, "", "", true)
	forced, _ := os.ReadFile(filepath.Join(dir, "tls.crt"))
	if string(forced) == string(before) {
		t.Error("force did not replace the certificate")
	}
}

// Verifies: DCM-SRS-103
func TestGenCertKeyTypes(t *testing.T) {
	for _, tc := range []struct {
		keyType string
		sig     x509.SignatureAlgorithm
		check   func(any) bool
	}{
		{"", x509.ECDSAWithSHA384, func(k any) bool { e, ok := k.(*ecdsa.PublicKey); return ok && e.Curve == elliptic.P384() }},
		{"p384", x509.ECDSAWithSHA384, func(k any) bool { e, ok := k.(*ecdsa.PublicKey); return ok && e.Curve == elliptic.P384() }},
		{"rsa3072", x509.SHA384WithRSA, func(k any) bool { r, ok := k.(*rsa.PublicKey); return ok && r.N.BitLen() == 3072 }},
	} {
		dir := filepath.Join(t.TempDir(), "tls")
		if err := genCert(dir, "pacs.clinic.local", tc.keyType, false); err != nil {
			t.Fatalf("%q: %v", tc.keyType, err)
		}
		pair, err := tls.LoadX509KeyPair(filepath.Join(dir, "tls.crt"), filepath.Join(dir, "tls.key"))
		if err != nil {
			t.Fatalf("%q: %v", tc.keyType, err)
		}
		c, _ := x509.ParseCertificate(pair.Certificate[0])
		if !tc.check(c.PublicKey) || c.SignatureAlgorithm != tc.sig {
			t.Errorf("%q: key %T, signature %v; want %v", tc.keyType, c.PublicKey, c.SignatureAlgorithm, tc.sig)
		}
		if err := c.CheckSignature(c.SignatureAlgorithm, c.RawTBSCertificate, c.Signature); err != nil {
			t.Errorf("%q: self-signature does not verify: %v", tc.keyType, err)
		}
		handshake(t, pair, c)
	}
}

// handshake runs a TLS 1.3 handshake against the generated pair with the
// certificate as the only trusted root, so the key really works for TLS.
func handshake(t *testing.T, pair tls.Certificate, c *x509.Certificate) {
	t.Helper()
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS13})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		s, err := ln.Accept()
		if err == nil {
			_, _ = io.Copy(io.Discard, s)
			_ = s.Close()
		}
	}()
	roots := x509.NewCertPool()
	roots.AddCert(c)
	cl, err := tls.DialWithDialer(&net.Dialer{Timeout: 5 * time.Second}, "tcp", ln.Addr().String(),
		&tls.Config{RootCAs: roots, ServerName: "pacs.clinic.local", MinVersion: tls.VersionTLS13})
	if err != nil {
		t.Fatalf("TLS handshake with the generated certificate: %v", err)
	}
	_ = cl.Close()
}

// Verifies: DCM-SRS-103
func TestGenCertRefusesOtherKeyTypes(t *testing.T) {
	for _, kt := range []string{"p256", "P384", "rsa2048", "rsa", "ed25519", "x"} {
		dir := filepath.Join(t.TempDir(), "tls")
		if err := genCert(dir, "", kt, false); err == nil {
			t.Errorf("key type %q accepted", kt)
		}
		if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("key type %q: %s was created (want nothing written)", kt, dir)
		}
	}
	// An unknown type is refused even when a certificate exists and force is set.
	dir := filepath.Join(t.TempDir(), "tls")
	if err := genCert(dir, "", "", false); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(filepath.Join(dir, "tls.crt"))
	if err := genCert(dir, "", "p256", true); err == nil {
		t.Error("p256 accepted with force")
	}
	if after, _ := os.ReadFile(filepath.Join(dir, "tls.crt")); string(after) != string(before) {
		t.Error("existing certificate changed by a refused key type")
	}
}
