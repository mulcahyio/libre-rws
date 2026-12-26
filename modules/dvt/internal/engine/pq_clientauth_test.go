package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mulcahyio/libre-rws/modules/dvt/internal/fakepeer"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/result"
)

// The target's answer to the client certificate, read from recorded real
// output. A TLS 1.3 client has finished its handshake before the server
// checks the certificate: the key exchange is a fact, the rejection another
// (issue #104).
//
// Verifies: DVT-SRS-171
func TestClientAuthRecordedOutput(t *testing.T) {
	for _, tc := range []struct {
		name, outcome, group, auth, detail string
		alert                              int
	}{
		{"mtls-accepted", ProbeCompleted, "X25519MLKEM768", ClientAuthAccepted, "session ticket", 0},
		{"mtls-accepted-no-ticket", ProbeCompleted, "X25519MLKEM768", ClientAuthNotRejected, "no rejection within 5 s, and no confirmation", 0},
		{"mtls-rejected-untrusted", ProbeCompleted, "X25519MLKEM768", ClientAuthRejected, "TLS alert 48, unknown_ca", 48},
		{"mtls-rejected-missing", ProbeCompleted, "X25519MLKEM768", ClientAuthRejected, "TLS alert 116, certificate_required", 116},
		{"mtls-tls12-accepted", ProbeCompleted, "x25519", ClientAuthAccepted, "completed the TLS 1.2 handshake", 0},
		{"mtls-tls12-rejected-untrusted", ProbeProblem, "", ClientAuthRejected, "TLS alert 48, unknown_ca", 48},
		{"mtls-tls12-rejected-missing", ProbeProblem, "", ClientAuthRejected, "TLS alert 40, handshake_failure", 40},
		// No certificate asked for: nothing to say about it.
		{"hybrid-default", ProbeCompleted, "X25519MLKEM768", "", "", 0},
		{"refused-alert40", ProbeRefused, "", "", "", 40},
	} {
		o, err := ParseSClient(fixture(t, tc.name))
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if o.Outcome != tc.outcome || o.Group != tc.group || o.ClientAuth != tc.auth || !strings.Contains(o.ClientAuthDetail, tc.detail) || o.Alert != tc.alert {
			t.Errorf("%s: outcome %q group %q client auth %q (%s) alert %d", tc.name, o.Outcome, o.Group, o.ClientAuth, o.ClientAuthDetail, o.Alert)
		}
	}
}

// Without a clear answer the probe never says "accepted": a closed
// connection is a rejection, and a result that shows no wait for the answer
// is an engine error.
//
// Verifies: DVT-SRS-171
func TestClientAuthFailsClosed(t *testing.T) {
	one := 1
	quiet := func(f func(*PQProbeResult)) PQProbeResult {
		r := fixture(t, "mtls-accepted-no-ticket")
		f(&r)
		return r
	}
	for name, r := range map[string]PQProbeResult{
		"closed by the target, exit 0": quiet(func(r *PQProbeResult) { r.EndedBy, r.WaitedMS = "target", 3 }),
		"closed by the target, exit 1": quiet(func(r *PQProbeResult) { r.EndedBy, r.WaitedMS, r.Exit = "target", 3, &one }),
	} {
		o, err := ParseSClient(r)
		if err != nil || o.ClientAuth != ClientAuthRejected || o.Outcome != ProbeCompleted || !strings.Contains(o.ClientAuthDetail, "without a TLS alert") {
			t.Errorf("%s: %+v, %v", name, o, err)
		}
	}
	for name, r := range map[string]PQProbeResult{
		"no wait":                  quiet(func(r *PQProbeResult) { r.WaitedMS = 0 }),
		"wait cut short":           quiet(func(r *PQProbeResult) { r.WaitedMS = ClientAuthWait.Milliseconds() - 1 }),
		"no end recorded":          quiet(func(r *PQProbeResult) { r.EndedBy = "" }),
		"full wait but exit not 0": quiet(func(r *PQProbeResult) { r.Exit = &one }),
	} {
		if o, err := ParseSClient(r); err == nil {
			t.Errorf("%s: accepted as %q (%s)", name, o.ClientAuth, o.ClientAuthDetail)
		}
	}
	// An alert counts even after a ticket.
	r := fixture(t, "mtls-rejected-untrusted")
	r.Ticket = true
	if o, err := ParseSClient(r); err != nil || o.ClientAuth != ClientAuthRejected {
		t.Errorf("alert after a ticket: %+v, %v", o, err)
	}
	// TLS 1.2: closed without an alert, and an alert that says nothing about
	// the client certificate.
	r = fixture(t, "mtls-tls12-rejected-untrusted")
	alert := r.Stderr
	r.Stderr = "Connecting to 127.0.0.1\n"
	if o, err := ParseSClient(r); err != nil || o.ClientAuth != ClientAuthRejected || o.ProblemKind != result.ProblemConnectionClosed {
		t.Errorf("TLS 1.2 closed: %+v, %v", o, err)
	}
	r.Stderr = strings.Replace(alert, "alert number 48", "alert number 80", 1)
	if o, err := ParseSClient(r); err != nil || o.ClientAuth != "" || o.Outcome != ProbeProblem {
		t.Errorf("TLS 1.2 internal_error: %+v, %v", o, err)
	}
}

// Verifies: DVT-SRS-172
func TestClientCertificateFile(t *testing.T) {
	p, err := fakepeer.NewPKI(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	l, err := p.Issue("client", fakepeer.LeafOpts{Issuer: p.Root, CN: "libredvt", Client: true})
	if err != nil {
		t.Fatal(err)
	}
	cert, _ := os.ReadFile(l.CertFile)
	key, _ := os.ReadFile(l.KeyFile)
	file := func(b []byte) string {
		f := filepath.Join(t.TempDir(), "f.pem")
		if err := os.WriteFile(f, b, 0o600); err != nil {
			t.Fatal(err)
		}
		return f
	}
	for name, b := range map[string][]byte{"certificate only": cert, "key first": append(append([]byte{}, key...), cert...)} {
		if c, err := ClientCertificate(file(b)); err != nil || c.Subject.CommonName != "libredvt" {
			t.Errorf("%s: %v, %v", name, c, err)
		}
	}
	for name, f := range map[string]string{"key only": file(key), "empty": file(nil), "missing": filepath.Join(t.TempDir(), "none")} {
		if _, err := ClientCertificate(f); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
