// Package gateway is the DIMSE front door of the Libre DCM module: it accepts
// associations and serves Verification (C-ECHO), Storage (C-STORE) and
// Query/Retrieve (C-FIND, C-MOVE, C-GET).
//
// The gateway is stateless. Everything durable lives behind three interfaces
// (blob.Store, index.Index, events.Publisher), which is what allows any number
// of gateway nodes to sit behind a TCP load balancer and be replaced at will.
package gateway

import (
	"context"
	"crypto/tls"
	"fmt"
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/godicom-dev/gonetdicom/ae"
	"github.com/godicom-dev/gonetdicom/pdu"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/mulcahyio/libre-rws/modules/dicom/internal/blob"
	"github.com/mulcahyio/libre-rws/modules/dicom/internal/dcm"
	"github.com/mulcahyio/libre-rws/modules/dicom/internal/events"
	"github.com/mulcahyio/libre-rws/modules/dicom/internal/index"
	"github.com/mulcahyio/libre-rws/platform/tlspolicy"
)

// RemoteAE is a peer this node may send to (C-MOVE destinations).
type RemoteAE struct {
	Host    string `yaml:"host"`
	Port    int    `yaml:"port"`
	AETitle string `yaml:"ae_title"` // called AE title; defaults to the map key
}

// Config is the DIMSE listener configuration.
type Config struct {
	AETitle               string        `yaml:"ae_title" env:"LIBRE_DCM_AE_TITLE,RWS_DICOM_AE_TITLE"`
	Listen                string        `yaml:"listen" env:"LIBRE_DCM_LISTEN,RWS_DICOM_LISTEN"`
	AllowAnyCalledAETitle bool          `yaml:"allow_any_called_ae_title" env:"LIBRE_DCM_ALLOW_ANY_CALLED_AE,RWS_DICOM_ALLOW_ANY_CALLED_AE"`
	AcceptAnySOPClass     bool          `yaml:"accept_any_sop_class" env:"LIBRE_DCM_ACCEPT_ANY_SOP_CLASS,RWS_DICOM_ACCEPT_ANY_SOP_CLASS"`
	MaxAssociations       int           `yaml:"max_associations" env:"LIBRE_DCM_MAX_ASSOCIATIONS,RWS_DICOM_MAX_ASSOCIATIONS"`
	MaxPDULength          uint32        `yaml:"max_pdu_length" env:"LIBRE_DCM_MAX_PDU,RWS_DICOM_MAX_PDU"`
	HandshakeTimeout      time.Duration `yaml:"handshake_timeout" env:"LIBRE_DCM_HANDSHAKE_TIMEOUT,RWS_DICOM_HANDSHAKE_TIMEOUT"`
	IdleTimeout           time.Duration `yaml:"idle_timeout" env:"LIBRE_DCM_IDLE_TIMEOUT,RWS_DICOM_IDLE_TIMEOUT"`
	FindLimit             int           `yaml:"find_limit" env:"LIBRE_DCM_FIND_LIMIT,RWS_DICOM_FIND_LIMIT"`
	GetMaxBytes           int64         `yaml:"get_max_bytes" env:"LIBRE_DCM_GET_MAX_BYTES,RWS_DICOM_GET_MAX_BYTES"`
	TLSCertFile           string        `yaml:"tls_cert_file" env:"LIBRE_DCM_TLS_CERT,RWS_DICOM_TLS_CERT"`
	TLSKeyFile            string        `yaml:"tls_key_file" env:"LIBRE_DCM_TLS_KEY,RWS_DICOM_TLS_KEY"`
	// TLSPolicy is the node-wide TLS policy level of the DICOM listener:
	// compatible, pq-preferred (default), pq-required or cnsa (DCM-SRS-104).
	TLSPolicy string `yaml:"tls_policy" env:"LIBRE_DCM_TLS_POLICY"`
	// TLSPolicyByAE gives single calling AE titles a level of their own,
	// stricter or looser than TLSPolicy, checked when the association
	// request arrives (DCM-SRS-106).
	TLSPolicyByAE map[string]string   `yaml:"tls_policy_by_ae"`
	RemoteAEs     map[string]RemoteAE `yaml:"remote_aes"`
	// AllowedAEs restricts which peers may associate: entries are "AE" (any
	// address) or "AE@IP" / "AE@CIDR". Empty allows any calling AE.
	AllowedAEs []string `yaml:"allowed_aes" env:"LIBRE_DCM_ALLOWED_AES"`
	// FindCaseSensitiveNames turns off case-insensitive PatientName matching
	// in C-FIND (on by default: "doe*" finds "DOE^JOHN").
	FindCaseSensitiveNames bool `yaml:"find_case_sensitive_names" env:"LIBRE_DCM_FIND_CASE_SENSITIVE_NAMES"`
	// AuditLogOff stops the audit=true log records (stores, queries, exports,
	// rejected associations). On by default.
	AuditLogOff bool `yaml:"audit_log_off" env:"LIBRE_DCM_AUDIT_LOG_OFF"`
	// EventsOmitPatientID leaves the patient ID out of bus events (consumers
	// then look it up by study). AuditOmitPatientID does the same for audit
	// records. Both default to including it; the installer asks.
	EventsOmitPatientID bool `yaml:"events_omit_patient_id" env:"LIBRE_DCM_EVENTS_OMIT_PATIENT_ID"`
	AuditOmitPatientID  bool `yaml:"audit_omit_patient_id" env:"LIBRE_DCM_AUDIT_OMIT_PATIENT_ID"`
	// PatientConflictPolicy says what C-STORE does with an instance whose
	// study is indexed under another Patient ID, or whose series or SOP
	// instance is indexed under another study: "quarantine" (default: store,
	// hold, wait for an administrator), "reject" (refuse with A778) or
	// "accept_separate" (store as a separate, visible patient/study entry).
	// Existing associations never change (DCM-SRS-070…072).
	PatientConflictPolicy string `yaml:"patient_conflict_policy" env:"LIBRE_DCM_PATIENT_CONFLICT_POLICY"`
	// PatientConflictVisibility: "hidden" (default) keeps held instances out
	// of C-FIND/C-MOVE/C-GET; "flagged" returns them under their own Patient
	// ID (DCM-SRS-073).
	PatientConflictVisibility string `yaml:"patient_conflict_visibility" env:"LIBRE_DCM_PATIENT_CONFLICT_VISIBILITY"`
	// PatientConflictCoercePatientID stores a conflicting instance's Patient
	// ID as "B000_" + received ID, recorded in the Original Attributes
	// Sequence, and answers C-STORE with Warning B000 (DCM-SRS-075).
	PatientConflictCoercePatientID bool `yaml:"patient_conflict_coerce_patient_id" env:"LIBRE_DCM_PATIENT_CONFLICT_COERCE_PATIENT_ID"`
}

