//go:build engines

// Certificate revocation positive controls with the real worker and the
// real openssl tool (card L4e, issue #67): an OpenSSL 3.5 s_server that
// staples an OCSP response (-status_file), and a recording HTTP server
// that serves the CRL and answers OCSP requests and records every request
// it gets. Runs in the LibreDVT test image only (DVT-SRS-180…-182).
package runner

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ocsp"

	"github.com/mulcahyio/libre-rws/modules/dvt/internal/engine"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/fakepeer"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/result"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/store"
)

// revPKI is a P-384 root, intermediate, OCSP responder and two leaves
// (good, serial 10; revoked, serial 11) whose CRL distribution point and
// OCSP URL name the recording server.
type revPKI struct {
	dir                        string
	root, inter, resp          *x509.Certificate
	rootKey, interKey, respKey *ecdsa.PrivateKey
	caFile, interFile          string
	good, revoked              *fakepeer.Leaf
	goodCert, revokedCert      *x509.Certificate
	crlURL, ocspURL            string
}

// revServer records every revocation request it is sent.
type revServer struct {
	srv       *httptest.Server
	mu        sync.Mutex
	reqs      []string // "METHOD path"
	headers   []http.Header
	inFlight  atomic.Int32
	maxFlight atomic.Int32
	crl       []byte
	ocspFn    func(req *ocsp.Request) []byte
	oversize  bool
}

func (s *revServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	n := s.inFlight.Add(1)
	defer s.inFlight.Add(-1)
	for m := s.maxFlight.Load(); n > m && !s.maxFlight.CompareAndSwap(m, n); m = s.maxFlight.Load() {
	}
	time.Sleep(50 * time.Millisecond) // so overlapping requests would be seen
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	s.mu.Lock()
	s.reqs = append(s.reqs, r.Method+" "+r.URL.Path)
	s.headers = append(s.headers, r.Header.Clone())
	s.mu.Unlock()
	switch {
	case r.URL.Path == "/redirect.crl":
		http.Redirect(w, r, "/inter.crl", http.StatusFound)
	case r.URL.Path == "/inter.crl" && s.oversize:
		w.Header().Set("Content-Type", "application/pkix-crl")
		_, _ = w.Write(make([]byte, 2<<20))
	case r.URL.Path == "/inter.crl":
		w.Header().Set("Content-Type", "application/pkix-crl")
		_, _ = w.Write(s.crl)
	case r.URL.Path == "/ocsp" && r.Method == http.MethodPost:
		req, err := ocsp.ParseRequest(body)
		if err != nil || s.ocspFn == nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/ocsp-response")
		_, _ = w.Write(s.ocspFn(req))
	default:
		http.NotFound(w, r)
	}
}

func newRevPKI(t *testing.T, base string) *revPKI {
	t.Helper()
	key := func() *ecdsa.PrivateKey {
		k, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	now := time.Now()
	nb, na := now.Add(-time.Hour), now.Add(24*time.Hour)
	mk := func(tmpl, parent *x509.Certificate, pub *ecdsa.PublicKey, signer *ecdsa.PrivateKey) *x509.Certificate {
		if parent == nil {
			parent = tmpl
		}
		der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, pub, signer)
		if err != nil {
			t.Fatal(err)
		}
		c, _ := x509.ParseCertificate(der)
		return c
	}
	p := &revPKI{dir: t.TempDir(), rootKey: key(), interKey: key(), respKey: key(),
		crlURL: base + "/inter.crl", ocspURL: base + "/ocsp"}
	p.root = mk(&x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "L4e root"}, NotBefore: nb, NotAfter: na,
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign}, nil, &p.rootKey.PublicKey, p.rootKey)
	p.inter = mk(&x509.Certificate{SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "L4e intermediate"}, NotBefore: nb, NotAfter: na,
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign}, p.root, &p.interKey.PublicKey, p.rootKey)
	p.resp = mk(&x509.Certificate{SerialNumber: big.NewInt(3), Subject: pkix.Name{CommonName: "L4e OCSP"}, NotBefore: nb, NotAfter: na,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageOCSPSigning}}, p.inter, &p.respKey.PublicKey, p.interKey)
	write := func(name string, blocks ...*pem.Block) string {
		f := filepath.Join(p.dir, name)
		var b []byte
		for _, x := range blocks {
			b = append(b, pem.EncodeToMemory(x)...)
		}
		if err := os.WriteFile(f, b, 0o600); err != nil {
			t.Fatal(err)
		}
		return f
	}
	p.caFile = write("root.pem", &pem.Block{Type: "CERTIFICATE", Bytes: p.root.Raw})
	p.interFile = write("inter.pem", &pem.Block{Type: "CERTIFICATE", Bytes: p.inter.Raw})
	leaf := func(name string, serial int64) (*fakepeer.Leaf, *x509.Certificate) {
		k := key()
		c := mk(&x509.Certificate{SerialNumber: big.NewInt(serial), Subject: pkix.Name{CommonName: "peer-" + name}, NotBefore: nb, NotAfter: na,
			IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, KeyUsage: x509.KeyUsageDigitalSignature,
			ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, CRLDistributionPoints: []string{p.crlURL},
			OCSPServer: []string{p.ocspURL}}, p.inter, &k.PublicKey, p.interKey)
		kd, err := x509.MarshalECPrivateKey(k)
		if err != nil {
			t.Fatal(err)
		}
		return &fakepeer.Leaf{
			CertFile: write(name+".pem", &pem.Block{Type: "CERTIFICATE", Bytes: c.Raw}),
			KeyFile:  write(name+".key", &pem.Block{Type: "EC PRIVATE KEY", Bytes: kd}),
		}, c
	}
	p.good, p.goodCert = leaf("good", 10)
	p.revoked, p.revokedCert = leaf("revoked", 11)
	return p
}

