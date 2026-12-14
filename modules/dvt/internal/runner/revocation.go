package runner

// Certificate revocation (LibreDVT 0.3, card L4e, issue #67; DVT-SRS-180,
// -181, -182; decision log entries 30, 33–36).

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/mulcahyio/libre-rws/modules/dvt/internal/engine"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/plan"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/result"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/store"
)

// systemTrust is the image's trust store, read to find the issuer of an
// intermediate when the target names no CA file.
const systemTrust = "/etc/ssl/certs/ca-certificates.crt"

// Status values of result.Revocation beyond the engine's chain statuses.
const (
	revOff         = "off"
	revEngineError = "engine_error"
)

func readCerts(path string) []*x509.Certificate {
	b, err := os.ReadFile(path) // #nosec G304 -- the target's own CA file, or the image trust store
	if err != nil {
		return nil
	}
	var out []*x509.Certificate
	for {
		var p *pem.Block
		p, b = pem.Decode(b)
		if p == nil {
			return out
		}
		if p.Type != "CERTIFICATE" {
			continue
		}
		if c, err := x509.ParseCertificate(p.Bytes); err == nil {
			out = append(out, c)
		}
	}
}

// revocation runs the revocation probe and decides the status of the
// target's chain (decisions 33–36). It runs once per run, after the steps.
func (rn *Runner) revocation(ctx context.Context, p *plan.Plan, t *store.Target) *result.Revocation {
	c := effectiveTLS(t)
	rv := &result.Revocation{Endpoint: t.Endpoint(), Started: time.Now().UTC(), Policy: c.Revocation,
		Lookups: c.RevocationLookups == store.LookupsAllowed, CRLFiles: c.CRLFiles}
	if c.Revocation == store.RevOff {
		rv.Status, rv.Detail = revOff, "not checked (tls.revocation: off)"
		return rv
	}
	pt, err := pqTarget(p, t)
	if err != nil {
		rv.Status, rv.Detail = engine.RevUndetermined, err.Error()
		return rv
	}
	rv.Probed = true
	res, _, err := rn.Engines.RevocationProbe(ctx, pt)
	if err != nil {
		rv.Status, rv.Detail = revEngineError, "engine error: "+err.Error()
		return rv
	}
	pc, err := engine.DecodeProbe(res)
	switch {
	case errors.Is(err, engine.ErrProbeTLS):
		rv.Status, rv.Detail = engine.RevUndetermined, err.Error()
		return rv
	case err != nil:
		rv.Status, rv.Detail = revEngineError, "engine error: "+err.Error()
		return rv
	}
	rv.Stapled = pc.Staple != nil
	rv.LeafSHA256 = fmt.Sprintf("%x", sha256.Sum256(pc.Chain[0].Raw))
	in := engine.RevocationInput{Chain: pc.Chain, Staple: pc.Staple, Now: time.Now().UTC()}
	if c.CAFile != "" {
		in.Roots = readCerts(c.CAFile)
	} else {
		in.Roots = readCerts(systemTrust)
	}
	for _, f := range c.CRLFiles {
		b, _ := os.ReadFile(f) // #nosec G304 -- a CRL file named in the target's record, checked like the CA file in preflight (DVT-SRS-141); unreadable here counts as undetermined
		in.CRLs = append(in.CRLs, engine.CRLFile{Name: f, Data: b})
	}
	if rv.Lookups {
		in.Fetch = func(url, method string, body []byte, ctype, accept string) (engine.FetchResult, error) {
			fr, _, err := rn.Engines.Fetch(ctx, url, method, body, ctype, accept, p.Limits.MaxResponseBytes, p.Timeout) // DVT-SRS-181: the plan's response limit (DVT-SRS-154)
			rec := result.RevocationFetch{URL: url, Method: method, Status: fr.Status, Size: fr.Size, Error: fr.Error}
			if err != nil {
				rec.Error = "engine error: " + err.Error()
			}
			rv.Fetches = append(rv.Fetches, rec)
			return fr, err
		}
	}
	rv.Certificates = engine.CheckRevocation(in)
	rv.Status = engine.ChainStatus(rv.Certificates)
	return rv
}

