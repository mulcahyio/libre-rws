package runner

// Per-target TLS settings (LibreDVT 0.3, card L4d, issue #65): decisions
// 13–15 asked for these "per allowed connection", which in LibreDVT is a
// target (v0.3-plan.md default 1).

import (
	"fmt"
	"strings"

	"github.com/mulcahyio/libre-rws/modules/dvt/internal/engine"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/plan"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/result"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/store"
)

// legacyWarnPrefix starts the message of a v0.1 step whose connection used
// a non-forward-secret suite the target allows (DVT-SRS-175).
const legacyWarnPrefix = "warning: legacy cipher suite "

// probesRefusedMsg is the reason a tls_version probe is not sent
// (DVT-SRS-177): the step fails, it never passes or skips (decision 8).
const probesRefusedMsg = "old-version probes disabled for this target (tls.old_version_probes: refused); refusal of TLS 1.0/1.1 not tested"

// legacySuite reports whether a negotiated cipher suite gives no forward
// secrecy. Every TLS 1.3 suite is forward-secret; in TLS 1.2 only the
// ECDHE and DHE suites are (OpenSSL names, as the worker reports them).
func legacySuite(version, cipher string) bool {
	if version != "TLSv1.2" || cipher == "" {
		return false
	}
	return !strings.HasPrefix(cipher, "ECDHE-") && !strings.HasPrefix(cipher, "DHE-")
}

func legacyAllowed(t *store.Target) bool {
	return t != nil && t.TLS != nil && t.TLS.LegacyCiphers == store.LegacyAllow
}

// v01Cipher applies DVT-SRS-175 to the connection of a v0.1 step. With
// `legacy_ciphers: refuse` LibreDVT never offers a legacy suite, so one in
// the facts is an engine error; with `allow` it is a warning the step
// carries (the step's verdict becomes pass with warnings in finishV01).
func v01Cipher(s *result.Step, t *store.Target, info *result.TLSInfo) bool {
	if !legacySuite(info.Version, info.Cipher) {
		return true
	}
	if !legacyAllowed(t) {
		s.Failf(fmt.Sprintf("engine error: the connection used %s, a cipher suite without forward secrecy that LibreDVT does not offer for this target (tls.legacy_ciphers: refuse)", info.Cipher))
		return false
	}
	s.Messages = append(s.Messages, legacyWarnPrefix+info.Cipher+" (no forward secrecy) used; allowed for this target by tls.legacy_ciphers: allow")
	return true
}

// finishV01 gives a passed v0.1 step that carries a legacy-suite warning
// the verdict pass with warnings, so the run cannot look clean.
func finishV01(s *result.Step) {
	if v02(s.Type) || s.Status != result.StepPassed {
		return
	}
	for _, m := range s.Messages {
		if strings.HasPrefix(m, legacyWarnPrefix) {
			s.Verdict = result.PassWithWarnings
			return
		}
	}
}

// ownConnections reports whether a step's connections use LibreDVT's own
// TLS offer. tls_reject and tls_pq connections are probes with offers of
// their own (an old version, fixed key-exchange groups): their handshakes
// and suites are their result, not a TLS problem of the step.
func ownConnections(typ string) bool {
	switch typ {
	case plan.Associate, plan.Qido, plan.Wado, plan.Stow, plan.MWL, plan.MPPS:
		return true
	}
	return false
}

// v02Cipher applies DVT-SRS-175 to every TLS connection of a v0.2 step.
func v02Cipher(s *result.Step, t *store.Target) {
	if s.Evidence == nil || !ownConnections(s.Type) {
		return
	}
	for _, x := range s.Evidence.Exchanges {
		if x.TLS == nil || !legacySuite(x.TLS.Version, x.TLS.Cipher) {
			continue
		}
		if !legacyAllowed(t) {
			s.AmendEvidence(nil, &result.Problem{Kind: result.ProblemEngine, Message: fmt.Sprintf(
				"the connection to %s used %s, a cipher suite without forward secrecy that LibreDVT does not offer for this target (tls.legacy_ciphers: refuse)", x.Endpoint, x.TLS.Cipher)})
			continue
		}
		s.AmendEvidence(&result.Assertion{ID: "tls.forward_secrecy", Subject: x.Endpoint, Expected: "forward-secret cipher suite",
			Actual: x.TLS.Cipher, Outcome: result.AssertWarn,
			Message: "legacy cipher suite (no forward secrecy) used; allowed for this target by tls.legacy_ciphers: allow"}, nil)
	}
}

