package tlspolicy

import (
	"crypto/tls"

	"github.com/prometheus/client_golang/prometheus"
)

// Recorder counts TLS connections by endpoint, negotiated group and class,
// so a classical fallback is visible (SDP §4.2 rule 4). A nil Recorder
// records nothing.
type Recorder struct {
	conns *prometheus.CounterVec
}

// NewRecorder registers libre_tls_connections_total in reg.
func NewRecorder(reg prometheus.Registerer) *Recorder {
	r := &Recorder{conns: prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "libre_tls_connections_total",
		Help: "TLS connections by endpoint, negotiated key-exchange group and class (hybrid, classical; refused = handshake failed, group none).",
	}, []string{"endpoint", "group", "class"})}
	reg.MustRegister(r.conns)
	return r
}

// Observe counts one connection; cs is nil when the handshake failed.
func (r *Recorder) Observe(endpoint string, cs *tls.ConnectionState) {
	if r == nil {
		return
	}
	if cs == nil {
		r.conns.WithLabelValues(endpoint, "none", "refused").Inc()
		return
	}
	r.conns.WithLabelValues(endpoint, GroupName(cs.CurveID), Class(cs.CurveID)).Inc()
}
