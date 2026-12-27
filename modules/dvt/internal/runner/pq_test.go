package runner

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/mulcahyio/libre-rws/modules/dvt/internal/engine"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/fakepeer"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/plan"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/result"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/store"
)

// goodOpenSSL is what the 0.3 image's self-check records.
var goodOpenSSL = map[string]string{
	"openssl-library":      "OpenSSL 3.5.10 1 Dec 2026",
	"openssl-tool":         "OpenSSL 3.5.10 1 Dec 2026 (Library: OpenSSL 3.5.10 1 Dec 2026)",
	"openssl-tls-groups":   "secp256r1:secp384r1:secp521r1:x25519:x448:brainpoolP256r1tls13:brainpoolP384r1tls13:brainpoolP512r1tls13:ffdhe2048:ffdhe3072:ffdhe4096:ffdhe6144:ffdhe8192:MLKEM512:MLKEM768:MLKEM1024:SecP256r1MLKEM768:X25519MLKEM768:SecP384r1MLKEM1024",
	"openssl-tls12-groups": "sect163k1:sect233k1:sect233r1:sect239k1:sect283k1:sect283r1:sect409k1:sect409r1:sect571k1:sect571r1:secp224k1:secp224r1:secp256k1:secp256r1:secp384r1:secp521r1:brainpoolP256r1:brainpoolP384r1:brainpoolP512r1:x25519:x448",
}

// sclient loads a recorded real s_client run (engine/testdata/sclient).
func sclient(t *testing.T, name string) engine.PQProbeResult {
	t.Helper()
	read := func(ext string) string {
		b, err := os.ReadFile(filepath.Join("..", "engine", "testdata", "sclient", name+ext))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	code, err := strconv.Atoi(strings.TrimSpace(read(".exit")))
	if err != nil {
		t.Fatal(err)
	}
	r := engine.PQProbeResult{Stdout: read(".out"), Stderr: read(".err"), Exit: &code}
	if b, err := os.ReadFile(filepath.Join("..", "engine", "testdata", "sclient", name+".end")); err == nil {
		if err := json.Unmarshal(b, &r); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

// withCert replaces the certificate in a recorded output (for certificate
// positive controls with fakepeer certificates).
func withCert(r engine.PQProbeResult, der []byte) engine.PQProbeResult {
	i := strings.Index(r.Stdout, "-----BEGIN CERTIFICATE-----")
	j := strings.Index(r.Stdout, "-----END CERTIFICATE-----")
	if i < 0 || j < 0 {
		return r
	}
	r.Stdout = r.Stdout[:i] + string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})) + r.Stdout[j+len("-----END CERTIFICATE-----\n"):]
	return r
}

// server describes a test peer by the recorded output each offer gets.
type server map[string]string

