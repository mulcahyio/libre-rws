package gateway

// Verification of the DICOM listener's TLS policy (issue #81, PQC plan L2):
// DCM-SRS-104 (levels), -106 (per calling AE), -107 (fail closed on bad
// configuration) and -108 (negotiated group recorded).

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/godicom-dev/godicom/uid"
	"github.com/godicom-dev/gonetdicom/ae"
	"github.com/godicom-dev/gonetdicom/status"
)

// tlsOffer is what a test client offers.
type tlsOffer struct {
	name   string
	groups []tls.CurveID
	maxVer uint16
}

var (
	offerHybrid    = tlsOffer{"X25519MLKEM768", []tls.CurveID{tls.X25519MLKEM768}, 0}
	offerCNSAGroup = tlsOffer{"SecP384r1MLKEM1024", []tls.CurveID{tls.SecP384r1MLKEM1024}, 0}
	offerP384      = tlsOffer{"secp384r1 TLS1.3", []tls.CurveID{tls.CurveP384}, 0}
	offerP384v12   = tlsOffer{"secp384r1 TLS1.2", []tls.CurveID{tls.CurveP384}, tls.VersionTLS12}
	offerX25519    = tlsOffer{"x25519", []tls.CurveID{tls.X25519}, 0}
	offerP256      = tlsOffer{"secp256r1", []tls.CurveID{tls.CurveP256}, 0}
)

func dialTLS(ctx context.Context, addr, callingAE string, pool *x509.CertPool, o tlsOffer) (*ae.Association, error) {
	dctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	a, err := ae.Dial(dctx, ae.Config{AETitle: callingAE, PresentationContexts: storeContexts(),
		TLS: &tls.Config{RootCAs: pool, ServerName: "127.0.0.1", CurvePreferences: o.groups, MaxVersion: o.maxVer}},
		addr, "RWS_TEST")
	if err != nil {
		return nil, err
	}
	if err := a.CEcho(dctx); err != nil {
		_ = a.Abort()
		return nil, err
	}
	return a, nil
}

// TestDICOMTLSPolicyLevels: each level accepts exactly its groups and TLS
// versions; every connection is logged and counted with its group and
// class, refused handshakes too. Go clients cannot restrict TLS 1.3
// ciphers, so cnsa refuses them all (its positive case is the OpenSSL run
// in the evidence, and tlspolicy.TestCheck).
// Verifies: DCM-SRS-104, DCM-SRS-108
func TestDICOMTLSPolicyLevels(t *testing.T) {
	certFile, keyFile, pool := writeTestCert(t)
	all := []tlsOffer{offerHybrid, offerCNSAGroup, offerP384, offerP384v12, offerX25519, offerP256}
	for _, c := range []struct {
		level  string
		accept map[string]bool
	}{
		{"compatible", map[string]bool{offerHybrid.name: true, offerCNSAGroup.name: true, offerP384.name: true,
			offerP384v12.name: true, offerX25519.name: true, offerP256.name: true}},
		{"pq-preferred", map[string]bool{offerHybrid.name: true, offerCNSAGroup.name: true, offerP384.name: true, offerP384v12.name: true}},
		{"", map[string]bool{offerHybrid.name: true, offerCNSAGroup.name: true, offerP384.name: true, offerP384v12.name: true}},
		{"pq-required", map[string]bool{offerHybrid.name: true, offerCNSAGroup.name: true}},
		{"cnsa", map[string]bool{}},
	} {
		t.Run("level="+c.level, func(t *testing.T) {
			buf := &syncBuf{}
			logSink = buf
			t.Cleanup(func() { logSink = nil })
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			n := startNode(t, ctx, nil, func(cfg *Config) {
				cfg.TLSCertFile, cfg.TLSKeyFile, cfg.TLSPolicy = certFile, keyFile, c.level
			})
			accepted, refused := 0, 0
			for _, o := range all {
				a, err := dialTLS(ctx, n.addr, "MODALITY", pool, o)
				if (err == nil) != c.accept[o.name] {
					t.Errorf("offer %s: accepted=%v (err %v), want %v", o.name, err == nil, err, c.accept[o.name])
				}
				if err == nil {
					accepted++
					_ = a.Release(ctx)
				} else {
					refused++
				}
			}
			want := c.level
			if want == "" {
				want = "pq-preferred"
			}
			log := waitLog(t, buf, fmt.Sprintf("tls_policy=%s", want))
			if c.accept[offerP384.name] && !strings.Contains(log, "msg=\"DICOM TLS connection\"") {
				t.Error("no DICOM TLS connection log line")
			}
			for _, w := range wantLogFor(c.accept) {
				if !strings.Contains(log, w) {
					t.Errorf("log missing %q", w)
				}
			}
			if c.level == "cnsa" && !strings.Contains(log, "needs TLS_AES_256_GCM_SHA384, negotiated TLS_AES_128_GCM_SHA256") {
				t.Error("cnsa: cipher refusal not logged")
			}
			// Counted: every accepted connection by group/class, every refused one as refused.
			mfs := gatherMetrics(t, n.reg)
			sum := func(class string) float64 {
				var s float64
				for _, m := range mfs["libre_tls_connections_total"].GetMetric() {
					lab := map[string]string{}
					for _, lp := range m.GetLabel() {
						lab[lp.GetName()] = lp.GetValue()
					}
					if lab["endpoint"] == "dicom" && lab["class"] == class {
						s += m.GetCounter().GetValue()
					}
				}
				return s
			}
			if got := sum("hybrid") + sum("classical"); int(got) != accepted {
				t.Errorf("counted %v accepted connections, want %d", got, accepted)
			}
			if got := sum("refused"); int(got) != refused {
				t.Errorf("counted %v refused handshakes, want %d", got, refused)
			}
		})
	}
}