// effectiveTLS is the target's TLS block with its defaults; an https
// DICOMweb target may have none.
func effectiveTLS(t *store.Target) store.TLS {
	if t.TLS != nil {
		return *t.TLS
	}
	return store.TLS{MinVersion: "1.2", LegacyCiphers: store.LegacyRefuse, OldVersionProbes: store.ProbesAllowed,
		Revocation: store.RevCheck, RevocationLookups: store.LookupsOff}
}

// tlsSettings is the target's TLS block as reports show it.
func tlsSettings(t *store.Target) *result.TLSSettings {
	if t == nil || !t.HasTLS() {
		return nil
	}
	c := effectiveTLS(t)
	trust := "image trust store"
	if c.CAFile != "" {
		trust = "configured CA file"
	}
	return &result.TLSSettings{MinVersion: c.MinVersion, LegacyCiphers: c.LegacyCiphers, OldVersionProbes: c.OldVersionProbes,
		MoveClientCert: c.MoveClientCert, ClientCert: c.ClientCertFile != "", Trust: trust,
		Revocation: c.Revocation, RevocationLookups: c.RevocationLookups, CRLFiles: len(c.CRLFiles)}
}

// offerText says what LibreDVT offered on the target's own connections.
func offerText(t *store.Target) string {
	c := effectiveTLS(t)
	suites := "forward-secret suites only"
	if c.LegacyCiphers == store.LegacyAllow {
		suites = "forward-secret and legacy RSA key-transport suites"
	}
	return fmt.Sprintf("TLS %s or later, %s", c.MinVersion, suites)
}

// errorClass sorts a v0.1 TLS error text (the worker's classify_error
// messages) into the problem kinds of the evidence model.
func errorClass(msg string) string {
	switch {
	case strings.Contains(msg, "within the timeout"):
		return result.ProblemTimeout
	case strings.Contains(msg, "closed the connection"), strings.Contains(msg, "was reset"),
		strings.Contains(msg, "connection refused"), strings.Contains(msg, "connection failed"):
		return result.ProblemConnectionClosed
	case strings.Contains(msg, "nothing was sent"):
		return result.ProblemConfig
	}
	return result.ProblemTLS
}

// handshakeFailures lists every failed TLS handshake of the run's own
// connections, with the target, its AE title or base URL and what was
// offered (DVT-SRS-176).
func handshakeFailures(r *result.Run, t *store.Target) []result.HandshakeFailure {
	if t == nil || !t.HasTLS() {
		return nil
	}
	base := result.HandshakeFailure{Target: t.Name, Offer: offerText(t)}
	if t.Proto() == store.DICOMweb {
		base.BaseURL = t.BaseURL
	} else {
		base.CalledAET, base.Endpoint = t.CalledAET, fmt.Sprintf("%s:%d", t.Host, t.Port)
	}
	var out []result.HandshakeFailure
	for _, s := range r.Steps {
		if s.Evidence == nil {
			for _, m := range s.Messages {
				if why, ok := strings.CutPrefix(m, "TLS error: "); ok {
					f := base
					f.Step, f.ErrorClass, f.Detail = s.ID, errorClass(why), why
					out = append(out, f)
				}
			}
			continue
		}
		if !ownConnections(s.Type) {
			continue
		}
		for _, x := range s.Evidence.Exchanges {
			if x.Operation != engine.OpTLS || x.Outcome == result.ExchangeCompleted {
				continue
			}
			f := base
			f.Step, f.ErrorClass, f.Detail = s.ID, result.ProblemTLS, "handshake "+x.Outcome
			if x.Error != nil {
				f.ErrorClass, f.Detail = x.Error.Kind, x.Error.Message
			}
			if x.Endpoint != "" {
				f.Endpoint = x.Endpoint
			}
			out = append(out, f)
		}
	}
	return out
}
