package report

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mulcahyio/libre-rws/modules/dvt/internal/result"
)

// Identity is what a run learned about the system under test: the TLS
// versions and certificates it saw and the implementation it announced
// (DVT-SRS-145). Reports show it once at the top, so an auditor sees the
// endpoint's identity without reading every exchange.
type Identity struct {
	TLSVersions []string   // distinct, in order of appearance
	Ciphers     []string   // distinct, in order of appearance
	Certs       []CertSeen // distinct leaf certificates (by SHA-256)
	Impl        []ImplSeen // distinct Implementation Class UID / Version Name pairs
	// KeyExchange is the run's Endpoint identity probe (DVT-SRS-170):
	// information only.
	KeyExchange *result.IdentityProbe
	Statement   string // result.ProbeStatement when KeyExchange is set (DVT-SRS-169)
}

// CertSeen is a peer certificate with what LibreDVT concluded about it.
type CertSeen struct {
	result.PeerCert
	Verified    bool   // verified in at least one handshake
	VerifyError string // the first verification error, when never verified
	AtRun       string // validity at the start of the run
}

// ImplSeen is an implementation identification from an A-ASSOCIATE-AC.
type ImplSeen struct {
	UID, Version string
}

// EndpointIdentity collects the identity facts of every v0.2 step. It
// returns nil for a run without any (v0.1 runs), so those render as before.
func EndpointIdentity(r *result.Run) *Identity {
	id := &Identity{}
	certs := map[string]int{}
	impls := map[ImplSeen]bool{}
	for _, s := range r.Steps {
		if s.Evidence == nil {
			continue
		}
		for _, x := range s.Evidence.Exchanges {
			if t := x.TLS; t != nil && t.Version != "" {
				id.TLSVersions = appendNew(id.TLSVersions, t.Version)
				id.Ciphers = appendNew(id.Ciphers, t.Cipher)
				if t.Peer != nil && t.Peer.SHA256 != "" {
					i, ok := certs[t.Peer.SHA256]
					if !ok {
						i = len(id.Certs)
						certs[t.Peer.SHA256] = i
						id.Certs = append(id.Certs, CertSeen{PeerCert: *t.Peer, AtRun: validity(*t.Peer, r.Started)})
					}
					c := &id.Certs[i]
					if t.Verified {
						c.Verified, c.VerifyError = true, ""
					} else if !c.Verified && c.VerifyError == "" {
						c.VerifyError = firstNonEmpty(t.VerifyError, "not verified")
					}
				}
			}
			if a := x.Association; a != nil && (a.ImplClassUID != "" || a.ImplVersion != "") {
				k := ImplSeen{UID: a.ImplClassUID, Version: a.ImplVersion}
				if !impls[k] {
					impls[k] = true
					id.Impl = append(id.Impl, k)
				}
			}
		}
	}
	if r.IdentityProbe != nil {
		id.KeyExchange, id.Statement = r.IdentityProbe, result.ProbeStatement
	}
	if len(id.TLSVersions) == 0 && len(id.Certs) == 0 && len(id.Impl) == 0 && id.KeyExchange == nil {
		return nil
	}
	return id
}

func appendNew(list []string, s string) []string {
	if s == "" {
		return list
	}
	for _, x := range list {
		if x == s {
			return list
		}
	}
	return append(list, s)
}

// validity says whether the certificate was valid when the run started and
// how long it had left, so an audit report shows an expiring certificate.
func validity(c result.PeerCert, at time.Time) string {
	nb, err1 := time.Parse(time.RFC3339, c.NotBefore)
	na, err2 := time.Parse(time.RFC3339, c.NotAfter)
	switch {
	case err1 != nil || err2 != nil || at.IsZero():
		return "unknown"
	case at.Before(nb):
		return "not yet valid at the start of the run"
	case !at.Before(na):
		return "expired at the start of the run"
	}
	days := int(na.Sub(at).Hours() / 24)
	return fmt.Sprintf("valid at the start of the run, %d day(s) left", days)
}

