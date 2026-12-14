package runner

// Per-target TLS settings (card L4d, issue #65).

import (
	"strings"
	"testing"

	"github.com/mulcahyio/libre-rws/modules/dvt/internal/engine"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/report"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/result"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/store"
)

// settingsTarget is a TLS target with the given per-target settings,
// normalised as a target file would be.
func settingsTarget(t *testing.T, legacy, probes string) *store.Target {
	t.Helper()
	tg := lab()
	tg.TLS = &store.TLS{LegacyCiphers: legacy, OldVersionProbes: probes}
	if err := tg.Normalize(); err != nil {
		t.Fatal(err)
	}
	return tg
}

func tlsExch(version, cipher string) result.Exchange {
	x := exch(1, "tls", engine.OpTLS, result.ExchangeCompleted)
	x.TLS = &result.TLSInfo{Version: version, Cipher: cipher, Verified: true}
	return x
}

// assocWith is goodAssoc behind a TLS handshake with the given suite.
func assocWith(version, cipher string) *fake {
	return &fake{assoc: func(engine.Peer, engine.AssociateRequest) engine.AssociateResult {
		r := goodAssoc()
		xs := []result.Exchange{tlsExch(version, cipher)}
		for i, x := range r.Exchanges {
			x.Seq = i + 2
			xs = append(xs, x)
		}
		r.Exchanges = xs
		return r
	}}
}

func echoWith(version, cipher string) *fake {
	return &fake{echo: engine.EchoResult{Associated: true, Status: ip(0), TLS: &result.TLSInfo{Version: version, Cipher: cipher, Verified: true}}}
}

func messages(s result.Step) string { return strings.Join(s.Messages, " | ") }

// Verifies: DVT-SRS-175
func TestLegacyCipherSetting(t *testing.T) {
	echoPlan := setup(t, "name: e\ntarget: t\nsteps:\n  - {id: echo, type: echo}\n")
	for _, c := range []struct {
		name, legacy, version, cipher string
		want                          result.Verdict
		text                          string // in the step's messages ("" = no legacy note at all)
	}{
		{"legacy suite, refuse", store.LegacyRefuse, "TLSv1.2", "AES128-SHA", result.Fail, "engine error: the connection used AES128-SHA, a cipher suite without forward secrecy that LibreDVT does not offer for this target (tls.legacy_ciphers: refuse)"},
		{"legacy suite, allow", store.LegacyAllow, "TLSv1.2", "AES128-GCM-SHA256", result.PassWithWarnings, "warning: legacy cipher suite AES128-GCM-SHA256 (no forward secrecy) used; allowed for this target by tls.legacy_ciphers: allow"},
		{"ECDHE suite, refuse", store.LegacyRefuse, "TLSv1.2", "ECDHE-RSA-AES128-SHA256", result.Pass, ""},
		{"DHE suite, allow", store.LegacyAllow, "TLSv1.2", "DHE-RSA-AES256-GCM-SHA384", result.Pass, ""},
		{"TLS 1.3, allow", store.LegacyAllow, "TLSv1.3", "TLS_AES_256_GCM_SHA384", result.Pass, ""},
	} {
		r := run(t, echoWith(c.version, c.cipher), echoPlan, settingsTarget(t, c.legacy, ""))
		s := stepOf(r, "echo")
		if r.Verdict != c.want {
			t.Errorf("v0.1 %s: run %s, want %s (%s)", c.name, r.Verdict, c.want, messages(s))
		}
		if c.text != "" && !strings.Contains(messages(s), c.text) {
			t.Errorf("v0.1 %s: messages %q, want %q", c.name, messages(s), c.text)
		}
		if c.text == "" && strings.Contains(messages(s), "legacy") {
			t.Errorf("v0.1 %s: unexpected legacy note %q", c.name, messages(s))
		}

		r = run(t, assocWith(c.version, c.cipher), setup(t, assocPlan), settingsTarget(t, c.legacy, ""))
		s = r.Steps[0]
		if r.Verdict != c.want || s.Verdict != c.want {
			t.Errorf("v0.2 %s: run %s step %s, want %s (%s)", c.name, r.Verdict, s.Verdict, c.want, messages(s))
		}
		var fs *result.Assertion
		for i, a := range s.Evidence.Assertions {
			if a.ID == "tls.forward_secrecy" {
				fs = &s.Evidence.Assertions[i]
			}
		}
		switch c.want {
		case result.PassWithWarnings:
			if fs == nil || fs.Outcome != result.AssertWarn || fs.Actual != c.cipher {
				t.Errorf("v0.2 %s: forward-secrecy assertion %+v", c.name, fs)
			}
			if !strings.HasSuffix(messages(s), "assertion(s) checked; verdict pass with warnings") {
				t.Errorf("v0.2 %s: closing message %q", c.name, messages(s))
			}
		case result.Fail:
			if len(s.Evidence.Errors) != 1 || s.Evidence.Errors[0].Kind != result.ProblemEngine || !strings.Contains(s.Evidence.Errors[0].Message, c.cipher) {
				t.Errorf("v0.2 %s: errors %+v", c.name, s.Evidence.Errors)
			}
			if strings.Contains(messages(s), "verdict pass") {
				t.Errorf("v0.2 %s: stale pass summary in %q", c.name, messages(s))
			}
		default:
			if fs != nil || len(s.Evidence.Errors) != 0 {
				t.Errorf("v0.2 %s: unexpected %+v %+v", c.name, fs, s.Evidence.Errors)
			}
		}
	}
}

