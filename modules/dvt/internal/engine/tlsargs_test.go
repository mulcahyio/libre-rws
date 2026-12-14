package engine

import (
	"slices"
	"testing"
)

// --legacy-ciphers reaches the worker only for a target that allows legacy
// suites: on its own connections and its tls_reject probes, never on the
// key-exchange probes, whose offers are fixed (DVT-SRS-165).
// Verifies: DVT-SRS-175
func TestTLSLegacyCipherArgs(t *testing.T) {
	for _, allow := range []bool{false, true} {
		tl := &TLS{MinVersion: "1.2", CAFile: "/ca.pem", LegacyCiphers: allow}
		if got := slices.Contains(tl.args(), "--legacy-ciphers"); got != allow {
			t.Errorf("allow=%t: connection args %v", allow, tl.args())
		}
		if got := slices.Contains(tl.offerArgs(), "--legacy-ciphers"); got != allow {
			t.Errorf("allow=%t: probe args %v", allow, tl.offerArgs())
		}
		if slices.Contains(tl.trustArgs(), "--legacy-ciphers") {
			t.Errorf("allow=%t: key-exchange probe args %v", allow, tl.trustArgs())
		}
		w := Web{BaseURL: "https://h/dw", TLS: tl}
		if got := slices.Contains(w.args("qido"), "--legacy-ciphers"); got != allow {
			t.Errorf("allow=%t: web args %v", allow, w.args("qido"))
		}
	}
}