func (g *Gateway) queryOptions() queryOptions {
	return queryOptions{caseInsensitivePN: !g.cfg.FindCaseSensitiveNames}
}

// DefaultConfig returns production-sane defaults.
func DefaultConfig() Config {
	return Config{
		AETitle:          "LIBREDCM",
		Listen:           ":11112",
		MaxAssociations:  64,
		MaxPDULength:     131072,
		HandshakeTimeout: 30 * time.Second,
		IdleTimeout:      5 * time.Minute,
		FindLimit:        1000,
		GetMaxBytes:      1 << 30, // C-GET buffers the response set in memory; see retrieve.go
		RemoteAEs:        map[string]RemoteAE{},
		TLSPolicy:        string(tlspolicy.Default),

		PatientConflictPolicy:     PolicyQuarantine,
		PatientConflictVisibility: VisibilityHidden,
	}
}

// Gateway serves DIMSE.
type Gateway struct {
	cfg    Config
	node   string
	log    *slog.Logger
	blobs  blob.Store
	idx    index.Index
	events events.Publisher
	m      *metrics
	cm     *conflictMetrics

	mu        sync.RWMutex
	remoteAEs map[string]RemoteAE

	allowed []allowRule // empty: any calling AE may associate (guarded by mu)

	// DICOM TLS policy (tlspolicy.go); set by Serve before it accepts.
	tlsLevel tlspolicy.Level // node level
	hsLevel  tlspolicy.Level // handshake level: least strict of node and per-AE levels
	aeLevels map[string]tlspolicy.Level
	tlsRec   *tlspolicy.Recorder
	tlsConns sync.Map // remote "IP:port" -> tls.ConnectionState

	outbox interface{ Nudge() } // nil: events are published directly (no outbox)
}

