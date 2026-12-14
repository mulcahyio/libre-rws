package engine

// Certificate revocation (LibreDVT 0.3, card L4e, issue #67; DVT-SRS-180,
// -181, -182; decisions 30, 33–36).
//
// The worker runs one openssl s_client handshake with -status -msg and
// returns only the server's Certificate and CertificateStatus handshake
// messages as hex. Go decodes them exactly (any length, type or structure
// that does not add up is an engine error), verifies every CRL and OCSP
// response it uses (signature by the certificate's issuer, validity
// times), and decides. Nothing here is taken from OpenSSL's text summary
// of the OCSP response.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ocsp"

	"github.com/mulcahyio/libre-rws/modules/dvt/internal/result"
)

// RevocationProbeResult is what the worker's revocation-probe command
// returns: facts only.
type RevocationProbeResult struct {
	Endpoint       string         `json:"endpoint"`
	Started        string         `json:"started"`
	DurationMS     int64          `json:"duration_ms"`
	Exit           *int           `json:"exit"`
	TimedOut       bool           `json:"timed_out"`
	Truncated      bool           `json:"truncated"`
	ClientCertSent bool           `json:"client_cert_sent"`
	Argv           []string       `json:"argv"`
	Stderr         string         `json:"stderr"`
	Messages       []HandshakeMsg `json:"messages"`
	Verify         string         `json:"verify"`
	Protocol       string         `json:"protocol"`
	OCSPLine       string         `json:"ocsp_line"`
}

// HandshakeMsg is one handshake message the server sent, as s_client -msg
// printed it.
type HandshakeMsg struct {
	Version string `json:"version"` // "TLS 1.2" or "TLS 1.3"
	Type    string `json:"type"`    // Certificate or CertificateStatus
	Length  string `json:"length"`  // as printed, hex
	Hex     string `json:"hex"`
}

// RevocationProbe runs the revocation probe handshake (decision 35).
func (c Config) RevocationProbe(ctx context.Context, t PQTarget) (RevocationProbeResult, string, error) {
	var r RevocationProbeResult
	args := []string{"revocation-probe", "--host", t.Host, "--port", strconv.Itoa(t.Port),
		"--timeout", strconv.FormatFloat(t.timeout().Seconds(), 'f', -1, 64)}
	tl := t.TLS
	if tl == nil {
		tl = &TLS{}
	}
	args = append(args, tl.trustArgs()...)
	if tl.ClientCert != "" {
		args = append(args, "--client-cert", tl.ClientCert, "--client-key", tl.ClientKey)
	}
	raw, err := c.workerCallStrict(ctx, t.timeout()+15*time.Second, &r, args...)
	return r, raw, err
}

// FetchResult is what the worker's fetch command returns.
type FetchResult struct {
	URL         string `json:"url"`
	Method      string `json:"method"`
	Status      int    `json:"status"`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
	BodyB64     string `json:"body_b64"`
	Truncated   bool   `json:"truncated"`
	Error       string `json:"error"`
	Redirect    string `json:"redirect"`
}

// Fetch makes one revocation lookup (DVT-SRS-181): no token, no client
// certificate, no redirect, at most maxBytes read.
func (c Config) Fetch(ctx context.Context, url, method string, body []byte, contentType, accept string, maxBytes int64, timeout time.Duration) (FetchResult, string, error) {
	var r FetchResult
	args := []string{"fetch", "--url", url, "--method", method, "--accept", accept,
		"--max-bytes", strconv.FormatInt(maxBytes, 10), "--timeout", strconv.FormatFloat(timeout.Seconds(), 'f', -1, 64)}
	if len(body) > 0 {
		args = append(args, "--body-hex", hex.EncodeToString(body))
	}
	if contentType != "" {
		args = append(args, "--content-type", contentType)
	}
	raw, err := c.workerCallStrict(ctx, timeout+15*time.Second, &r, args...)
	return r, raw, err
}

func errRev(format string, a ...any) error {
	return fmt.Errorf("revocation probe output not recognised: "+format, a...)
}