func (p *revPKI) ocspFor(t *testing.T, serial *big.Int, status int, this, next time.Time) []byte {
	t.Helper()
	b, err := ocsp.CreateResponse(p.inter, p.resp, ocsp.Response{Status: status, SerialNumber: serial,
		ThisUpdate: this, NextUpdate: next, RevokedAt: this, Certificate: p.resp}, p.respKey)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (p *revPKI) crl(t *testing.T, revoked []int64, this, next time.Time) []byte {
	t.Helper()
	tmpl := &x509.RevocationList{Number: big.NewInt(1), ThisUpdate: this, NextUpdate: next}
	for _, s := range revoked {
		tmpl.RevokedCertificateEntries = append(tmpl.RevokedCertificateEntries, x509.RevocationListEntry{SerialNumber: big.NewInt(s), RevocationTime: this})
	}
	b, err := x509.CreateRevocationList(rand.Reader, tmpl, p.inter, p.interKey)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// startRevocationEnv starts the recording server and the PKI pointing at it.
func startRevocationEnv(t *testing.T) (*revPKI, *revServer) {
	t.Helper()
	rs := &revServer{}
	rs.srv = httptest.NewServer(rs)
	t.Cleanup(rs.srv.Close)
	p := newRevPKI(t, rs.srv.URL)
	now := time.Now()
	rs.crl = p.crl(t, []int64{11}, now.Add(-time.Minute), now.Add(time.Hour))
	rs.ocspFn = func(req *ocsp.Request) []byte {
		st := ocsp.Good
		if req.SerialNumber.Int64() == 11 {
			st = ocsp.Revoked
		}
		return p.ocspFor(t, req.SerialNumber, st, now.Add(-time.Minute), now.Add(time.Hour))
	}
	return p, rs
}

func revRealTarget(t *testing.T, p *revPKI, port int, policy, lookups string, crlFiles ...string) *store.Target {
	t.Helper()
	tg := &store.Target{Name: "t", Class: store.Lab, Host: "127.0.0.1", Port: port, CalledAET: "SSERVER", CallingAET: "LIBREDVT",
		TLS: &store.TLS{CAFile: p.caFile, Revocation: policy, RevocationLookups: lookups, CRLFiles: crlFiles}}
	if err := tg.Normalize(); err != nil {
		t.Fatal(err)
	}
	return tg
}

// runRevReal runs a one-step tls_pq plan (it has no own connection the
// revocation result is applied to) and returns the run's revocation record.
func runRevReal(t *testing.T, tg *store.Target) *result.Revocation {
	t.Helper()
	rn := &Runner{Engines: realEngines(t), WorkDir: t.TempDir(), Version: "0.3.0-dev"}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	r := rn.Run(ctx, "id", setup(t, "name: rev\ntarget: t\nsteps:\n  - {id: pq, type: tls_pq, level: compatible}\n"), tg, nil)
	if r.Revocation == nil {
		t.Fatalf("no revocation record: %+v", r)
	}
	return r.Revocation
}

func (s *revServer) seen() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.reqs...)
}

