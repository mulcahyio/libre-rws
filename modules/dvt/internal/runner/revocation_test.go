package runner

// Certificate revocation in a run (card L4e, issue #67).

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mulcahyio/libre-rws/modules/dvt/internal/engine"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/report"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/result"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/store"
)

func revProbeFixture(t *testing.T, name string) engine.RevocationProbeResult {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "engine", "testdata", "revocation", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var r engine.RevocationProbeResult
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

// fixtureLeaf is the SHA-256 of the leaf the recorded probe saw, so a fake
// step can present the same certificate.
func fixtureLeaf(t *testing.T, name string) string {
	t.Helper()
	pc, err := engine.DecodeProbe(revProbeFixture(t, name))
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%x", sha256.Sum256(pc.Chain[0].Raw))
}

func revTarget(t *testing.T, policy, lookups string) *store.Target {
	t.Helper()
	tg := lab()
	tg.TLS = &store.TLS{Revocation: policy, RevocationLookups: lookups}
	if err := tg.Normalize(); err != nil {
		t.Fatal(err)
	}
	return tg
}

// revFake answers every echo over TLS with the leaf `leaf`, and the
// revocation probe with the recorded fixture `probe`.
func revFake(t *testing.T, probe, leaf string) *fake {
	t.Helper()
	f := echoWith("TLSv1.3", "TLS_AES_256_GCM_SHA384")
	f.echo.TLS.Peer = &result.PeerCert{Subject: "CN=peer", SHA256: leaf}
	pr := revProbeFixture(t, probe)
	f.revFn = func(engine.PQTarget) (engine.RevocationProbeResult, string, error) { return pr, "{}", nil }
	return f
}

func echoRun(t *testing.T, f *fake, tg *store.Target) *result.Run {
	t.Helper()
	return run(t, f, setup(t, "name: e\ntarget: t\nsteps:\n  - {id: echo, type: echo}\n"), tg)
}

// Verifies: DVT-SRS-180, DVT-SRS-182
func TestRevocationInRun(t *testing.T) {
	revokedLeaf := fixtureLeaf(t, "tls13-staple-revoked")
	goodLeaf := fixtureLeaf(t, "tls13-no-staple")
	for _, c := range []struct {
		name, probe, leaf, policy, lookups string
		want                               result.Verdict
		status                             string // the run's revocation status
		text                               string // in the step's messages ("" = no revocation note)
	}{
		{"revoked staple, check", "tls13-staple-revoked", revokedLeaf, "", "", result.Fail, "revoked", "revocation: certificate revoked: "},
		{"revoked staple, require", "tls13-staple-revoked", revokedLeaf, store.RevRequire, "", result.Fail, "revoked", "revocation: certificate revoked: "},
		{"revoked staple, off", "tls13-staple-revoked", revokedLeaf, store.RevOff, "", result.Pass, "off", ""},
		{"no source, check (default)", "tls13-no-staple", goodLeaf, "", "", result.Pass, "no_source", ""},
		{"no source, require", "tls13-no-staple", goodLeaf, store.RevRequire, "", result.Fail, "no_source", "not checked: no revocation source (tls.revocation: require)"},
		{"another leaf than the probe, check", "tls13-staple-revoked", goodLeaf, "", "", result.PassWithWarnings, "revoked", "warning: revocation status could not be determined: this step's connection presented another certificate"},
		{"another leaf than the probe, require", "tls13-staple-revoked", goodLeaf, store.RevRequire, "", result.Fail, "revoked", "revocation: status could not be determined (tls.revocation: require): this step's connection presented another certificate"},
		{"no source, another leaf, check", "tls13-no-staple", revokedLeaf, "", "", result.Pass, "no_source", ""},
		{"no source, another leaf, require", "tls13-no-staple", revokedLeaf, store.RevRequire, "", result.Fail, "no_source", "status could not be determined (tls.revocation: require): this step's connection presented another certificate"},
		{"lookups fail, check", "tls13-no-staple", goodLeaf, "", store.LookupsAllowed, result.PassWithWarnings, "undetermined", "warning: revocation status could not be determined"},
		{"lookups fail, require", "tls13-no-staple", goodLeaf, store.RevRequire, store.LookupsAllowed, result.Fail, "undetermined", "status could not be determined (tls.revocation: require)"},
	} {
		f := revFake(t, c.probe, c.leaf)
		r := echoRun(t, f, revTarget(t, c.policy, c.lookups))
		s := stepOf(r, "echo")
		if r.Verdict != c.want || r.Revocation == nil || r.Revocation.Status != c.status {
			t.Errorf("%s: run %s, revocation %+v, want %s/%s (%s)", c.name, r.Verdict, r.Revocation, c.want, c.status, messages(s))
			continue
		}
		if c.text == "" && strings.Contains(messages(s), "revocation") {
			t.Errorf("%s: unexpected note %q", c.name, messages(s))
		}
		if c.text != "" && !strings.Contains(messages(s), c.text) {
			t.Errorf("%s: messages %q, want %q", c.name, messages(s), c.text)
		}
		switch c.lookups {
		case store.LookupsAllowed: // the leaf's own URLs, in order, nothing else
			if strings.Join(f.fetched, " ") != "http://crl.test/inter.crl http://ocsp.test/" {
				t.Errorf("%s: lookups %v", c.name, f.fetched)
			}
			if len(r.Revocation.Fetches) != 2 {
				t.Errorf("%s: lookups not recorded: %+v", c.name, r.Revocation.Fetches)
			}
		default:
			if len(f.fetched) != 0 {
				t.Errorf("%s: lookups made although off: %v", c.name, f.fetched)
			}
		}
		if (c.policy == store.RevOff) == (f.revCalls != 0) {
			t.Errorf("%s: %d revocation probes", c.name, f.revCalls)
		}
	}
}

// A v0.2 step gets the assertion tls.revocation; a probe whose handshake
// failed leaves the status undetermined; an output LibreDVT cannot read is
// an engine error that fails the step.
// Verifies: DVT-SRS-180, DVT-SRS-182
func TestRevocationOnV02Steps(t *testing.T) {
	revokedLeaf := fixtureLeaf(t, "tls13-staple-revoked")
	assoc := func(leaf string) *fake {
		f := assocWith("TLSv1.3", "TLS_AES_256_GCM_SHA384")
		inner := f.assoc
		f.assoc = func(p engine.Peer, req engine.AssociateRequest) engine.AssociateResult {
			r := inner(p, req)
			r.Exchanges[0].TLS.Peer = &result.PeerCert{Subject: "CN=peer", SHA256: leaf}
			return r
		}
		return f
	}
	f := assoc(revokedLeaf)
	pr := revProbeFixture(t, "tls13-staple-revoked")
	f.revFn = func(engine.PQTarget) (engine.RevocationProbeResult, string, error) { return pr, "{}", nil }
	r := run(t, f, setup(t, assocPlan), revTarget(t, "", ""))
	var a *result.Assertion
	for i, x := range r.Steps[0].Evidence.Assertions {
		if x.ID == "tls.revocation" {
			a = &r.Steps[0].Evidence.Assertions[i]
		}
	}
	if r.Verdict != result.Fail || a == nil || a.Outcome != result.AssertFail || a.Actual != "revoked" || !strings.Contains(a.Message, "OCSP status revoked") {
		t.Fatalf("revoked on a v0.2 step: %s %+v", r.Verdict, a)
	}

	failed := revProbeFixture(t, "tls13-no-staple")
	failed.Verify = "62 (hostname mismatch)"
	for policy, want := range map[string]result.Verdict{"": result.PassWithWarnings, store.RevRequire: result.Fail} {
		f = assoc(revokedLeaf)
		f.revFn = func(engine.PQTarget) (engine.RevocationProbeResult, string, error) { return failed, "{}", nil }
		r = run(t, f, setup(t, assocPlan), revTarget(t, policy, ""))
		if r.Verdict != want || r.Revocation.Status != engine.RevUndetermined || !strings.Contains(r.Revocation.Detail, "hostname mismatch") {
			t.Errorf("probe handshake failed, policy %q: %s %+v", policy, r.Verdict, r.Revocation)
		}
	}

	garbage := revProbeFixture(t, "tls13-no-staple")
	garbage.Messages[0].Length = "0001"
	f = assoc(revokedLeaf)
	f.revFn = func(engine.PQTarget) (engine.RevocationProbeResult, string, error) { return garbage, "{}", nil }
	r = run(t, f, setup(t, assocPlan), revTarget(t, "", ""))
	ev := r.Steps[0].Evidence
	if r.Verdict != result.Fail || r.Revocation.Status != "engine_error" || len(ev.Errors) != 1 || ev.Errors[0].Kind != result.ProblemEngine {
		t.Fatalf("unreadable probe output: %s %+v %+v", r.Verdict, r.Revocation, ev.Errors)
	}
}

// Steps without a verified connection of their own (tls_reject probes,
// failed handshakes, plain targets) get nothing; every report shows the
// run's revocation record.
// Verifies: DVT-SRS-180
func TestRevocationReported(t *testing.T) {
	f := revFake(t, "tls13-staple-revoked", fixtureLeaf(t, "tls13-staple-revoked"))
	r := echoRun(t, f, revTarget(t, "", ""))
	html, err := report.HTML(r)
	if err != nil {
		t.Fatal(err)
	}
	junit, err := report.JUnit(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`id="revocation"`, "REVOKED", "CN=peer-revoked: revoked", "stapled_ocsp handshake: revoked"} {
		if !strings.Contains(string(html), want) {
			t.Errorf("HTML lacks %q", want)
		}
	}
	for _, want := range []string{`name="revocation.status" value="revoked"`, "revocation.certificate.1"} {
		if !strings.Contains(string(junit), want) {
			t.Errorf("JUnit lacks %q", want)
		}
	}
	// Plain target: no probe, no record.
	f = revFake(t, "tls13-staple-revoked", "x")
	f.echo = engine.EchoResult{Associated: true, Status: ip(0)}
	r = run(t, f, setup(t, "name: e\ntarget: t\nsteps:\n  - {id: echo, type: echo}\n"), lab())
	if r.Revocation != nil || f.revCalls != 0 || r.Verdict != result.Pass {
		t.Fatalf("plain target: %+v, %d probes, %s", r.Revocation, f.revCalls, r.Verdict)
	}
}

// A chain whose leaf was checked but whose intermediate had no source is
// "partly checked", never "not checked" (decision 33).
// Verifies: DVT-SRS-180
func TestRevocationLinePartly(t *testing.T) {
	rv := &result.Revocation{Policy: "check", Status: "no_source", Probed: true, Stapled: true, Certificates: []result.CertRevocation{
		{Subject: "CN=leaf", Status: "good"}, {Subject: "CN=inter", Status: "no_source"}}}
	if got := report.RevocationLine(rv); got != "partly checked: no revocation source for CN=inter; the other certificates are not revoked (policy check, OCSP response stapled: yes)" {
		t.Errorf("partly: %q", got)
	}
	rv.Certificates[0].Status = "no_source"
	rv.Stapled = false
	if got := report.RevocationLine(rv); !strings.HasPrefix(got, "not checked: no revocation source (no CRL file") {
		t.Errorf("none: %q", got)
	}
}
