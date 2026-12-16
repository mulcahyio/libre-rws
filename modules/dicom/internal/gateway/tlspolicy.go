package gateway

import (
	"crypto/tls"
	"fmt"
	"net"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/mulcahyio/libre-rws/platform/tlspolicy"
)

// TLS policy of the DICOM listener (issue #81, PQC plan L2, DCM-SRS-104…108).
// The node-wide level (tls_policy) applies to every calling AE without a
// level of its own (tls_policy_by_ae), which may be stricter or looser. The
// TLS handshake happens before the A-ASSOCIATE-RQ names the calling AE, so
// the handshake accepts the least strict level in force, and each
// association is checked against its calling AE's level when the request
// arrives. A requestor that offers a group the node level accepts always
// gets the node level's handshake (handshakeConfig), so a looser exception
// for one AE does not lower what other requestors negotiate. With only
// stricter per-AE levels nothing below the node level completes a handshake.

// UseTLSRecorder makes the gateway count TLS connections by group and class
// in rec (shared with the control API). Call before Run.
func (g *Gateway) UseTLSRecorder(rec *tlspolicy.Recorder) { g.tlsRec = rec }

// parseTLSPolicy validates tls_policy and tls_policy_by_ae and returns the
// node level, the per-AE levels and the handshake level (the least strict
// of them all).
func parseTLSPolicy(node string, byAE map[string]string) (level, handshake tlspolicy.Level, out map[string]tlspolicy.Level, err error) {
	level, err = tlspolicy.Parse(node)
	if err != nil {
		return "", "", nil, fmt.Errorf("dicom.tls_policy: %w", err)
	}
	handshake = level
	out = make(map[string]tlspolicy.Level, len(byAE))
	for ae, s := range byAE {
		ae = strings.TrimSpace(ae)
		if ae == "" || len(ae) > 16 {
			return "", "", nil, fmt.Errorf("dicom.tls_policy_by_ae: AE title %q must be 1-16 characters", ae)
		}
		if strings.TrimSpace(s) == "" {
			return "", "", nil, fmt.Errorf("dicom.tls_policy_by_ae[%s]: empty level", ae)
		}
		l, err := tlspolicy.Parse(s)
		if err != nil {
			return "", "", nil, fmt.Errorf("dicom.tls_policy_by_ae[%s]: %w", ae, err)
		}
		if !l.StricterOrEqual(handshake) {
			handshake = l
		}
		out[ae] = l
	}
	return level, handshake, out, nil
}

// handshakeConfig returns the listener's TLS configuration. A ClientHello
// gets the strictest level, from the node level down to the least strict
// per-AE level, that it can meet (a group of that level offered, and
// TLS 1.3 offered where the level needs it). Every candidate verifies the
// handshake against the least strict level only: the cnsa cipher rule, for
// example, must not refuse an excepted AE whose offer merely contains a
// cnsa group. The association-time check (tlsAllowed) then holds every
// calling AE to its own level.
func (g *Gateway) handshakeConfig(base *tls.Config) *tls.Config {
	node := g.tlsLevel.ServerConfig(base)
	if g.hsLevel == g.tlsLevel {
		return node
	}
	var looser []tlspolicy.Level
	for _, l := range g.aeLevels {
		if !l.StricterOrEqual(g.tlsLevel) && !slices.Contains(looser, l) {
			looser = append(looser, l)
		}
	}
	sort.Slice(looser, func(i, j int) bool { return looser[i].StricterOrEqual(looser[j]) })
	cands := []*tls.Config{node}
	levels := []tlspolicy.Level{g.tlsLevel}
	for _, l := range looser {
		cands, levels = append(cands, l.ServerConfig(base)), append(levels, l)
	}
	loosest := g.hsLevel.ServerConfig(base).VerifyConnection
	for _, c := range cands {
		c.VerifyConnection = loosest
	}
	out := node.Clone()
	out.GetConfigForClient = func(hi *tls.ClientHelloInfo) (*tls.Config, error) {
		for i, l := range levels {
			if canMeet(hi, l) {
				return cands[i], nil
			}
		}
		return nil, nil // nothing fits: the node level refuses the handshake
	}
	return out
}

// canMeet reports whether a ClientHello offers a group of l and, when l
// needs TLS 1.3, offers TLS 1.3.
func canMeet(hi *tls.ClientHelloInfo, l tlspolicy.Level) bool {
	if l.MinVersion() == tls.VersionTLS13 && !slices.Contains(hi.SupportedVersions, tls.VersionTLS13) {
		return false
	}
	for _, c := range hi.SupportedCurves {
		if slices.Contains(l.Groups(), c) {
			return true
		}
	}
	return false
}

// TLSPolicy returns the node-wide level and the per-calling-AE levels in
// force, sorted by AE title (empty when DICOM TLS is off).
func (g *Gateway) TLSPolicy() (level string, byAE []string) {
	if g.tlsLevel == "" {
		return "", nil
	}
	for ae, l := range g.aeLevels {
		byAE = append(byAE, ae+"="+string(l))
	}
	sort.Strings(byAE)
	return string(g.tlsLevel), byAE
}

// tlsState returns the negotiated state of the TLS connection from remote,
// or nil for a plain connection.
func (g *Gateway) tlsState(remote string) *tls.ConnectionState {
	v, ok := g.tlsConns.Load(remote)
	if !ok {
		return nil
	}
	cs := v.(tls.ConnectionState)
	return &cs
}

// tlsAllowed is the association-time check: nil for a plain listener, or
// when the connection meets the calling AE's level (its own, else the node
// level).
func (g *Gateway) tlsAllowed(callingAE string, remote string) error {
	if g.tlsLevel == "" {
		return nil
	}
	l, ok := g.aeLevels[callingAE]
	if !ok {
		l = g.tlsLevel
	}
	cs := g.tlsState(remote)
	if cs == nil {
		return fmt.Errorf("TLS policy %s for calling AE %s: no TLS state for the connection", l, callingAE)
	}
	return l.Check(*cs)
}

// tlsHandshake runs on the first read of a DICOM TLS connection: it
// completes the handshake (under the deadline the association code set),
// then records the negotiated group in the log, the metrics and the table
// the association-time checks and audit records read.
func (g *Gateway) tlsHandshake(tc *tls.Conn) error {
	remote := tc.RemoteAddr().String()
	if err := tc.Handshake(); err != nil {
		g.log.Warn("DICOM TLS handshake refused or failed", "remote", remote, "tls_policy", string(g.tlsLevel), "err", err)
		g.tlsRec.Observe("dicom", nil)
		return err
	}
	cs := tc.ConnectionState()
	g.tlsConns.Store(remote, cs)
	g.tlsRec.Observe("dicom", &cs)
	g.log.Info("DICOM TLS connection", append([]any{"remote", remote, "tls_policy", string(g.tlsLevel)}, tlspolicy.Attrs(cs)...)...)
	return nil
}

// tlsConn wraps an accepted DICOM TLS connection so that its handshake is
// recorded once and its state forgotten when it closes.
type tlsConn struct {
	net.Conn
	tc      *tls.Conn
	g       *Gateway
	hs      sync.Once
	hsErr   error
	closing sync.Once
}

func (c *tlsConn) Read(p []byte) (int, error) {
	c.hs.Do(func() { c.hsErr = c.g.tlsHandshake(c.tc) })
	if c.hsErr != nil {
		return 0, c.hsErr
	}
	return c.Conn.Read(p)
}

func (c *tlsConn) Close() error {
	c.closing.Do(func() { c.g.tlsConns.Delete(c.tc.RemoteAddr().String()) })
	return c.Conn.Close()
}
