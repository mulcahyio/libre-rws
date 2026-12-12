package fakepeer

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/x509"
	"testing"
)

// The synthetic PKI uses P-384 unless a test asks for another algorithm
// (SDP §4.2, issue #56); the flagged algorithms exist only as positive
// controls.
func TestPKIDefaultsToP384AndOffersKeyAlgorithms(t *testing.T) {
	p, err := NewPKI(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range []*Authority{p.Root, p.Inter, p.OtherCA} {
		if k, ok := a.Cert.PublicKey.(*ecdsa.PublicKey); !ok || k.Curve != elliptic.P384() {
			t.Errorf("authority %s: key %T, want P-384", a.Cert.Subject.CommonName, a.Cert.PublicKey)
		}
	}
	check := map[string]func(any) bool{
		"":         func(k any) bool { e, ok := k.(*ecdsa.PublicKey); return ok && e.Curve == elliptic.P384() },
		KeyP384:    func(k any) bool { e, ok := k.(*ecdsa.PublicKey); return ok && e.Curve == elliptic.P384() },
		KeyRSA3072: func(k any) bool { r, ok := k.(*rsa.PublicKey); return ok && r.N.BitLen() == 3072 },
		KeyP256:    func(k any) bool { e, ok := k.(*ecdsa.PublicKey); return ok && e.Curve == elliptic.P256() },
		KeyRSA2048: func(k any) bool { r, ok := k.(*rsa.PublicKey); return ok && r.N.BitLen() == 2048 },
		KeyEd25519: func(k any) bool { _, ok := k.(ed25519.PublicKey); return ok },
	}
	for alg, ok := range check {
		l, err := p.Issue("leaf-"+alg, LeafOpts{Issuer: p.Root, CN: "x", DNS: []string{"x.test"}, KeyAlg: alg})
		if err != nil {
			t.Fatalf("%q: %v", alg, err)
		}
		c := l.TLS.Leaf
		if c == nil {
			c = mustParse(t, l.DER)
		}
		if !ok(c.PublicKey) {
			t.Errorf("%q: leaf key %T", alg, c.PublicKey)
		}
		if err := c.CheckSignatureFrom(p.Root.Cert); err != nil {
			t.Errorf("%q: not signed by the root: %v", alg, err)
		}
	}
	if _, err := p.Issue("bad", LeafOpts{Issuer: p.Root, CN: "x", KeyAlg: "dsa"}); err == nil {
		t.Error("unknown key algorithm accepted")
	}
}

func mustParse(t *testing.T, der []byte) *x509.Certificate {
	t.Helper()
	c, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return c
}
