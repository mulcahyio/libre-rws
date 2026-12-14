// Package result holds LibreDVT's result model and the verdict rules. The
// rules live here, in one place, so every caller (web UI, CLI, reports)
// decides pass and fail the same way (DVT-SRS-009, DVT-SRS-042).
package result

import "time"

// Severity of a finding.
type Severity string

// Finding severities.
const (
	Error   Severity = "error"
	Warning Severity = "warning"
)

// Finding is one problem reported by an engine (DVT-SRS-005).
type Finding struct {
	Engine   string   `json:"engine"`
	File     string   `json:"file,omitempty"`
	Severity Severity `json:"severity"`
	Path     string   `json:"path,omitempty"` // attribute path or tag, when the engine gives one
	Message  string   `json:"message"`
}

// EngineError records that an engine could not produce a trustworthy result
// (not run, crashed, timed out, unparseable output). It always fails the
// verdict (DVT-SRS-007).
type EngineError struct {
	Engine  string `json:"engine"`
	Message string `json:"message"`
}

// Verdict of a file, validation, step or run.
type Verdict string

// Verdicts.
const (
	Pass             Verdict = "pass"
	PassWithWarnings Verdict = "pass with warnings"
	Fail             Verdict = "fail"
)

// Passed reports whether v counts as a pass.
func (v Verdict) Passed() bool { return v == Pass || v == PassWithWarnings }

// Decide applies DVT-SRS-009: fail on any error finding or engine error,
// pass with warnings if only warnings, pass otherwise.
func Decide(findings []Finding, engineErrors []EngineError) Verdict {
	if len(engineErrors) > 0 {
		return Fail
	}
	warn := false
	for _, f := range findings {
		switch f.Severity {
		case Warning:
			warn = true
		default: // errors and anything unexpected fail safe
			return Fail
		}
	}
	if warn {
		return PassWithWarnings
	}
	return Pass
}

// FileResult is the validation result of one file.
type FileResult struct {
	File         string            `json:"file"`
	Name         string            `json:"name"`          // display name (relative to the upload)
	Raw          map[string]string `json:"raw,omitempty"` // engine -> raw output (DVT-SRS-005)
	Findings     []Finding         `json:"findings"`
	EngineErrors []EngineError     `json:"engine_errors,omitempty"`
	Verdict      Verdict           `json:"verdict"`
}

// Validation is one object-validation run over a set of files.
type Validation struct {
	ID          string            `json:"id"`
	Label       string            `json:"label"`
	Created     time.Time         `json:"created"`
	Finished    time.Time         `json:"finished"`
	Running     bool              `json:"running,omitempty"`
	Files       []FileResult      `json:"files"`
	SetFindings []Finding         `json:"set_findings"` // cross-file consistency (dcentvfy)
	SetErrors   []EngineError     `json:"set_engine_errors,omitempty"`
	SetRaw      string            `json:"set_raw,omitempty"`
	Versions    map[string]string `json:"versions"` // DVT-SRS-008
	Verdict     Verdict           `json:"verdict"`
}

// Finish computes the file verdicts and the overall verdict: the worst file
// verdict, also failing on set-level errors. An empty validation fails, so
// "nothing was checked" can never look like a pass.
func (v *Validation) Finish() {
	var all []Finding
	var errs []EngineError
	for i := range v.Files {
		f := &v.Files[i]
		f.Verdict = Decide(f.Findings, f.EngineErrors)
		all = append(all, f.Findings...)
		errs = append(errs, f.EngineErrors...)
	}
	all = append(all, v.SetFindings...)
	errs = append(errs, v.SetErrors...)
	if len(v.Files) == 0 {
		errs = append(errs, EngineError{Engine: "libredvt", Message: "no files to validate"})
	}
	v.Verdict = Decide(all, errs)
	v.Running = false
}

