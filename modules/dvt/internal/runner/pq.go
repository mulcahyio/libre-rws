package runner

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mulcahyio/libre-rws/modules/dvt/internal/engine"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/plan"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/result"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/store"
)

// OpTLSProbe is the operation name of a post-quantum probe handshake in
// the evidence (DVT-SRS-165).
const OpTLSProbe = "TLS-PROBE"

// ProbeStatement is the sentence every report shows with probe results
// (DVT-SRS-169).
const ProbeStatement = result.ProbeStatement

// pqTarget is the TLS endpoint of a target for a probe: host and port of
// a DIMSE target, or of an https base URL.
func pqTarget(p *plan.Plan, t *store.Target) (engine.PQTarget, error) {
	pt := engine.PQTarget{Timeout: p.Timeout, TLS: engineTLS(t)}
	if t.Proto() != store.DICOMweb {
		pt.Host, pt.Port = t.Host, t.Port
		return pt, nil
	}
	u, err := url.Parse(t.BaseURL)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" {
		return pt, fmt.Errorf("base URL %q is not an https URL", t.BaseURL)
	}
	pt.Host, pt.Port = u.Hostname(), 443
	if s := u.Port(); s != "" {
		if pt.Port, err = strconv.Atoi(s); err != nil {
			return pt, fmt.Errorf("base URL %q: bad port", t.BaseURL)
		}
	}
	return pt, nil
}

// probe is one probe's record.
type probe struct {
	offer string
	obs   engine.PQObservation
	info  *result.ProbeInfo
}

// runProbe makes one probe handshake and reads it. An error is an engine
// error: the output could not be trusted (DVT-SRS-166).
func (rn *Runner) runProbe(ctx context.Context, pt engine.PQTarget, client *result.CertAlgInfo, offer string) (*probe, result.Exchange, string, error) {
	x := result.Exchange{Protocol: "tls", Operation: OpTLSProbe, Endpoint: pt.Host + ":" + strconv.Itoa(pt.Port), Started: time.Now().UTC()}
	r, raw, err := rn.Engines.PQProbe(ctx, pt, offer)
	if err == nil {
		if !r.Started.IsZero() {
			x.Started = r.Started
		}
		x.DurationMS = r.DurationMS
		var o engine.PQObservation
		if o, err = engine.ParseSClient(r); err == nil {
			pr := &probe{offer: offer, obs: o, info: probeInfo(r, o)}
			pr.info.ClientCertificate = client
			x.Probe = pr.info
			switch o.Outcome {
			case engine.ProbeCompleted:
				x.Outcome = result.ExchangeCompleted
			case engine.ProbeRefused:
				x.Outcome = result.ExchangeRefused
			default:
				x.Outcome = result.ExchangeError
				x.Error = &result.Problem{Kind: o.ProblemKind, Message: o.Detail}
			}
			return pr, x, raw, nil
		}
	}
	x.Outcome = result.ExchangeError
	x.Error = &result.Problem{Kind: result.ProblemEngine, Message: err.Error()}
	return nil, x, raw, err
}

// probeInfo is the evidence record of a probe.
func probeInfo(r engine.PQProbeResult, o engine.PQObservation) *result.ProbeInfo {
	i := &result.ProbeInfo{Offer: r.Offer, Groups: r.Groups, Ciphersuites: r.Ciphersuites, TLSMax: r.TLSMax, Outcome: o.Outcome, Detail: o.Detail, Alert: o.Alert,
		ClientCertSent: r.ClientCertSent, ClientAuth: o.ClientAuth, ClientAuthDetail: o.ClientAuthDetail}
	if o.Outcome != engine.ProbeCompleted {
		return i
	}
	i.Version, i.Cipher, i.Group, i.GroupClass, i.GroupSource = o.Version, o.Cipher, o.Group, o.GroupClass, o.GroupSource
	if o.PeerSigType != "" {
		i.SignatureType = o.PeerSigType
		i.SignatureTypeStatus, _ = engine.SigTypeStatus(o.PeerSigType, o.Version)
		i.SignatureTypeClass = engine.SigTypeClass(o.PeerSigType)
	}
	var classes []string
	for k, a := range engine.CertAlgorithms(o.Chain) {
		i.Certificates = append(i.Certificates, certAlgInfo(o.Chain[k], a))
		classes = append(classes, a.AuthClass)
	}
	i.Authentication = engine.AuthSummary(i.SignatureTypeClass, classes)
	return i
}

