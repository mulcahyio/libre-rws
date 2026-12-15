package gateway

import (
	"crypto/tls"
	"fmt"
	"net"
	"sort"
	"strings"
	"sync"

	"github.com/mulcahyio/libre-rws/platform/tlspolicy"
)

// TLS policy of the DICOM listener (issue #81, PQC plan L2, DCM-SRS-104…108).
// The node-wide level (tls_policy) shapes the handshake. A level for one
// calling AE (tls_policy_by_ae) can only be stricter: the TLS handshake
// happens before the A-ASSOCIATE-RQ names the calling AE, so it is checked
// when the request arrives, against the connection's negotiated state.

// UseTLSRecorder makes the gateway count TLS connections by group and class
// in rec (shared with the control API). Call before Run.
func (g *Gateway) UseTLSRecorder(rec *tlspolicy.Recorder) { g.tlsRec = rec }

// parseTLSPolicy validates tls_policy and tls_policy_by_ae.
func parseTLSPolicy(node string, byAE map[string]string) (tlspolicy.Level, map[string]tlspolicy.Level, error) {
	level, err := tlspolicy.Parse(node)
	if err != nil {
		return "", nil, fmt.Errorf("dicom.tls_policy: %w", err)
	}
	out := make(map[string]tlspolicy.Level, len(byAE))
	for ae, s := range byAE {
		ae = strings.TrimSpace(ae)
		if ae == "" || len(ae) > 16 {
			return "", nil, fmt.Errorf("dicom.tls_policy_by_ae: AE title %q must be 1-16 characters", ae)
		}
		if strings.TrimSpace(s) == "" {
			return "", nil, fmt.Errorf("dicom.tls_policy_by_ae[%s]: empty level", ae)
		}
		l, err := tlspolicy.Parse(s)
		if err != nil {
			return "", nil, fmt.Errorf("dicom.tls_policy_by_ae[%s]: %w", ae, err)
		}
		if !l.StricterOrEqual(level) {
			return "", nil, fmt.Errorf("dicom.tls_policy_by_ae[%s]: %s is less strict than tls_policy %s; "+
				"the handshake already refused what it would allow, so a per-AE level can only be stricter", ae, l, level)
		}
		out[ae] = l
	}
	return level, out, nil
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

// tlsAllowed is the association-time per-AE check: nil when callingAE has
// no level of its own or the connection meets it.
func (g *Gateway) tlsAllowed(callingAE string, remote string) error {
	l, ok := g.aeLevels[callingAE]
	if !ok {
		return nil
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