func (s *revServer) reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reqs = nil // headers are kept for the whole test
}

// Verifies: DVT-SRS-180, DVT-SRS-181, DVT-SRS-182
func TestRealRevocation(t *testing.T) {
	p, rs := startRevocationEnv(t)
	now := time.Now()
	staple := func(c *x509.Certificate, st int) string {
		f := filepath.Join(p.dir, c.Subject.CommonName+".ocsp")
		if err := os.WriteFile(f, p.ocspFor(t, c.SerialNumber, st, now.Add(-time.Minute), now.Add(time.Hour)), 0o600); err != nil {
			t.Fatal(err)
		}
		return f
	}
	crlFile := filepath.Join(p.dir, "inter.crl")
	if err := os.WriteFile(crlFile, rs.crl, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name            string
		leaf            *fakepeer.Leaf
		sargs           []string
		policy, lookups string
		crls            []string
		status          string
		stapled         bool
		requests        []string
		leafSrc         string // the leaf's sources, kind:outcome joined
	}{
		{"good, stapled", p.good, []string{"-status_file", staple(p.goodCert, ocsp.Good)}, "", "", nil, "no_source", true, nil, "stapled_ocsp:good"},
		{"revoked, stapled", p.revoked, []string{"-status_file", staple(p.revokedCert, ocsp.Revoked)}, "", "", nil, "revoked", true, nil, "stapled_ocsp:revoked"},
		{"revoked, TLS 1.2 stapled", p.revoked, []string{"-tls1_2", "-status_file", staple(p.revokedCert, ocsp.Revoked)}, "", "", nil, "revoked", true, nil, "stapled_ocsp:revoked"},
		// compresses its certificates for a client that allows it (RFC 8879), like Java 27
		{"revoked, stapled, compressing server", p.revoked, []string{"-cert_comp", "-status_file", staple(p.revokedCert, ocsp.Revoked)}, "", "", nil, "revoked", true, nil, "stapled_ocsp:revoked"},
		{"good, no source", p.good, nil, "", "", nil, "no_source", false, nil, ""},
		{"revoked, CRL file", p.revoked, nil, "", "", []string{crlFile}, "revoked", false, nil, "crl_file:revoked"},
		{"good, CRL file", p.good, nil, "", "", []string{crlFile}, "no_source", false, nil, "crl_file:good"},
		{"revoked, lookups", p.revoked, nil, "", store.LookupsAllowed, nil, "revoked", false, []string{"GET /inter.crl", "POST /ocsp"}, "crl_lookup:revoked ocsp_lookup:revoked"},
		{"good, lookups", p.good, nil, store.RevRequire, store.LookupsAllowed, nil, "no_source", false, []string{"GET /inter.crl", "POST /ocsp"}, "crl_lookup:good ocsp_lookup:good"},
		{"off", p.revoked, []string{"-status_file", staple(p.revokedCert, ocsp.Revoked)}, store.RevOff, store.LookupsAllowed, nil, "off", false, nil, ""},
	} {
		rs.reset()
		s := startSServer(t, c.leaf, append([]string{"-cert_chain", p.interFile}, c.sargs...)...)
		rv := runRevReal(t, revRealTarget(t, p, s.port, c.policy, c.lookups, c.crls...))
		got := rv.Status
		// The intermediate has no source of its own here (its issuer is the
		// root, which publishes nothing), so a good leaf leaves the chain at
		// no_source: the leaf's own status is checked below.
		if got != c.status || rv.Stapled != c.stapled {
			t.Errorf("%s: status %s, stapled %t (%s); want %s, %t", c.name, got, rv.Stapled, rv.Detail, c.status, c.stapled)
			continue
		}
		if c.policy == store.RevOff {
			if len(rv.Certificates) != 0 || len(rs.seen()) != 0 {
				t.Errorf("off: checked anyway: %+v %v", rv.Certificates, rs.seen())
			}
			continue
		}
		if len(rv.Certificates) != 2 || rv.Certificates[1].Subject != "CN=L4e intermediate" || rv.Certificates[1].Status != "no_source" {
			t.Errorf("%s: certificates %+v", c.name, rv.Certificates)
			continue
		}
		var srcs []string
		for _, x := range rv.Certificates[0].Sources {
			srcs = append(srcs, x.Kind+":"+x.Outcome)
			if x.Outcome != "undetermined" && x.NextUpdate.IsZero() {
				t.Errorf("%s: %s without validity times", c.name, x.Kind)
			}
		}
		if strings.Join(srcs, " ") != c.leafSrc {
			t.Errorf("%s: leaf sources %v, want %s", c.name, srcs, c.leafSrc)
		}
		if strings.Join(rs.seen(), ",") != strings.Join(c.requests, ",") {
			t.Errorf("%s: requests %v, want %v", c.name, rs.seen(), c.requests)
		}
		if len(rv.Fetches) != len(c.requests) {
			t.Errorf("%s: %d lookups recorded, %d made", c.name, len(rv.Fetches), len(c.requests))
		}
	}
	// Nothing a lookup carries identifies the client (DVT-SRS-181), and
	// lookups are made one at a time.
	rs.mu.Lock()
	if len(rs.headers) != 4 {
		t.Errorf("%d lookups recorded over the test, want 4", len(rs.headers))
	}
	for _, h := range rs.headers {
		if h.Get("Authorization") != "" || h.Get("Cookie") != "" {
			t.Errorf("lookup carried credentials: %v", h)
		}
	}
	rs.mu.Unlock()
	if m := rs.maxFlight.Load(); m != 1 {
		t.Errorf("%d lookups at once", m)
	}
}