func certAlgInfo(c *x509.Certificate, a engine.CertAlgorithm) result.CertAlgInfo {
	sum := sha256.Sum256(c.Raw)
	return result.CertAlgInfo{Subject: a.Subject, Key: a.Key, Signature: a.Signature,
		Status: a.Status, Reasons: a.Reasons, CNSA: a.CNSA, AuthClass: a.AuthClass, SHA256: hex.EncodeToString(sum[:])}
}

// clientCertInfo is the subject and algorithms of the client certificate the
// target is configured with, nil when it has none (DVT-SRS-172).
func clientCertInfo(pt engine.PQTarget) (*result.CertAlgInfo, error) {
	if pt.TLS == nil || pt.TLS.ClientCert == "" {
		return nil, nil
	}
	c, err := engine.ClientCertificate(pt.TLS.ClientCert)
	if err != nil {
		return nil, fmt.Errorf("client certificate: %w", err)
	}
	i := certAlgInfo(c, engine.CertAlgorithms([]*x509.Certificate{c})[0])
	return &i, nil
}

// clientAuthText is the target's answer to the client certificate, or empty
// when it asked for none (DVT-SRS-171).
func clientAuthText(p *result.ProbeInfo) string {
	if p.ClientAuth == "" {
		return ""
	}
	what := "the client certificate"
	if !p.ClientCertSent {
		what = "a client without a certificate (none is configured)"
	}
	return what + ": " + p.ClientAuth + ", " + p.ClientAuthDetail
}

// probeText is the one-line summary of a probe for every report
// (DVT-SRS-169): offer, outcome, group and time.
func probeText(p *result.ProbeInfo, started time.Time) string {
	at := started.UTC().Format(time.RFC3339)
	switch p.Outcome {
	case engine.ProbeCompleted:
		s := fmt.Sprintf("probe %s (offered %s) at %s: %s, group %s (%s), cipher %s", p.Offer, offered(p), at, p.Version, p.Group, p.GroupClass, p.Cipher)
		if a := clientAuthText(p); a != "" {
			s += "; " + a
		}
		return s
	case engine.ProbeRefused:
		return fmt.Sprintf("probe %s (offered %s) at %s: refused by the target (TLS alert %d)", p.Offer, offered(p), at, p.Alert)
	}
	return fmt.Sprintf("probe %s (offered %s) at %s: no result: %s", p.Offer, offered(p), at, p.Detail)
}

// offered is a probe's offer: groups, TLS 1.3 suites when limited, and
// the highest TLS version when limited.
func offered(p *result.ProbeInfo) string {
	s := p.Groups
	if p.Ciphersuites != "" {
		s += " with " + p.Ciphersuites
	}
	if p.TLSMax != "" {
		s += " on TLS " + p.TLSMax + " only"
	}
	return s
}