// UseOutbox makes C-STORE write its event to the index outbox in the same
// transaction as the instance; relay publishes it. Call before Run.
func (g *Gateway) UseOutbox(relay interface{ Nudge() }) { g.outbox = relay }

// CountEventFailure records a failed event publish (used by the outbox relay).
func (g *Gateway) CountEventFailure() { g.m.eventFailures.Inc() }

// New builds a Gateway and registers its metrics.
func New(cfg Config, node string, log *slog.Logger, reg prometheus.Registerer,
	blobs blob.Store, idx index.Index, pub events.Publisher) *Gateway {
	g := &Gateway{
		cfg: cfg, node: node, log: log.With("component", "dimse"),
		blobs: blobs, idx: idx, events: pub, m: newMetrics(reg),
		remoteAEs: map[string]RemoteAE{},
	}
	g.registerConflictMetrics(reg)
	g.validateConflictConfig()
	g.SetRemoteAEs(cfg.RemoteAEs)
	if err := g.SetAllowedAEs(cfg.AllowedAEs); err != nil {
		// Fail closed: a typo in the allow-list must not open the gateway.
		g.log.Error("invalid allowed_aes; rejecting all associations until fixed", "err", err)
		g.allowed = []allowRule{{ae: ""}} // matches nothing: empty calling AEs are refused earlier
	}
	return g
}

// SetRemoteAEs replaces the destination table at runtime (config reload hook).
func (g *Gateway) SetRemoteAEs(m map[string]RemoteAE) {
	cp := make(map[string]RemoteAE, len(m))
	for k, v := range m {
		if v.AETitle == "" {
			v.AETitle = k
		}
		cp[k] = v
	}
	g.mu.Lock()
	g.remoteAEs = cp
	g.mu.Unlock()
}

// RemoteAEs returns a copy of the C-MOVE destinations that are in force now.
func (g *Gateway) RemoteAEs() map[string]RemoteAE {
	g.mu.RLock()
	defer g.mu.RUnlock()
	cp := make(map[string]RemoteAE, len(g.remoteAEs))
	for k, v := range g.remoteAEs {
		cp[k] = v
	}
	return cp
}

func (g *Gateway) remoteAE(name string) (RemoteAE, bool) {
	g.mu.RLock()
	defer g.mu.RUnlock()
	r, ok := g.remoteAEs[name]
	return r, ok
}

// Name implements runtime.Component.
func (g *Gateway) Name() string { return "dimse-gateway" }

// Run listens until ctx is cancelled.
func (g *Gateway) Run(ctx context.Context) error {
	ln, err := net.Listen("tcp", g.cfg.Listen)
	if err != nil {
		return fmt.Errorf("listen %s: %w", g.cfg.Listen, err)
	}
	return g.Serve(ctx, ln)
}

// Serve runs on an existing listener (used by tests).
func (g *Gateway) Serve(ctx context.Context, ln net.Listener) error {
	sc := g.serverConfig()
	if g.cfg.TLSCertFile != "" {
		cert, err := tls.LoadX509KeyPair(g.cfg.TLSCertFile, g.cfg.TLSKeyFile)
		if err != nil {
			return fmt.Errorf("load TLS keypair: %w", err)
		}
		level, handshake, byAE, err := parseTLSPolicy(g.cfg.TLSPolicy, g.cfg.TLSPolicyByAE)
		if err != nil {
			return err // fail closed: a typo must not weaken the listener
		}
		g.tlsLevel, g.hsLevel, g.aeLevels = level, handshake, byAE
		sc.TLS = g.handshakeConfig(&tls.Config{Certificates: []tls.Certificate{cert}})
		ln = tls.NewListener(ln, sc.TLS)
	} else if len(g.cfg.TLSPolicyByAE) > 0 {
		// Fail closed: without TLS the per-AE levels could not be enforced.
		return fmt.Errorf("dicom.tls_policy_by_ae needs DICOM TLS (tls_cert_file, tls_key_file)")
	}
	attrs := []any{"addr", ln.Addr().String(), "ae_title", g.cfg.AETitle, "tls", sc.TLS != nil}
	if pol, byAE := g.TLSPolicy(); pol != "" {
		attrs = append(attrs, "tls_policy", pol, "tls_policy_by_ae", byAE, "tls_handshake_policy", string(g.hsLevel))
	}
	g.log.Info("DICOM listener started", attrs...)
	return ae.Serve(ctx, &countingListener{Listener: ln, m: g.m, g: g}, sc)
}

