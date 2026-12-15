package tlspolicy

import (
	"crypto/tls"
	"reflect"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
)

// Verifies: DCM-SRS-104
func TestParse(t *testing.T) {
	for in, want := range map[string]Level{"": PQPreferred, " cnsa ": CNSA, "compatible": Compatible,
		"pq-preferred": PQPreferred, "pq-required": PQRequired} {
		if got, err := Parse(in); err != nil || got != want {
			t.Errorf("Parse(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"PQ-REQUIRED", "pq_required", "strict", "none"} {
		if _, err := Parse(in); err == nil {
			t.Errorf("Parse(%q) accepted", in)
		}
	}
	if Default != PQPreferred {
		t.Errorf("default level %s, LS-Q-04 says pq-preferred", Default)
	}
}

// The exact groups per level, hybrids first (SDP §4.2 rule 4), and the
// minimum version: TLS 1.2 stays for DICOM PS3.15 B.12/B.13 below pq-required.
// Verifies: DCM-SRS-104
func TestGroupsAndVersions(t *testing.T) {
	want := map[Level][]tls.CurveID{
		Compatible:  {tls.X25519MLKEM768, tls.SecP384r1MLKEM1024, tls.CurveP384, tls.X25519, tls.CurveP256, tls.CurveP521},
		PQPreferred: {tls.X25519MLKEM768, tls.SecP384r1MLKEM1024, tls.CurveP384},
		PQRequired:  {tls.X25519MLKEM768, tls.SecP384r1MLKEM1024},
		CNSA:        {tls.SecP384r1MLKEM1024},
	}
	for l, g := range want {
		if got := l.Groups(); !reflect.DeepEqual(got, g) {
			t.Errorf("%s groups %v, want %v", l, got, g)
		}
		if !Hybrid(l.Groups()[0]) {
			t.Errorf("%s does not offer a hybrid first", l)
		}
	}
	for l, v := range map[Level]uint16{Compatible: tls.VersionTLS12, PQPreferred: tls.VersionTLS12,
		PQRequired: tls.VersionTLS13, CNSA: tls.VersionTLS13} {
		if l.MinVersion() != v {
			t.Errorf("%s min version %x, want %x", l, l.MinVersion(), v)
		}
	}
	if !CNSA.StricterOrEqual(PQRequired) || PQPreferred.StricterOrEqual(PQRequired) || !Compatible.StricterOrEqual(Compatible) {
		t.Error("StricterOrEqual order wrong")
	}
}

// Verifies: DCM-SRS-104, DCM-SRS-106
func TestCheck(t *testing.T) {
	cs := func(g tls.CurveID, v, c uint16) tls.ConnectionState {
		return tls.ConnectionState{CurveID: g, Version: v, CipherSuite: c}
	}
	const v12, v13 = tls.VersionTLS12, tls.VersionTLS13
	aes128, aes256 := tls.TLS_AES_128_GCM_SHA256, tls.TLS_AES_256_GCM_SHA384
	for _, c := range []struct {
		l    Level
		cs   tls.ConnectionState
		want string // "" = meets the level
	}{
		{CNSA, cs(tls.SecP384r1MLKEM1024, v13, aes256), ""},
		{CNSA, cs(tls.SecP384r1MLKEM1024, v13, aes128), "needs TLS_AES_256_GCM_SHA384, negotiated TLS_AES_128_GCM_SHA256"},
		{CNSA, cs(tls.X25519MLKEM768, v13, aes256), "does not accept key-exchange group X25519MLKEM768"},
		{PQRequired, cs(tls.X25519MLKEM768, v13, aes128), ""},
		{PQRequired, cs(tls.CurveP384, v13, aes128), "does not accept key-exchange group secp384r1"},
		{PQRequired, cs(tls.CurveP384, v12, tls.TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384), "needs TLS 1.3 or later, negotiated TLS 1.2"},
		{PQPreferred, cs(tls.CurveP384, v12, tls.TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384), ""},
		{PQPreferred, cs(tls.X25519, v13, aes128), "does not accept key-exchange group x25519"},
		{PQPreferred, cs(tls.CurveP256, v13, aes128), "does not accept key-exchange group secp256r1"},
		{PQPreferred, cs(tls.CurveP384, tls.VersionTLS11, 0), "needs TLS 1.2 or later"},
		{Compatible, cs(tls.CurveP256, v12, tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256), ""},
		{Compatible, cs(0, v12, tls.TLS_RSA_WITH_AES_128_GCM_SHA256), "does not accept key-exchange group none"},
	} {
		err := c.l.Check(c.cs)
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s %v: %v", c.l, c.cs.CurveID, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%s %v: err %v, want %q", c.l, c.cs.CurveID, err, c.want)
		}
	}
}