// The worker gets --legacy-ciphers only for an "allow" target, on its own
// connections and tls_reject probes, never on key-exchange probes.
// Verifies: DVT-SRS-175
func TestLegacyCipherArgs(t *testing.T) {
	for _, c := range []struct {
		legacy string
		want   bool
	}{{store.LegacyRefuse, false}, {store.LegacyAllow, true}} {
		tg := settingsTarget(t, c.legacy, "")
		if got := engineTLS(tg).LegacyCiphers; got != c.want {
			t.Errorf("%s: engine TLS LegacyCiphers %t", c.legacy, got)
		}
	}
}

// A tls_reject probe's connection is the probe's result: a legacy suite on
// it is not a TLS problem of the step and adds no warning.
// Verifies: DVT-SRS-175
func TestLegacyCipherIgnoresProbes(t *testing.T) {
	f := &fake{probe: func(engine.Peer, string, string) engine.ProbeResult {
		x := tlsExch("TLSv1.2", "AES128-SHA")
		return engine.ProbeResult{Observation: engine.ObsHandshakeAlert, Detail: "alert", Exchanges: []result.Exchange{x}}
	}}
	r := run(t, f, setup(t, "name: p\ntarget: t\nsteps:\n  - {id: p, type: tls_reject, mode: no_client_cert}\n"), settingsTarget(t, store.LegacyRefuse, ""))
	s := r.Steps[0]
	if strings.Contains(messages(s), "legacy") || strings.Contains(messages(s), "forward secrecy") {
		t.Fatalf("probe connection checked for legacy suites: %s", messages(s))
	}
}

// Verifies: DVT-SRS-177
func TestOldVersionProbesSetting(t *testing.T) {
	src := "name: p\ntarget: t\nsteps:\n  - {id: v10, type: tls_reject, mode: tls_version, tls_version: \"1.0\"}\n  - {id: plain, type: tls_reject, mode: plaintext}\n"
	refused := func(engine.Peer, string, string) engine.ProbeResult {
		return engine.ProbeResult{Observation: engine.ObsHandshakeAlert, Detail: "protocol version"}
	}
	f := &fake{probe: refused}
	r := run(t, f, setup(t, src), settingsTarget(t, "", store.ProbesRefused))
	v10 := stepOf(r, "v10")
	if v10.Status != result.StepFailed || v10.Evidence == nil || len(v10.Evidence.Errors) != 1 ||
		v10.Evidence.Errors[0].Kind != result.ProblemConfig || !strings.Contains(v10.Evidence.Errors[0].Message, "old-version probes disabled for this target") ||
		len(v10.Evidence.Exchanges) != 0 {
		t.Fatalf("refused: %s %+v", v10.Status, v10.Evidence)
	}
	if len(f.calls) != 1 || f.calls[0] != "tls-probe" { // only the plaintext probe ran
		t.Fatalf("worker calls %v, want only the plaintext probe", f.calls)
	}
	if r.TLSSettings == nil || r.TLSSettings.OldVersionProbes != store.ProbesRefused {
		t.Fatalf("settings not in the run: %+v", r.TLSSettings)
	}

	f = &fake{probe: refused}
	r = run(t, f, setup(t, src), settingsTarget(t, "", ""))
	if s := stepOf(r, "v10"); s.Status != result.StepPassed || len(f.calls) != 2 {
		t.Fatalf("allowed (default): %s %v %s", s.Status, f.calls, messages(s))
	}
}