func (g *Gateway) serverConfig() ae.ServerConfig {
	syntaxes := append([]string{}, ae.AllStorageSOPClasses...)
	syntaxes = append(syntaxes,
		ae.PatientRootQueryRetrieveInformationModelFind,
		ae.StudyRootQueryRetrieveInformationModelFind,
		ae.PatientRootQueryRetrieveInformationModelMove,
		ae.StudyRootQueryRetrieveInformationModelMove,
		ae.PatientRootQueryRetrieveInformationModelGet,
		ae.StudyRootQueryRetrieveInformationModelGet,
	)
	if g.cfg.AcceptAnySOPClass {
		syntaxes = append(syntaxes, "*")
	}
	// C-GET sends C-STORE back over the requestor's association, so the
	// acceptor must agree to act as SCU for the storage classes (role selection).
	roles := make([]pdu.RoleSelection, 0, len(ae.AllStorageSOPClasses))
	for _, uid := range ae.AllStorageSOPClasses {
		roles = append(roles, ae.BuildRole(uid, true, true))
	}

	storageSet := make(map[string]bool, len(ae.AllStorageSOPClasses))
	for _, u := range ae.AllStorageSOPClasses {
		storageSet[u] = true
	}

	return ae.ServerConfig{
		AETitle:                   g.cfg.AETitle,
		AllowAnyCalledAETitle:     g.cfg.AllowAnyCalledAETitle,
		MaxPDULength:              g.cfg.MaxPDULength,
		ImplementationClassUID:    dcm.ImplementationClassUID,
		ImplementationVersionName: dcm.ImplementationVersionName,
		AcceptedAbstractSyntaxes:  syntaxes,
		MaxConcurrentAssociations: g.cfg.MaxAssociations,
		HandshakeTimeout:          g.cfg.HandshakeTimeout,
		IdleTimeout:               g.cfg.IdleTimeout,
		RoleSelections:            roles,
		AcceptCallingAE:           g.callingAEAllowed,
		SelectTransferSyntax:      selectSyntax(storageSet),
		OnCStore:                  g.onCStore,
		OnCFind:                   g.onCFind,
		OnCMove:                   g.onCMove,
		OnCGet:                    g.onCGet,
		Logger:                    g.log,
	}
}

// countingListener tracks association (TCP connection) counts for metrics.
type countingListener struct {
	net.Listener
	m *metrics
	g *Gateway
}

func (l *countingListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	l.m.connsTotal.Inc()
	l.m.connsActive.Inc()
	if tc, ok := c.(*tls.Conn); ok && l.g != nil {
		c = &tlsConn{Conn: tc, tc: tc, g: l.g}
	}
	return &countingConn{Conn: c, m: l.m}, nil
}

type countingConn struct {
	net.Conn
	m    *metrics
	once sync.Once
}

func (c *countingConn) Close() error {
	c.once.Do(func() { c.m.connsActive.Dec() })
	return c.Conn.Close()
}

// selectSyntax archives storage objects in whatever (supported) syntax the
// sender prefers, and uses a native syntax for everything else.
func selectSyntax(storage map[string]bool) func(string, []string) (string, bool) {
	return func(abstract string, proposed []string) (string, bool) {
		if storage[abstract] {
			return dcm.SelectStorageSyntax(proposed)
		}
		if ts, ok := dcm.SelectNativeSyntax(proposed); ok {
			return ts, true
		}
		return dcm.SelectStorageSyntax(proposed) // e.g. private classes via accept_any_sop_class
	}
}