// stepLeaf is the SHA-256 of the leaf certificate a step's own connection
// verified, "" when it had none.
func stepLeaf(s *result.Step) string {
	if s.Evidence == nil {
		return s.PeerLeaf
	}
	if !ownConnections(s.Type) {
		return ""
	}
	for _, x := range s.Evidence.Exchanges {
		if x.TLS != nil && x.TLS.Verified && x.TLS.Peer != nil {
			return x.TLS.Peer.SHA256
		}
	}
	return ""
}

// revocationOutcome is what the run's revocation result means for one
// step (DVT-SRS-180, decision 33): "" for nothing on the step, else
// pass, warn or fail with a reason.
func revocationOutcome(rv *result.Revocation, leaf string) (outcome, why string) {
	status, detail := rv.Status, rv.Detail
	if status == engine.RevNoSource && rv.Policy != store.RevRequire {
		return "", "" // nothing could be checked: information only, in the run's record (decision 33)
	}
	if rv.LeafSHA256 != "" && leaf != rv.LeafSHA256 {
		status, detail = engine.RevUndetermined, fmt.Sprintf("this step's connection presented another certificate (SHA-256 %s) than the revocation probe saw (%s)", leaf, rv.LeafSHA256)
	}
	if detail == "" {
		detail = certSummary(rv)
	}
	switch status {
	case revOff:
		return "", ""
	case revEngineError:
		return result.AssertFail, detail
	case engine.RevRevoked:
		return result.AssertFail, "certificate revoked: " + detail
	case engine.RevGood:
		return result.AssertPass, detail
	case engine.RevNoSource:
		if rv.Policy == store.RevRequire {
			return result.AssertFail, "not checked: no revocation source (tls.revocation: require): " + detail
		}
		return "", "" // information only, in the run's revocation record (decision 33)
	}
	if rv.Policy == store.RevRequire {
		return result.AssertFail, "status could not be determined (tls.revocation: require): " + detail
	}
	return result.AssertWarn, "status could not be determined: " + detail
}

// certSummary is the per-certificate result on one line.
func certSummary(rv *result.Revocation) string {
	var parts []string
	for _, c := range rv.Certificates {
		s := c.Subject + " " + c.Status
		var srcs []string
		for _, x := range c.Sources {
			srcs = append(srcs, x.Kind+" "+x.Outcome+(func() string {
				if x.Detail != "" {
					return " (" + x.Detail + ")"
				}
				return ""
			})())
		}
		if len(srcs) > 0 {
			s += " [" + strings.Join(srcs, "; ") + "]"
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, ", ")
}

// applyRevocation puts the run's revocation result on every step whose own
// connection verified the target's certificate (decision 35).
func applyRevocation(r *result.Run, rv *result.Revocation) {
	if rv == nil {
		return
	}
	for i := range r.Steps {
		s := &r.Steps[i]
		if s.Status != result.StepPassed && s.Status != result.StepFailed {
			continue
		}
		leaf := stepLeaf(s)
		if leaf == "" {
			continue
		}
		outcome, why := revocationOutcome(rv, leaf)
		if outcome == "" {
			continue
		}
		if s.Evidence != nil {
			if rv.Status == revEngineError {
				s.AmendEvidence(nil, &result.Problem{Kind: result.ProblemEngine, Message: "revocation check: " + why})
				continue
			}
			s.AmendEvidence(&result.Assertion{ID: "tls.revocation", Subject: rv.Endpoint, Expected: "not revoked",
				Actual: revActual(outcome, rv, leaf), Outcome: outcome, Message: why}, nil)
			continue
		}
		switch outcome {
		case result.AssertFail:
			s.Failf("revocation: " + why)
			s.Verdict = ""
		case result.AssertWarn:
			s.Messages = append(s.Messages, "warning: revocation "+why)
			if s.Status == result.StepPassed {
				s.Verdict = result.PassWithWarnings
			}
		default:
			s.Messages = append(s.Messages, "revocation: not revoked ("+why+")")
		}
	}
}

func revActual(outcome string, rv *result.Revocation, leaf string) string {
	if rv.LeafSHA256 != "" && leaf != rv.LeafSHA256 {
		return engine.RevUndetermined
	}
	if outcome == result.AssertPass {
		return "not revoked"
	}
	return rv.Status
}