// Handshake message types (RFC 8446 §4, RFC 6066 §8).
const (
	hsCertificate       = 11
	hsCertificateStatus = 22
	extStatusRequest    = 5
	statusTypeOCSP      = 1
)

// ProbeChain is what the revocation probe saw: the server's certificate
// chain as sent (leaf first) and the OCSP response it stapled, if any.
type ProbeChain struct {
	Protocol string
	Chain    []*x509.Certificate
	Staple   []byte
}

// ErrProbeTLS marks a probe whose handshake did not verify: a TLS problem
// of the target, not an engine error.
var ErrProbeTLS = errors.New("revocation probe handshake failed")

// DecodeProbe decodes the server's chain and stapled OCSP response from the
// probe's handshake messages (DVT-SRS-182). Anything that does not add up
// exactly is an error; a failed verification is ErrProbeTLS.
func DecodeProbe(r RevocationProbeResult) (ProbeChain, error) {
	var pc ProbeChain
	switch {
	case r.TimedOut:
		return pc, fmt.Errorf("%w: no answer within the timeout", ErrProbeTLS)
	case r.Truncated:
		return pc, errRev("output larger than the limit")
	case r.Exit == nil:
		return pc, errRev("openssl did not run: %s", r.Stderr)
	case r.Verify != "0 (ok)":
		if r.Verify == "" {
			return pc, fmt.Errorf("%w: handshake did not complete (exit %d)", ErrProbeTLS, *r.Exit)
		}
		return pc, fmt.Errorf("%w: certificate verification: %s", ErrProbeTLS, r.Verify)
	case *r.Exit != 0:
		return pc, fmt.Errorf("%w: openssl exit %d", ErrProbeTLS, *r.Exit)
	}
	var want string
	switch r.Protocol {
	case "TLSv1.3":
		want = "TLS 1.3"
	case "TLSv1.2":
		want = "TLS 1.2"
	default:
		return pc, errRev("protocol %q", r.Protocol)
	}
	pc.Protocol = r.Protocol
	var cert, status []byte
	for _, m := range r.Messages {
		b, err := decodeMsg(m, want)
		if err != nil {
			return pc, err
		}
		switch m.Type {
		case "Certificate":
			if cert != nil {
				return pc, errRev("two Certificate messages")
			}
			cert = b
		case "CertificateStatus":
			if status != nil || want != "TLS 1.2" {
				return pc, errRev("unexpected CertificateStatus message (%s)", want)
			}
			status = b
		default:
			return pc, errRev("message type %q", m.Type)
		}
	}
	if cert == nil {
		return pc, errRev("no Certificate message")
	}
	var err error
	if want == "TLS 1.3" {
		pc.Chain, pc.Staple, err = parseCert13(cert[4:])
	} else {
		pc.Chain, err = parseCert12(cert[4:])
		if err == nil && status != nil {
			pc.Staple, err = parseStatus(status[4:])
		}
	}
	if err != nil {
		return pc, err
	}
	switch {
	case r.OCSPLine == "present" && pc.Staple == nil:
		return pc, errRev("openssl reports an OCSP response, the handshake holds none")
	case r.OCSPLine == "no response sent" && pc.Staple != nil:
		return pc, errRev("the handshake holds an OCSP response, openssl reports none")
	case r.OCSPLine != "present" && r.OCSPLine != "no response sent":
		return pc, errRev("OCSP line %q", r.OCSPLine)
	}
	return pc, nil
}

// decodeMsg checks one message: version, hex, printed length, type byte and
// the handshake length field.
func decodeMsg(m HandshakeMsg, version string) ([]byte, error) {
	if m.Version != version {
		return nil, errRev("%s message in a %s handshake", m.Version, version)
	}
	b, err := hex.DecodeString(m.Hex)
	if err != nil {
		return nil, errRev("%s message is not hex", m.Type)
	}
	n, err := strconv.ParseUint(m.Length, 16, 32)
	if err != nil || int(n) != len(b) || len(b) < 4 {
		return nil, errRev("%s message length %q, %d bytes", m.Type, m.Length, len(b))
	}
	typ := map[string]byte{"Certificate": hsCertificate, "CertificateStatus": hsCertificateStatus}[m.Type]
	if b[0] != typ || u24(b[1:4]) != len(b)-4 {
		return nil, errRev("%s message header %x", m.Type, b[:4])
	}
	return b, nil
}

