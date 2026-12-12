package main

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Key types for -gen-cert (DCM-SRS-103). P-384 and RSA-3072 are the interim
// classical choices of the SDP cryptography rule (SDP §4.2): no P-256 and no
// RSA below 3072 bits. Both are signed with SHA-384.
const (
	certKeyP384    = "p384"
	certKeyRSA3072 = "rsa3072"
)

// checkCertKeyType refuses any key type other than p384 (or empty, meaning
// p384) and rsa3072.
func checkCertKeyType(keyType string) error {
	switch keyType {
	case "", certKeyP384, certKeyRSA3072:
		return nil
	}
	return fmt.Errorf("unknown key type %q (use %s or %s)", keyType, certKeyP384, certKeyRSA3072)
}

// newCertKey returns a key of the requested type and the signature
// algorithm for the self-signed certificate.
func newCertKey(keyType string) (crypto.Signer, x509.SignatureAlgorithm, error) {
	if err := checkCertKeyType(keyType); err != nil {
		return nil, 0, err
	}
	switch keyType {
	case "", certKeyP384:
		k, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
		return k, x509.ECDSAWithSHA384, err
	case certKeyRSA3072:
		k, err := rsa.GenerateKey(rand.Reader, 3072)
		return k, x509.SHA384WithRSA, err
	}
	return nil, 0, fmt.Errorf("unknown key type %q", keyType) // unreachable after checkCertKeyType
}

// genCert writes a self-signed certificate and key (tls.crt, tls.key) to dir,
// for installs that choose "self-signed" TLS. hosts lists DNS names and IP
// addresses for the certificate; the machine's hostname and localhost are
// always included. keyType is p384 (default) or rsa3072. Existing files are
// kept unless force is set, so re-running the installer doesn't change a
// certificate peers may have pinned.
func genCert(dir, hosts, keyType string, force bool) error {
	crt, key := filepath.Join(dir, "tls.crt"), filepath.Join(dir, "tls.key")
	// Check the key type before anything else, so a typo never leaves a
	// half-written or default certificate behind (DCM-SRS-103).
	if err := checkCertKeyType(keyType); err != nil {
		return err
	}
	if !force {
		if _, err := os.Stat(crt); err == nil {
			fmt.Println("certificate exists, kept:", crt)
			return nil
		}
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	priv, sigAlg, err := newCertKey(keyType)
	if err != nil {
		return err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return err
	}
	hn, _ := os.Hostname()
	tmpl := x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "LibreDCM " + hn, Organization: []string{"Libre RWS"}},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().AddDate(0, 0, 825),
		SignatureAlgorithm:    sigAlg,
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		BasicConstraintsValid: true,
	}
	for _, h := range append(strings.Split(hosts, ","), hn, "localhost", "127.0.0.1") {
		h = strings.TrimSpace(h)
		if h == "" {
			continue
		}
		if ip := net.ParseIP(h); ip != nil {
			tmpl.IPAddresses = append(tmpl.IPAddresses, ip)
		} else {
			tmpl.DNSNames = append(tmpl.DNSNames, h)
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, priv.Public(), priv)
	if err != nil {
		return err
	}
	kb, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return err
	}
	if err := os.WriteFile(key, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: kb}), 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(crt, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644); err != nil { // #nosec G306 -- public certificate; the key is written 0600
		return err
	}
	fmt.Println("self-signed certificate written:", crt)
	return nil
}
