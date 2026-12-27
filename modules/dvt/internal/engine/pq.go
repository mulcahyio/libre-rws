package engine

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/mulcahyio/libre-rws/modules/dvt/internal/result"
)

// Post-quantum probe handshakes (DVT-SRS-165…-168, architecture §8.2–§8.3).
//
// The worker runs `openssl s_client` once per offer and returns its exit
// status and output; everything that decides a verdict is here, in Go: the
// output is read only through exact line formats and an exact group table,
// and anything else is an engine error, never a pass (DVT-SRS-166).

// Offers: the key-exchange groups a probe sends (SRS §12 definitions). The
// strings are passed to `s_client -groups` as they are and recorded in the
// evidence. Group names are the ones `openssl list -tls-groups` prints, so
// DVT-SRS-160 can check every one is supported.
const (
	OfferDefault   = "default"
	OfferClassical = "classical"
	OfferPQ        = "pq"
	OfferCNSA      = "cnsa"
	OfferTLS12     = "tls12"
	// The classical-keys offers confirm a refused `classical` offer
	// (DVT-SRS-174). They are made only then, so they are not in Offers.
	OfferClassicalKeys  = "classical-keys"
	OfferClassicalKeys2 = "classical-keys-2"
	OfferClassicalKeys3 = "classical-keys-3"
	OfferClassicalKeys4 = "classical-keys-4"
)

// Offers lists the offers in the order a tls_pq step probes them. `tls12`
// is last so the first four probes keep their 0.3-design order.
var Offers = []string{OfferDefault, OfferClassical, OfferPQ, OfferCNSA, OfferTLS12}

// ConfirmOffers are the offers that must all be refused before a refused
// `classical` offer counts, in the order they are made. Together they send a
// key share for every classical TLS 1.3 group OpenSSL 3.5 knows: a server may
// refuse a group it accepts when the key share is missing (DVT-SRS-174).
var ConfirmOffers = []string{OfferClassicalKeys, OfferClassicalKeys2, OfferClassicalKeys3, OfferClassicalKeys4}

// OfferGroups is the -groups argument of each offer. `default` is OpenSSL
// 3.5's built-in default list written out (hybrid first, key shares for
// X25519MLKEM768 and x25519; the same list LibreDVT's own Python client
// offers, evidence/v0.3-design), so an OpenSSL update cannot change it
// silently. `?` (skip unsupported) is never used: an unsupported group is
// an engine error (DVT-SRS-160).
var OfferGroups = map[string]string{
	OfferDefault:   "*X25519MLKEM768/*x25519:secp256r1/x448:secp384r1:secp521r1/ffdhe2048:ffdhe3072",
	OfferClassical: "x25519:secp256r1:secp384r1:secp521r1",
	OfferPQ:        "X25519MLKEM768:SecP256r1MLKEM768:SecP384r1MLKEM1024",
	OfferCNSA:      "SecP384r1MLKEM1024:MLKEM1024",
	// Every curve OpenSSL 3.5 offers on TLS 1.2 at its default security level
	// (224 bits and more). The finite-field groups are left out: a server
	// uses any DH parameters for a client that names none (RFC 7919).
	OfferTLS12: "x25519:secp256r1:secp384r1:secp521r1:x448:brainpoolP256r1:brainpoolP384r1:brainpoolP512r1:secp256k1:secp224r1:secp224k1:sect233k1:sect233r1:sect239k1:sect283k1:sect283r1:sect409k1:sect409r1:sect571k1:sect571r1",
	// Every classical TLS 1.3 group of RFC 8446. `*` sends a key share:
	// OpenSSL 3.5 sends at most four, so x448 and the ffdhe groups are only
	// listed here and get their key shares in the next offers. `classical`
	// sends one for x25519 alone, and a server that refuses instead of asking
	// for another key share hides that it accepts the other groups
	// (DVT-SRS-174).
	OfferClassicalKeys:  "*x25519:*secp256r1:*secp384r1:*secp521r1:x448:ffdhe2048:ffdhe3072:ffdhe4096:ffdhe6144:ffdhe8192",
	OfferClassicalKeys2: "*x448:*ffdhe2048:*ffdhe3072:*ffdhe4096",
	OfferClassicalKeys3: "*ffdhe6144:*ffdhe8192:*brainpoolP256r1tls13:*brainpoolP384r1tls13",
	OfferClassicalKeys4: "*brainpoolP512r1tls13",
}

// OfferMaxVersion is the highest TLS version an offer allows; offers not
// listed allow TLS 1.3. The `tls12` offer is classical groups on
// TLS 1.2 only: a server that supports TLS 1.3 answers the `classical`
// probe on TLS 1.3, so only this probe shows whether it still accepts
// TLS 1.2, which cannot carry ML-KEM and which DICOM PS3.15 B.12/B.13
// servers must support (DVT-SRS-189).
var OfferMaxVersion = map[string]string{
	OfferTLS12: "1.2",
}

// OfferCiphersuites is the -ciphersuites argument of an offer that limits
// the TLS 1.3 cipher suites; offers not listed use OpenSSL's default. The
// `cnsa` offer allows only AES-256 (CNSA 2.0), so a server that prefers
// AES-128 cannot complete a `cnsa` probe on it (DVT-SRS-186).
var OfferCiphersuites = map[string]string{
	OfferCNSA: CNSACipher,
}

// CNSA 2.0 parameters a `cnsa` probe must negotiate (DVT-SRS-186): the
// hybrid SecP384r1MLKEM1024 or ML-KEM-1024 alone, with AES-256.
const CNSACipher = "TLS_AES_256_GCM_SHA384"

var cnsaGroups = map[string]bool{"SecP384r1MLKEM1024": true, "MLKEM1024": true}