func u24(b []byte) int { return int(b[0])<<16 | int(b[1])<<8 | int(b[2]) }
func u16(b []byte) int { return int(b[0])<<8 | int(b[1]) }

// reader takes length-prefixed fields off a byte slice; any overrun sets err.
type reader struct {
	b   []byte
	err error
}

func (r *reader) take(n int) []byte {
	if r.err != nil {
		return nil
	}
	if n > len(r.b) {
		r.err = errRev("field of %d bytes overruns the message (%d left)", n, len(r.b))
		return nil
	}
	v := r.b[:n]
	r.b = r.b[n:]
	return v
}

func (r *reader) vec(lenBytes int) []byte {
	l := r.take(lenBytes)
	if r.err != nil {
		return nil
	}
	n := int(l[0])
	switch lenBytes {
	case 2:
		n = u16(l)
	case 3:
		n = u24(l)
	}
	return r.take(n)
}

func (r *reader) end(what string) error {
	if r.err == nil && len(r.b) != 0 {
		r.err = errRev("%d bytes left over in %s", len(r.b), what)
	}
	return r.err
}

func parseCerts(ders [][]byte) ([]*x509.Certificate, error) {
	if len(ders) == 0 {
		return nil, errRev("empty certificate list")
	}
	var out []*x509.Certificate
	for i, d := range ders {
		c, err := x509.ParseCertificate(d)
		if err != nil {
			return nil, errRev("certificate %d: %v", i, err)
		}
		out = append(out, c)
	}
	return out, nil
}

// parseCert13 is RFC 8446 §4.4.2: context, then entries of certificate and
// extensions; status_request in the leaf's extensions holds the OCSP
// response (§4.4.2.1).
func parseCert13(body []byte) ([]*x509.Certificate, []byte, error) {
	r := &reader{b: body}
	if ctx := r.vec(1); r.err == nil && len(ctx) != 0 {
		return nil, nil, errRev("server Certificate with a request context")
	}
	list := &reader{b: r.vec(3)}
	if err := r.end("Certificate"); err != nil {
		return nil, nil, err
	}
	var ders [][]byte
	var staple []byte
	for len(list.b) > 0 && list.err == nil {
		ders = append(ders, list.vec(3))
		exts := &reader{b: list.vec(2)}
		for len(exts.b) > 0 && exts.err == nil {
			typ := exts.take(2)
			data := exts.vec(2)
			if exts.err != nil {
				break
			}
			if u16(typ) != extStatusRequest {
				continue
			}
			if len(ders) != 1 || staple != nil {
				return nil, nil, errRev("status_request extension outside the leaf entry or twice")
			}
			s, err := parseStatus(data)
			if err != nil {
				return nil, nil, err
			}
			staple = s
		}
		if exts.err != nil {
			return nil, nil, exts.err
		}
	}
	if list.err != nil {
		return nil, nil, list.err
	}
	chain, err := parseCerts(ders)
	return chain, staple, err
}

// parseCert12 is RFC 5246 §7.4.2: a list of certificates.
func parseCert12(body []byte) ([]*x509.Certificate, error) {
	r := &reader{b: body}
	list := &reader{b: r.vec(3)}
	if err := r.end("Certificate"); err != nil {
		return nil, err
	}
	var ders [][]byte
	for len(list.b) > 0 && list.err == nil {
		ders = append(ders, list.vec(3))
	}
	if list.err != nil {
		return nil, list.err
	}
	return parseCerts(ders)
}

// parseStatus is CertificateStatus (RFC 6066 §8): status type ocsp, then
// the DER OCSP response.
func parseStatus(body []byte) ([]byte, error) {
	r := &reader{b: body}
	if t := r.take(1); r.err == nil && t[0] != statusTypeOCSP {
		return nil, errRev("certificate status type %d", t[0])
	}
	resp := r.vec(3)
	if err := r.end("CertificateStatus"); err != nil {
		return nil, err
	}
	if len(resp) == 0 {
		return nil, errRev("empty OCSP response")
	}
	return resp, nil
}