// tlsPQ runs a tls_pq step (DVT-SRS-168): one probe per offer, then the
// level and certificate assertions, decided here from the parsed probes.
func (rn *Runner) tlsPQ(ctx context.Context, p *plan.Plan, ps plan.Step, t *store.Target, st *sent, s *result.Step) {
	ev := result.NewEvidence(t.Info())
	if err := engine.CheckOpenSSL(st.versions, append(slices.Clone(engine.Offers), engine.ConfirmOffers...)...); err != nil {
		ev.Problemf(result.ProblemEngine, "engine error: %v (DVT-SRS-160)", err)
		s.ApplyEvidence(ev)
		return
	}
	pt, err := pqTarget(p, t)
	if err != nil {
		ev.Problemf(result.ProblemConfig, "%v", err)
		s.ApplyEvidence(ev)
		return
	}
	client, err := clientCertInfo(pt)
	if err != nil {
		ev.Problemf(result.ProblemConfig, "%v", err)
		s.ApplyEvidence(ev)
		return
	}
	s.Messages = append(s.Messages, ProbeStatement)
	if client != nil {
		s.Messages = append(s.Messages, fmt.Sprintf("client certificate offered: %s, key %s, signature %s", client.Subject, client.Key, client.Signature))
	}
	probes := map[string]*probe{}
	raws := map[string]any{}
	// key is the offer, except for the control probe, which repeats one.
	run := func(key, off string) {
		pr, x, raw, err := rn.runProbe(ctx, pt, client, off)
		raws[key] = rawJSON(raw)
		x.Seq = len(ev.Exchanges) + 1
		ev.Exchanges = append(ev.Exchanges, x)
		if err != nil {
			ev.Problemf(result.ProblemEngine, "engine error: probe %s: %v", off, err)
			return
		}
		probes[key] = pr
		s.Messages = append(s.Messages, probeText(pr.info, x.Started))
		if pr.obs.Outcome == engine.ProbeProblem && pr.obs.ClientAuth != engine.ClientAuthRejected { // a rejection is asserted below
			ev.Problemf(pr.obs.ProblemKind, "probe %s: %s", off, pr.obs.Detail)
		}
	}
	for _, off := range engine.Offers {
		run(off, off)
	}
	if off := controlOffer(probes); off != "" && len(ev.Errors) == 0 && refusedProbe(probes[engine.OfferClassical]) &&
		(ps.Level == plan.LevelPQRequired || ps.Level == plan.LevelCNSA) {
		// The refusal is about to earn a pass: confirm it (DVT-SRS-174).
		for _, keys := range engine.ConfirmOffers {
			if run(keys, keys); !refusedProbe(probes[keys]) {
				break
			}
		}
		run(controlProbe, off)
	}
	s.Details = raws
	assertClientAuth(ev, probes)
	if len(ev.Errors) == 0 {
		assertLevel(ev, ps.Level, probes)
		assertCertificates(ev, ps.Certificates, probes)
	}
	s.ApplyEvidence(ev)
}

// assertClientAuth fails the step for every probe whose client certificate,
// or lack of one, the target rejected (DVT-SRS-171, decision 71). It is
// separate from the key-exchange assertions: the group was negotiated all the
// same. It runs even when another probe had a problem.
func assertClientAuth(ev *result.Evidence, probes map[string]*probe) {
	for _, off := range append(append(slices.Clone(engine.Offers), engine.ConfirmOffers...), controlProbe) {
		p := probes[off]
		if p == nil || p.obs.ClientAuth == "" {
			continue
		}
		msg := ""
		if p.obs.ClientAuth == engine.ClientAuthRejected && !p.info.ClientCertSent {
			msg = "the target asks for a client certificate and none is configured for it"
		}
		ev.AssertIf("tls_pq.client_certificate", off+" offer", "not rejected by the target", p.obs.ClientAuth+": "+p.obs.ClientAuthDetail,
			p.obs.ClientAuth == engine.ClientAuthAccepted || p.obs.ClientAuth == engine.ClientAuthNotRejected, msg)
	}
}

func completed(p *probe) bool { return p != nil && p.obs.Outcome == engine.ProbeCompleted }

func refusedProbe(p *probe) bool { return p != nil && p.obs.Outcome == engine.ProbeRefused }

// controlProbe is the key of the probe made after the classical-keys offers: the `pq`
// or `cnsa` offer once more, to show that the target still answers.
const controlProbe = "control"

// controlOffer is the offer of the control probe, empty when neither
// completed: then no refusal is credited anyway.
func controlOffer(probes map[string]*probe) string {
	for _, off := range []string{engine.OfferPQ, engine.OfferCNSA} {
		if completed(probes[off]) {
			return off
		}
	}
	return ""
}

// classicalRefused reports whether the refused `classical` offer counts
// (DVT-SRS-168, -174), and what was seen.
func classicalRefused(probes map[string]*probe) (bool, string) {
	cl := probes[engine.OfferClassical]
	switch {
	case !refusedProbe(cl):
		return false, groupText(cl)
	case controlOffer(probes) == "":
		return false, "refused, not credited: no pq or cnsa probe to this target completed"
	}
	for _, off := range engine.ConfirmOffers {
		switch keys := probes[off]; {
		case completed(keys):
			return false, "refused, but the " + off + " offer was accepted: " + versionGroupText(keys)
		case !refusedProbe(keys):
			return false, "refused, not confirmed: " + off + " offer: " + groupText(keys)
		}
	}
	if !completed(probes[controlProbe]) {
		return false, "refused, not credited: no pq or cnsa probe completed after it"
	}
	return true, "refused, confirmed by the classical-keys offers"
}