// Verifies: DVT-SRS-176
func TestHandshakeFailuresByTargetAndAE(t *testing.T) {
	src := "name: h\ntarget: t\nsteps:\n  - {id: echo, type: echo}\n" +
		"  - id: a\n    type: associate\n    contexts:\n      - {abstract_syntax: \"1.2.840.10008.1.1\", transfer_syntaxes: [\"1.2.840.10008.1.2\"], expect: accepted}\n" +
		"  - {id: probe, type: tls_reject, mode: no_client_cert}\n"
	f := &fake{
		echo: engine.EchoResult{TLSError: "certificate verification failed: unable to get local issuer certificate (code 20)"},
		assoc: func(engine.Peer, engine.AssociateRequest) engine.AssociateResult {
			x := exch(1, "tls", engine.OpTLS, result.ExchangeRefused)
			x.Error = &result.Problem{Kind: result.ProblemTLS, Message: "the target sent a TLS alert: HANDSHAKE_FAILURE"}
			return engine.AssociateResult{Exchanges: []result.Exchange{x}}
		},
		probe: func(engine.Peer, string, string) engine.ProbeResult { // a refused probe is the probe's result
			x := exch(1, "tls", engine.OpTLS, result.ExchangeRefused)
			x.Error = &result.Problem{Kind: result.ProblemTLS, Message: "alert certificate required"}
			return engine.ProbeResult{Observation: engine.ObsHandshakeAlert, Detail: "certificate required", Exchanges: []result.Exchange{x}}
		},
	}
	tg := settingsTarget(t, store.LegacyAllow, "")
	tg.Name, tg.CalledAET = "vendor-pacs", "VENDOR_PACS"
	r := run(t, f, setup(t, src), tg)
	hf := r.HandshakeFailures
	if len(hf) != 2 {
		t.Fatalf("handshake failures %+v, want the echo and the associate step only", hf)
	}
	want := []struct{ step, class, detail string }{
		{"echo", result.ProblemTLS, "unable to get local issuer certificate"},
		{"a", result.ProblemTLS, "HANDSHAKE_FAILURE"},
	}
	for i, w := range want {
		f := hf[i]
		if f.Step != w.step || f.Target != "vendor-pacs" || f.CalledAET != "VENDOR_PACS" || f.Endpoint != "h:104" ||
			f.ErrorClass != w.class || !strings.Contains(f.Detail, w.detail) ||
			f.Offer != "TLS 1.2 or later, forward-secret and legacy RSA key-transport suites" {
			t.Errorf("failure %d: %+v", i, f)
		}
	}
	// Every report format lists them.
	html, err := report.HTML(r)
	if err != nil {
		t.Fatal(err)
	}
	junit, err := report.JUnit(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range hf {
		line := report.HandshakeFailureLine(f)
		if !strings.Contains(string(junit), "tls.handshake_failure.") || !strings.Contains(string(junit), strings.ReplaceAll(f.Detail, "'", "&#39;")) {
			t.Errorf("JUnit lacks %q", line)
		}
		if !strings.Contains(string(html), f.Detail) || !strings.Contains(string(html), "VENDOR_PACS") {
			t.Errorf("HTML lacks %q", line)
		}
	}
	if !strings.Contains(string(html), `id="handshake-failures"`) || !strings.Contains(string(html), "legacy cipher suites: allow") {
		t.Errorf("HTML lacks the TLS settings card")
	}

	// Error classes of v0.1 messages.
	for msg, class := range map[string]string{
		"no answer within the timeout":                              result.ProblemTimeout,
		"the target closed the connection":                          result.ProblemConnectionClosed,
		"connection refused":                                        result.ProblemConnectionClosed,
		"client certificate or key not usable: x; nothing was sent": result.ProblemConfig,
		"the target sent a TLS alert: PROTOCOL_VERSION":             result.ProblemTLS,
	} {
		if got := errorClass(msg); got != class {
			t.Errorf("errorClass(%q) = %s, want %s", msg, got, class)
		}
	}
}

// A target without TLS has no TLS settings and no handshake list; a run
// with TLS and no failure says so.
// Verifies: DVT-SRS-176
func TestNoHandshakeFailures(t *testing.T) {
	p := setup(t, "name: e\ntarget: t\nsteps:\n  - {id: echo, type: echo}\n")
	if r := run(t, echoWith("", ""), p, lab()); r.TLSSettings != nil || r.HandshakeFailures != nil {
		t.Fatalf("plain target: %+v %+v", r.TLSSettings, r.HandshakeFailures)
	}
	r := run(t, echoWith("TLSv1.3", "TLS_AES_256_GCM_SHA384"), p, settingsTarget(t, "", ""))
	if r.TLSSettings == nil || r.TLSSettings.LegacyCiphers != store.LegacyRefuse || len(r.HandshakeFailures) != 0 {
		t.Fatalf("TLS target: %+v %+v", r.TLSSettings, r.HandshakeFailures)
	}
	html, _ := report.HTML(r)
	if !strings.Contains(string(html), "No failed TLS handshakes") {
		t.Fatal("HTML does not say there were no failed handshakes")
	}
}