// Revocation statuses of a certificate and of a chain (DVT-SRS-180,
// decision 33). A chain takes the worst of its certificates, in this order.
const (
	RevRevoked      = "revoked"
	RevUndetermined = "undetermined"
	RevNoSource     = "no_source"
	RevGood         = "good"
)

var revRank = map[string]int{RevGood: 0, RevNoSource: 1, RevUndetermined: 2, RevRevoked: 3}

// Revocation source kinds.
const (
	SrcStapled   = "stapled_ocsp"
	SrcCRLFile   = "crl_file"
	SrcCRLLookup = "crl_lookup"
	SrcOCSP      = "ocsp_lookup"
)

// SourceResult and CertRevocation are the evidence types (result package).
type (
	SourceResult   = result.RevocationSource
	CertRevocation = result.CertRevocation
)

// CRLFile is a CRL file configured for the target.
type CRLFile struct {
	Name string // the configured path, as reports show it
	Data []byte
}

// Fetcher makes one lookup; nil means lookups are off (decision 34).
type Fetcher func(url, method string, body []byte, contentType, accept string) (FetchResult, error)

// RevocationInput is everything the decision uses.
type RevocationInput struct {
	Chain  []*x509.Certificate
	Staple []byte
	Roots  []*x509.Certificate // the target's trust anchors, to find an intermediate's issuer
	CRLs   []CRLFile
	Fetch  Fetcher
	Now    time.Time
}

// clockSkew is how far a response's thisUpdate may lie in the future.
const clockSkew = 5 * time.Minute

// CheckRevocation decides the revocation status of the chain's leaf and
// intermediate certificates (DVT-SRS-180). Self-signed certificates (trust
// anchors) are not checked. Every lookup is made one at a time, in order,
// only to URLs named in the certificate (DVT-SRS-181).
func CheckRevocation(in RevocationInput) []CertRevocation {
	crls := parseCRLs(in.CRLs)
	var out []CertRevocation
	for i, c := range in.Chain {
		if i > 0 && bytes.Equal(c.RawIssuer, c.RawSubject) && c.CheckSignatureFrom(c) == nil {
			continue // a trust anchor the server sent along
		}
		cr := CertRevocation{Subject: c.Subject.String(), SHA256: fmt.Sprintf("%x", sha256.Sum256(c.Raw))}
		issuer := findIssuer(c, append(append([]*x509.Certificate{}, in.Chain[i+1:]...), in.Roots...))
		if i == 0 && in.Staple != nil {
			cr.Sources = append(cr.Sources, ocspSource(SrcStapled, "handshake", in.Staple, c, issuer, in.Now))
		}
		for _, f := range crls {
			// A file that does not parse may have been meant for any
			// certificate: it is a source that could not tell.
			if f.err == nil && !bytes.Equal(f.issuer, c.RawIssuer) {
				continue
			}
			cr.Sources = append(cr.Sources, crlSource(SrcCRLFile, f.name, f.rl, f.err, c, issuer, in.Now))
		}
		if in.Fetch != nil {
			cr.Sources = append(cr.Sources, lookups(in.Fetch, c, issuer, in.Now)...)
		}
		cr.Status = combine(cr.Sources)
		out = append(out, cr)
	}
	return out
}

// ChainStatus is the worst status of the checked certificates.
func ChainStatus(cs []CertRevocation) string {
	st := RevGood
	if len(cs) == 0 {
		return RevUndetermined
	}
	for _, c := range cs {
		if revRank[c.Status] > revRank[st] {
			st = c.Status
		}
	}
	return st
}