func groupText(p *probe) string {
	switch {
	case p == nil:
		return "no probe"
	case completed(p):
		return p.obs.Group + " (" + p.obs.GroupClass + ")"
	}
	return p.obs.Outcome
}

// assertLevel applies the level rule of DVT-SRS-168. A refused classical
// probe is credited only when a pq or cnsa probe to the same target in the
// same step completed, so a target that refuses every handshake cannot
// pass (DVT-HAZ-011).
func assertLevel(ev *result.Evidence, level string, probes map[string]*probe) {
	def := probes[engine.OfferDefault]
	switch level {
	case plan.LevelCompatible:
		ev.AssertIf("tls_pq.default_completed", "default offer", "completed", groupText(def), completed(def), "")
		classicalFindings(ev, probes)
		return
	case plan.LevelPQPreferred, plan.LevelPQRequired:
		pq := completed(def) && (def.obs.GroupClass == engine.ClassPQHybrid || def.obs.GroupClass == engine.ClassPQ)
		ev.AssertIf("tls_pq.default_pq", "default offer", "a pq-hybrid or pq group", groupText(def), pq, "")
		if level == plan.LevelPQPreferred {
			classicalFindings(ev, probes)
			return
		}
	case plan.LevelCNSA:
		c := probes[engine.OfferCNSA]
		ok := completed(c) && engine.CNSAGroup(c.obs.Group)
		ev.AssertIf("tls_pq.cnsa_group", "cnsa offer", "SecP384r1MLKEM1024 or MLKEM1024", groupText(c), ok, "")
		// The offer allows only AES-256, but the cipher is checked as well:
		// a CNSA claim must never rest on the offer alone (DVT-SRS-186).
		cipher := "no probe"
		if completed(c) {
			cipher = c.obs.Cipher
		}
		ev.AssertIf("tls_pq.cnsa_cipher", "cnsa offer", engine.CNSACipher, cipher, completed(c) && c.obs.Cipher == engine.CNSACipher, "")
	default: // unreachable: plan.Parse checks the level; fail safe anyway
		ev.Problemf(result.ProblemEngine, "engine error: unknown tls_pq level %q", level)
		return
	}
	ok, actual := classicalRefused(probes)
	ev.AssertIf("tls_pq.classical_refused", "classical offer", "refused, with and without key shares, between completed pq or cnsa probes", actual, ok, "")
	// TLS 1.2 cannot carry ML-KEM: a level that requires post-quantum key
	// exchange must see TLS 1.2 refused too (DVT-SRS-189).
	t12 := probes[engine.OfferTLS12]
	credit, refused := controlOffer(probes) != "", refusedProbe(t12)
	actual = versionGroupText(t12)
	if refused && !credit {
		actual = "refused, not credited: no pq or cnsa probe to this target completed"
	}
	ev.AssertIf("tls_pq.tls12_refused", "tls12 offer", "refused, after a completed pq or cnsa probe", actual, refused && credit, "")
}

// versionGroupText is a probe's protocol version and group.
func versionGroupText(p *probe) string {
	if completed(p) {
		return p.obs.Version + ", group " + groupText(p)
	}
	return groupText(p)
}

// Named findings of DVT-SRS-189 / decision 43: a classical handshake the
// target accepted, said separately for TLS 1.2 and for TLS 1.3. Warnings,
// not failures: at `compatible` and `pq-preferred` classical acceptance is
// allowed, and DICOM PS3.15 B.12/B.13 servers must accept TLS 1.2.
const (
	findingTLS13 = "classical key exchange accepted on TLS 1.3: the target could refuse classical groups on TLS 1.3 and still meet DICOM PS3.15 B.13; quantum-vulnerable (NIST IR 8547: deprecated after 2030, disallowed after 2035)"
	findingTLS12 = "classical key exchange accepted on TLS 1.2, which cannot carry ML-KEM; DICOM PS3.15 B.12/B.13 servers must support TLS 1.2, so removing it (TLS 1.3 only, or a gateway for TLS 1.2 clients) takes the link outside B.12/B.13; quantum-vulnerable (NIST IR 8547: deprecated after 2030, disallowed after 2035)"
)