// ExchangeResult is the short result of an exchange: the HTTP status, the
// association result, the DIMSE status or the TLS version.
func ExchangeResult(x result.Exchange) string {
	var out string
	switch {
	case x.Probe != nil:
		out = ProbeLine(x.Probe)
	case x.HTTP != nil && x.HTTP.Status != 0:
		out = fmt.Sprintf("HTTP %d", x.HTTP.Status)
	case x.Association != nil:
		out = "association " + x.Association.Result
	case x.DIMSEStatus != "":
		out = "status " + x.DIMSEStatus
		if x.DIMSE != nil && x.DIMSE.ErrorComment != "" {
			out += " (" + x.DIMSE.ErrorComment + ")"
		}
	case x.TLS != nil && x.TLS.Version != "":
		out = x.TLS.Version
	}
	if x.Error != nil {
		out = strings.TrimSpace(out + " " + x.Error.Kind + " error: " + x.Error.Message)
	}
	return out
}

// OperationText is an exchange's operation, with its direction when one was
// recorded (DVT-SRS-196).
func OperationText(x result.Exchange) string {
	if x.Direction == "" {
		return x.Operation
	}
	return x.Operation + " (" + x.Direction + ")"
}

// matchText says whether an attribute matched the key sent for it.
func matchText(m *bool) string {
	if m == nil {
		return ""
	}
	return yesno(*m)
}

// junitWorklist are the facts of a worklist query as properties
// (DVT-SRS-196, -198).
func junitWorklist(w *result.Worklist) []junitProperty {
	ps := []junitProperty{{"workflow.statement", result.WorkflowStatement},
		{"worklist.masked", yesno(w.Masked)}, {"worklist.items", fmt.Sprint(len(w.Items))}}
	for _, k := range w.Keys {
		ps = append(ps, junitProperty{"worklist.key." + k.Name, k.Value})
	}
	if w.Profile != "" {
		ps = append(ps, junitProperty{"worklist.profile", w.Profile})
	}
	return ps
}

// junitMPPS are the facts of an mpps step as properties (DVT-SRS-196, -198).
func junitMPPS(m *result.MPPS) []junitProperty {
	ps := []junitProperty{{"workflow.statement", result.WorkflowStatement}, {"mpps.statement", result.MPPSStatement},
		{"mpps.sop_instance_uid", m.SOPInstanceUID}, {"mpps.final", m.Final}, {"mpps.references", fmt.Sprint(m.References)}}
	if m.TestID != "" {
		ps = append(ps, junitProperty{"mpps.test_id", m.TestID})
	}
	for _, r := range m.Refusals {
		ps = append(ps, junitProperty{"mpps.refusal." + r.Case, fmt.Sprintf("%s, expected %s, credited %s", r.Status, r.ExpectedStatus, yesno(r.Credited))})
	}
	for i, u := range m.LeftOpen {
		ps = append(ps, junitProperty{fmt.Sprintf("mpps.left_open.%d", i+1), u})
	}
	return ps
}

// ProbeLine is one probe on one line: offer, outcome and group
// (DVT-SRS-169).
func ProbeLine(p *result.ProbeInfo) string {
	switch p.Outcome {
	case "completed":
		s := fmt.Sprintf("offer %s: %s, group %s (%s)", p.Offer, p.Version, p.Group, p.GroupClass)
		if p.ClientAuth == result.ClientAuthRejected {
			s += "; " + ClientAuthLine(p)
		}
		return s
	case "refused":
		return fmt.Sprintf("offer %s: refused (TLS alert %d)", p.Offer, p.Alert)
	}
	if p.ClientAuth == result.ClientAuthRejected {
		return fmt.Sprintf("offer %s: %s", p.Offer, ClientAuthLine(p))
	}
	return fmt.Sprintf("offer %s: no result", p.Offer)
}

// ClientAuthLine is the target's answer to the client certificate, or to its
// absence, on one line; empty when it asked for none (DVT-SRS-171).
func ClientAuthLine(p *result.ProbeInfo) string {
	if p.ClientAuth == "" {
		return ""
	}
	what := "client certificate"
	if !p.ClientCertSent {
		what = "client without a certificate"
	}
	return what + " " + p.ClientAuth + " (" + p.ClientAuthDetail + ")"
}