// wantLogFor lists the log fragments that accepted offers must produce.
func wantLogFor(accept map[string]bool) []string {
	var w []string
	if accept[offerHybrid.name] {
		w = append(w, "tls_group=X25519MLKEM768 tls_class=hybrid tls_version=TLSv1.3")
	}
	if accept[offerP384v12.name] {
		w = append(w, "tls_group=secp384r1 tls_class=classical tls_version=TLSv1.2")
	}
	if accept[offerP256.name] {
		w = append(w, "tls_group=secp256r1 tls_class=classical")
	}
	if len(accept) < 6 {
		w = append(w, "DICOM TLS handshake refused or failed")
	}
	return w
}

func waitLog(t *testing.T, buf *syncBuf, want string) string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		s := buf.String()
		if strings.Contains(s, want) || time.Now().After(deadline) {
			return s
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestDICOMTLSPolicyPerAE: a calling AE with a stricter level is refused
// when its connection is below that level, with an audit record naming the
// group; the same AE on a hybrid connection, and other AEs at the node
// level, associate, and their audit records carry the group.
// Verifies: DCM-SRS-106, DCM-SRS-108
func TestDICOMTLSPolicyPerAE(t *testing.T) {
	buf := &syncBuf{}
	logSink = buf
	t.Cleanup(func() { logSink = nil })
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	certFile, keyFile, pool := writeTestCert(t)
	n := startNode(t, ctx, nil, func(cfg *Config) {
		cfg.TLSCertFile, cfg.TLSKeyFile = certFile, keyFile
		cfg.TLSPolicyByAE = map[string]string{"STRICT": "pq-required", "CNSA1": "cnsa"}
	})

	if a, err := dialTLS(ctx, n.addr, "STRICT", pool, offerP384); err == nil {
		_ = a.Release(ctx)
		t.Fatal("STRICT (pq-required) associated over classical secp384r1")
	}
	if a, err := dialTLS(ctx, n.addr, "CNSA1", pool, offerCNSAGroup); err == nil {
		_ = a.Release(ctx)
		t.Fatal("CNSA1 (cnsa) associated with TLS_AES_128_GCM_SHA256")
	}
	store := func(callingAE string, o tlsOffer, n0 int) {
		t.Helper()
		a, err := dialTLS(ctx, n.addr, callingAE, pool, o)
		if err != nil {
			t.Fatalf("%s over %s: %v", callingAE, o.name, err)
		}
		study, series := "1.3.6.1.4.1.67686.9.1.81", fmt.Sprintf("1.3.6.1.4.1.67686.9.1.81.%d", n0)
		res, err := a.CStore(ctx, ae.StoreRequest{AffectedSOPClassUID: string(uid.CTImageStorage),
			AffectedSOPInstanceUID: series + ".1", Data: ctImage(study, series, series+".1", 1)})
		if err != nil || res.Status != status.Success {
			t.Fatalf("%s C-STORE: %v %+v", callingAE, err, res)
		}
		_ = a.Release(ctx)
	}
	store("STRICT", offerHybrid, 1)
	store("MODALITY", offerP384, 2)

	log := waitLog(t, buf, "calling_ae=MODALITY called_ae=RWS_TEST")
	for _, want := range []string{
		"event=SecurityAlert.association-rejected outcome=minor-failure calling_ae=STRICT",
		"reason=tls-policy detail=\"TLS policy pq-required does not accept key-exchange group secp384r1\" tls_group=secp384r1 tls_class=classical",
		"calling_ae=CNSA1", "detail=\"TLS policy cnsa needs TLS_AES_256_GCM_SHA384, negotiated TLS_AES_128_GCM_SHA256\"",
		"event=DICOMInstancesTransferred.received outcome=success calling_ae=STRICT",
		"event=DICOMInstancesTransferred.received outcome=success calling_ae=MODALITY",
	} {
		if !strings.Contains(log, want) {
			t.Errorf("log missing %q", want)
		}
	}
	for _, l := range strings.Split(log, "\n") {
		if !strings.Contains(l, "event=DICOMInstancesTransferred.received") {
			continue
		}
		switch {
		case strings.Contains(l, "calling_ae=STRICT") && !strings.Contains(l, "tls_group=X25519MLKEM768 tls_class=hybrid"):
			t.Errorf("STRICT store audit lacks its hybrid group: %s", l)
		case strings.Contains(l, "calling_ae=MODALITY") && !strings.Contains(l, "tls_group=secp384r1 tls_class=classical"):
			t.Errorf("MODALITY store audit lacks its classical group: %s", l)
		}
	}
	if v := metricValue(t, gatherMetrics(t, n.reg), "libre_dcm_associations_tls_policy_rejected_total", nil); v != 2 {
		t.Errorf("tls-policy rejections counted %v, want 2", v)
	}
	if lvl, byAE := n.gw.TLSPolicy(); lvl != "pq-preferred" || strings.Join(byAE, ",") != "CNSA1=cnsa,STRICT=pq-required" {
		t.Errorf("TLSPolicy() = %q %v", lvl, byAE)
	}
}

// TestDICOMTLSPolicyConfigErrors: a configuration the policy cannot honour
// stops the listener instead of weakening it.
// Verifies: DCM-SRS-107
func TestDICOMTLSPolicyConfigErrors(t *testing.T) {
	certFile, keyFile, _ := writeTestCert(t)
	for _, c := range []struct {
		name string
		mod  func(*Config)
		want string
	}{
		{"unknown level", func(cfg *Config) { cfg.TLSPolicy = "pq-prefered" }, `dicom.tls_policy: TLS policy "pq-prefered"`},
		{"unknown per-AE level", func(cfg *Config) { cfg.TLSPolicyByAE = map[string]string{"CT1": "strict"} }, `dicom.tls_policy_by_ae[CT1]: TLS policy "strict"`},
		{"empty per-AE level", func(cfg *Config) { cfg.TLSPolicyByAE = map[string]string{"CT1": " "} }, "dicom.tls_policy_by_ae[CT1]: empty level"},
		{"looser per-AE level", func(cfg *Config) {
			cfg.TLSPolicy = "pq-required"
			cfg.TLSPolicyByAE = map[string]string{"OLDMOD": "compatible"}
		}, "dicom.tls_policy_by_ae[OLDMOD]: compatible is less strict than tls_policy pq-required"},
		{"bad AE title", func(cfg *Config) { cfg.TLSPolicyByAE = map[string]string{"AE_TITLE_LONGER_THAN_16": "cnsa"} }, "must be 1-16 characters"},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			n := startNode(t, ctx, nil, func(cfg *Config) { cfg.TLSCertFile, cfg.TLSKeyFile = certFile, keyFile; c.mod(cfg) })
			select {
			case err := <-n.done:
				if err == nil || !strings.Contains(err.Error(), c.want) {
					t.Fatalf("Serve = %v, want error containing %q", err, c.want)
				}
			case <-ctx.Done():
				t.Fatal("listener started with an invalid TLS policy")
			}
		})
	}
	t.Run("per-AE level without TLS", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		n := startNode(t, ctx, nil, func(cfg *Config) { cfg.TLSPolicyByAE = map[string]string{"CT1": "pq-required"} })
		select {
		case err := <-n.done:
			if err == nil || !strings.Contains(err.Error(), "dicom.tls_policy_by_ae needs DICOM TLS") {
				t.Fatalf("Serve = %v", err)
			}
		case <-ctx.Done():
			t.Fatal("plain listener started with per-AE TLS levels it cannot enforce")
		}
	})
}