// CNSAGroup reports whether a negotiated group meets CNSA 2.0.
func CNSAGroup(name string) bool { return cnsaGroups[name] }

// Group classes (SRS §12).
const (
	ClassPQHybrid  = "pq-hybrid"
	ClassPQ        = "pq"
	ClassClassical = "classical"
)

// groupClass is the exact table of group names (as `openssl list
// -tls-groups` and `Negotiated TLS1.3 group:` print them). A name that is
// not here is an engine error: it is never guessed from a substring
// (DVT-SRS-166; `x25519` is not `X25519MLKEM768`).
var groupClass = map[string]string{
	"X25519MLKEM768":     ClassPQHybrid,
	"SecP256r1MLKEM768":  ClassPQHybrid,
	"SecP384r1MLKEM1024": ClassPQHybrid,
	"MLKEM512":           ClassPQ,
	"MLKEM768":           ClassPQ,
	"MLKEM1024":          ClassPQ,
	"x25519":             ClassClassical,
	"x448":               ClassClassical,
	"secp256r1":          ClassClassical,
	"secp384r1":          ClassClassical,
	"secp521r1":          ClassClassical,
	"ffdhe2048":          ClassClassical,
	"ffdhe3072":          ClassClassical,
	"ffdhe4096":          ClassClassical,
	"ffdhe6144":          ClassClassical,
	"ffdhe8192":          ClassClassical,
	// `-groups` names brainpool on TLS 1.3 with the suffix; the key line of a
	// session has none.
	"brainpoolP256r1tls13": ClassClassical,
	"brainpoolP384r1tls13": ClassClassical,
	"brainpoolP512r1tls13": ClassClassical,
	"brainpoolP256r1":      ClassClassical,
	"brainpoolP384r1":      ClassClassical,
	"brainpoolP512r1":      ClassClassical,
	"secp224k1":            ClassClassical,
	"secp224r1":            ClassClassical,
	"secp256k1":            ClassClassical,
	"sect233k1":            ClassClassical,
	"sect233r1":            ClassClassical,
	"sect239k1":            ClassClassical,
	"sect283k1":            ClassClassical,
	"sect283r1":            ClassClassical,
	"sect409k1":            ClassClassical,
	"sect409r1":            ClassClassical,
	"sect571k1":            ClassClassical,
	"sect571r1":            ClassClassical,
}

// GroupClass returns the class of a group name from the exact table.
func GroupClass(name string) (string, bool) {
	c, ok := groupClass[name]
	return c, ok
}

// PQProbeResult is the worker's record of one probe handshake.
type PQProbeResult struct {
	Offer          string    `json:"offer"`
	Groups         string    `json:"groups"`
	Ciphersuites   string    `json:"ciphersuites"`
	TLSMax         string    `json:"tls_max"`
	Endpoint       string    `json:"endpoint"`
	Started        time.Time `json:"started"`
	DurationMS     int64     `json:"duration_ms"`
	Exit           *int      `json:"exit"`
	TimedOut       bool      `json:"timed_out"`
	Stdout         string    `json:"stdout"`
	Stderr         string    `json:"stderr"`
	Truncated      bool      `json:"truncated"`
	ClientCertSent bool      `json:"client_cert_sent"`
	// What ended the connection after the handshake (DVT-SRS-171):
	// "target", "probe" (LibreDVT closed it) or empty when it never got there.
	EndedBy  string   `json:"ended_by"`
	WaitedMS int64    `json:"waited_ms"` // how long the probe waited for the target's answer to the client certificate
	Ticket   bool     `json:"ticket"`    // the target sent a TLS 1.3 session ticket after the handshake
	Argv     []string `json:"argv"`
}

// PQTarget is the TLS endpoint a probe connects to.
type PQTarget struct {
	Host    string
	Port    int
	TLS     *TLS // trust settings and client certificate (paths only); nil = defaults
	Timeout time.Duration
}

func (t PQTarget) timeout() time.Duration {
	if t.Timeout <= 0 {
		return 30 * time.Second
	}
	return t.Timeout
}

// ClientAuthWait is how long a probe keeps a TLS 1.3 connection open for the
// target's answer when the target asked for a client certificate and has
// neither rejected the client nor sent a session ticket (DVT-SRS-171).
const ClientAuthWait = 5 * time.Second

// PQProbe makes one probe handshake with the given offer. The worker gets
// file paths, never key material (DVT-SRS-153), and sends nothing after the
// handshake (DVT-SRS-165).
func (c Config) PQProbe(ctx context.Context, t PQTarget, offer string) (PQProbeResult, string, error) {
	var r PQProbeResult
	groups, ok := OfferGroups[offer]
	if !ok {
		return r, "", fmt.Errorf("unknown offer %q", offer)
	}
	args := []string{"pq-probe", "--host", t.Host, "--port", strconv.Itoa(t.Port),
		"--timeout", strconv.FormatFloat(t.timeout().Seconds(), 'f', -1, 64),
		"--offer", offer, "--groups", groups,
		"--client-auth-wait", strconv.FormatFloat(ClientAuthWait.Seconds(), 'f', -1, 64)}
	ciphers := OfferCiphersuites[offer]
	if ciphers != "" {
		args = append(args, "--ciphersuites", ciphers)
	}
	maxV := OfferMaxVersion[offer]
	if maxV != "" {
		args = append(args, "--tls-max", maxV)
	}
	tl := t.TLS
	if tl == nil {
		tl = &TLS{}
	}
	args = append(args, tl.trustArgs()...)
	if tl.ClientCert != "" {
		args = append(args, "--client-cert", tl.ClientCert, "--client-key", tl.ClientKey)
	}
	raw, err := c.workerCallStrict(ctx, 2*t.timeout()+ClientAuthWait+15*time.Second, &r, args...)
	if err != nil {
		return r, raw, err
	}
	endpoint := t.Host + ":" + strconv.Itoa(t.Port)
	switch {
	case r.Offer != offer || r.Groups != groups || r.Ciphersuites != ciphers || r.TLSMax != maxV:
		return r, raw, fmt.Errorf("worker pq-probe: result for offer %q/%q/%q/%q, expected %q/%q/%q/%q", r.Offer, r.Groups, r.Ciphersuites, r.TLSMax, offer, groups, ciphers, maxV)
	case r.Endpoint != endpoint:
		return r, raw, fmt.Errorf("worker pq-probe: result for %q, expected %q", r.Endpoint, endpoint)
	case r.ClientCertSent != (tl.ClientCert != ""):
		return r, raw, errors.New("worker pq-probe: client certificate use differs from the target's configuration")
	}
	for _, k := range sessionSecrets {
		if strings.Contains(r.Stdout, k) || strings.Contains(r.Stderr, k) {
			return PQProbeResult{Offer: r.Offer}, "", fmt.Errorf("worker pq-probe: output holds session state (%s); discarded (DVT-SRS-152)", k)
		}
	}
	return r, raw, nil
}