// KeyExchangeLine is the Endpoint identity probe on one line.
func KeyExchangeLine(ip *result.IdentityProbe) string {
	if ip.Probe == nil {
		return "not determined (" + ip.NotDetermined + ")"
	}
	p := ip.Probe
	return fmt.Sprintf("%s, group %s (%s), by a probe with the default offer at %s; authentication: %s", p.Version, p.Group, p.GroupClass,
		ip.Started.UTC().Format(time.RFC3339), AuthText(p.Authentication))
}

// AuthText is an authentication class for a report (DVT-SRS-188):
// classical algorithms always carry the NIST IR 8547 note.
func AuthText(class string) string {
	switch class {
	case result.AuthClassical:
		return "classical (" + result.AuthNote + ")"
	case result.AuthPQ:
		return "post-quantum (ML-DSA)"
	}
	return "not determined"
}

// OfferedText is what a probe offered: groups, and TLS 1.3 suites when
// the offer limits them (DVT-SRS-186).
func OfferedText(p *result.ProbeInfo) string {
	if p.Ciphersuites == "" {
		return p.Groups
	}
	return p.Groups + " with " + p.Ciphersuites
}

// CertAlgLine is one presented certificate's algorithms (DVT-SRS-167,
// -188).
func CertAlgLine(c result.CertAlgInfo) string {
	s := fmt.Sprintf("%s: key %s, signature %s, %s", c.Subject, c.Key, c.Signature, c.Status)
	if len(c.Reasons) > 0 {
		s += " (" + strings.Join(c.Reasons, "; ") + ")"
	}
	if c.AuthClass != "" {
		s += "; " + AuthText(c.AuthClass)
	}
	return s
}

// exchangeLine is one exchange on one line (JUnit).
func exchangeLine(x result.Exchange) string {
	s := fmt.Sprintf("%s %s %s: %s", x.Protocol, OperationText(x), x.Endpoint, x.Outcome)
	if r := ExchangeResult(x); r != "" {
		s += " (" + r + ")"
	}
	return s
}

// AssertionLine is one assertion on one line (JUnit system-out).
func AssertionLine(a result.Assertion) string {
	s := a.Outcome + " " + a.ID
	if a.Subject != "" {
		s += " " + a.Subject
	}
	s += ": expected " + a.Expected + ", got " + a.Actual
	if a.Message != "" {
		s += " (" + a.Message + ")"
	}
	return s
}

// AssertionCounts is "N passed, N warned, N failed".
func AssertionCounts(e *result.Evidence) string {
	var p, w, f int
	for _, a := range e.Assertions {
		switch a.Outcome {
		case result.AssertPass:
			p++
		case result.AssertWarn:
			w++
		default:
			f++
		}
	}
	return fmt.Sprintf("%d passed, %d warned, %d failed", p, w, f)
}

// headerLines renders a header map as sorted "Name: value" lines. Values
// arrive already redacted (the Authorization value is [REDACTED]).
func headerLines(h map[string][]string) []string {
	out := make([]string, 0, len(h))
	for k, vs := range h {
		for _, v := range vs {
			out = append(out, k+": "+v)
		}
	}
	sort.Strings(out)
	return out
}

func pixels(sent, received string) string {
	switch {
	case sent == "" && received == "":
		return ""
	case sent == received:
		return "identical"
	case received == "":
		return "not received"
	default:
		return "different"
	}
}

func roles(r *result.Roles) string {
	if r == nil {
		return ""
	}
	return fmt.Sprintf("SCU %s, SCP %s", yesno(r.SCU), yesno(r.SCP))
}