// Counts returns the number of error and warning findings.
func (v *Validation) Counts() (errors, warnings, engineErrors int) {
	count := func(fs []Finding) {
		for _, f := range fs {
			if f.Severity == Warning {
				warnings++
			} else {
				errors++
			}
		}
	}
	for _, f := range v.Files {
		count(f.Findings)
		engineErrors += len(f.EngineErrors)
	}
	count(v.SetFindings)
	engineErrors += len(v.SetErrors)
	return
}

// StepStatus of a plan step.
type StepStatus string

// Step statuses. NotRun counts as failed (DVT-SRS-042).
const (
	StepPassed StepStatus = "passed"
	StepFailed StepStatus = "failed"
	StepNotRun StepStatus = "not run"
)

// Step is the result of one plan step.
type Step struct {
	// PeerLeaf is the SHA-256 of the leaf certificate a v0.1 step's own TLS
	// connection verified; runner-internal, never serialised, so v0.1
	// output is unchanged (revocation, decision 35).
	PeerLeaf   string        `json:"-"`
	ID         string        `json:"id"`
	Type       string        `json:"type"`
	Verifies   []string      `json:"verifies,omitempty"`
	Status     StepStatus    `json:"status"`
	Messages   []string      `json:"messages,omitempty"` // why it failed, or what was checked
	Started    time.Time     `json:"started"`
	Duration   time.Duration `json:"duration"`
	Validation *Validation   `json:"validation,omitempty"`
	Details    any           `json:"details,omitempty"` // raw worker output
	// v0.2 (DVT-SRS-143, -144): protocol-neutral evidence and the verdict
	// DecideStep derived from it. Empty for v0.1 step types, so stored v0.1
	// runs load unchanged.
	Verdict  Verdict   `json:"verdict,omitempty"`
	Evidence *Evidence `json:"evidence,omitempty"`
}

// Failf marks the step failed with a message.
func (s *Step) Failf(msg string) {
	s.Status = StepFailed
	s.Messages = append(s.Messages, msg)
}

// Run is the result of a test plan run.
type Run struct {
	ID         string `json:"id"`
	Plan       string `json:"plan"`
	PlanSHA256 string `json:"plan_sha256"`
	Target     string `json:"target"`
	TargetDesc string `json:"target_desc"`
	// TargetInfo is the target's protocol, endpoint and class for reports
	// (DVT-SRS-145). Runs stored by v0.1 have none and render as before.
	TargetInfo *TargetInfo       `json:"target_info,omitempty"`
	Started    time.Time         `json:"started"`
	Finished   time.Time         `json:"finished"`
	Running    bool              `json:"running,omitempty"`
	Error      string            `json:"error,omitempty"` // plan-level failure (plan invalid, target unknown)
	Steps      []Step            `json:"steps"`
	Versions   map[string]string `json:"versions"`
	Verdict    Verdict           `json:"verdict"`
	// IdentityProbe is the one default-offer probe of a run against a TLS
	// target: information only, never an input to a verdict (DVT-SRS-170).
	IdentityProbe *IdentityProbe `json:"identity_probe,omitempty"`
	// TLSSettings are the target's per-target TLS settings the run used
	// (DVT-SRS-175, -177, decision 14); nil for a target without TLS.
	TLSSettings *TLSSettings `json:"tls_settings,omitempty"`
	// HandshakeFailures lists every failed TLS handshake of a connection
	// that was meant to succeed, by target and AE title (DVT-SRS-176).
	HandshakeFailures []HandshakeFailure `json:"handshake_failures,omitempty"`
	// Revocation is the run's certificate revocation check; nil for a
	// target without TLS.
	Revocation *Revocation `json:"revocation,omitempty"`
}

// Revocation is the run's certificate revocation check (DVT-SRS-180, -181,
// -182; decisions 30, 33–36).
type Revocation struct {
	Endpoint string    `json:"endpoint"`
	Started  time.Time `json:"started"`
	Policy   string    `json:"policy"`  // off, check or require
	Lookups  bool      `json:"lookups"` // network lookups allowed for the target
	CRLFiles []string  `json:"crl_files,omitempty"`
	// Status: good, revoked, undetermined, no_source (decision 33), off
	// (not checked by setting) or engine_error.
	Status       string            `json:"status"`
	Detail       string            `json:"detail,omitempty"`
	LeafSHA256   string            `json:"leaf_sha256,omitempty"`
	Probed       bool              `json:"probed"`  // the revocation probe handshake was attempted
	Stapled      bool              `json:"stapled"` // the server stapled an OCSP response
	Certificates []CertRevocation  `json:"certificates,omitempty"`
	Fetches      []RevocationFetch `json:"fetches,omitempty"` // every URL contacted, in order (DVT-SRS-181)
}