func classicalFindings(ev *result.Evidence, probes map[string]*probe) {
	seen := map[string]bool{}
	for _, off := range []string{engine.OfferClassical, engine.OfferTLS12} {
		p := probes[off]
		if !completed(p) {
			continue
		}
		id, msg := "tls_pq.classical_tls12_accepted", findingTLS12
		if p.obs.Version == "TLSv1.3" {
			id, msg = "tls_pq.classical_tls13_accepted", findingTLS13
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		ev.Warn(id, off+" offer", "refused", versionGroupText(p), msg)
	}
}

// assertCertificates applies the certificate expectation of DVT-SRS-168
// to every distinct certificate and handshake signature type the
// completed probes saw (DVT-SRS-167).
func assertCertificates(ev *result.Evidence, want string, probes map[string]*probe) {
	if want == "" || want == plan.CertsAny {
		return
	}
	seenCert, seenSig := map[string]bool{}, map[string]bool{}
	n := 0
	for _, off := range engine.Offers {
		p := probes[off]
		if !completed(p) {
			continue
		}
		for k, c := range p.info.Certificates {
			if seenCert[c.SHA256] {
				continue
			}
			seenCert[c.SHA256] = true
			n++
			subj := fmt.Sprintf("certificate %d of the chain (%s): %s, %s", k, c.Subject, c.Key, c.Signature)
			reason := strings.Join(c.Reasons, "; ")
			ev.AssertIf("tls_pq.certificate_not_flagged", subj, "no flagged algorithm", c.Status, c.Status == engine.AlgOK, reason)
			if want == plan.CertsCNSA {
				ev.AssertIf("tls_pq.certificate_cnsa", subj, "P-384 or RSA-3072+ key, SHA-384+ signature", cnsaText(c.CNSA), c.CNSA, "")
			}
		}
		if sig := p.info.SignatureType; !seenSig[sig] {
			seenSig[sig] = true
			subj := "handshake signature type " + sig + " (" + p.info.Version + ")"
			ev.AssertIf("tls_pq.signature_not_flagged", subj, "no flagged algorithm", p.info.SignatureTypeStatus, p.info.SignatureTypeStatus == engine.AlgOK, "")
			if want == plan.CertsCNSA {
				_, c := engine.SigTypeStatus(sig, p.info.Version)
				ev.AssertIf("tls_pq.signature_cnsa", subj, "SHA-384 or stronger", cnsaText(c), c, "")
			}
		}
	}
	if n == 0 {
		ev.AssertIf("tls_pq.certificate_not_flagged", "presented certificates", "at least one certificate seen", "none", false, "no probe completed, so no certificate could be checked")
	}
}

func cnsaText(ok bool) string {
	if ok {
		return "meets CNSA"
	}
	return "does not meet CNSA"
}

// identityProbe records the Endpoint identity probe of a run against a TLS
// target: one default-offer probe, information only; it never changes a
// verdict, and any failure is recorded as "not determined" (DVT-SRS-170).
func (rn *Runner) identityProbe(ctx context.Context, p *plan.Plan, t *store.Target, versions map[string]string) *result.IdentityProbe {
	ip := &result.IdentityProbe{Endpoint: t.Endpoint(), Started: time.Now().UTC()}
	if err := engine.CheckOpenSSL(versions, engine.OfferDefault); err != nil {
		ip.NotDetermined = "engine: " + err.Error()
		return ip
	}
	pt, err := pqTarget(p, t)
	if err != nil {
		ip.NotDetermined = err.Error()
		return ip
	}
	client, err := clientCertInfo(pt)
	if err != nil {
		ip.NotDetermined = err.Error()
		return ip
	}
	pr, x, _, err := rn.runProbe(ctx, pt, client, engine.OfferDefault)
	ip.Started = x.Started
	switch {
	case err != nil:
		ip.NotDetermined = "engine: " + err.Error()
	case pr.obs.Outcome != engine.ProbeCompleted:
		ip.NotDetermined = pr.obs.Outcome + ": " + pr.obs.Detail
	default:
		ip.Probe = pr.info
	}
	return ip
}
