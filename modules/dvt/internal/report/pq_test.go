package report

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/mulcahyio/libre-rws/modules/dvt/internal/redact"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/result"
)

// pqRun is a run with a tls_pq step (four probes) and an Endpoint
// identity probe, as the runner builds it.
func pqRun() *result.Run {
	at := time.Date(2026, 12, 12, 23, 0, 0, 0, time.UTC)
	cert := result.CertAlgInfo{Subject: "CN=pacs.test", Key: "EC P-256", Signature: "ECDSA-SHA384", Status: "flagged",
		Reasons: []string{"P-256 key (SDP §4.2 rule 1: only P-384 and P-521 curves)"}, AuthClass: "classical", SHA256: "ab12"}
	probe := func(seq int, offer, groups, outcome, group, class string, alert int) result.Exchange {
		p := &result.ProbeInfo{Offer: offer, Groups: groups, Outcome: outcome, Group: group, GroupClass: class, Alert: alert}
		x := result.Exchange{Seq: seq, Protocol: "tls", Operation: "TLS-PROBE", Endpoint: "pacs.test:2762",
			Started: at.Add(time.Duration(seq) * time.Second), Outcome: outcome, Probe: p}
		if outcome == "completed" {
			p.Version, p.Cipher, p.GroupSource = "TLSv1.3", "TLS_AES_256_GCM_SHA384", "Negotiated TLS1.3 group"
			p.SignatureType, p.SignatureTypeStatus, p.SignatureTypeClass = "ecdsa_secp256r1_sha256", "flagged", "classical"
			p.Authentication = "classical"
			p.Certificates = []result.CertAlgInfo{cert}
		}
		return x
	}
	ev := result.NewEvidence(result.TargetInfo{Name: "pacs", Class: "lab", Protocol: "dimse", Endpoint: "pacs.test:2762"})
	ev.Exchanges = []result.Exchange{
		probe(1, "default", "*X25519MLKEM768/*x25519:secp256r1/x448:secp384r1:secp521r1/ffdhe2048:ffdhe3072", "completed", "X25519MLKEM768", "pq-hybrid", 0),
		probe(2, "classical", "x25519:secp256r1:secp384r1:secp521r1", "completed", "x25519", "classical", 0),
		probe(3, "pq", "X25519MLKEM768:SecP256r1MLKEM768:SecP384r1MLKEM1024", "completed", "X25519MLKEM768", "pq-hybrid", 0),
		probe(4, "cnsa", "SecP384r1MLKEM1024:MLKEM1024", "refused", "", "", 40),
	}
	ev.Exchanges[3].Probe.Ciphersuites = "TLS_AES_256_GCM_SHA384"
	ev.AssertIf("tls_pq.default_pq", "default offer", "a pq-hybrid or pq group", "X25519MLKEM768 (pq-hybrid)", true, "")
	ev.AssertIf("tls_pq.classical_refused", "classical offer", "refused, after a completed pq or cnsa probe", "x25519 (classical)", false, "")
	s := result.Step{ID: "pq", Type: "tls_pq", Started: at, Messages: []string{result.ProbeStatement}}
	s.ApplyEvidence(ev)
	r := &result.Run{ID: "r", Plan: "pq audit", Target: "pacs", Started: at, Finished: at.Add(time.Minute),
		TargetInfo: &ev.Target, Steps: []result.Step{s}, Versions: map[string]string{"libredvt": "test"}}
	r.IdentityProbe = &result.IdentityProbe{Endpoint: "pacs.test:2762", Started: at.Add(50 * time.Second), Probe: ev.Exchanges[0].Probe}
	r.Finish()
	return r
}

