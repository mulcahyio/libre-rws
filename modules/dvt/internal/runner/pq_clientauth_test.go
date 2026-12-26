package runner

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/mulcahyio/libre-rws/modules/dvt/internal/engine"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/fakepeer"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/result"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/store"
)

// mtls is a hybrid server that requires a client certificate: TLS 1.3
// offers get one recorded answer, the tls12 offer another.
func mtls(tls13, tls12 string) server {
	return server{"default": tls13, "classical": "refused-alert40", "pq": tls13, "cnsa": "cnsa-refused-by-default-server", "tls12": tls12}
}

// A client the target rejects fails the step at every level, with the key
// exchange reported separately; an accepted one changes nothing.
//
// Verifies: DVT-SRS-171
func TestTLSPQClientAuth(t *testing.T) {
	for _, tc := range []struct {
		name string
		sv   server
		pass bool
		want []string // every outcome that is not a pass
	}{
		{"accepted", mtls("mtls-accepted", "refused-alert40"), true, nil},
		{"accepted without a ticket", mtls("mtls-accepted-no-ticket", "refused-alert40"), true, nil},
		{"untrusted certificate, TLS 1.3 only", mtls("mtls-rejected-untrusted", "tls12-refused-tls13-only"), false, []string{
			"tls_pq.client_certificate: rejected: the target ended the connection after the handshake (TLS alert 48, unknown_ca)",
			"tls_pq.client_certificate: rejected: the target ended the connection after the handshake (TLS alert 48, unknown_ca)"}},
		{"no certificate, TLS 1.3 only", mtls("mtls-rejected-missing", "tls12-refused-tls13-only"), false, []string{
			"tls_pq.client_certificate: rejected: the target ended the connection after the handshake (TLS alert 116, certificate_required)",
			"tls_pq.client_certificate: rejected: the target ended the connection after the handshake (TLS alert 116, certificate_required)"}},
		{"untrusted certificate, only TLS 1.2 rejects", mtls("mtls-accepted", "mtls-tls12-rejected-untrusted"), false, []string{
			"tls_pq.client_certificate: rejected: the target ended the handshake after it asked for a client certificate (TLS alert 48, unknown_ca)"}},
	} {
		for _, level := range []string{"compatible", "pq-preferred"} {
			s := runPQ(t, tc.sv.fake(t, nil), level, "").Steps[0]
			if s.Verdict.Passed() != tc.pass {
				t.Errorf("%s at %s: verdict %s: %v", tc.name, level, s.Verdict, failedAssertions(s))
			}
			if got := failedAssertions(s); strings.Join(got, "\n") != strings.Join(tc.want, "\n") {
				t.Errorf("%s at %s: outcomes\n%s\nwant\n%s", tc.name, level, strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
			}
			if s.Evidence.Exchanges[0].Probe.Group != "X25519MLKEM768" {
				t.Errorf("%s at %s: the negotiated group was lost: %+v", tc.name, level, s.Evidence.Exchanges[0].Probe)
			}
		}
	}
	// A client-certificate rejection on TLS 1.2 is not a refusal of TLS 1.2.
	s := runPQ(t, mtls("mtls-accepted", "mtls-tls12-rejected-missing").fake(t, nil), "pq-required", "").Steps[0]
	if got := strings.Join(failedAssertions(s), "\n"); s.Verdict.Passed() || !strings.Contains(got, "tls_pq.tls12_refused: problem") {
		t.Errorf("TLS 1.2 rejection credited as a refusal: %s\n%s", s.Verdict, got)
	}
	// Servers that ask for no certificate get no such assertion.
	s = runPQ(t, default35.fake(t, nil), "compatible", "").Steps[0]
	for _, a := range s.Evidence.Assertions {
		if a.ID == "tls_pq.client_certificate" {
			t.Errorf("assertion about a certificate the target never asked for: %+v", a)
		}
	}
	// Another probe's problem does not hide the rejection.
	sv := mtls("mtls-rejected-untrusted", "refused-alert40")
	sv["cnsa"] = "connect-refused"
	s = runPQ(t, sv.fake(t, nil), "compatible", "").Steps[0]
	if got := strings.Join(failedAssertions(s), "\n"); !strings.Contains(got, "tls_pq.client_certificate: rejected") || !strings.Contains(got, "problem") {
		t.Errorf("rejection hidden by another probe's problem:\n%s", got)
	}
}

// The configured client certificate's subject and algorithms are in the
// evidence and messages, for the step and Endpoint identity; an unreadable
// file fails the step before any probe.
//
// Verifies: DVT-SRS-172, DVT-SRS-170
func TestTLSPQClientCertificateReported(t *testing.T) {
	pki, err := fakepeer.NewPKI(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	l, err := pki.Issue("client", fakepeer.LeafOpts{Issuer: pki.Root, CN: "modality-7", Client: true, KeyAlg: fakepeer.KeyP256})
	if err != nil {
		t.Fatal(err)
	}
	tg := lab()
	tg.TLS = &store.TLS{MinVersion: "1.2", CAFile: pki.Root.File, MoveClientCert: "required", ClientCertFile: l.CertFile, ClientKeyFile: l.KeyFile}
	f := mtls("mtls-rejected-untrusted", "tls12-refused-tls13-only").fake(t, nil)
	run := func() *result.Run {
		return (&Runner{Engines: f, WorkDir: t.TempDir(), Version: "test"}).Run(context.Background(), "r1", pqPlan(t, "compatible", ""), tg, nil)
	}
	r := run()
	s := r.Steps[0]
	if s.Verdict != result.Fail {
		t.Fatalf("verdict %s", s.Verdict)
	}
	for _, x := range s.Evidence.Exchanges {
		if c := x.Probe.ClientCertificate; c == nil || !strings.Contains(c.Subject, "CN=modality-7") || c.Key != "EC P-256" || c.Signature == "" || c.SHA256 == "" {
			t.Fatalf("probe %s: client certificate %+v", x.Probe.Offer, c)
		}
	}
	if m := strings.Join(s.Messages, "\n"); !strings.Contains(m, "client certificate offered: ") || !strings.Contains(m, "CN=modality-7") ||
		!strings.Contains(m, "the client certificate: rejected, ") {
		t.Errorf("messages:\n%s", m)
	}
	if ip := r.IdentityProbe; ip == nil || ip.Probe == nil || ip.Probe.ClientAuth != engine.ClientAuthRejected || ip.Probe.ClientCertificate == nil {
		t.Errorf("Endpoint identity probe: %+v", ip)
	}
	if err := os.WriteFile(l.CertFile, []byte("not a certificate"), 0o600); err != nil {
		t.Fatal(err)
	}
	r = run()
	if s = r.Steps[0]; s.Verdict.Passed() || (s.Evidence != nil && len(s.Evidence.Exchanges) != 0) {
		t.Errorf("unreadable client certificate: %s, %v", s.Verdict, failedAssertions(s))
	}
	// Checked again where the probe reads it, so it can never be left out
	// of the report silently.
	if c, err := clientCertInfo(engine.PQTarget{TLS: &engine.TLS{ClientCert: l.CertFile}}); err == nil {
		t.Errorf("unreadable client certificate read as %+v", c)
	}
	if c, err := clientCertInfo(engine.PQTarget{TLS: &engine.TLS{}}); err != nil || c != nil {
		t.Errorf("no client certificate configured: %+v, %v", c, err)
	}
}