// sessionSecrets are s_client field names the worker must have removed
// (session keys and tickets); finding one discards the whole output.
var sessionSecrets = []string{"Master-Key", "Resumption PSK", "Session-ID", "session ticket", "PSK identity"}

// Exact output formats of OpenSSL 3.5 s_client (recorded real output in
// testdata/sclient, evidence/v0.3-design).
var (
	reNegotiated = regexp.MustCompile(`^Negotiated TLS1\.3 group: (\S+)$`)
	reTempX      = regexp.MustCompile(`^Peer Temp Key: (X25519|X448), ([0-9]+) bits$`)
	reTempECDH   = regexp.MustCompile(`^Peer Temp Key: ECDH, ([A-Za-z0-9]+), ([0-9]+) bits$`)
	reTempDH     = regexp.MustCompile(`^Peer Temp Key: DH, ([0-9]+) bits$`)
	// The `New,` line names the cipher's protocol version (`SSLv3` for
	// AES128-SHA, `TLSv1.0` for ECDHE-RSA-AES128-SHA even in a TLS 1.2
	// session); the negotiated version is on the `Protocol:` line.
	reNew      = regexp.MustCompile(`^New, (SSLv3|TLSv1\.[0-3]|TLSv1|\(NONE\)), Cipher is (\S+)$`)
	reProtocol = regexp.MustCompile(`^Protocol: (TLSv1\.[0-3]|TLSv1|SSLv3)$`)
	reVerify   = regexp.MustCompile(`^Verify return code: ([0-9]+) \((.*)\)$`)
	reSigType  = regexp.MustCompile(`^Peer signature type: ([A-Za-z0-9_]+)$`)
	reRead     = regexp.MustCompile(`^SSL handshake has read ([0-9]+) bytes and written [0-9]+ bytes$`)
	reAlert    = regexp.MustCompile(`:SSL alert number ([0-9]+)$`)
	reErrno    = regexp.MustCompile(`^connect:errno=([0-9]+)$`)
)

// tempKeys maps a `Peer Temp Key` line to the group name and the bit size
// OpenSSL prints for it.
var tempKeys = map[string]struct {
	group string
	bits  int
}{
	"X25519":     {"x25519", 253},
	"X448":       {"x448", 448},
	"prime256v1": {"secp256r1", 256},
	"secp384r1":  {"secp384r1", 384},
	"secp521r1":  {"secp521r1", 521},
	// Recorded from OpenSSL 3.5.9; some print the size of the group order.
	"brainpoolP256r1": {"brainpoolP256r1", 256},
	"brainpoolP384r1": {"brainpoolP384r1", 384},
	"brainpoolP512r1": {"brainpoolP512r1", 512},
	"secp224k1":       {"secp224k1", 225},
	"secp224r1":       {"secp224r1", 224},
	"secp256k1":       {"secp256k1", 256},
	"sect233k1":       {"sect233k1", 232},
	"sect233r1":       {"sect233r1", 233},
	"sect239k1":       {"sect239k1", 238},
	"sect283k1":       {"sect283k1", 281},
	"sect283r1":       {"sect283r1", 282},
	"sect409k1":       {"sect409k1", 407},
	"sect409r1":       {"sect409r1", 409},
	"sect571k1":       {"sect571k1", 570},
	"sect571r1":       {"sect571r1", 570},
}

// alertRecordBytes is the size of one unencrypted TLS alert record: a target
// that sent exactly this much sent no other handshake message.
const alertRecordBytes = "7"

// Probe outcomes.
const (
	ProbeCompleted = "completed"
	ProbeRefused   = "refused" // the target answered the offer with handshake_failure (alert 40), the tls12 offer with protocol_version (alert 70), or a post-quantum-only offer with unexpected_message (alert 10)
	ProbeProblem   = "problem" // anything else: no key-exchange fact can be taken from it
)

// PQObservation is what a probe showed, decided by ParseSClient.
type PQObservation struct {
	Outcome     string // completed, refused or problem
	ProblemKind string // result.Problem* when Outcome is problem
	Detail      string
	Version     string // TLSv1.2 or TLSv1.3 (completed)
	Cipher      string
	Group       string // exact group name (completed)
	GroupClass  string
	GroupSource string // "Negotiated TLS1.3 group" or "Peer Temp Key"
	Alert       int    // TLS alert number received, 0 = none
	PeerSigType string
	Chain       []*x509.Certificate
	// ClientAuth is the target's answer to the client certificate, or to its
	// absence; empty when the target asked for none or the probe never got
	// that far (DVT-SRS-171).
	ClientAuth       string
	ClientAuthDetail string
}

