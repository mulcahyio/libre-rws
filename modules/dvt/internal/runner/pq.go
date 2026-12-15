package runner

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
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
func (rn *Runner) runProbe(ctx context.Context, pt engine.PQTarget, offer string) (*probe, result.Exchange, string, error) {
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
		ClientCertSent: r.ClientCertSent}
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
		sum := sha256.Sum256(o.Chain[k].Raw)
		i.Certificates = append(i.Certificates, result.CertAlgInfo{Subject: a.Subject, Key: a.Key, Signature: a.Signature,
			Status: a.Status, Reasons: a.Reasons, CNSA: a.CNSA, AuthClass: a.AuthClass, SHA256: hex.EncodeToString(sum[:])})
		classes = append(classes, a.AuthClass)
	}
	i.Authentication = engine.AuthSummary(i.SignatureTypeClass, classes)
	return i
}

// probeText is the one-line summary of a probe for every report
// (DVT-SRS-169): offer, outcome, group and time.
func probeText(p *result.ProbeInfo, started time.Time) string {
	at := started.UTC().Format(time.RFC3339)
	switch p.Outcome {
	case engine.ProbeCompleted:
		return fmt.Sprintf("probe %s (offered %s) at %s: %s, group %s (%s), cipher %s", p.Offer, offered(p), at, p.Version, p.Group, p.GroupClass, p.Cipher)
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
	if err := engine.CheckOpenSSL(st.versions, engine.Offers...); err != nil {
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
	s.Messages = append(s.Messages, ProbeStatement)
	probes := map[string]*probe{}
	raws := map[string]any{}
	for _, off := range engine.Offers {
		pr, x, raw, err := rn.runProbe(ctx, pt, off)
		raws[off] = rawJSON(raw)
		x.Seq = len(ev.Exchanges) + 1
		ev.Exchanges = append(ev.Exchanges, x)
		if err != nil {
			ev.Problemf(result.ProblemEngine, "engine error: probe %s: %v", off, err)
			continue
		}
		probes[off] = pr
		s.Messages = append(s.Messages, probeText(pr.info, x.Started))
		if pr.obs.Outcome == engine.ProbeProblem {
			ev.Problemf(pr.obs.ProblemKind, "probe %s: %s", off, pr.obs.Detail)
		}
	}
	s.Details = raws
	if len(ev.Errors) == 0 {
		assertLevel(ev, ps.Level, probes)
		assertCertificates(ev, ps.Certificates, probes)
	}
	s.ApplyEvidence(ev)
}

func completed(p *probe) bool { return p != nil && p.obs.Outcome == engine.ProbeCompleted }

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
	def, cl := probes[engine.OfferDefault], probes[engine.OfferClassical]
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
	credit := completed(probes[engine.OfferPQ]) || completed(probes[engine.OfferCNSA])
	refused := cl != nil && cl.obs.Outcome == engine.ProbeRefused
	actual := groupText(cl)
	if refused && !credit {
		actual = "refused, not credited: no pq or cnsa probe to this target completed"
	}
	ev.AssertIf("tls_pq.classical_refused", "classical offer", "refused, after a completed pq or cnsa probe", actual, refused && credit, "")
	// TLS 1.2 cannot carry ML-KEM: a level that requires post-quantum key
	// exchange must see TLS 1.2 refused too (DVT-SRS-189).
	t12 := probes[engine.OfferTLS12]
	refused = t12 != nil && t12.obs.Outcome == engine.ProbeRefused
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
	pr, x, _, err := rn.runProbe(ctx, pt, engine.OfferDefault)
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
