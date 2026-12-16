package gateway

import "github.com/prometheus/client_golang/prometheus"

type metrics struct {
	connsTotal     prometheus.Counter
	connsActive    prometheus.Gauge
	stores         *prometheus.CounterVec // by result
	storeBytes     prometheus.Counter
	storeSeconds   prometheus.Histogram
	finds          *prometheus.CounterVec // by level, result
	findSeconds    prometheus.Histogram
	retrieveSubOps *prometheus.CounterVec // by op (move|get), result
	eventFailures  prometheus.Counter
	rejected       prometheus.Counter
	tlsRejected    prometheus.Counter
}

func newMetrics(reg prometheus.Registerer) *metrics {
	m := &metrics{
		connsTotal: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "libre_dcm_connections_total", Help: "DICOM TCP connections accepted.",
		}),
		connsActive: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "libre_dcm_connections_active", Help: "DICOM TCP connections currently open.",
		}),
		stores: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "libre_dcm_cstore_total", Help: "C-STORE requests handled, by result.",
		}, []string{"result"}),
		storeBytes: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "libre_dcm_cstore_bytes_total", Help: "Bytes archived via C-STORE.",
		}),
		storeSeconds: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name: "libre_dcm_cstore_seconds", Help: "Time to archive, index and publish one instance.",
			Buckets: prometheus.ExponentialBuckets(0.002, 2, 14),
		}),
		finds: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "libre_dcm_cfind_total", Help: "C-FIND requests handled, by level and result.",
		}, []string{"level", "result"}),
		findSeconds: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name: "libre_dcm_cfind_seconds", Help: "C-FIND query time.",
			Buckets: prometheus.ExponentialBuckets(0.001, 2, 14),
		}),
		retrieveSubOps: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "libre_dcm_retrieve_subops_total", Help: "C-MOVE/C-GET sub-operations, by op and result.",
		}, []string{"op", "result"}),
		eventFailures: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "libre_dcm_event_publish_failures_total", Help: "Events that failed to publish.",
		}),
		rejected: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "libre_dcm_associations_rejected_total", Help: "Associations refused because the calling AE is not in allowed_aes.",
		}),
		tlsRejected: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "libre_dcm_associations_tls_policy_rejected_total",
			Help: "Associations refused because the connection is below the calling AE's tls_policy_by_ae level.",
		}),
	}
	reg.MustRegister(m.tlsRejected)
	reg.MustRegister(m.connsTotal, m.connsActive, m.stores, m.storeBytes, m.storeSeconds,
		m.finds, m.findSeconds, m.retrieveSubOps, m.eventFailures, m.rejected)
	return m
}