// Answers of a target that asked for a client certificate (DVT-SRS-171).
const (
	ClientAuthAccepted    = result.ClientAuthAccepted
	ClientAuthNotRejected = result.ClientAuthNotRejected
	ClientAuthRejected    = result.ClientAuthRejected
)

// alertNames are the TLS alerts a server answers a client certificate with
// (RFC 8446 §6.2, RFC 5246 §7.2.2). In TLS 1.2 a missing certificate gets
// handshake_failure.
var alertNames = map[int]string{
	10: "unexpected_message", 40: "handshake_failure", 41: "no_certificate", 42: "bad_certificate", 43: "unsupported_certificate", 44: "certificate_revoked",
	45: "certificate_expired", 46: "certificate_unknown", 47: "illegal_parameter", 48: "unknown_ca", 49: "access_denied",
	51: "decrypt_error", 71: "insufficient_security", 80: "internal_error", 116: "certificate_required",
}

// clientCertAlerts are the ones that reject the client during a TLS 1.2
// handshake; another alert there stays an unexplained problem.
var clientCertAlerts = map[int]bool{40: true, 41: true, 42: true, 43: true, 44: true, 45: true, 46: true, 48: true, 49: true, 116: true}

func alertText(n int) string {
	if s := alertNames[n]; s != "" {
		return fmt.Sprintf("TLS alert %d, %s", n, s)
	}
	return fmt.Sprintf("TLS alert %d", n)
}

// tls13ClientAuth reads the target's answer to the client certificate after
// a completed TLS 1.3 handshake. A client finishes that handshake before the
// server has checked its certificate, so the handshake alone proves nothing
// (issue #104). An end of the connection by the target without a sign of
// acceptance counts as a rejection; a result that shows no wait is an engine
// error.
func (o *PQObservation) tls13ClientAuth(r PQProbeResult) error {
	switch {
	case o.Alert != 0:
		o.ClientAuth, o.ClientAuthDetail = ClientAuthRejected, "the target ended the connection after the handshake ("+alertText(o.Alert)+")"
	case r.Ticket:
		o.ClientAuth, o.ClientAuthDetail = ClientAuthAccepted, "the target sent a session ticket"
	case r.EndedBy == "target":
		o.ClientAuth, o.ClientAuthDetail = ClientAuthRejected, "the target closed the connection after the handshake without a TLS alert"
	case r.EndedBy == "probe" && *r.Exit == 0 && r.WaitedMS >= ClientAuthWait.Milliseconds():
		o.ClientAuth, o.ClientAuthDetail = ClientAuthNotRejected, fmt.Sprintf("no rejection within %g s, and no confirmation", ClientAuthWait.Seconds())
	default:
		return fmt.Errorf("the target asked for a client certificate, but the probe did not wait for its answer (ended by %q after %d ms, exit status %d)", r.EndedBy, r.WaitedMS, *r.Exit)
	}
	return nil
}

// errFormat makes every unrecognised output an engine error (DVT-SRS-166).
func errFormat(format string, a ...any) error {
	return fmt.Errorf("s_client output not recognised: "+format, a...)
}

// single records v for key and reports two different values as a
// contradiction.
func single(seen map[string]string, key, v string) error {
	if old, ok := seen[key]; ok && old != v {
		return errFormat("contradicting %s lines (%q and %q)", key, old, v)
	}
	seen[key] = v
	return nil
}