var (
	hybridOnly    = server{"default": "hybrid-default", "classical": "refused-alert40", "pq": "hybrid-pq-offer", "cnsa": "cnsa-with-tickets", "tls12": "tls12-refused-hybrid-only"}
	default35     = server{"default": "hybrid-default", "classical": "classical-x25519-tls13", "pq": "hybrid-pq-offer", "cnsa": "cnsa-refused-by-default-server", "tls12": "tls12-x25519-default35"}
	classicalOnly = server{"default": "classical-x25519-tls13", "classical": "classical-x25519-tls13", "pq": "refused-alert40", "cnsa": "refused-alert40", "tls12": "classical-x25519-tls12"}
	refusesAll    = server{"default": "refused-alert40", "classical": "refused-alert40", "pq": "refused-alert40", "cnsa": "refused-alert40", "tls12": "refused-alert40"}
	cnsaOnly      = server{"default": "refused-alert40", "classical": "refused-alert40", "pq": "cnsa-with-tickets", "cnsa": "cnsa-with-tickets", "tls12": "tls12-refused-tls13-only"}
	untrusted     = server{"default": "verify-failed-group-shown", "classical": "verify-failed-group-shown", "pq": "verify-failed-group-shown", "cnsa": "verify-failed-group-shown", "tls12": "verify-failed-group-shown"}
	// hybrid on TLS 1.3, but still RSA key transport on TLS 1.2
	hybridRSA12 = server{"default": "hybrid-default", "classical": "refused-alert40", "pq": "hybrid-pq-offer", "cnsa": "cnsa-with-tickets", "tls12": "classical-rsa-key-transport-tls12"}
	// Java 21 (dcm4che): no post-quantum group, refusals with alert 10
	java21 = server{"default": "classical-x25519-tls13", "classical": "classical-x25519-tls13", "pq": "pq-refused-java-alert10", "cnsa": "pq-refused-java-alert10", "tls12": "classical-x25519-tls12"}
	// Java 27 with post-quantum groups only (dcm4che): refusals with alert 10,
	// TLS 1.2 with alert 70
	javaPQ = server{"default": "hybrid-default", "classical": "classical-refused-java-alert10", "pq": "hybrid-pq-offer", "cnsa": "cnsa-with-tickets", "tls12": "tls12-refused-tls13-only", "classical-keys": "keys-refused-java-alert10"}
	// Java 27 with SecP384r1MLKEM1024 only: refuses `default` too
	javaCNSA = server{"default": "pq-refused-java-alert10", "classical": "classical-refused-java-alert10", "pq": "cnsa-with-tickets", "cnsa": "cnsa-with-tickets", "tls12": "tls12-refused-tls13-only", "classical-keys": "keys-refused-java-alert10"}
	// made up: alert 10 to the classical offers of a post-quantum server
	alert10Classical = server{"default": "hybrid-default", "classical": "pq-refused-java-alert10", "pq": "hybrid-pq-offer", "cnsa": "cnsa-with-tickets", "tls12": "pq-refused-java-alert10"}
	// TLS 1.2 only, classical (an OpenSSL 3.0 / legacy device)
	legacy12 = server{"default": "classical-x25519-tls12", "classical": "classical-x25519-tls12", "pq": "refused-alert40", "cnsa": "refused-alert40", "tls12": "classical-x25519-tls12"}
)

// A server without an answer to a classical-keys offer answers it like the
// one before, the first like `classical`.
// "control" is its answer to the second `pq` or `cnsa` probe, the same as to
// the first when absent.
func (sv server) fake(t *testing.T, der []byte) *fake {
	asked := map[string]bool{}
	return &fake{versions: goodOpenSSL, pqFn: func(pt engine.PQTarget, offer string) (engine.PQProbeResult, error) {
		name := sv[offer]
		for i := slices.Index(engine.ConfirmOffers, offer); name == "" && i >= 0; i-- {
			if name = sv[engine.OfferClassical]; i > 0 {
				name = sv[engine.ConfirmOffers[i-1]]
			}
		}
		if asked[offer] && sv[controlProbe] != "" {
			name = sv[controlProbe]
		}
		asked[offer] = true
		r := sclient(t, name)
		if der != nil {
			r = withCert(r, der)
		}
		r.Offer, r.Groups, r.Ciphersuites, r.TLSMax, r.Endpoint = offer, engine.OfferGroups[offer], engine.OfferCiphersuites[offer], engine.OfferMaxVersion[offer], pt.Host+":"+strconv.Itoa(pt.Port)
		return r, nil
	}}
}

// pqTLSTarget is a lab DIMSE target with TLS and a readable CA file.
func pqTLSTarget(t *testing.T) *store.Target {
	return tlsTarget(t)
}

