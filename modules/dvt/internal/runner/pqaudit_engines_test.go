//go:build engines

package runner

// The bundled PQC readiness audit plans (DVT-SRS-185, decision log entry
// 43) run unchanged against real peers through the real worker and
// openssl: they must fail a deliberately classical target naming each
// finding, pass a post-quantum hybrid one, and name the classical
// handshakes a hybrid target still accepts (DVT-SRS-189).

import (
	"context"
	"crypto/tls"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/mulcahyio/libre-rws/modules/dvt/internal/fakepeer"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/plan"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/result"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/store"
)

// runBundled runs a bundled plan file against tg, as a production target:
// the audit plans must not need a lab target.
func runBundled(t *testing.T, file string, tg *store.Target) *result.Run {
	t.Helper()
	_, here, _, _ := runtime.Caller(0)
	dir := filepath.Join(filepath.Dir(here), "..", "..", "plans")
	data, err := os.ReadFile(filepath.Join(dir, file)) // #nosec G304 -- bundled plan in the repository
	if err != nil {
		t.Fatal(err)
	}
	p, err := plan.Parse(data, dir)
	if err != nil {
		t.Fatal(err)
	}
	tg.Class = store.Production
	rn := &Runner{Engines: realEngines(t), WorkDir: t.TempDir(), Version: "0.3.0-dev"}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	r := rn.Run(ctx, "id", p, tg, nil)
	for _, s := range r.Steps {
		t.Logf("  %-18s %-18s %s", s.ID, s.Verdict, strings.Join(s.Messages, " | "))
	}
	return r
}

// outcomes lists every non-pass assertion and problem of a run as
// "step: id: actual".
func outcomes(r *result.Run) []string {
	var out []string
	for _, s := range r.Steps {
		if s.Evidence == nil { // v0.1 step type (echo): status only
			if s.Status != result.StepPassed {
				out = append(out, s.ID+": status "+string(s.Status))
			}
			continue
		}
		for _, f := range failedAssertions(s) {
			out = append(out, s.ID+": "+f)
		}
	}
	return out
}

// Verifies: DVT-SRS-185, DVT-SRS-189
func TestPQCReadinessAuditDIMSE(t *testing.T) {
	k := newPQPKI(t)
	hybrid := []tls.CurveID{tls.X25519MLKEM768, tls.SecP384r1MLKEM1024}
	for _, tc := range []struct {
		name    string
		leaf    string
		groups  []tls.CurveID
		verdict result.Verdict
		want    []string // every non-pass outcome, in order
		min13   bool     // target allows only TLS 1.3 for LibreDVT's own connections
	}{
		{"classical-only peer", "p384", []tls.CurveID{tls.X25519, tls.CurveP384}, result.Fail, []string{
			"pqc-readiness: tls_pq.default_pq: x25519 (classical)",
			"pqc-readiness: tls_pq.classical_tls13_accepted: TLSv1.3, group x25519 (classical)",
			"pqc-readiness: tls_pq.classical_tls12_accepted: TLSv1.2, group x25519 (classical)"}, false},
		{"Go default (hybrid, accepts classical)", "p384", nil, result.PassWithWarnings, []string{
			"pqc-readiness: tls_pq.classical_tls13_accepted: TLSv1.3, group x25519 (classical)",
			"pqc-readiness: tls_pq.classical_tls12_accepted: TLSv1.2, group x25519 (classical)"}, false},
		// The tls12 probe offers TLS 1.2 whatever the target's minimum
		// (DVT-SRS-189): the finding must not disappear with the setting.
		{"Go default, target minimum TLS 1.3", "p384", nil, result.PassWithWarnings, []string{
			"pqc-readiness: tls_pq.classical_tls13_accepted: TLSv1.3, group x25519 (classical)",
			"pqc-readiness: tls_pq.classical_tls12_accepted: TLSv1.2, group x25519 (classical)"}, true},
		{"hybrid-only, P-384 certificate", "p384", hybrid, result.Pass, nil, false},
		{"hybrid-only, P-256 certificate", "p256", hybrid, result.Fail, []string{
			"pqc-readiness: tls_pq.certificate_not_flagged: flagged",
			"pqc-readiness: tls_pq.signature_not_flagged: flagged"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, _ := k.goPeer(t, tc.leaf, tc.groups, false)
			tg := peerTarget(p, k.target(p.Port, false))
			if tc.min13 {
				tg.TLS.MinVersion = "1.3"
			}
			r := runBundled(t, "pqc-readiness-audit-dimse.yaml", tg)
			if r.Verdict != tc.verdict {
				t.Fatalf("verdict %s, want %s: %v", r.Verdict, tc.verdict, outcomes(r))
			}
			if got := outcomes(r); strings.Join(got, "\n") != strings.Join(tc.want, "\n") {
				t.Fatalf("outcomes\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
			}
			if len(r.Steps) != 6 {
				t.Fatalf("%d steps, want 6", len(r.Steps))
			}
		})
	}
}

// Verifies: DVT-SRS-185, DVT-SRS-189
func TestPQCReadinessAuditDICOMweb(t *testing.T) {
	k := newPQPKI(t)
	for _, tc := range []struct {
		name    string
		groups  []tls.CurveID
		minTLS  uint16
		verdict result.Verdict
		want    []string
	}{
		{"classical-only HTTPS peer", []tls.CurveID{tls.CurveP384}, tls.VersionTLS12, result.Fail, []string{
			"pqc-readiness: tls_pq.default_pq: secp384r1 (classical)",
			"pqc-readiness: tls_pq.classical_tls13_accepted: TLSv1.3, group secp384r1 (classical)",
			"pqc-readiness: tls_pq.classical_tls12_accepted: TLSv1.2, group secp384r1 (classical)"}},
		{"hybrid, TLS 1.3 only", []tls.CurveID{tls.X25519MLKEM768, tls.SecP384r1MLKEM1024}, tls.VersionTLS13, result.Pass, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &tls.Config{Certificates: []tls.Certificate{k.leafs["p384"].TLS}, MinVersion: tc.minTLS, CurvePreferences: tc.groups}
			w := startWeb(t, cfg, fakepeer.WebScript{})
			tg := webTargetFor(t, w.URL, "secret-token-for-the-audit", &store.TLS{CAFile: k.pki.Root.File, Revocation: store.RevOff})
			r := runBundled(t, "pqc-readiness-audit-dicomweb.yaml", tg)
			if r.Verdict != tc.verdict {
				t.Fatalf("verdict %s, want %s: %v", r.Verdict, tc.verdict, outcomes(r))
			}
			if got := outcomes(r); strings.Join(got, "\n") != strings.Join(tc.want, "\n") {
				t.Fatalf("outcomes\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
			}
			if n := len(w.Requests()); n != 0 {
				t.Fatalf("the audit sent %d HTTP request(s): %+v", n, w.Requests())
			}
		})
	}
}
