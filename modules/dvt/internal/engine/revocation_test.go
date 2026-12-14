package engine

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ocsp"
)

// The fixtures were recorded on 2026-12-14 against OpenSSL 3.5.10 s_server
// (testdata/revocation/cap.sh, mkpki.sh); this is a time inside every
// validity period they contain.
var fixtureNow = time.Date(2026, 12, 14, 18, 0, 0, 0, time.UTC)

func revFixture(t *testing.T, name string) RevocationProbeResult {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "revocation", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var r RevocationProbeResult
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func pkiFile(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "revocation", "pki", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func pkiCert(t *testing.T, name string) *x509.Certificate {
	t.Helper()
	p, _ := pem.Decode(pkiFile(t, name))
	c, err := x509.ParseCertificate(p.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// Verifies: DVT-SRS-182
func TestDecodeProbeRecorded(t *testing.T) {
	for _, c := range []struct {
		name, proto, leaf string
		staple            bool
	}{
		{"tls13-staple-good", "TLSv1.3", "CN=peer-good", true},
		{"tls13-staple-revoked", "TLSv1.3", "CN=peer-revoked", true},
		{"tls13-no-staple", "TLSv1.3", "CN=peer-good", false},
		{"tls12-staple-good", "TLSv1.2", "CN=peer-good", true},
		{"tls12-no-staple", "TLSv1.2", "CN=peer-good", false},
	} {
		pc, err := DecodeProbe(revFixture(t, c.name))
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if pc.Protocol != c.proto || len(pc.Chain) != 2 || pc.Chain[0].Subject.String() != c.leaf ||
			pc.Chain[1].Subject.String() != "CN=rev-inter" || (pc.Staple != nil) != c.staple {
			t.Errorf("%s: %s, %d certs, leaf %v, staple %t", c.name, pc.Protocol, len(pc.Chain), pc.Chain[0].Subject, pc.Staple != nil)
		}
	}
	// The staple is the exact response the server was given.
	pc, _ := DecodeProbe(revFixture(t, "tls13-staple-good"))
	if string(pc.Staple) != string(pkiFile(t, "good.ocsp.der")) {
		t.Error("TLS 1.3 staple differs from the response s_server stapled")
	}
	pc, _ = DecodeProbe(revFixture(t, "tls12-staple-good"))
	if string(pc.Staple) != string(pkiFile(t, "good.ocsp.der")) {
		t.Error("TLS 1.2 staple differs from the response s_server stapled")
	}
}

// Anything that does not add up exactly is an engine error; a failed
// verification is a TLS problem (ErrProbeTLS), never a result.
// Verifies: DVT-SRS-182
func TestDecodeProbeErrors(t *testing.T) {
	mod := func(name string, f func(r *RevocationProbeResult)) RevocationProbeResult {
		r := revFixture(t, name)
		f(&r)
		return r
	}
	flip := func(h string, i int, v string) string { return h[:2*i] + v + h[2*i+2:] }
	engineErr := map[string]RevocationProbeResult{
		"printed length wrong": mod("tls13-staple-good", func(r *RevocationProbeResult) { r.Messages[0].Length = "075d" }),
		"hex cut":              mod("tls13-staple-good", func(r *RevocationProbeResult) { r.Messages[0].Hex = r.Messages[0].Hex[:len(r.Messages[0].Hex)-2] }),
		"not hex":              mod("tls13-staple-good", func(r *RevocationProbeResult) { r.Messages[0].Hex = "zz" + r.Messages[0].Hex[2:] }),
		"header length wrong":  mod("tls13-staple-good", func(r *RevocationProbeResult) { r.Messages[0].Hex = flip(r.Messages[0].Hex, 3, "5d") }),
		"wrong type byte":      mod("tls13-staple-good", func(r *RevocationProbeResult) { r.Messages[0].Hex = flip(r.Messages[0].Hex, 0, "0c") }),
		"version mismatch":     mod("tls13-staple-good", func(r *RevocationProbeResult) { r.Messages[0].Version = "TLS 1.2" }),
		"two certificates":     mod("tls13-no-staple", func(r *RevocationProbeResult) { r.Messages = append(r.Messages, r.Messages[0]) }),
		"no certificate":       mod("tls13-no-staple", func(r *RevocationProbeResult) { r.Messages = nil }),
		"status in TLS 1.3": mod("tls13-no-staple", func(r *RevocationProbeResult) {
			s := revFixture(t, "tls12-staple-good").Messages[1]
			s.Version = "TLS 1.3"
			r.Messages = append(r.Messages, s)
		}),
		"staple not reported":   mod("tls13-staple-good", func(r *RevocationProbeResult) { r.OCSPLine = "no response sent" }),
		"staple reported, none": mod("tls12-no-staple", func(r *RevocationProbeResult) { r.OCSPLine = "present" }),
		"unknown OCSP line":     mod("tls12-no-staple", func(r *RevocationProbeResult) { r.OCSPLine = "maybe" }),
		"unknown protocol":      mod("tls12-no-staple", func(r *RevocationProbeResult) { r.Protocol = "TLSv1.1" }),
		"status type 2": mod("tls12-staple-good", func(r *RevocationProbeResult) {
			r.Messages[1].Hex = flip(r.Messages[1].Hex, 4, "02")
		}),
		"trailing bytes": mod("tls12-no-staple", func(r *RevocationProbeResult) {
			b, _ := hex.DecodeString(r.Messages[0].Hex)
			b = append(b, 0)
			n := len(b) - 4
			b[1], b[2], b[3] = byte(n>>16), byte(n>>8), byte(n)
			r.Messages[0].Hex, r.Messages[0].Length = hex.EncodeToString(b), fmt.Sprintf("%04x", len(b))
		}),
		"unknown message type": mod("tls12-no-staple", func(r *RevocationProbeResult) { r.Messages[0].Type = "ServerHello" }),
		"truncated":            mod("tls12-no-staple", func(r *RevocationProbeResult) { r.Truncated = true }),
		"did not run":          mod("tls12-no-staple", func(r *RevocationProbeResult) { r.Exit = nil }),
	}
	for name, r := range engineErr {
		if _, err := DecodeProbe(r); err == nil || errors.Is(err, ErrProbeTLS) {
			t.Errorf("%s: %v, want an engine error", name, err)
		}
	}
	tlsErr := map[string]RevocationProbeResult{
		"verification failed": mod("tls13-no-staple", func(r *RevocationProbeResult) { r.Verify = "62 (hostname mismatch)" }),
		"no verify line":      mod("tls13-no-staple", func(r *RevocationProbeResult) { r.Verify = "" }),
		"exit 1":              mod("tls13-no-staple", func(r *RevocationProbeResult) { one := 1; r.Exit = &one }),
		"timed out":           mod("tls13-no-staple", func(r *RevocationProbeResult) { r.TimedOut = true }),
	}
	for name, r := range tlsErr {
		if _, err := DecodeProbe(r); !errors.Is(err, ErrProbeTLS) {
			t.Errorf("%s: %v, want ErrProbeTLS", name, err)
		}
	}
}

func statuses(cs []CertRevocation) string {
	var s []string
	for _, c := range cs {
		s = append(s, c.Subject+"="+c.Status)
	}
	return strings.Join(s, ", ")
}

// Real OpenSSL-made CRL and OCSP responses (DVT-SRS-180, decision 33).
// Verifies: DVT-SRS-180
func TestCheckRevocationRecorded(t *testing.T) {
	root := pkiCert(t, "root.crt")
	crl := CRLFile{Name: "/pki/inter.crl", Data: pkiFile(t, "inter.crl")}
	run := func(name string, crls []CRLFile, now time.Time) []CertRevocation {
		pc, err := DecodeProbe(revFixture(t, name))
		if err != nil {
			t.Fatal(err)
		}
		return CheckRevocation(RevocationInput{Chain: pc.Chain, Staple: pc.Staple, Roots: []*x509.Certificate{root}, CRLs: crls, Now: now})
	}
	for _, c := range []struct {
		name   string
		crls   []CRLFile
		now    time.Time
		leaf   string
		inter  string
		chain  string
		detail string
	}{
		{"tls13-staple-good", nil, fixtureNow, RevGood, RevNoSource, RevNoSource, "OCSP status good"},
		{"tls13-staple-good", []CRLFile{crl}, fixtureNow, RevGood, RevNoSource, RevNoSource, ""},
		{"tls13-staple-revoked", nil, fixtureNow, RevRevoked, RevNoSource, RevRevoked, "OCSP status revoked"},
		{"tls12-no-staple", nil, fixtureNow, RevNoSource, RevNoSource, RevNoSource, ""},
		{"tls12-no-staple", []CRLFile{crl}, fixtureNow, RevGood, RevNoSource, RevNoSource, "not listed in a current CRL"},
		{"tls12-staple-good", nil, fixtureNow.Add(48 * time.Hour), RevUndetermined, RevNoSource, RevUndetermined, "OCSP response expired"},
		{"tls12-no-staple", []CRLFile{crl}, fixtureNow.Add(72 * time.Hour), RevUndetermined, RevNoSource, RevUndetermined, "CRL expired"},
	} {
		cs := run(c.name, c.crls, c.now)
		if len(cs) != 2 || cs[0].Status != c.leaf || cs[1].Status != c.inter || ChainStatus(cs) != c.chain {
			t.Errorf("%s %v: %s (chain %s), want leaf %s inter %s chain %s", c.name, c.now, statuses(cs), ChainStatus(cs), c.leaf, c.inter, c.chain)
			continue
		}
		if c.detail != "" && (len(cs[0].Sources) == 0 || !strings.HasPrefix(cs[0].Sources[0].Detail, c.detail)) {
			t.Errorf("%s: leaf sources %+v, want %q", c.name, cs[0].Sources, c.detail)
		}
	}
	// A revoked leaf with a CRL that lists it: revoked by both sources.
	pc, _ := DecodeProbe(revFixture(t, "tls13-staple-revoked"))
	cs := CheckRevocation(RevocationInput{Chain: pc.Chain, Staple: pc.Staple, Roots: []*x509.Certificate{root}, CRLs: []CRLFile{crl}, Now: fixtureNow})
	if cs[0].Status != RevRevoked || len(cs[0].Sources) != 2 || cs[0].Sources[1].Outcome != RevRevoked || cs[0].Sources[1].RevokedAt.IsZero() {
		t.Errorf("revoked leaf with CRL: %+v", cs[0])
	}
	// The good certificate's OCSP response stapled by a server presenting
	// the revoked certificate is a response for another certificate.
	cs = CheckRevocation(RevocationInput{Chain: pc.Chain, Staple: pkiFile(t, "good.ocsp.der"), Roots: []*x509.Certificate{root}, Now: fixtureNow})
	if cs[0].Status != RevUndetermined || !strings.Contains(cs[0].Sources[0].Detail, "OCSP response not usable") {
		t.Errorf("response for another certificate: %+v", cs[0])
	}
}

// genPKI is a Go-made PKI for the cases OpenSSL's tools do not easily make.
type genPKI struct {
	rootKey, interKey, respKey *ecdsa.PrivateKey
	root, inter, leaf, resp    *x509.Certificate
}

func newGenPKI(t *testing.T, respEKU bool) *genPKI {
	t.Helper()
	key := func() *ecdsa.PrivateKey {
		k, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	mk := func(tmpl, parent *x509.Certificate, pub *ecdsa.PublicKey, signer *ecdsa.PrivateKey) *x509.Certificate {
		if parent == nil {
			parent = tmpl // self-signed
		}
		der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, pub, signer)
		if err != nil {
			t.Fatal(err)
		}
		c, _ := x509.ParseCertificate(der)
		return c
	}
	g := &genPKI{rootKey: key(), interKey: key(), respKey: key()}
	nb, na := fixtureNow.Add(-time.Hour), fixtureNow.Add(48*time.Hour)
	g.root = mk(&x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "gen-root"}, NotBefore: nb, NotAfter: na,
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign}, nil, &g.rootKey.PublicKey, g.rootKey)
	rootTmpl := g.root
	g.inter = mk(&x509.Certificate{SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "gen-inter"}, NotBefore: nb, NotAfter: na,
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		CRLDistributionPoints: []string{"http://crl.test/root.crl"}}, rootTmpl, &g.interKey.PublicKey, g.rootKey)
	leafKey := key()
	g.leaf = mk(&x509.Certificate{SerialNumber: big.NewInt(3), Subject: pkix.Name{CommonName: "gen-leaf"}, NotBefore: nb, NotAfter: na,
		CRLDistributionPoints: []string{"http://crl.test/inter.crl", "ldap://crl.test/ignored"}, OCSPServer: []string{"http://ocsp.test/"},
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}, g.inter, &leafKey.PublicKey, g.interKey)
	respTmpl := &x509.Certificate{SerialNumber: big.NewInt(4), Subject: pkix.Name{CommonName: "gen-ocsp"}, NotBefore: nb, NotAfter: na}
	if respEKU {
		respTmpl.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageOCSPSigning}
	}
	g.resp = mk(respTmpl, g.inter, &g.respKey.PublicKey, g.interKey)
	return g
}