// ParseSClient reads one probe's output. It returns an error (an engine
// error for the step) whenever the output is not in a known format, is
// incomplete or contradicts itself; it never guesses (DVT-SRS-166).
func ParseSClient(r PQProbeResult) (PQObservation, error) {
	var o PQObservation
	if r.Truncated {
		return o, errFormat("output over the worker's limit")
	}
	if r.TimedOut {
		o.Outcome, o.ProblemKind, o.Detail = ProbeProblem, result.ProblemTimeout, "no handshake within the timeout"
		return o, nil
	}
	if r.Exit == nil {
		return o, fmt.Errorf("openssl s_client did not run: %s", strings.TrimSpace(r.Stderr))
	}
	seen := map[string]string{}
	var tempGroup string
	noPeerCert, connected, certAsked := false, false, false
	for _, line := range strings.Split(r.Stdout, "\n") {
		switch {
		case strings.HasPrefix(line, "CONNECTED("):
			connected = true
		case strings.HasPrefix(line, "Requested Signature Algorithms:"):
			certAsked = true // the target sent a CertificateRequest
		case strings.HasPrefix(line, "SSL handshake has read"):
			m := reRead.FindStringSubmatch(line)
			if m == nil {
				return o, errFormat("%q", line)
			}
			if err := single(seen, "bytes read", m[1]); err != nil {
				return o, err
			}
		case line == "no peer certificate available":
			noPeerCert = true
		case strings.HasPrefix(line, "Negotiated"):
			m := reNegotiated.FindStringSubmatch(line)
			if m == nil {
				return o, errFormat("%q", line)
			}
			if err := single(seen, "negotiated", m[1]); err != nil {
				return o, err
			}
		case strings.HasPrefix(line, "Peer Temp Key"), strings.HasPrefix(line, "Server Temp Key"):
			g, err := tempKeyGroup(line)
			if err != nil {
				return o, err
			}
			if err := single(seen, "temp key", g); err != nil {
				return o, err
			}
			tempGroup = g
		case strings.HasPrefix(line, "New, "):
			m := reNew.FindStringSubmatch(line)
			if m == nil {
				return o, errFormat("%q", line)
			}
			if err := single(seen, "session", m[1]+" "+m[2]); err != nil {
				return o, err
			}
			o.Cipher = m[2]
		case strings.HasPrefix(line, "Protocol"):
			m := reProtocol.FindStringSubmatch(line)
			if m == nil {
				return o, errFormat("%q", line)
			}
			if err := single(seen, "protocol", m[1]); err != nil {
				return o, err
			}
			o.Version = m[1]
		case strings.HasPrefix(line, "Verify return code:"):
			m := reVerify.FindStringSubmatch(line)
			if m == nil {
				return o, errFormat("%q", line)
			}
			if err := single(seen, "verify", m[1]+" "+m[2]); err != nil {
				return o, err
			}
		case strings.HasPrefix(line, "Peer signature type:"):
			m := reSigType.FindStringSubmatch(line)
			if m == nil {
				return o, errFormat("%q", line)
			}
			if err := single(seen, "signature type", m[1]); err != nil {
				return o, err
			}
			o.PeerSigType = m[1]
		}
	}
	chain, err := pemChain(r.Stdout)
	if err != nil {
		return o, err
	}
	o.Chain = chain
	alerts, errno := map[string]bool{}, ""
	for _, line := range strings.Split(r.Stderr, "\n") {
		if m := reAlert.FindStringSubmatch(line); m != nil {
			alerts[m[1]] = true
		}
		if m := reErrno.FindStringSubmatch(line); m != nil {
			errno = m[1]
		}
	}
	if len(alerts) > 1 {
		return o, errFormat("more than one TLS alert in one probe")
	}
	for a := range alerts {
		o.Alert, _ = strconv.Atoi(a)
	}
	neg, hasNeg := seen["negotiated"]
	verify, hasVerify := seen["verify"]
	_, hasSession := seen["session"]
	noSession := o.Cipher == "(NONE)"
	// A TLS 1.3 handshake that completed for the client, whatever the target
	// did after it checked the client certificate (DVT-SRS-171).
	answered := certAsked && o.Version == "TLSv1.3" && connected && hasSession && !noSession && verify == "0 ok" && !noPeerCert && len(chain) > 0

	if *r.Exit == 0 || answered {
		switch {
		case !connected || !hasSession || noSession:
			return o, errFormat("exit 0 without an established session")
		case o.Version != "TLSv1.2" && o.Version != "TLSv1.3":
			return o, errFormat("exit 0 with protocol %q (LibreDVT offers TLS 1.2 and 1.3 only)", o.Version)
		case !hasVerify || verify != "0 ok":
			return o, errFormat("exit 0 with verification result %q", verify)
		case noPeerCert || len(chain) == 0:
			return o, errFormat("exit 0 without the target's certificate")
		case o.Alert != 0 && !answered:
			return o, errFormat("exit 0 with TLS alert %d", o.Alert)
		case hasNeg && tempGroup != "":
			return o, errFormat("both a negotiated group (%s) and a temporary key (%s)", neg, tempGroup)
		case hasNeg && neg == "<NULL>":
			return o, errFormat("exit 0 with no negotiated group")
		case hasNeg && o.Version != "TLSv1.3":
			return o, errFormat("TLS 1.3 group line in a %s session", o.Version)
		case hasNeg:
			o.Group, o.GroupSource = neg, "Negotiated TLS1.3 group"
		case tempGroup == "" && o.Version == "TLSv1.2" && !strings.HasPrefix(o.Cipher, "ECDHE-") && !strings.HasPrefix(o.Cipher, "DHE-"):
			// TLS 1.2 static RSA key transport: no ephemeral key at all
			// (testdata/sclient/classical-rsa-key-transport-tls12).
			o.Group, o.GroupClass, o.GroupSource, o.Outcome = "RSA", ClassClassical, "cipher suite (RSA key transport, no ephemeral key)", ProbeCompleted
			o.tls12ClientAuth(certAsked)
			return o, nil
		case tempGroup != "":
			o.Group, o.GroupSource = tempGroup, "Peer Temp Key"
			if strings.HasPrefix(tempGroup, "DH-") {
				if o.Version != "TLSv1.3" {
					o.GroupClass = ClassClassical // TLS 1.2 finite-field DH: classical, group not named
					o.Outcome = ProbeCompleted
					o.tls12ClientAuth(certAsked)
					return o, nil
				}
				o.Group = "ffdhe" + strings.TrimPrefix(tempGroup, "DH-")
			}
		default:
			return o, errFormat("no key-exchange group line")
		}
		c, ok := GroupClass(o.Group)
		if !ok {
			return o, errFormat("group %q is not in LibreDVT's group table", o.Group)
		}
		o.GroupClass, o.Outcome = c, ProbeCompleted
		if answered {
			return o, o.tls13ClientAuth(r)
		}
		o.tls12ClientAuth(certAsked)
		return o, nil
	}

	// Exit status not 0: refused, a TLS or connection problem, or unknown.
	switch {
	case !connected && errno != "":
		o.Outcome, o.ProblemKind, o.Detail = ProbeProblem, result.ProblemConnectionClosed, "connection failed (errno "+errno+")"
	case hasVerify && verify != "0 ok":
		// Certificate or host-name verification failed. A group line may
		// still be printed; it is never used (testdata/sclient/hostname-mismatch).
		o.Outcome, o.ProblemKind, o.Detail = ProbeProblem, result.ProblemTLS, "certificate verification failed: "+verify
	case (o.Alert == 40 || o.Alert == 71) && connected && noPeerCert && noSession && (!hasNeg || neg == "<NULL>") && tempGroup == "":
		// RFC 9846 section 4.1.1 allows either alert when nothing offered is
		// acceptable.
		o.Outcome, o.Detail = ProbeRefused, "the target refused the offer ("+alertText(o.Alert)+")"
	case o.Alert == 70 && r.TLSMax == "1.2" && connected && noPeerCert && noSession && !hasNeg && tempGroup == "":
		// A TLS 1.3-only server refuses the TLS 1.2-only offer with
		// protocol_version; for any other offer alert 70 stays a problem
		// (DVT-SRS-189; testdata/sclient/tls12-refused-tls13-only).
		o.Outcome, o.Detail = ProbeRefused, "the target refused TLS 1.2 (TLS alert 70, protocol_version)"
	case o.Alert == 10 && r.TLSMax == "" && seen["bytes read"] == alertRecordBytes &&
		connected && noPeerCert && noSession && (!hasNeg || neg == "<NULL>") && tempGroup == "":
		// Java (JSSE) answers a TLS 1.3 ClientHello without a group it knows
		// with unexpected_message, where the RFC asks for handshake_failure.
		// It counts only when the alert is all the target sent. On TLS 1.2
		// Java answers with 40 or 70, so there alert 10 stays a problem. A
		// refusal earns a pass only after its confirmation (DVT-SRS-173,
		// -174; testdata/sclient/pq-refused-java-alert10).
		o.Outcome, o.Detail = ProbeRefused, "the target refused the offer ("+alertText(o.Alert)+")"
	case certAsked && o.Version == "TLSv1.2" && len(chain) > 0 && !noPeerCert && (clientCertAlerts[o.Alert] || o.Alert == 0):
		// TLS 1.2: the target checks the client certificate before it
		// finishes the handshake, so a rejection ends the handshake.
		o.Outcome, o.ProblemKind, o.Detail = ProbeProblem, result.ProblemTLS, "the target ended the handshake after it asked for a client certificate ("+alertText(o.Alert)+")"
		if o.Alert == 0 {
			o.ProblemKind, o.Detail = result.ProblemConnectionClosed, "the target closed the connection during the handshake, after it asked for a client certificate"
		}
		o.ClientAuth, o.ClientAuthDetail = ClientAuthRejected, o.Detail
	case o.Alert != 0:
		o.Outcome, o.ProblemKind, o.Detail = ProbeProblem, result.ProblemTLS, fmt.Sprintf("the target sent TLS alert %d", o.Alert)
	case connected && noSession:
		o.Outcome, o.ProblemKind, o.Detail = ProbeProblem, result.ProblemConnectionClosed, "the target closed the connection during the handshake"
	default:
		return o, errFormat("exit status %d with no recognised failure", *r.Exit)
	}
	return o, nil
}