// Every report format names where key-exchange results come from and each
// probe's offer, group and time (DVT-SRS-169), and the Endpoint identity
// probe (DVT-SRS-170).
//
// Verifies: DVT-SRS-169, DVT-SRS-170
func TestReportsShowProbes(t *testing.T) {
	a, _, err := Render(pqRun(), &redact.Set{})
	if err != nil {
		t.Fatal(err)
	}
	h, j := string(a.HTML), string(a.JUnit)
	for name, doc := range map[string]string{"HTML": h, "JUnit": j} {
		for _, want := range []string{
			"Key-exchange results come from probe handshakes",
			"*X25519MLKEM768/*x25519:secp256r1/x448:secp384r1:secp521r1/ffdhe2048:ffdhe3072",
			"x25519:secp256r1:secp384r1:secp521r1", "SecP384r1MLKEM1024",
			"X25519MLKEM768", "pq-hybrid", "classical", "refused", "40",
			"ecdsa_secp256r1_sha256", "EC P-256", "P-256 key (SDP §4.2 rule 1",
			"group X25519MLKEM768 (pq-hybrid), by a probe with the default offer at 2026-12-12T23:00:50Z",
		} {
			if !strings.Contains(doc, want) && !strings.Contains(doc, esc(want)) {
				t.Errorf("%s lacks %q", name, want)
			}
		}
	}
	// The statement stands with the probe table and with the identity
	// probe, not only somewhere in the page; refused probes show the alert
	// in the exchange line of every format.
	for _, id := range []string{"evidence-pq", "endpoint-identity"} {
		if sec := card(t, h, id); !strings.Contains(sec, "Key-exchange results come from probe handshakes") {
			t.Errorf("HTML section %s lacks the probe statement", id)
		}
	}
	if sec := card(t, h, "evidence-pq"); !strings.Contains(sec, "Probe handshakes") || !strings.Contains(sec, "offer cnsa: refused (TLS alert 40)") {
		t.Error("HTML probe section lacks the probe table or the refused probe's alert")
	}
	if !strings.Contains(j, "offer cnsa: refused (TLS alert 40)") {
		t.Error("JUnit exchange line lacks the refused probe's alert")
	}
	if !strings.Contains(h, "2026-12-12 23:00:01 UTC") || !strings.Contains(h, "2026-12-12 23:00:04 UTC") {
		t.Error("HTML lacks the probe start times")
	}
	if !strings.Contains(h, "Information only: this probe never changes a verdict") {
		t.Error("HTML does not say the identity probe is information only")
	}
	var back result.Run
	if err := json.Unmarshal(a.JSON, &back); err != nil {
		t.Fatal(err)
	}
	p := back.Steps[0].Evidence.Exchanges[3].Probe
	if p == nil || p.Offer != "cnsa" || p.Outcome != "refused" || p.Alert != 40 || back.IdentityProbe == nil || back.IdentityProbe.Probe.Group != "X25519MLKEM768" {
		t.Errorf("JSON probe fields: %+v %+v", p, back.IdentityProbe)
	}
	// "Not determined" is shown with its reason.
	r := pqRun()
	r.IdentityProbe = &result.IdentityProbe{Endpoint: "pacs.test:2762", NotDetermined: "refused: the target refused the offer"}
	a, _, err = Render(r, &redact.Set{})
	if err != nil {
		t.Fatal(err)
	}
	for _, doc := range []string{string(a.HTML), string(a.JUnit)} {
		if !strings.Contains(doc, "not determined (refused: the target refused the offer)") {
			t.Error("not-determined identity probe not shown with its reason")
		}
	}
}

// forbidden are claims a report must never make (DVT-SRS-169, DVT-HAZ-011).
var forbidden = regexp.MustCompile(`(?i)quantum[- ]?(safe|resistant|proof|secure)|post[- ]?quantum[- ]?(secure|safe)`)

// Verifies: DVT-SRS-169
func TestNoQuantumSafeWording(t *testing.T) {
	a, _, err := Render(pqRun(), &redact.Set{})
	if err != nil {
		t.Fatal(err)
	}
	for name, b := range map[string][]byte{"HTML": a.HTML, "JUnit": a.JUnit, "JSON": a.JSON} {
		if m := forbidden.Find(b); m != nil {
			t.Errorf("%s report says %q", name, m)
		}
	}
	// Templates, the web UI and every Go source that writes report text.
	var files []string
	for _, g := range []string{"*.tmpl", "*.go", "../web/*.tmpl", "../web/*.html", "../web/*.go", "../runner/*.go", "../engine/*.go", "../../cmd/libredvt/*.go"} {
		m, _ := filepath.Glob(g)
		files = append(files, m...)
	}
	if len(files) < 10 {
		t.Fatalf("only %d files scanned", len(files))
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f) // #nosec G304 -- test reads the module's own sources
		if err != nil {
			t.Fatal(err)
		}
		if m := forbidden.Find(b); m != nil {
			t.Errorf("%s contains %q", f, m)
		}
	}
	// The pattern itself finds the phrases.
	for _, s := range []string{"quantum-safe", "Quantum Resistant", "post-quantum secure", "quantum safe"} {
		if !forbidden.MatchString(s) {
			t.Errorf("pattern misses %q", s)
		}
	}
}

// card returns the HTML of the card with the given id, up to the next card.
func card(t *testing.T, h, id string) string {
	t.Helper()
	i := strings.Index(h, `id="`+id+`"`)
	if i < 0 {
		t.Fatalf("no card %s", id)
	}
	rest := h[i:]
	if j := strings.Index(rest[1:], `<div class="card`); j >= 0 {
		rest = rest[:j+1]
	}
	return rest
}