func (g *genPKI) ocspResp(t *testing.T, status int, serial int64, this, next time.Time) []byte {
	t.Helper()
	b, err := ocsp.CreateResponse(g.inter, g.resp, ocsp.Response{Status: status, SerialNumber: big.NewInt(serial), ThisUpdate: this, NextUpdate: next,
		RevokedAt: this, Certificate: g.resp}, g.respKey)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// ocspRespNoEKU is signed by a responder of the same PKI (issued by the
// leaf's issuer) whose certificate lacks the OCSP-signing EKU, so only the
// EKU check can reject it (RFC 6960 §4.2.2.2).
func (g *genPKI) ocspRespNoEKU(t *testing.T, serial int64, this, next time.Time) []byte {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.CreateCertificate(rand.Reader, &x509.Certificate{SerialNumber: big.NewInt(5), Subject: pkix.Name{CommonName: "gen-not-ocsp"},
		NotBefore: this.Add(-time.Hour), NotAfter: next.Add(time.Hour), ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}, g.inter, &k.PublicKey, g.interKey)
	if err != nil {
		t.Fatal(err)
	}
	rc, _ := x509.ParseCertificate(der)
	b, err := ocsp.CreateResponse(g.inter, rc, ocsp.Response{Status: ocsp.Good, SerialNumber: big.NewInt(serial), ThisUpdate: this, NextUpdate: next, Certificate: rc}, k)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (g *genPKI) crl(t *testing.T, issuer *x509.Certificate, key *ecdsa.PrivateKey, revoked []int64, this, next time.Time) []byte {
	t.Helper()
	tmpl := &x509.RevocationList{Number: big.NewInt(1), ThisUpdate: this, NextUpdate: next}
	for _, s := range revoked {
		tmpl.RevokedCertificateEntries = append(tmpl.RevokedCertificateEntries, x509.RevocationListEntry{SerialNumber: big.NewInt(s), RevocationTime: this})
	}
	b, err := x509.CreateRevocationList(rand.Reader, tmpl, issuer, key)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// Verifies: DVT-SRS-180
func TestCheckRevocationCases(t *testing.T) {
	g := newGenPKI(t, true)
	noEKU := newGenPKI(t, false)
	now, next := fixtureNow, fixtureNow.Add(24*time.Hour)
	chain := []*x509.Certificate{g.leaf, g.inter}
	roots := []*x509.Certificate{g.root}
	check := func(staple []byte, crls ...[]byte) CertRevocation {
		var fs []CRLFile
		for i, c := range crls {
			fs = append(fs, CRLFile{Name: "crl" + string(rune('0'+i)), Data: c})
		}
		return CheckRevocation(RevocationInput{Chain: chain, Staple: staple, Roots: roots, CRLs: fs, Now: now})[0]
	}
	for name, c := range map[string]struct {
		got    CertRevocation
		status string
		detail string
	}{
		"OCSP good":                    {check(g.ocspResp(t, ocsp.Good, 3, now, next)), RevGood, "OCSP status good"},
		"OCSP revoked":                 {check(g.ocspResp(t, ocsp.Revoked, 3, now, next)), RevRevoked, "OCSP status revoked"},
		"OCSP unknown":                 {check(g.ocspResp(t, ocsp.Unknown, 3, now, next)), RevUndetermined, "OCSP status unknown"},
		"OCSP for another certificate": {check(g.ocspResp(t, ocsp.Good, 99, now, next)), RevUndetermined, "OCSP response"},
		"OCSP without nextUpdate":      {check(g.ocspResp(t, ocsp.Good, 3, now, time.Time{})), RevUndetermined, "OCSP response has no nextUpdate"},
		"OCSP not yet valid":           {check(g.ocspResp(t, ocsp.Good, 3, now.Add(time.Hour), next)), RevUndetermined, "OCSP response not yet valid"},
		"OCSP responder without EKU":   {check(g.ocspRespNoEKU(t, 3, now, next)), RevUndetermined, "OCSP responder certificate lacks the OCSP-signing extended key usage"},
		"OCSP signed by another PKI":   {check(noEKU.ocspResp(t, ocsp.Good, 3, now, next)), RevUndetermined, "OCSP response not usable"},
		"OCSP garbage":                 {check([]byte("not ocsp")), RevUndetermined, "OCSP response not usable"},
		"CRL not listing":              {check(nil, g.crl(t, g.inter, g.interKey, []int64{7}, now, next)), RevGood, "not listed in a current CRL"},
		"CRL listing":                  {check(nil, g.crl(t, g.inter, g.interKey, []int64{3}, now, next)), RevRevoked, "listed in the CRL"},
		"CRL expired":                  {check(nil, g.crl(t, g.inter, g.interKey, nil, now.Add(-48*time.Hour), now.Add(-time.Hour))), RevUndetermined, "CRL expired"},
		"CRL expired but listing":      {check(nil, g.crl(t, g.inter, g.interKey, []int64{3}, now.Add(-48*time.Hour), now.Add(-time.Hour))), RevRevoked, "listed in the CRL"},
		"CRL signed by another key":    {check(nil, g.crl(t, g.inter, noEKU.interKey, nil, now, next)), RevUndetermined, "CRL signature not valid"},
		"CRL of another issuer only":   {check(nil, g.crl(t, g.root, g.rootKey, []int64{3}, now, next)), RevNoSource, ""},
		"staple good, CRL revoked":     {check(g.ocspResp(t, ocsp.Good, 3, now, next), g.crl(t, g.inter, g.interKey, []int64{3}, now, next)), RevRevoked, ""},
		"staple expired, CRL good":     {check(g.ocspResp(t, ocsp.Good, 3, now.Add(-48*time.Hour), now.Add(-time.Hour)), g.crl(t, g.inter, g.interKey, nil, now, next)), RevGood, ""},
		"no source":                    {check(nil), RevNoSource, ""},
		"PEM CRL file":                 {check(nil, pem.EncodeToMemory(&pem.Block{Type: "X509 CRL", Bytes: g.crl(t, g.inter, g.interKey, []int64{3}, now, next)})), RevRevoked, ""},
		"unreadable CRL file":          {check(nil, []byte("-----BEGIN X509 CRL-----\nAAAA\n-----END X509 CRL-----\n")), RevUndetermined, "CRL not readable"},
		"file without a CRL":           {check(nil, []byte("hello")), RevUndetermined, "CRL not readable"},
	} {
		if c.got.Status != c.status {
			t.Errorf("%s: %s %+v, want %s", name, c.got.Status, c.got.Sources, c.status)
			continue
		}
		if c.detail != "" && (len(c.got.Sources) == 0 || !strings.HasPrefix(c.got.Sources[0].Detail, c.detail)) {
			t.Errorf("%s: sources %+v, want detail %q", name, c.got.Sources, c.detail)
		}
	}
	// The intermediate is checked against a CRL of its issuer (the root,
	// found among the trust anchors).
	cs := CheckRevocation(RevocationInput{Chain: chain, Roots: roots, Now: now,
		CRLs: []CRLFile{{Name: "root.crl", Data: g.crl(t, g.root, g.rootKey, []int64{2}, now, next)}}})
	if len(cs) != 2 || cs[1].Status != RevRevoked || ChainStatus(cs) != RevRevoked {
		t.Errorf("revoked intermediate: %s", statuses(cs))
	}
	// Without its issuer an intermediate's CRL cannot be checked.
	cs = CheckRevocation(RevocationInput{Chain: chain, Now: now,
		CRLs: []CRLFile{{Name: "root.crl", Data: g.crl(t, g.root, g.rootKey, nil, now, next)}}})
	if cs[1].Status != RevUndetermined || !strings.Contains(cs[1].Sources[0].Detail, "issuer certificate not found") {
		t.Errorf("intermediate without issuer: %+v", cs[1])
	}
	// A self-signed certificate the server sends along is not checked.
	cs = CheckRevocation(RevocationInput{Chain: []*x509.Certificate{g.leaf, g.inter, g.root}, Roots: roots, Now: now})
	if len(cs) != 2 {
		t.Errorf("root checked: %s", statuses(cs))
	}
}

// Lookups go one at a time to the URLs in the certificate only (no other
// scheme), with no credentials (the Fetcher has none to give), and every
// failure leaves the status undetermined (DVT-SRS-181).
// Verifies: DVT-SRS-180, DVT-SRS-181
func TestRevocationLookups(t *testing.T) {
	g := newGenPKI(t, true)
	now, next := fixtureNow, fixtureNow.Add(24*time.Hour)
	ok := func(b []byte) FetchResult {
		return FetchResult{Status: 200, Size: int64(len(b)), BodyB64: base64.StdEncoding.EncodeToString(b)}
	}
	type call struct{ url, method, ctype, accept string }
	var calls []call
	fetch := func(answers map[string]FetchResult) Fetcher {
		calls = nil
		return func(url, method string, body []byte, ctype, accept string) (FetchResult, error) {
			calls = append(calls, call{url, method, ctype, accept})
			if method == "POST" {
				if _, err := ocsp.ParseRequest(body); err != nil {
					t.Errorf("OCSP request not parseable: %v", err)
				}
			}
			r, found := answers[url]
			if !found {
				return FetchResult{Error: "connection refused"}, nil
			}
			return r, nil
		}
	}
	good := map[string]FetchResult{
		"http://crl.test/inter.crl": ok(g.crl(t, g.inter, g.interKey, nil, now, next)),
		"http://ocsp.test/":         ok(g.ocspResp(t, ocsp.Good, 3, now, next)),
		"http://crl.test/root.crl":  ok(g.crl(t, g.root, g.rootKey, nil, now, next)),
	}
	cs := CheckRevocation(RevocationInput{Chain: []*x509.Certificate{g.leaf, g.inter}, Roots: []*x509.Certificate{g.root}, Fetch: fetch(good), Now: now})
	if ChainStatus(cs) != RevGood || len(cs[0].Sources) != 2 || len(cs[1].Sources) != 1 {
		t.Fatalf("all lookups good: %s %+v", statuses(cs), cs)
	}
	want := []call{
		{"http://crl.test/inter.crl", "GET", "", "application/pkix-crl"},
		{"http://ocsp.test/", "POST", "application/ocsp-request", "application/ocsp-response"},
		{"http://crl.test/root.crl", "GET", "", "application/pkix-crl"},
	}
	if len(calls) != len(want) {
		t.Fatalf("calls %+v, want %+v (ldap URL must be skipped)", calls, want)
	}
	for i := range want {
		if calls[i] != want[i] {
			t.Errorf("call %d: %+v, want %+v", i, calls[i], want[i])
		}
	}
	for name, ans := range map[string]map[string]FetchResult{
		"unreachable":   {},
		"HTTP 404":      {"http://crl.test/inter.crl": {Status: 404, Error: "HTTP 404"}, "http://ocsp.test/": {Status: 404, Error: "HTTP 404"}},
		"size mismatch": {"http://crl.test/inter.crl": {Status: 200, Size: 5, BodyB64: "AAAA"}, "http://ocsp.test/": {Status: 200, Size: 9, BodyB64: "AAAA"}},
		"oversize":      {"http://crl.test/inter.crl": {Status: 200, Truncated: true, Error: "response larger than 10 bytes"}},
		"redirect":      {"http://ocsp.test/": {Status: 302, Redirect: "http://elsewhere/", Error: "redirect to http://elsewhere/ not followed"}},
	} {
		cs := CheckRevocation(RevocationInput{Chain: []*x509.Certificate{g.leaf, g.inter}, Roots: []*x509.Certificate{g.root}, Fetch: fetch(ans), Now: now})
		if cs[0].Status != RevUndetermined {
			t.Errorf("%s: leaf %s %+v", name, cs[0].Status, cs[0].Sources)
		}
		for _, s := range cs[0].Sources {
			if s.Outcome != RevUndetermined || !strings.HasPrefix(s.Detail, "lookup failed") {
				t.Errorf("%s: source %+v", name, s)
			}
		}
	}
	// A revoked answer from a lookup fails the leaf.
	rev := map[string]FetchResult{"http://ocsp.test/": ok(g.ocspResp(t, ocsp.Revoked, 3, now, next))}
	if cs := CheckRevocation(RevocationInput{Chain: []*x509.Certificate{g.leaf}, Roots: []*x509.Certificate{g.inter}, Fetch: fetch(rev), Now: now}); cs[0].Status != RevRevoked {
		t.Errorf("revoked by OCSP lookup: %+v", cs[0])
	}
	_ = crypto.SHA256
}