// tls12ClientAuth: a completed TLS 1.2 handshake holds the target's Finished,
// which it sends only after it accepted the client certificate or its absence.
func (o *PQObservation) tls12ClientAuth(asked bool) {
	if asked && o.Version == "TLSv1.2" {
		o.ClientAuth, o.ClientAuthDetail = ClientAuthAccepted, "the target completed the TLS 1.2 handshake"
	}
}

func tempKeyGroup(line string) (string, error) {
	if m := reTempX.FindStringSubmatch(line); m != nil {
		return checkBits(m[1], m[2], line)
	}
	if m := reTempECDH.FindStringSubmatch(line); m != nil {
		return checkBits(m[1], m[2], line)
	}
	if m := reTempDH.FindStringSubmatch(line); m != nil {
		switch m[1] {
		case "2048", "3072", "4096", "6144", "8192":
			return "DH-" + m[1], nil
		}
		return "", errFormat("%q", line)
	}
	return "", errFormat("%q", line)
}

func checkBits(name, bits, line string) (string, error) {
	k, ok := tempKeys[name]
	if !ok || strconv.Itoa(k.bits) != bits {
		return "", errFormat("%q", line)
	}
	return k.group, nil
}

// pemChain returns the certificates s_client -showcerts printed, in order.
func pemChain(out string) ([]*x509.Certificate, error) {
	var chain []*x509.Certificate
	rest := []byte(out)
	for {
		i := strings.Index(string(rest), "-----BEGIN ")
		if i < 0 {
			return chain, nil
		}
		var b *pem.Block
		b, rest = pem.Decode(rest[i:])
		if b == nil {
			return nil, errFormat("broken PEM block")
		}
		if b.Type != "CERTIFICATE" {
			return nil, errFormat("unexpected PEM block %q", b.Type)
		}
		c, err := x509.ParseCertificate(b.Bytes)
		if err != nil {
			return nil, errFormat("certificate %d: %v", len(chain), err)
		}
		chain = append(chain, c)
	}
}

// ClientCertificate reads the first certificate of a target's client
// certificate file, for the report (DVT-SRS-172). Only CERTIFICATE blocks
// are decoded further: a private key in the same file is skipped.
func ClientCertificate(path string) (*x509.Certificate, error) {
	b, err := os.ReadFile(path) // #nosec G304 -- path from the target registry, checked by the store
	if err != nil {
		return nil, err
	}
	for {
		var bl *pem.Block
		if bl, b = pem.Decode(b); bl == nil {
			return nil, errors.New("no certificate in the client certificate file")
		}
		if bl.Type == "CERTIFICATE" {
			return x509.ParseCertificate(bl.Bytes)
		}
	}
}

// Algorithm status of a certificate or signature type (DVT-SRS-167).
const (
	AlgOK           = "ok"
	AlgFlagged      = "flagged"      // SDP §4.2 rule 1, RSA below 3072, SHA-1
	AlgUnrecognised = "unrecognised" // not evaluated: never counted as not flagged
)

// CertAlgorithm describes one presented certificate.
type CertAlgorithm struct {
	Subject   string
	Key       string // "EC P-384", "RSA 3072", "Ed25519", ...
	Signature string // as crypto/x509 names it, e.g. ECDSA-SHA384
	Status    string
	Reasons   []string
	CNSA      bool // P-384 or RSA-3072+ key and SHA-384+ signature
	// AuthClass is AuthPQ when key and signature are both ML-DSA,
	// AuthClassical when either is RSA, ECDSA or EdDSA, and empty when
	// unrecognised (DVT-SRS-188). Information only.
	AuthClass string
}