func yesno(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func assertClass(outcome string) string {
	switch outcome {
	case result.AssertPass:
		return "pass"
	case result.AssertWarn:
		return "warn"
	default:
		return "fail"
	}
}

// junitIdentity adds the run's target and endpoint identity as suite
// properties.
func junitIdentity(r *result.Run) []junitProperty {
	var ps []junitProperty
	if t := r.TargetInfo; t != nil {
		ps = append(ps, junitProperty{"target.name", t.Name}, junitProperty{"target.protocol", t.Protocol},
			junitProperty{"target.endpoint", t.Endpoint}, junitProperty{"target.class", t.Class})
	}
	id := EndpointIdentity(r)
	if id == nil {
		return ps
	}
	if len(id.TLSVersions) > 0 {
		ps = append(ps, junitProperty{"identity.tls_versions", strings.Join(id.TLSVersions, ", ")},
			junitProperty{"identity.cipher_suites", strings.Join(id.Ciphers, ", ")})
	}
	for i, c := range id.Certs {
		p := fmt.Sprintf("identity.cert.%d.", i+1)
		ps = append(ps, junitProperty{p + "subject", c.Subject}, junitProperty{p + "issuer", c.Issuer},
			junitProperty{p + "san_dns", strings.Join(c.SANDNS, ", ")}, junitProperty{p + "san_ip", strings.Join(c.SANIP, ", ")},
			junitProperty{p + "not_before", c.NotBefore}, junitProperty{p + "not_after", c.NotAfter},
			junitProperty{p + "sha256", c.SHA256}, junitProperty{p + "verified", yesno(c.Verified)},
			junitProperty{p + "at_run", c.AtRun})
		if c.VerifyError != "" {
			ps = append(ps, junitProperty{p + "verify_error", c.VerifyError})
		}
	}
	for i, m := range id.Impl {
		p := fmt.Sprintf("identity.implementation.%d.", i+1)
		ps = append(ps, junitProperty{p + "class_uid", m.UID}, junitProperty{p + "version_name", m.Version})
	}
	if k := id.KeyExchange; k != nil {
		ps = append(ps, junitProperty{"identity.key_exchange", KeyExchangeLine(k)}, junitProperty{"identity.key_exchange.statement", id.Statement})
		if k.Probe != nil {
			ps = append(ps, probeProps("identity.key_exchange", k.Probe)...)
		}
	}
	return ps
}

// junitEvidence adds a v0.2 step's evidence as test case properties: the
// verdict, every exchange with its TLS and association facts, and every
// per-instance result (DVT-SRS-145).
func junitEvidence(s result.Step) []junitProperty {
	e := s.Evidence
	if e == nil {
		return nil
	}
	ps := []junitProperty{{"verdict", string(s.Verdict)}, {"assertions", AssertionCounts(e)},
		{"target.protocol", e.Target.Protocol}, {"target.endpoint", e.Target.Endpoint}}
	for _, x := range e.Exchanges {
		p := fmt.Sprintf("exchange.%d", x.Seq)
		ps = append(ps, junitProperty{p, exchangeLine(x)})
		if t := x.TLS; t != nil {
			ps = append(ps, junitProperty{p + ".tls.version", t.Version}, junitProperty{p + ".tls.cipher", t.Cipher},
				junitProperty{p + ".tls.verified", yesno(t.Verified)}, junitProperty{p + ".tls.client_cert_sent", yesno(t.ClientCertSent)})
			if t.VerifyError != "" {
				ps = append(ps, junitProperty{p + ".tls.verify_error", t.VerifyError})
			}
			if c := t.Peer; c != nil {
				ps = append(ps, junitProperty{p + ".tls.peer_subject", c.Subject}, junitProperty{p + ".tls.peer_issuer", c.Issuer},
					junitProperty{p + ".tls.peer_not_after", c.NotAfter}, junitProperty{p + ".tls.peer_sha256", c.SHA256})
			}
		}
		if x.Probe != nil {
			ps = append(ps, probeProps(p+".probe", x.Probe)...)
		}
		if a := x.Association; a != nil {
			ps = append(ps, junitProperty{p + ".association.result", a.Result})
			if a.ImplClassUID != "" || a.ImplVersion != "" {
				ps = append(ps, junitProperty{p + ".association.impl_class_uid", a.ImplClassUID}, junitProperty{p + ".association.impl_version", a.ImplVersion})
			}
			if a.Reject != nil {
				ps = append(ps, junitProperty{p + ".association.reject", fmt.Sprintf("result %d, source %d, reason %d", a.Reject.Result, a.Reject.Source, a.Reject.Reason)})
			}
			for _, c := range a.Contexts {
				v := c.AbstractSyntax + " " + c.Result
				if c.AcceptedTransferSyntax != "" {
					v += " " + c.AcceptedTransferSyntax
				}
				if c.Reason != "" {
					v += " (" + c.Reason + ")"
				}
				ps = append(ps, junitProperty{fmt.Sprintf("%s.association.context.%d", p, c.ID), v})
			}
		}
	}
	for i, in := range e.Instances {
		v := in.SOPInstanceUID
		if in.RemoteResult != "" {
			v += ": " + in.RemoteResult
		}
		if in.Reason != "" {
			v += " (" + in.Reason + ")"
		}
		if px := pixels(in.PixelSHA256Sent, in.PixelSHA256Received); px != "" {
			v += "; pixels " + px
		}
		ps = append(ps, junitProperty{fmt.Sprintf("instance.%d", i+1), v})
	}
	if e.Worklist != nil {
		ps = append(ps, junitWorklist(e.Worklist)...)
	}
	if e.MPPS != nil {
		ps = append(ps, junitMPPS(e.MPPS)...)
	}
	for i, p := range e.Errors {
		ps = append(ps, junitProperty{fmt.Sprintf("problem.%d", i+1), p.Kind + ": " + p.Message})
	}
	return ps
}

// probeProps are a probe's facts as JUnit properties (DVT-SRS-165, -167,
// -169).
func probeProps(p string, pr *result.ProbeInfo) []junitProperty {
	ps := []junitProperty{{p + ".offer", pr.Offer}, {p + ".offered_groups", pr.Groups}, {p + ".outcome", pr.Outcome}}
	if pr.Ciphersuites != "" {
		ps = append(ps, junitProperty{p + ".offered_ciphersuites", pr.Ciphersuites})
	}
	if pr.Group != "" {
		ps = append(ps, junitProperty{p + ".version", pr.Version}, junitProperty{p + ".group", pr.Group},
			junitProperty{p + ".group_class", pr.GroupClass}, junitProperty{p + ".group_source", pr.GroupSource},
			junitProperty{p + ".cipher", pr.Cipher}, junitProperty{p + ".authentication", AuthText(pr.Authentication)})
	}
	if pr.Alert != 0 {
		ps = append(ps, junitProperty{p + ".alert", fmt.Sprint(pr.Alert)})
	}
	if pr.ClientAuth != "" {
		ps = append(ps, junitProperty{p + ".client_auth", ClientAuthLine(pr)})
	}
	if pr.ClientCertificate != nil {
		ps = append(ps, junitProperty{p + ".client_certificate", CertAlgLine(*pr.ClientCertificate)})
	}
	if pr.SignatureType != "" {
		ps = append(ps, junitProperty{p + ".signature_type", pr.SignatureType + " (" + pr.SignatureTypeStatus + ")" + classSuffix(pr.SignatureTypeClass)})
	}
	for i, c := range pr.Certificates {
		ps = append(ps, junitProperty{fmt.Sprintf("%s.certificate.%d", p, i), CertAlgLine(c)})
	}
	return ps
}

// TLSSettingsLine is the target's per-target TLS settings on one line
// (DVT-SRS-175, -177, decision 14).
func TLSSettingsLine(t *result.TLSSettings) string {
	s := fmt.Sprintf("TLS %s or later; legacy cipher suites: %s; old-version probes: %s; client certificate: %s; trust: %s; revocation: %s (lookups %s, %d CRL file(s))",
		t.MinVersion, t.LegacyCiphers, t.OldVersionProbes, yesno(t.ClientCert), t.Trust, t.Revocation, t.RevocationLookups, t.CRLFiles)
	if t.MoveClientCert != "" {
		s += "; client certificate on C-MOVE to LibreDVT: " + t.MoveClientCert
	}
	return s
}

// HandshakeFailureLine is one failed TLS handshake (DVT-SRS-176): target,
// AE title or base URL, endpoint, error class and offer.
func HandshakeFailureLine(f result.HandshakeFailure) string {
	who := "called AE " + f.CalledAET
	if f.BaseURL != "" {
		who = "base URL " + f.BaseURL
	}
	return fmt.Sprintf("target %s, %s, %s, step %s: %s error: %s (offered %s)", f.Target, who, f.Endpoint, f.Step, f.ErrorClass, f.Detail, f.Offer)
}

// junitTLS are the run's TLS settings and failed handshakes as properties.
func junitTLS(r *result.Run) []junitProperty {
	var ps []junitProperty
	if r.TLSSettings != nil {
		ps = append(ps, junitProperty{"tls_settings", TLSSettingsLine(r.TLSSettings)})
	}
	ps = append(ps, junitProperty{"tls.handshake_failures", fmt.Sprint(len(r.HandshakeFailures))})
	for i, f := range r.HandshakeFailures {
		ps = append(ps, junitProperty{fmt.Sprintf("tls.handshake_failure.%d", i+1), HandshakeFailureLine(f)})
	}
	return ps
}

// revocationText says what each run-level revocation status means.
var revocationText = map[string]string{
	"good":         "not revoked: every checked certificate is good",
	"revoked":      "REVOKED",
	"undetermined": "could not be determined",
	"no_source":    "not checked: no revocation source (no CRL file, no lookups allowed, no OCSP response stapled)",
	"off":          "not checked (tls.revocation: off)",
	"engine_error": "engine error",
}

// RevocationLine is the run's revocation check on one line (DVT-SRS-180).
func RevocationLine(rv *result.Revocation) string {
	text := firstNonEmpty(revocationText[rv.Status], rv.Status)
	if rv.Status == "no_source" {
		var none []string
		for _, c := range rv.Certificates {
			if c.Status == "no_source" {
				none = append(none, c.Subject)
			}
		}
		if len(none) < len(rv.Certificates) {
			text = fmt.Sprintf("partly checked: no revocation source for %s; the other certificates are not revoked", strings.Join(none, ", "))
		}
	}
	s := fmt.Sprintf("%s (policy %s", text, rv.Policy)
	if rv.Probed {
		s += fmt.Sprintf(", OCSP response stapled: %s", yesno(rv.Stapled))
	}
	s += ")"
	if rv.Detail != "" {
		s += ": " + rv.Detail
	}
	return s
}

// RevocationCertLine is one checked certificate with its sources.
func RevocationCertLine(c result.CertRevocation) string {
	s := fmt.Sprintf("%s: %s", c.Subject, c.Status)
	for _, x := range c.Sources {
		s += fmt.Sprintf("; %s %s: %s", x.Kind, x.Ref, x.Outcome)
		if x.Detail != "" {
			s += " (" + x.Detail + ")"
		}
		if !x.NextUpdate.IsZero() {
			s += fmt.Sprintf(", valid %s to %s", x.ThisUpdate.UTC().Format(time.RFC3339), x.NextUpdate.UTC().Format(time.RFC3339))
		}
		if !x.RevokedAt.IsZero() {
			s += ", revoked at " + x.RevokedAt.UTC().Format(time.RFC3339)
		}
	}
	return s
}

// RevocationFetchLine is one lookup LibreDVT made (DVT-SRS-181).
func RevocationFetchLine(f result.RevocationFetch) string {
	s := fmt.Sprintf("%s %s", f.Method, f.URL)
	if f.Status != 0 {
		s += fmt.Sprintf(": HTTP %d, %d bytes", f.Status, f.Size)
	}
	if f.Error != "" {
		s += ": " + f.Error
	}
	return s
}

// junitRevocation are the run's revocation facts as properties.
func junitRevocation(rv *result.Revocation) []junitProperty {
	ps := []junitProperty{{"revocation", RevocationLine(rv)}, {"revocation.status", rv.Status}}
	for i, c := range rv.Certificates {
		ps = append(ps, junitProperty{fmt.Sprintf("revocation.certificate.%d", i+1), RevocationCertLine(c)})
	}
	for i, f := range rv.Fetches {
		ps = append(ps, junitProperty{fmt.Sprintf("revocation.lookup.%d", i+1), RevocationFetchLine(f)})
	}
	return ps
}

// classSuffix is "; <authentication class>" for a known class.
func classSuffix(class string) string {
	if class == "" {
		return ""
	}
	return "; " + AuthText(class)
}
