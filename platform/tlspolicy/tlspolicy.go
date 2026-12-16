// Package tlspolicy holds Libre Systems' TLS policy levels (SDP §4.2 rule 4,
// LS-PQC-PLAN-001 L2, decision LS-Q-04): which key-exchange groups, TLS
// versions and ciphers a Libre server accepts, and how a negotiated
// connection is described in logs, audit records and metrics.
package tlspolicy

import (
	"crypto/tls"
	"fmt"
	"strings"
)

// Level is a TLS policy level.
type Level string

// The levels, from least to most strict.
const (
	Compatible  Level = "compatible"
	PQPreferred Level = "pq-preferred"
	PQRequired  Level = "pq-required"
	CNSA        Level = "cnsa"
)

// Default is the level for new installs (LS-Q-04).
const Default = PQPreferred

var rank = map[Level]int{Compatible: 0, PQPreferred: 1, PQRequired: 2, CNSA: 3}

// Parse returns the level named by s; "" means Default.
func Parse(s string) (Level, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return Default, nil
	}
	l := Level(s)
	if _, ok := rank[l]; !ok {
		return "", fmt.Errorf("TLS policy %q: want compatible, pq-preferred, pq-required or cnsa", s)
	}
	return l, nil
}

// StricterOrEqual reports whether l is at least as strict as other.
func (l Level) StricterOrEqual(other Level) bool { return rank[l] >= rank[other] }

// Groups returns the key-exchange groups the level accepts, hybrids listed
// first (SDP §4.2 rule 4). Go 1.26 uses CurvePreferences as a filter only:
// its server picks a hybrid first, then a group the client sent a key share
// for, then its fixed order (P-384, P-521, X25519, P-256). Every level
// lists its hybrids explicitly so the filter keeps them.
func (l Level) Groups() []tls.CurveID {
	switch l {
	case Compatible:
		return []tls.CurveID{tls.X25519MLKEM768, tls.SecP384r1MLKEM1024, tls.CurveP384,
			tls.X25519, tls.CurveP256, tls.CurveP521}
	case PQRequired:
		return []tls.CurveID{tls.X25519MLKEM768, tls.SecP384r1MLKEM1024}
	case CNSA:
		return []tls.CurveID{tls.SecP384r1MLKEM1024}
	default:
		return []tls.CurveID{tls.X25519MLKEM768, tls.SecP384r1MLKEM1024, tls.CurveP384}
	}
}

// MinVersion returns the lowest TLS version the level accepts. DICOM
// PS3.15 B.12/B.13 servers must support TLS 1.2, which cannot carry ML-KEM,
// so only the opt-in pq-required and cnsa levels require TLS 1.3.
func (l Level) MinVersion() uint16 {
	if l.StricterOrEqual(PQRequired) {
		return tls.VersionTLS13
	}
	return tls.VersionTLS12
}

// Check reports why a negotiated connection does not meet the level, or nil.
// Go's TLS 1.3 server cannot be told to prefer AES-256 (TLS 1.3 cipher
// suites are not configurable), so cnsa's cipher rule is enforced here.
func (l Level) Check(cs tls.ConnectionState) error {
	if cs.Version < l.MinVersion() {
		return fmt.Errorf("TLS policy %s needs %s or later, negotiated %s", l,
			tls.VersionName(l.MinVersion()), tls.VersionName(cs.Version))
	}
	ok := false
	for _, g := range l.Groups() {
		if cs.CurveID == g {
			ok = true
			break
		}
	}
	if !ok {
		return fmt.Errorf("TLS policy %s does not accept key-exchange group %s", l, GroupName(cs.CurveID))
	}
	if l == CNSA && cs.CipherSuite != tls.TLS_AES_256_GCM_SHA384 {
		return fmt.Errorf("TLS policy cnsa needs TLS_AES_256_GCM_SHA384, negotiated %s", tls.CipherSuiteName(cs.CipherSuite))
	}
	return nil
}

// ServerConfig returns a copy of base with the level's groups and minimum
// version set, and a VerifyConnection that refuses a handshake below the
// level (in depth: the group list already refuses most of them).
func (l Level) ServerConfig(base *tls.Config) *tls.Config {
	c := base.Clone()
	c.MinVersion = l.MinVersion()
	c.CurvePreferences = l.Groups()
	next := c.VerifyConnection
	c.VerifyConnection = func(cs tls.ConnectionState) error {
		if err := l.Check(cs); err != nil {
			return err
		}
		if next != nil {
			return next(cs)
		}
		return nil
	}
	return c
}

// Hybrid reports whether g is a post-quantum hybrid group.
func Hybrid(g tls.CurveID) bool {
	switch g {
	case tls.X25519MLKEM768, tls.SecP256r1MLKEM768, tls.SecP384r1MLKEM1024:
		return true
	}
	return false
}

// Class is "hybrid" for a post-quantum hybrid group and "classical" for
// any other; a classical connection is the fallback the policy counts.
func Class(g tls.CurveID) string {
	if Hybrid(g) {
		return "hybrid"
	}
	return "classical"
}

// GroupName names a group as OpenSSL and IANA do (X25519MLKEM768,
// secp384r1, x25519), so log lines match what LibreDVT and s_client report.
func GroupName(g tls.CurveID) string {
	switch g {
	case tls.X25519MLKEM768:
		return "X25519MLKEM768"
	case tls.SecP256r1MLKEM768:
		return "SecP256r1MLKEM768"
	case tls.SecP384r1MLKEM1024:
		return "SecP384r1MLKEM1024"
	case tls.X25519:
		return "x25519"
	case tls.CurveP256:
		return "secp256r1"
	case tls.CurveP384:
		return "secp384r1"
	case tls.CurveP521:
		return "secp521r1"
	case 0:
		return "none"
	}
	return fmt.Sprintf("group-%d", uint16(g))
}

// VersionName names a TLS version as OpenSSL does (TLSv1.3).
func VersionName(v uint16) string {
	return strings.Replace(tls.VersionName(v), "TLS ", "TLSv", 1)
}

// Attrs describes a negotiated connection for a log or audit record.
func Attrs(cs tls.ConnectionState) []any {
	return []any{"tls_group", GroupName(cs.CurveID), "tls_class", Class(cs.CurveID),
		"tls_version", VersionName(cs.Version), "tls_cipher", tls.CipherSuiteName(cs.CipherSuite)}
}