// Authentication classes (DVT-SRS-188). Every RSA and elliptic-curve
// algorithm is quantum-vulnerable at any size: NIST IR 8547 (final, 2026)
// deprecates them after 2030 and disallows them after 2035.
const (
	AuthPQ        = result.AuthPQ
	AuthClassical = result.AuthClassical
)

// CertAlgorithms evaluates every certificate the target presented.
func CertAlgorithms(chain []*x509.Certificate) []CertAlgorithm {
	out := make([]CertAlgorithm, 0, len(chain))
	for _, c := range chain {
		a := CertAlgorithm{Subject: c.Subject.String(), Signature: c.SignatureAlgorithm.String(), Status: AlgOK}
		keyCNSA := false
		switch k := c.PublicKey.(type) {
		case *ecdsa.PublicKey:
			name := k.Curve.Params().Name
			a.Key = "EC " + name
			switch k.Curve {
			case elliptic.P384():
				keyCNSA = true
			case elliptic.P521():
			default:
				a.flag(name + " key (SDP §4.2 rule 1: only P-384 and P-521 curves)")
			}
		case *rsa.PublicKey:
			bits := k.N.BitLen()
			a.Key = "RSA " + strconv.Itoa(bits)
			if bits < 3072 {
				a.flag(fmt.Sprintf("RSA-%d key (below 3072 bits, SDP §4.2 rule 3)", bits))
			} else {
				keyCNSA = true
			}
		case ed25519.PublicKey:
			a.Key = "Ed25519"
			a.flag("Ed25519 key (EdDSA, SDP §4.2 rule 1)")
		default:
			if name, ok := mldsaKey(c); ok {
				a.Key = name
				keyCNSA = name == "ML-DSA-87"
				break
			}
			a.Key = c.PublicKeyAlgorithm.String()
			a.unrecognised("key algorithm " + a.Key + " not recognised by LibreDVT")
		}
		sigCNSA := false
		switch c.SignatureAlgorithm {
		case x509.ECDSAWithSHA384, x509.ECDSAWithSHA512, x509.SHA384WithRSA, x509.SHA512WithRSA,
			x509.SHA384WithRSAPSS, x509.SHA512WithRSAPSS:
			sigCNSA = true
		case x509.ECDSAWithSHA256, x509.SHA256WithRSA, x509.SHA256WithRSAPSS:
		case x509.PureEd25519:
			a.flag("Ed25519 signature (EdDSA, SDP §4.2 rule 1)")
		case x509.SHA1WithRSA, x509.ECDSAWithSHA1, x509.DSAWithSHA1, x509.MD5WithRSA, x509.MD2WithRSA:
			a.flag(a.Signature + " signature (SHA-1/MD5)")
		default:
			if name, ok := mldsaSignature(c); ok {
				a.Signature = name
				sigCNSA = name == "ML-DSA-87"
				break
			}
			a.unrecognised("signature algorithm " + a.Signature + " not recognised by LibreDVT")
		}
		a.CNSA = keyCNSA && sigCNSA && a.Status == AlgOK
		if a.Status != AlgUnrecognised {
			a.AuthClass = AuthClassical
			if strings.HasPrefix(a.Key, "ML-DSA-") && strings.HasPrefix(a.Signature, "ML-DSA-") {
				a.AuthClass = AuthPQ
			}
		}
		out = append(out, a)
	}
	return out
}

func (a *CertAlgorithm) flag(why string) {
	if a.Status == AlgOK {
		a.Status = AlgFlagged
	}
	a.Reasons = append(a.Reasons, why)
}

func (a *CertAlgorithm) unrecognised(why string) {
	a.Status = AlgUnrecognised
	a.Reasons = append(a.Reasons, why)
}

// sigTypes is the exact table of TLS handshake signature types (`Peer
// signature type:`): status, and whether it meets CNSA (SHA-384 or
// stronger). In TLS 1.2, OpenSSL names ECDSA types by hash only
// (`ecdsa_secp256r1_sha256` is ECDSA with SHA-256 on any curve), so the
// P-256 entry is flagged only for TLS 1.3, where the name binds the curve.
var sigTypes = map[string]struct {
	status string
	cnsa   bool
}{
	"ecdsa_secp384r1_sha384": {AlgOK, true},
	"ecdsa_secp521r1_sha512": {AlgOK, true},
	"ecdsa_secp256r1_sha256": {AlgFlagged, false},
	"rsa_pss_rsae_sha256":    {AlgOK, false},
	"rsa_pss_rsae_sha384":    {AlgOK, true},
	"rsa_pss_rsae_sha512":    {AlgOK, true},
	"rsa_pss_pss_sha256":     {AlgOK, false},
	"rsa_pss_pss_sha384":     {AlgOK, true},
	"rsa_pss_pss_sha512":     {AlgOK, true},
	"rsa_pkcs1_sha256":       {AlgOK, false},
	"rsa_pkcs1_sha384":       {AlgOK, true},
	"rsa_pkcs1_sha512":       {AlgOK, true},
	"mldsa44":                {AlgOK, false},
	"mldsa65":                {AlgOK, false},
	"mldsa87":                {AlgOK, true},
	"ed25519":                {AlgFlagged, false},
	"ed448":                  {AlgFlagged, false},
	"rsa_pkcs1_sha1":         {AlgFlagged, false},
	"ecdsa_sha1":             {AlgFlagged, false},
}