// combine: revoked if any source validly says so (a revocation is
// permanent), good if any source validly says good, undetermined when
// sources existed but none could tell, no_source when there was none.
func combine(srcs []SourceResult) string {
	if len(srcs) == 0 {
		return RevNoSource
	}
	good := false
	for _, s := range srcs {
		switch s.Outcome {
		case RevRevoked:
			return RevRevoked
		case RevGood:
			good = true
		}
	}
	if good {
		return RevGood
	}
	return RevUndetermined
}

func findIssuer(c *x509.Certificate, candidates []*x509.Certificate) *x509.Certificate {
	for _, p := range candidates {
		if bytes.Equal(p.RawSubject, c.RawIssuer) && c.CheckSignatureFrom(p) == nil {
			return p
		}
	}
	return nil
}

type parsedCRL struct {
	name   string
	issuer []byte
	rl     *x509.RevocationList
	err    error
}

// parseCRLs reads PEM ("X509 CRL") or DER CRL files. A file that does not
// parse is kept with its error, so it counts as a source that could not
// tell, never as silently absent.
func parseCRLs(files []CRLFile) []parsedCRL {
	var out []parsedCRL
	for _, f := range files {
		ders := [][]byte{f.Data}
		if bytes.Contains(f.Data, []byte("-----BEGIN")) {
			ders = nil
			rest := f.Data
			for {
				var b *pem.Block
				b, rest = pem.Decode(rest)
				if b == nil {
					break
				}
				if b.Type == "X509 CRL" {
					ders = append(ders, b.Bytes)
				}
			}
		}
		if len(ders) == 0 {
			out = append(out, parsedCRL{name: f.Name, err: errors.New("no CRL in the file")})
		}
		for _, d := range ders {
			rl, err := x509.ParseRevocationList(d)
			if err != nil {
				out = append(out, parsedCRL{name: f.Name, err: err})
				continue
			}
			out = append(out, parsedCRL{name: f.Name, issuer: rl.RawIssuer, rl: rl})
		}
	}
	return out
}

func crlSource(kind, ref string, rl *x509.RevocationList, perr error, c, issuer *x509.Certificate, now time.Time) SourceResult {
	s := SourceResult{Kind: kind, Ref: ref, Outcome: RevUndetermined}
	switch {
	case perr != nil:
		s.Detail = "CRL not readable: " + perr.Error()
		return s
	case issuer == nil:
		s.Detail = "issuer certificate not found, CRL signature cannot be checked"
		return s
	}
	s.ThisUpdate, s.NextUpdate = rl.ThisUpdate, rl.NextUpdate
	if err := rl.CheckSignatureFrom(issuer); err != nil {
		s.Detail = "CRL signature not valid: " + err.Error()
		return s
	}
	for _, e := range rl.RevokedCertificateEntries {
		if e.SerialNumber.Cmp(c.SerialNumber) == 0 {
			s.Outcome, s.RevokedAt, s.Detail = RevRevoked, e.RevocationTime, "listed in the CRL"
			return s
		}
	}
	switch {
	case rl.ThisUpdate.After(now.Add(clockSkew)):
		s.Detail = "CRL not yet valid (thisUpdate " + rl.ThisUpdate.UTC().Format(time.RFC3339) + ")"
	case rl.NextUpdate.IsZero():
		s.Detail = "CRL has no nextUpdate"
	case !now.Before(rl.NextUpdate):
		s.Detail = "CRL expired (nextUpdate " + rl.NextUpdate.UTC().Format(time.RFC3339) + ")"
	default:
		s.Outcome, s.Detail = RevGood, "not listed in a current CRL"
	}
	return s
}