// Every report format shows the authentication class with the NIST IR 8547
// note on classical algorithms, and the cipher suites a `cnsa` probe offered
// (LS-DVT-PQC-GAP-001 G1, G4).
//
// Verifies: DVT-SRS-186, DVT-SRS-188
func TestReportsShowAuthentication(t *testing.T) {
	a, _, err := Render(pqRun(), &redact.Set{})
	if err != nil {
		t.Fatal(err)
	}
	note := "classical (quantum-vulnerable; NIST IR 8547: deprecated after 2030, disallowed after 2035)"
	for name, doc := range map[string]string{"HTML": string(a.HTML), "JUnit": string(a.JUnit)} {
		for _, want := range []string{
			"P-256 key (SDP §4.2 rule 1: only P-384 and P-521 curves)); " + note,
			"authentication: " + note,
			"SecP384r1MLKEM1024:MLKEM1024",
			"TLS_AES_256_GCM_SHA384",
		} {
			if !strings.Contains(doc, want) && !strings.Contains(doc, esc(want)) {
				t.Errorf("%s lacks %q", name, want)
			}
		}
	}
	if !strings.Contains(string(a.HTML), esc("SecP384r1MLKEM1024:MLKEM1024 with TLS_AES_256_GCM_SHA384")) {
		t.Error("HTML probe table lacks the cnsa cipher-suite offer")
	}
	if !strings.Contains(string(a.JUnit), "offered_ciphersuites") {
		t.Error("JUnit lacks offered_ciphersuites")
	}
	if got := AuthText(""); got != "not determined" {
		t.Errorf("empty class: %q", got)
	}
	if got := AuthText(result.AuthPQ); got != "post-quantum (ML-DSA)" {
		t.Errorf("post-quantum class: %q", got)
	}
}

// Reports show the configured client certificate's subject and algorithms,
// and the target's answer to it, in the step and in Endpoint identity; a
// rejection is on the exchange line. Nothing is shown when neither exists.
//
// Verifies: DVT-SRS-171, DVT-SRS-172
func TestReportsShowClientAuth(t *testing.T) {
	render := func(r *result.Run) (string, string) {
		a, _, err := Render(r, &redact.Set{})
		if err != nil {
			t.Fatal(err)
		}
		return string(a.HTML), string(a.JUnit)
	}
	h, j := render(pqRun())
	for name, doc := range map[string]string{"HTML": h, "JUnit": j} {
		if strings.Contains(strings.ToLower(doc), "client certificate offered") || strings.Contains(doc, "client_auth") || strings.Contains(doc, "Client authentication") {
			t.Errorf("%s names a client certificate that was neither configured nor asked for", name)
		}
	}
	r := pqRun()
	cc := &result.CertAlgInfo{Subject: "CN=modality-7", Key: "EC P-384", Signature: "ECDSA-SHA384", Status: "ok", AuthClass: "classical", SHA256: "cd34"}
	for i := range r.Steps[0].Evidence.Exchanges {
		p := r.Steps[0].Evidence.Exchanges[i].Probe
		p.ClientCertificate, p.ClientCertSent = cc, true
		if p.Outcome == "completed" {
			p.ClientAuth, p.ClientAuthDetail, p.Alert = result.ClientAuthRejected, "the target ended the connection after the handshake (TLS alert 48, unknown_ca)", 48
		}
	}
	h, j = render(r)
	const cert = "CN=modality-7: key EC P-384, signature ECDSA-SHA384, ok"
	const answer = "client certificate rejected (the target ended the connection after the handshake (TLS alert 48, unknown_ca))"
	for name, doc := range map[string]string{"HTML step": card(t, h, "evidence-pq"), "HTML identity": card(t, h, "endpoint-identity"), "JUnit": j} {
		for _, want := range []string{cert, answer} {
			if !strings.Contains(doc, want) {
				t.Errorf("%s lacks %q", name, want)
			}
		}
	}
	if want := "offer default: TLSv1.3, group X25519MLKEM768 (pq-hybrid); " + answer; !strings.Contains(h, want) || !strings.Contains(j, want) {
		t.Error("the exchange line does not show the rejection next to the group")
	}
	for _, p := range []string{"identity.key_exchange.client_auth", "identity.key_exchange.client_certificate"} {
		if !strings.Contains(j, p) {
			t.Errorf("JUnit lacks the property %s", p)
		}
	}
	if s := ClientAuthLine(&result.ProbeInfo{Offer: "tls12", ClientAuth: result.ClientAuthRejected, ClientAuthDetail: "x"}); s != "client without a certificate rejected (x)" {
		t.Errorf("no certificate configured: %q", s)
	}
}