// ML-DSA certificates (FIPS 204, RFC 9881). Go 1.26 reports them as an
// unknown key and signature algorithm; Go 1.27 parses them (x509.MLDSA,
// x509.MLDSA44/65/87) but names the key only "ML-DSA". Either way LibreDVT
// reads the algorithm identifier itself, by exact OID with absent
// parameters as RFC 9881 requires, so the result does not depend on the Go
// version; anything else stays unrecognised (DVT-SRS-187).
var mldsaOIDs = map[string]string{
	"2.16.840.1.101.3.4.3.17": "ML-DSA-44",
	"2.16.840.1.101.3.4.3.18": "ML-DSA-65",
	"2.16.840.1.101.3.4.3.19": "ML-DSA-87",
}

func mldsaName(alg pkix.AlgorithmIdentifier) (string, bool) {
	if p := alg.Parameters; len(p.FullBytes) != 0 || len(p.Bytes) != 0 || p.Tag != 0 || p.Class != 0 {
		return "", false // RFC 9881 §2: parameters absent
	}
	n, ok := mldsaOIDs[alg.Algorithm.String()]
	return n, ok
}

// mldsaKey names the certificate's key when it is ML-DSA.
func mldsaKey(c *x509.Certificate) (string, bool) {
	var spki struct {
		Algorithm pkix.AlgorithmIdentifier
		PublicKey asn1.BitString
	}
	if rest, err := asn1.Unmarshal(c.RawSubjectPublicKeyInfo, &spki); err != nil || len(rest) != 0 {
		return "", false
	}
	return mldsaName(spki.Algorithm)
}

// mldsaSignature names the certificate's signature algorithm when it is
// ML-DSA (the outer signatureAlgorithm of the certificate).
func mldsaSignature(c *x509.Certificate) (string, bool) {
	var cert struct {
		TBS       asn1.RawValue
		Algorithm pkix.AlgorithmIdentifier
		Signature asn1.BitString
	}
	if rest, err := asn1.Unmarshal(c.Raw, &cert); err != nil || len(rest) != 0 {
		return "", false
	}
	return mldsaName(cert.Algorithm)
}

// SigTypeClass is the authentication class of a known handshake signature
// type (DVT-SRS-188); empty for an unknown name.
func SigTypeClass(name string) string {
	if _, ok := sigTypes[name]; !ok {
		return ""
	}
	if strings.HasPrefix(name, "mldsa") {
		return AuthPQ
	}
	return AuthClassical
}

// AuthSummary is the authentication class of one probe: post-quantum only
// when the handshake signature and every certificate are; classical when
// any of them is; otherwise not determined (DVT-SRS-188).
func AuthSummary(sigClass string, certClasses []string) string {
	all := append([]string{sigClass}, certClasses...)
	for _, c := range all {
		if c == AuthClassical {
			return AuthClassical
		}
	}
	if len(certClasses) == 0 {
		return ""
	}
	for _, c := range all {
		if c != AuthPQ {
			return ""
		}
	}
	return AuthPQ
}

// SigTypeStatus returns the status of a handshake signature type and
// whether it meets CNSA. An unknown name is unrecognised.
func SigTypeStatus(name, version string) (status string, cnsa bool) {
	s, ok := sigTypes[name]
	if !ok {
		return AlgUnrecognised, false
	}
	if name == "ecdsa_secp256r1_sha256" && version != "TLSv1.3" {
		return AlgOK, false
	}
	return s.status, s.cnsa
}

// OpenSSL version rule of DVT-SRS-160.
var (
	reToolVersion = regexp.MustCompile(`^OpenSSL ([0-9]+)\.([0-9]+)\.([0-9]+) [^(]*\(Library: OpenSSL ([0-9]+\.[0-9]+\.[0-9]+) [^)]*\)$`)
	reLibVersion  = regexp.MustCompile(`^OpenSSL ([0-9]+\.[0-9]+\.[0-9]+) `)
)

// CheckOpenSSL applies DVT-SRS-160 to the versions the engine self-check
// recorded: OpenSSL 3.5 or later, the same version for the worker's
// library, the tool and the tool's library, and every group of the offers
// supported. Any failure is an engine error for a post-quantum step.
func CheckOpenSSL(v map[string]string, offers ...string) error {
	tool, lib := v["openssl-tool"], v["openssl-library"]
	tm := reToolVersion.FindStringSubmatch(tool)
	if tm == nil {
		return fmt.Errorf("openssl tool version not recognised: %q", tool)
	}
	lm := reLibVersion.FindStringSubmatch(lib)
	if lm == nil {
		return fmt.Errorf("OpenSSL library version not recognised: %q", lib)
	}
	toolV := tm[1] + "." + tm[2] + "." + tm[3]
	if toolV != tm[4] || toolV != lm[1] {
		return fmt.Errorf("OpenSSL versions differ: tool %s, tool's library %s, worker library %s", toolV, tm[4], lm[1])
	}
	major, _ := strconv.Atoi(tm[1])
	minor, _ := strconv.Atoi(tm[2])
	if major < 3 || (major == 3 && minor < 5) {
		return fmt.Errorf("OpenSSL %s is older than 3.5: no post-quantum key exchange", toolV)
	}
	have := map[string]map[string]bool{}
	for maxV, key := range map[string]string{"": "openssl-tls-groups", "1.2": "openssl-tls12-groups"} {
		have[maxV] = map[string]bool{}
		for _, g := range strings.Split(v[key], ":") {
			have[maxV][g] = true
		}
	}
	for _, off := range offers {
		spec, ok := OfferGroups[off]
		if !ok {
			return fmt.Errorf("unknown offer %q", off)
		}
		for _, g := range strings.FieldsFunc(spec, func(r rune) bool { return r == ':' || r == '/' }) {
			g = strings.TrimPrefix(g, "*")
			if !have[OfferMaxVersion[off]][g] {
				return fmt.Errorf("OpenSSL %s does not support group %s (offer %s)", toolV, g, off)
			}
		}
	}
	return nil
}