func pqPlan(t *testing.T, level, certs string) *plan.Plan {
	t.Helper()
	y := "name: pq\ntarget: " + lab().Name + "\nsteps:\n  - id: pq\n    type: tls_pq\n    level: " + level + "\n"
	if certs != "" {
		y += "    certificates: " + certs + "\n"
	}
	p, err := plan.Parse([]byte(y), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func runPQ(t *testing.T, f *fake, level, certs string) *result.Run {
	t.Helper()
	rn := &Runner{Engines: f, WorkDir: t.TempDir(), Version: "test"}
	return rn.Run(context.Background(), "r1", pqPlan(t, level, certs), pqTLSTarget(t), nil)
}

func failedAssertions(s result.Step) []string {
	var out []string
	if s.Evidence == nil {
		return []string{"no evidence"}
	}
	for _, a := range s.Evidence.Assertions {
		if a.Outcome != result.AssertPass {
			out = append(out, a.ID+": "+a.Actual)
		}
	}
	for _, p := range s.Evidence.Errors {
		out = append(out, "problem "+p.Kind+": "+p.Message)
	}
	return out
}

// The level rule of DVT-SRS-168 against the positive and negative controls
// its acceptance criteria name.
//
// Verifies: DVT-SRS-168, DVT-SRS-174, DVT-SRS-189
func TestTLSPQLevels(t *testing.T) {
	for _, tc := range []struct {
		name  string
		sv    server
		level string
		pass  bool
		why   string // a failed assertion or problem that must be present
	}{
		{"hybrid-only at pq-required", hybridOnly, "pq-required", true, ""},
		{"hybrid-only at compatible", hybridOnly, "compatible", true, ""},
		{"default 3.5 at compatible", default35, "compatible", true, ""},
		{"default 3.5 at pq-preferred", default35, "pq-preferred", true, ""},
		{"default 3.5 accepts classical: pq-required fails", default35, "pq-required", false, "tls_pq.classical_refused: x25519 (classical)"},
		{"default 3.5 has no SecP384r1MLKEM1024: cnsa fails", default35, "cnsa", false, "tls_pq.cnsa_group: refused"},
		{"classical-only at pq-preferred fails", classicalOnly, "pq-preferred", false, "tls_pq.default_pq: x25519 (classical)"},
		{"classical-only at compatible passes", classicalOnly, "compatible", true, ""},
		{"refuses everything: refusal not credited", refusesAll, "pq-required", false, "tls_pq.classical_refused: refused, not credited"},
		{"refuses everything at compatible fails", refusesAll, "compatible", false, "tls_pq.default_completed: refused"},
		{"cnsa peer at cnsa", cnsaOnly, "cnsa", true, ""},
		{"hybrid TLS 1.3 but RSA key transport on TLS 1.2: pq-required fails", hybridRSA12, "pq-required", false, "tls_pq.tls12_refused: TLSv1.2, group RSA (classical)"},
		{"hybrid TLS 1.3 but RSA key transport on TLS 1.2: cnsa fails", hybridRSA12, "cnsa", false, "tls_pq.tls12_refused: TLSv1.2"},
		{"default 3.5 accepts TLS 1.2: pq-required names it", default35, "pq-required", false, "tls_pq.tls12_refused: TLSv1.2, group x25519 (classical)"},
		{"TLS 1.2 refused by everything: not credited", refusesAll, "pq-required", false, "tls_pq.tls12_refused: refused, not credited"},
		{"legacy TLS 1.2 device at pq-preferred fails", legacy12, "pq-preferred", false, "tls_pq.default_pq: x25519 (classical)"},
		{"untrusted certificate: TLS problem, group never used", untrusted, "compatible", false, "problem tls: probe default: certificate verification failed"},
	} {
		r := runPQ(t, tc.sv.fake(t, nil), tc.level, "")
		s := r.Steps[0]
		if got := s.Verdict.Passed(); got != tc.pass {
			t.Errorf("%s: verdict %s %v", tc.name, s.Verdict, failedAssertions(s))
			continue
		}
		if tc.why != "" && !strings.Contains(strings.Join(failedAssertions(s), "\n"), tc.why) {
			t.Errorf("%s: want %q in %v", tc.name, tc.why, failedAssertions(s))
		}
		want := 5
		if tc.level[:2] != "co" && tc.level != "pq-preferred" && tc.sv["classical"] == "refused-alert40" && tc.sv["pq"] != "refused-alert40" {
			want = 6 + len(engine.ConfirmOffers) // the refusal is confirmed (DVT-SRS-174)
		}
		if len(s.Evidence.Exchanges) != want {
			t.Errorf("%s: %d probe exchanges, want %d", tc.name, len(s.Evidence.Exchanges), want)
		}
		if err := s.Evidence.Check(); err != nil {
			t.Errorf("%s: evidence: %v", tc.name, err)
		}
	}
}

// Classical acceptance is a named finding (decision 43): a warning that says
// whether it came through TLS 1.2 or a classical TLS 1.3 group, at
// `compatible` and `pq-preferred` only; it never fails a step by itself.
//
// Verifies: DVT-SRS-189
func TestTLSPQClassicalFindings(t *testing.T) {
	for _, tc := range []struct {
		name    string
		sv      server
		level   string
		verdict result.Verdict
		want    []string // warning ID: actual
	}{
		{"default 3.5 at pq-preferred", default35, "pq-preferred", result.PassWithWarnings,
			[]string{"tls_pq.classical_tls13_accepted: TLSv1.3, group x25519 (classical)", "tls_pq.classical_tls12_accepted: TLSv1.2, group x25519 (classical)"}},
		{"default 3.5 at compatible", default35, "compatible", result.PassWithWarnings,
			[]string{"tls_pq.classical_tls13_accepted: TLSv1.3, group x25519 (classical)", "tls_pq.classical_tls12_accepted: TLSv1.2, group x25519 (classical)"}},
		{"hybrid-only, TLS 1.2 refused", hybridOnly, "pq-preferred", result.Pass, nil},
		{"hybrid on TLS 1.3, RSA key transport on TLS 1.2", hybridRSA12, "pq-preferred", result.PassWithWarnings,
			[]string{"tls_pq.classical_tls12_accepted: TLSv1.2, group RSA (classical)"}},
		{"TLS 1.3 only (cnsa peer)", cnsaOnly, "compatible", result.Fail, nil},
		{"legacy TLS 1.2 device: one TLS 1.2 finding for two probes", legacy12, "pq-preferred", result.Fail,
			[]string{"tls_pq.classical_tls12_accepted: TLSv1.2, group x25519 (classical)"}},
		{"pq-required: failures, no findings", default35, "pq-required", result.Fail, nil},
	} {
		s := runPQ(t, tc.sv.fake(t, nil), tc.level, "").Steps[0]
		if s.Verdict != tc.verdict {
			t.Errorf("%s: verdict %s, want %s %v", tc.name, s.Verdict, tc.verdict, failedAssertions(s))
		}
		var got []string
		for _, a := range s.Evidence.Assertions {
			if a.Outcome != result.AssertWarn {
				continue
			}
			got = append(got, a.ID+": "+a.Actual)
			want := "TLS 1.2, which cannot carry ML-KEM; DICOM PS3.15 B.12/B.13 servers must support TLS 1.2"
			if a.ID == "tls_pq.classical_tls13_accepted" {
				want = "classical key exchange accepted on TLS 1.3: the target could refuse classical groups on TLS 1.3 and still meet DICOM PS3.15 B.13"
			}
			if !strings.Contains(a.Message, want) || !strings.Contains(a.Message, "NIST IR 8547") || a.Expected != "refused" {
				t.Errorf("%s: finding %s: %+v", tc.name, a.ID, a)
			}
		}
		if strings.Join(got, "\n") != strings.Join(tc.want, "\n") {
			t.Errorf("%s: findings\n%v\nwant\n%v", tc.name, got, tc.want)
		}
		if m := strings.Join(s.Messages, "\n"); !strings.Contains(m, "probe tls12 (offered "+engine.OfferGroups[engine.OfferTLS12]+" on TLS 1.2 only)") {
			t.Errorf("%s: messages lack the tls12 offer:\n%s", tc.name, m)
		}
	}
}

// The `cnsa` level needs a CNSA 2.0 group (SecP384r1MLKEM1024 or ML-KEM-1024
// alone) and AES-256: a session on AES-128 or on ML-KEM-768 fails, whatever
// the offer was (LS-DVT-PQC-GAP-001 G1, G7).
//
// Verifies: DVT-SRS-168, DVT-SRS-186
func TestTLSPQCNSACipherAndGroup(t *testing.T) {
	for _, tc := range []struct {
		name, from, to string
		pass           bool
		why            string
	}{
		{"recorded cnsa peer", "", "", true, ""},
		{"AES-128 session", "TLS_AES_256_GCM_SHA384", "TLS_AES_128_GCM_SHA256", false, "tls_pq.cnsa_cipher: TLS_AES_128_GCM_SHA256"},
		{"ML-KEM-1024 alone", "group: SecP384r1MLKEM1024", "group: MLKEM1024", true, ""},
		{"ML-KEM-768 alone", "group: SecP384r1MLKEM1024", "group: MLKEM768", false, "tls_pq.cnsa_group: MLKEM768 (pq)"},
	} {
		f := cnsaOnly.fake(t, nil)
		inner := f.pqFn
		f.pqFn = func(pt engine.PQTarget, offer string) (engine.PQProbeResult, error) {
			r, err := inner(pt, offer)
			if offer == engine.OfferCNSA && tc.from != "" {
				if !strings.Contains(r.Stdout, tc.from) {
					t.Fatalf("%s: fixture lacks %q", tc.name, tc.from)
				}
				r.Stdout = strings.ReplaceAll(r.Stdout, tc.from, tc.to)
			}
			return r, err
		}
		s := runPQ(t, f, "cnsa", "").Steps[0]
		if got := s.Verdict.Passed(); got != tc.pass {
			t.Errorf("%s: verdict %s %v", tc.name, s.Verdict, failedAssertions(s))
			continue
		}
		if tc.why != "" && !strings.Contains(strings.Join(failedAssertions(s), "\n"), tc.why) {
			t.Errorf("%s: want %q in %v", tc.name, tc.why, failedAssertions(s))
		}
		n := 0
		for _, a := range s.Evidence.Assertions {
			if a.ID == "tls_pq.cnsa_cipher" {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%s: %d cnsa_cipher assertions, want 1", tc.name, n)
		}
	}
}

// Verifies: DVT-SRS-160
func TestTLSPQOpenSSLEngineError(t *testing.T) {
	for name, v := range map[string]map[string]string{
		"OpenSSL 3.0.22":  {"openssl-library": "OpenSSL 3.0.22 1 Jul 2026", "openssl-tool": "OpenSSL 3.0.22 1 Jul 2026 (Library: OpenSSL 3.0.22 1 Jul 2026)", "openssl-tls-groups": goodOpenSSL["openssl-tls-groups"], "openssl-tls12-groups": goodOpenSSL["openssl-tls12-groups"]},
		"versions differ": {"openssl-library": "OpenSSL 3.5.9 1 Oct 2026", "openssl-tool": goodOpenSSL["openssl-tool"], "openssl-tls-groups": goodOpenSSL["openssl-tls-groups"], "openssl-tls12-groups": goodOpenSSL["openssl-tls12-groups"]},
	} {
		f := hybridOnly.fake(t, nil)
		f.versions = v
		r := runPQ(t, f, "compatible", "")
		s := r.Steps[0]
		if s.Verdict != result.Fail || len(s.Evidence.Errors) != 1 || s.Evidence.Errors[0].Kind != result.ProblemEngine {
			t.Errorf("%s: %s %v", name, s.Verdict, failedAssertions(s))
		}
		for _, c := range f.calls {
			if strings.HasPrefix(c, "pq-probe") {
				t.Errorf("%s: probe sent although the engine check failed", name)
			}
		}
	}
	// An unparseable probe output is an engine error too (DVT-SRS-166).
	f := hybridOnly.fake(t, nil)
	inner := f.pqFn
	f.pqFn = func(pt engine.PQTarget, offer string) (engine.PQProbeResult, error) {
		r, err := inner(pt, offer)
		r.Stdout = strings.Replace(r.Stdout, "Negotiated TLS1.3 group: X25519MLKEM768", "Negotiated TLS1.3 group: X25519", 1)
		r.Stdout = strings.Replace(r.Stdout, "Negotiated TLS1.3 group: X25519\n", "Negotiated TLS1.3 group: X25519MLKEM\n", 1)
		return r, err
	}
	s := runPQ(t, f, "compatible", "").Steps[0]
	if s.Verdict != result.Fail || !strings.Contains(strings.Join(failedAssertions(s), "\n"), "problem engine") {
		t.Errorf("unknown group: %s %v", s.Verdict, failedAssertions(s))
	}
}

// Verifies: DVT-SRS-167, DVT-SRS-168
func TestTLSPQCertificates(t *testing.T) {
	p, err := fakepeer.NewPKI(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	leaf := func(alg string) []byte {
		l, err := p.Issue("l-"+alg, fakepeer.LeafOpts{Issuer: p.Root, CN: "x", DNS: []string{"x.test"}, KeyAlg: alg})
		if err != nil {
			t.Fatal(err)
		}
		return l.DER
	}
	for _, tc := range []struct {
		name, certs string
		sv          server
		der         []byte
		level       string
		pass        bool
	}{
		{"P-384 at no-flagged", "no-flagged", hybridOnly, leaf(fakepeer.KeyP384), "pq-required", true},
		{"P-256 at no-flagged", "no-flagged", hybridOnly, leaf(fakepeer.KeyP256), "pq-required", false},
		{"RSA-2048 at no-flagged", "no-flagged", hybridOnly, leaf(fakepeer.KeyRSA2048), "pq-required", false},
		{"Ed25519 at no-flagged", "no-flagged", hybridOnly, leaf(fakepeer.KeyEd25519), "pq-required", false},
		{"P-256 at any", "any", hybridOnly, leaf(fakepeer.KeyP256), "pq-required", true},
		{"P-384/SHA-384 at cnsa", "cnsa", cnsaOnly, leaf(fakepeer.KeyP384), "cnsa", true},
		{"recorded P-384/SHA-256 at cnsa", "cnsa", cnsaOnly, nil, "cnsa", false},
	} {
		r := runPQ(t, tc.sv.fake(t, tc.der), tc.level, tc.certs)
		s := r.Steps[0]
		if s.Verdict.Passed() != tc.pass {
			t.Errorf("%s: %s %v", tc.name, s.Verdict, failedAssertions(s))
		}
		// Every completed probe records the certificate algorithms.
		for _, x := range s.Evidence.Exchanges {
			if x.Probe != nil && x.Probe.Outcome == engine.ProbeCompleted && (len(x.Probe.Certificates) != 1 || x.Probe.SignatureType == "") {
				t.Errorf("%s: probe %s certificates %v signature type %q", tc.name, x.Probe.Offer, x.Probe.Certificates, x.Probe.SignatureType)
			}
		}
	}
}

// Every report text names the probes and says where the results come from
// (DVT-SRS-169).
//
// Verifies: DVT-SRS-169
func TestTLSPQMessages(t *testing.T) {
	s := runPQ(t, default35.fake(t, nil), "pq-preferred", "").Steps[0]
	all := strings.Join(s.Messages, "\n")
	for _, want := range []string{ProbeStatement, "probe default (offered *X25519MLKEM768/", "group X25519MLKEM768 (pq-hybrid)",
		"probe classical (offered x25519:secp256r1:secp384r1:secp521r1)", "probe cnsa (offered SecP384r1MLKEM1024:MLKEM1024 with TLS_AES_256_GCM_SHA384)", "refused by the target (TLS alert 40)"} {
		if !strings.Contains(all, want) {
			t.Errorf("messages lack %q:\n%s", want, all)
		}
	}
}

// The Endpoint identity probe is information only (DVT-SRS-170): it is
// recorded for a TLS target and never changes a verdict.
//
// Verifies: DVT-SRS-170
func TestIdentityProbe(t *testing.T) {
	echoPlan, err := plan.Parse([]byte("name: e\ntarget: "+lab().Name+"\nsteps:\n  - id: e\n    type: echo\n"), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ok := 0
	okEcho := engine.EchoResult{Associated: true, Status: &ok, TLS: &result.TLSInfo{Version: "TLSv1.3", Cipher: "TLS_AES_256_GCM_SHA384", Verified: true}}
	tg := pqTLSTarget(t)
	run := func(f *fake) *result.Run {
		f.echo = okEcho
		rn := &Runner{Engines: f, WorkDir: t.TempDir(), Version: "test"}
		return rn.Run(context.Background(), "r", echoPlan, tg, nil)
	}
	r := run(classicalOnly.fake(t, nil))
	if r.Verdict != result.Pass || r.IdentityProbe == nil || r.IdentityProbe.Probe == nil || r.IdentityProbe.Probe.Group != "x25519" ||
		r.IdentityProbe.Probe.GroupClass != engine.ClassClassical || r.IdentityProbe.Probe.Offer != engine.OfferDefault {
		t.Fatalf("classical peer: verdict %s, identity %+v", r.Verdict, r.IdentityProbe)
	}
	// A probe that fails is "not determined"; the verdict stays the same.
	f := classicalOnly.fake(t, nil)
	f.pqFn = func(engine.PQTarget, string) (engine.PQProbeResult, error) {
		return engine.PQProbeResult{}, errors.New("dropped")
	}
	r = run(f)
	if r.Verdict != result.Pass || r.IdentityProbe == nil || r.IdentityProbe.Probe != nil || !strings.Contains(r.IdentityProbe.NotDetermined, "dropped") {
		t.Fatalf("dropped probe: verdict %s, identity %+v", r.Verdict, r.IdentityProbe)
	}
	r = run(refusesAll.fake(t, nil))
	if r.Verdict != result.Pass || r.IdentityProbe.Probe != nil || !strings.HasPrefix(r.IdentityProbe.NotDetermined, "refused") {
		t.Fatalf("refused probe: verdict %s, identity %+v", r.Verdict, r.IdentityProbe)
	}
	// No TLS: no probe at all.
	plain := *tg
	plain.TLS = nil
	f = classicalOnly.fake(t, nil)
	f.echo = engine.EchoResult{Associated: true, Status: &ok}
	r = (&Runner{Engines: f, WorkDir: t.TempDir(), Version: "test"}).Run(context.Background(), "r", echoPlan, &plain, nil)
	if r.IdentityProbe != nil || strings.Contains(strings.Join(f.calls, ","), "pq-probe") {
		t.Fatalf("plain target probed: %+v %v", r.IdentityProbe, f.calls)
	}
}

// An algorithm LibreDVT does not recognise is never counted as "not
// flagged" (DVT-HAZ-011): no-flagged fails on it.
//
// Verifies: DVT-SRS-167
func TestTLSPQUnrecognisedNeverPasses(t *testing.T) {
	for _, tc := range []struct{ cert, sig string }{
		{engine.AlgUnrecognised, engine.AlgOK},
		{engine.AlgOK, engine.AlgUnrecognised},
	} {
		info := &result.ProbeInfo{Offer: "default", Outcome: engine.ProbeCompleted, Version: "TLSv1.3", Group: "X25519MLKEM768",
			GroupClass: engine.ClassPQHybrid, SignatureType: "mldsa99", SignatureTypeStatus: tc.sig,
			Certificates: []result.CertAlgInfo{{Subject: "CN=x", Key: "ML-DSA-87", Signature: "ML-DSA-87", Status: tc.cert, SHA256: "aa"}}}
		pr := &probe{offer: "default", obs: engine.PQObservation{Outcome: engine.ProbeCompleted}, info: info}
		ev := result.NewEvidence(result.TargetInfo{Name: "t"})
		assertCertificates(ev, plan.CertsNoFlagged, map[string]*probe{"default": pr})
		if result.DecideStep(ev).Passed() {
			t.Errorf("cert %s / signature %s passed no-flagged", tc.cert, tc.sig)
		}
	}
}

// A Java 21 server's alert 10 is a refusal of the post-quantum-only offers:
// a classical server passes `compatible` and fails the other levels on the
// level's own assertion. Alert 10 to a classical offer is never credited.
//
// Verifies: DVT-SRS-173, DVT-SRS-168
func TestTLSPQJavaRefusal(t *testing.T) {
	for _, tc := range []struct {
		sv     server
		level  string
		pass   bool
		want   string
		noProb bool
	}{
		{java21, plan.LevelCompatible, true, "", true},
		{java21, plan.LevelPQPreferred, false, "tls_pq.default_pq", true},
		{java21, plan.LevelPQRequired, false, "tls_pq.classical_refused", true},
		{java21, plan.LevelCNSA, false, "tls_pq.cnsa_group", true},
		{javaPQ, plan.LevelCompatible, true, "", true},
		{javaPQ, plan.LevelPQPreferred, true, "", true},
		{javaPQ, plan.LevelPQRequired, true, "", true},
		{javaPQ, plan.LevelCNSA, true, "", true},
		{javaCNSA, plan.LevelCompatible, false, "tls_pq.default_completed: refused", true},
		{javaCNSA, plan.LevelPQRequired, false, "tls_pq.default_pq: refused", true},
		{javaCNSA, plan.LevelCNSA, true, "", true},
		{alert10Classical, plan.LevelPQRequired, false, "probe tls12: the target sent TLS alert 10", false},
		{alert10Classical, plan.LevelCNSA, false, "probe tls12: the target sent TLS alert 10", false},
	} {
		s := runPQ(t, tc.sv.fake(t, nil), tc.level, "").Steps[0]
		got := failedAssertions(s)
		all := strings.Join(got, "\n")
		if passed := s.Status == result.StepPassed; passed != tc.pass || !strings.Contains(all, tc.want) || strings.Contains(all, "problem ") == tc.noProb {
			t.Errorf("%s: status %s, %v", tc.level, s.Status, got)
		}
	}
}

// A refused `classical` offer counts only when every classical-keys offer is
// refused too and the target completes a post-quantum probe after them. The
// answers are recorded ones; "problem" cases must never pass either.
//
// Verifies: DVT-SRS-174
func TestTLSPQConfirmsClassicalRefusal(t *testing.T) {
	const id = "tls_pq.classical_refused: "
	type tcase struct {
		name          string
		at            int    // the confirmation offer that gets the answer
		keys, control string // answers to it and to the control probe
		why           string // empty: passes
	}
	last := len(engine.ConfirmOffers) - 1
	cases := []tcase{
		{"refused every time, still alive", 0, "keys-refused-java-alert10", "", ""},
		{"refused every time with alert 40", 0, "keys-refused-alert40", "", ""},
		{"accepts P-256 when it gets a key share", 0, "keys-accepted-faulty-p256", "", "TLSv1.3, group secp256r1 (classical)"},
		{"dead after the refusals", last, "keys-refused-alert40", "refused-alert40", id + "refused, not credited: no pq or cnsa probe completed after it"},
		{"nothing listening for the control probe", last, "keys-refused-alert40", "connect-refused", "probe pq: connection failed"},
	}
	for i, off := range engine.ConfirmOffers {
		cases = append(cases,
			tcase{"accepts x448", i, "keys-accepted-x448", "", id + "refused, but the " + off + " offer was accepted: TLSv1.3, group x448 (classical)"},
			tcase{"nothing listening", i, "connect-refused", "", "probe " + off + ": connection failed"})
	}
	for _, tc := range cases {
		for _, level := range []string{plan.LevelPQRequired, plan.LevelCNSA} {
			name := fmt.Sprintf("%s, %s at %s", tc.name, engine.ConfirmOffers[tc.at], level)
			sv := maps.Clone(javaPQ)
			sv[engine.OfferClassicalKeys] = "keys-refused-alert40"
			sv[engine.ConfirmOffers[tc.at]], sv[controlProbe] = tc.keys, tc.control
			s := runPQ(t, sv.fake(t, nil), level, "").Steps[0]
			got := strings.Join(failedAssertions(s), "\n")
			if s.Verdict.Passed() != (tc.why == "") || !strings.Contains(got, tc.why) {
				t.Errorf("%s: %s, %q; want %q", name, s.Verdict, got, tc.why)
			}
			var offers []string
			for _, x := range s.Evidence.Exchanges {
				if x.Probe != nil {
					offers = append(offers, x.Probe.Offer)
				}
			}
			// The first confirmation that is not refused is the last one made.
			made := engine.ConfirmOffers
			if !strings.HasPrefix(tc.keys, "keys-refused") {
				made = made[:tc.at+1]
			}
			want := append(append(slices.Clone(engine.Offers), made...), engine.OfferPQ)
			if !slices.Equal(offers, want) {
				t.Errorf("%s: probes %v, want %v", name, offers, want)
			}
			if err := s.Evidence.Check(); err != nil {
				t.Errorf("%s: evidence: %v", name, err)
			}
			raw, _ := s.Details.(map[string]any)
			for _, key := range append(slices.Clone(made), controlProbe) {
				if raw[key] == nil {
					t.Errorf("%s: raw output of %s is missing", name, key)
				}
			}
		}
	}
	// At the other levels a refusal earns nothing, so nothing is confirmed.
	for _, level := range []string{plan.LevelCompatible, plan.LevelPQPreferred} {
		if n := len(runPQ(t, javaPQ.fake(t, nil), level, "").Steps[0].Evidence.Exchanges); n != 5 {
			t.Errorf("%s: %d probes, want 5", level, n)
		}
	}
}

// A confirmation without a result never counts, even if the step's own
// problem handling were to miss it.
//
// Verifies: DVT-SRS-174
func TestClassicalRefusedNeedsConfirmation(t *testing.T) {
	pr := func(outcome string) *probe { return &probe{obs: engine.PQObservation{Outcome: outcome}} }
	probes := map[string]*probe{
		engine.OfferClassical: pr(engine.ProbeRefused), engine.OfferPQ: pr(engine.ProbeCompleted),
		controlProbe: pr(engine.ProbeCompleted),
	}
	for _, off := range engine.ConfirmOffers {
		probes[off] = pr(engine.ProbeRefused)
	}
	if ok, why := classicalRefused(probes); !ok {
		t.Fatalf("confirmed refusal not counted: %s", why)
	}
	for _, key := range append(slices.Clone(engine.ConfirmOffers), controlProbe) {
		for label, p := range map[string]*probe{"missing": nil, "problem": pr(engine.ProbeProblem)} {
			m := maps.Clone(probes)
			m[key] = p
			if ok, why := classicalRefused(m); ok {
				t.Errorf("%s probe %s: refusal counted (%s)", key, label, why)
			}
		}
	}
}