func ocspSource(kind, ref string, der []byte, c, issuer *x509.Certificate, now time.Time) SourceResult {
	s := SourceResult{Kind: kind, Ref: ref, Outcome: RevUndetermined}
	if issuer == nil {
		s.Detail = "issuer certificate not found, OCSP response cannot be checked"
		return s
	}
	resp, err := ocsp.ParseResponseForCert(der, c, issuer)
	if err != nil {
		s.Detail = "OCSP response not usable: " + err.Error()
		return s
	}
	if resp.Certificate != nil && !hasOCSPSigning(resp.Certificate) { // delegated responder must be authorised (RFC 6960 §4.2.2.2)
		s.Detail = "OCSP responder certificate lacks the OCSP-signing extended key usage"
		return s
	}
	if resp.SerialNumber == nil || resp.SerialNumber.Cmp(c.SerialNumber) != 0 {
		s.Detail = "OCSP response is for another certificate"
		return s
	}
	s.ThisUpdate, s.NextUpdate = resp.ThisUpdate, resp.NextUpdate
	if resp.Status == ocsp.Revoked {
		s.Outcome, s.RevokedAt, s.Detail = RevRevoked, resp.RevokedAt, "OCSP status revoked"
		return s
	}
	switch {
	case resp.Status != ocsp.Good:
		s.Detail = "OCSP status unknown"
	case resp.ThisUpdate.After(now.Add(clockSkew)):
		s.Detail = "OCSP response not yet valid"
	case resp.NextUpdate.IsZero():
		s.Detail = "OCSP response has no nextUpdate"
	case !now.Before(resp.NextUpdate):
		s.Detail = "OCSP response expired (nextUpdate " + resp.NextUpdate.UTC().Format(time.RFC3339) + ")"
	default:
		s.Outcome, s.Detail = RevGood, "OCSP status good"
	}
	return s
}

func hasOCSPSigning(c *x509.Certificate) bool {
	for _, u := range c.ExtKeyUsage {
		if u == x509.ExtKeyUsageOCSPSigning {
			return true
		}
	}
	return false
}

func lookupURL(u string) bool {
	return strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://")
}

// lookups queries the certificate's own CRL distribution points and OCSP
// responders, one at a time (DVT-SRS-181, decision 34).
func lookups(fetch Fetcher, c, issuer *x509.Certificate, now time.Time) []SourceResult {
	var out []SourceResult
	for _, u := range c.CRLDistributionPoints {
		if !lookupURL(u) {
			continue
		}
		s := SourceResult{Kind: SrcCRLLookup, Ref: u, Outcome: RevUndetermined}
		body, err := fetchBody(fetch, u, "GET", nil, "", "application/pkix-crl")
		if err != nil {
			s.Detail = err.Error()
			out = append(out, s)
			continue
		}
		rl, perr := x509.ParseRevocationList(pemOrDER(body, "X509 CRL"))
		out = append(out, crlSource(SrcCRLLookup, u, rl, perr, c, issuer, now))
	}
	for _, u := range c.OCSPServer {
		if !lookupURL(u) {
			continue
		}
		s := SourceResult{Kind: SrcOCSP, Ref: u, Outcome: RevUndetermined}
		if issuer == nil {
			s.Detail = "issuer certificate not found, no OCSP request can be made"
			out = append(out, s)
			continue
		}
		req, err := ocsp.CreateRequest(c, issuer, nil)
		if err != nil {
			s.Detail = "OCSP request: " + err.Error()
			out = append(out, s)
			continue
		}
		body, err := fetchBody(fetch, u, "POST", req, "application/ocsp-request", "application/ocsp-response")
		if err != nil {
			s.Detail = err.Error()
			out = append(out, s)
			continue
		}
		out = append(out, ocspSource(SrcOCSP, u, body, c, issuer, now))
	}
	return out
}

func fetchBody(fetch Fetcher, u, method string, body []byte, ctype, accept string) ([]byte, error) {
	r, err := fetch(u, method, body, ctype, accept)
	switch {
	case err != nil:
		return nil, fmt.Errorf("lookup failed: %v", err)
	case r.Error != "":
		return nil, fmt.Errorf("lookup failed: %s", r.Error)
	case r.Status != 200:
		return nil, fmt.Errorf("lookup failed: HTTP %d", r.Status)
	}
	b, err := base64.StdEncoding.DecodeString(r.BodyB64)
	if err != nil || int64(len(b)) != r.Size {
		return nil, errors.New("lookup failed: body does not match its size")
	}
	return b, nil
}

func pemOrDER(b []byte, typ string) []byte {
	if p, _ := pem.Decode(b); p != nil && p.Type == typ {
		return p.Bytes
	}
	return b
}