// Failing lookups leave the status undetermined: warn under check, fail
// under require; a redirect is not followed; an oversize CRL names the
// limit (DVT-SRS-181, DVT-SRS-154).
// Verifies: DVT-SRS-180, DVT-SRS-181
func TestRealRevocationLookupFailures(t *testing.T) {
	p, rs := startRevocationEnv(t)
	cfg := realEngines(t)
	ctx := context.Background()
	fr, _, err := cfg.Fetch(ctx, rs.srv.URL+"/redirect.crl", "GET", nil, "", "application/pkix-crl", 1<<20, 10*time.Second)
	if err != nil || fr.Status != 302 || !strings.Contains(fr.Error, "not followed") || fr.BodyB64 != "" {
		t.Errorf("redirect: %+v %v", fr, err)
	}
	if got := rs.seen(); len(got) != 1 {
		t.Errorf("redirect followed: %v", got)
	}
	rs.oversize = true
	fr, _, err = cfg.Fetch(ctx, rs.srv.URL+"/inter.crl", "GET", nil, "", "application/pkix-crl", 1<<20, 10*time.Second)
	if err != nil || !fr.Truncated || fr.Error != "response larger than 1048576 bytes" || fr.BodyB64 != "" {
		t.Errorf("oversize: %+v %v", fr, err)
	}
	fr, _, err = cfg.Fetch(ctx, "file:///etc/passwd", "GET", nil, "", "application/pkix-crl", 1<<20, 10*time.Second)
	if err != nil || !strings.HasPrefix(fr.Error, "refused") {
		t.Errorf("file URL: %+v %v", fr, err)
	}
	rs.oversize = false

	// The responder and the CRL server go away: status undetermined.
	rs.srv.Close()
	for policy, want := range map[string]result.Verdict{"": result.PassWithWarnings, store.RevRequire: result.Fail} {
		s := startSServer(t, p.good, "-cert_chain", p.interFile)
		tg := revRealTarget(t, p, s.port, policy, store.LookupsAllowed)
		rv := runRevReal(t, tg)
		if rv.Status != "undetermined" || len(rv.Fetches) != 2 || rv.Fetches[0].Error == "" {
			t.Errorf("unreachable, policy %q: %+v", policy, rv)
		}
		outcome, _ := revocationOutcome(rv, rv.LeafSHA256)
		if (want == result.Fail) != (outcome == result.AssertFail) || (want == result.PassWithWarnings) != (outcome == result.AssertWarn) {
			t.Errorf("unreachable, policy %q: outcome %s", policy, outcome)
		}
	}

	// A probe handshake that does not verify leaves the status
	// undetermined and names why.
	s := startSServer(t, p.good, "-cert_chain", p.interFile)
	tg := revRealTarget(t, p, s.port, "", "")
	tg.TLS.ServerName = "not-this-host.test"
	rv := runRevReal(t, tg)
	if rv.Status != "undetermined" || !strings.Contains(rv.Detail, "revocation probe handshake failed") {
		t.Errorf("unverified probe: %+v", rv)
	}
	_ = engine.RevGood
}