// CertRevocation is the result for one certificate of the chain.
type CertRevocation struct {
	Subject string             `json:"subject"`
	SHA256  string             `json:"sha256"`
	Status  string             `json:"status"` // good, revoked, undetermined or no_source
	Sources []RevocationSource `json:"sources,omitempty"`
}

// RevocationSource is what one source said about one certificate.
type RevocationSource struct {
	Kind       string    `json:"kind"`    // stapled_ocsp, crl_file, crl_lookup or ocsp_lookup
	Ref        string    `json:"ref"`     // CRL file, URL, or "handshake"
	Outcome    string    `json:"outcome"` // good, revoked or undetermined
	Detail     string    `json:"detail,omitempty"`
	ThisUpdate time.Time `json:"this_update,omitzero"`
	NextUpdate time.Time `json:"next_update,omitzero"`
	RevokedAt  time.Time `json:"revoked_at,omitzero"`
}

// RevocationFetch is one lookup LibreDVT made.
type RevocationFetch struct {
	URL    string `json:"url"`
	Method string `json:"method"`
	Status int    `json:"status,omitempty"`
	Size   int64  `json:"size"`
	Error  string `json:"error,omitempty"`
}

// TLSSettings of the run's target, as reports show them.
type TLSSettings struct {
	MinVersion        string `json:"min_version"`
	LegacyCiphers     string `json:"legacy_ciphers"`     // refuse or allow
	OldVersionProbes  string `json:"old_version_probes"` // allowed or refused
	MoveClientCert    string `json:"move_client_cert,omitempty"`
	ClientCert        bool   `json:"client_cert"`        // a client certificate is configured
	Trust             string `json:"trust"`              // "configured CA file" or "image trust store"
	Revocation        string `json:"revocation"`         // off, check or require
	RevocationLookups string `json:"revocation_lookups"` // off or allowed
	CRLFiles          int    `json:"crl_files"`
}

// HandshakeFailure is one failed TLS handshake (DVT-SRS-176).
type HandshakeFailure struct {
	Step       string `json:"step"`
	Target     string `json:"target"`
	CalledAET  string `json:"called_aet,omitempty"` // DIMSE
	BaseURL    string `json:"base_url,omitempty"`   // DICOMweb
	Endpoint   string `json:"endpoint"`             // host:port
	ErrorClass string `json:"error_class"`          // tls, connection_closed, timeout ...
	Detail     string `json:"detail"`
	Offer      string `json:"offer"` // what LibreDVT offered
}

// IdentityProbe records the Endpoint identity probe of a run. Exactly one
// of Probe and NotDetermined is set.
type IdentityProbe struct {
	Endpoint      string     `json:"endpoint"`
	Started       time.Time  `json:"started"`
	Probe         *ProbeInfo `json:"probe,omitempty"`
	NotDetermined string     `json:"not_determined,omitempty"` // why no key-exchange fact was obtained
}

// Finish applies DVT-SRS-042: the run passes only if it has steps, no
// run-level error, and every step passed. A v0.2 step that passed with
// warnings makes the run "pass with warnings" (evidence-model.md §4).
func (r *Run) Finish() {
	r.Running = false
	r.Verdict = Pass
	if r.Error != "" || len(r.Steps) == 0 {
		r.Verdict = Fail
		return
	}
	for _, s := range r.Steps {
		if s.Status != StepPassed {
			r.Verdict = Fail
			return
		}
		if s.Verdict == PassWithWarnings {
			r.Verdict = PassWithWarnings
		}
	}
}