// ServerConfig keeps the base settings, sets the level's groups and
// version, and chains an existing VerifyConnection after the level check.
// Verifies: DCM-SRS-104
func TestServerConfig(t *testing.T) {
	called := false
	base := &tls.Config{ServerName: "x", MinVersion: tls.VersionTLS10, VerifyConnection: func(tls.ConnectionState) error { called = true; return nil }}
	c := PQRequired.ServerConfig(base)
	if c.ServerName != "x" || c.MinVersion != tls.VersionTLS13 || !reflect.DeepEqual(c.CurvePreferences, PQRequired.Groups()) {
		t.Fatalf("config %+v", c)
	}
	if base.MinVersion != tls.VersionTLS10 || base.CurvePreferences != nil {
		t.Error("base config modified")
	}
	if err := c.VerifyConnection(tls.ConnectionState{CurveID: tls.CurveP384, Version: tls.VersionTLS13}); err == nil || called {
		t.Errorf("classical connection passed pq-required (err %v, next called %v)", err, called)
	}
	if err := c.VerifyConnection(tls.ConnectionState{CurveID: tls.X25519MLKEM768, Version: tls.VersionTLS13}); err != nil || !called {
		t.Errorf("hybrid connection: err %v, next called %v", err, called)
	}
}

// Verifies: DCM-SRS-108
func TestNamesAndRecorder(t *testing.T) {
	for g, n := range map[tls.CurveID]string{tls.X25519MLKEM768: "X25519MLKEM768", tls.SecP256r1MLKEM768: "SecP256r1MLKEM768",
		tls.SecP384r1MLKEM1024: "SecP384r1MLKEM1024", tls.X25519: "x25519", tls.CurveP256: "secp256r1",
		tls.CurveP384: "secp384r1", tls.CurveP521: "secp521r1", 0: "none", 4242: "group-4242"} {
		if GroupName(g) != n {
			t.Errorf("GroupName(%d) = %s, want %s", g, GroupName(g), n)
		}
	}
	if Class(tls.SecP256r1MLKEM768) != "hybrid" || Class(tls.CurveP384) != "classical" || Class(0) != "classical" {
		t.Error("Class wrong")
	}
	if VersionName(tls.VersionTLS13) != "TLSv1.3" {
		t.Errorf("VersionName = %s", VersionName(tls.VersionTLS13))
	}
	reg := prometheus.NewRegistry()
	r := NewRecorder(reg)
	r.Observe("dicom", &tls.ConnectionState{CurveID: tls.CurveP384})
	r.Observe("dicom", &tls.ConnectionState{CurveID: tls.CurveP384})
	r.Observe("control", &tls.ConnectionState{CurveID: tls.X25519MLKEM768})
	r.Observe("dicom", nil)
	(*Recorder)(nil).Observe("dicom", nil) // nil recorder: no panic
	mfs, err := reg.Gather()
	if err != nil || len(mfs) != 1 {
		t.Fatalf("gather: %v %d", err, len(mfs))
	}
	got := map[string]float64{}
	for _, m := range mfs[0].GetMetric() {
		got[labels(m)] = m.GetCounter().GetValue()
	}
	want := map[string]float64{"dicom/secp384r1/classical": 2, "control/X25519MLKEM768/hybrid": 1, "dicom/none/refused": 1}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("counts %v, want %v", got, want)
	}
}

func labels(m *dto.Metric) string {
	l := map[string]string{}
	for _, lp := range m.GetLabel() {
		l[lp.GetName()] = lp.GetValue()
	}
	return l["endpoint"] + "/" + l["group"] + "/" + l["class"]
}
