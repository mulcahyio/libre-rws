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

	"github.com/mulcahyio/libre-rws/platform/tlspolicy"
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
	// offerMixed offers x25519 and P-384. Under GODEBUG=tlsdemote256ecc=0
	// the Go client sends its key share for x25519, as DCMTK on OpenSSL 3.0
	// sends one for a group the node level refuses while also offering P-384.
	offerMixed = tlsOffer{"x25519+secp384r1", []tls.CurveID{tls.X25519, tls.CurveP384}, 0}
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
			// The client sees a refusal before the server has logged and counted
			// it (issue #99): wait for the last count, then for any surplus one.
			sum := func(class string) float64 {
				var s float64
				for _, m := range gatherMetrics(t, n.reg)["libre_tls_connections_total"].GetMetric() {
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
			for end := time.Now().Add(5 * time.Second); int(sum("refused")) < refused && time.Now().Before(end); {
				time.Sleep(20 * time.Millisecond)
			}
			time.Sleep(100 * time.Millisecond)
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

// TestDICOMTLSPolicyLooserAE: a calling AE may have a looser level than the
// node (an old modality offering only x25519). The handshake then accepts
// that level, and every other calling AE is held to the node level when its
// association request arrives: refused, audited and counted.
// Verifies: DCM-SRS-106, DCM-SRS-108
func TestDICOMTLSPolicyLooserAE(t *testing.T) {
	// Go's server takes a group the client sent a key share for before its
	// fixed order; this makes the test client send x25519's share first.
	t.Setenv("GODEBUG", "tlsdemote256ecc=0")
	buf := &syncBuf{}
	logSink = buf
	t.Cleanup(func() { logSink = nil })
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	certFile, keyFile, pool := writeTestCert(t)
	n := startNode(t, ctx, nil, func(cfg *Config) {
		cfg.TLSCertFile, cfg.TLSKeyFile = certFile, keyFile
		cfg.TLSPolicyByAE = map[string]string{"OLDMOD": "compatible", "STRICT": "pq-required"}
	})
	for _, c := range []struct {
		ae     string
		o      tlsOffer
		accept bool
	}{
		{"OLDMOD", offerX25519, true},
		{"OLDMOD", offerP256, true},
		{"MODALITY", offerX25519, false},
		{"MODALITY", offerP256, false},
		{"MODALITY", offerP384, true},
		{"MODALITY", offerMixed, true}, // not lowered to x25519 by OLDMOD's exception
		{"STRICT", offerP384, false},
		{"STRICT", offerHybrid, true},
	} {
		a, err := dialTLS(ctx, n.addr, c.ae, pool, c.o)
		if (err == nil) != c.accept {
			t.Errorf("%s over %s: accepted=%v (err %v), want %v", c.ae, c.o.name, err == nil, err, c.accept)
		}
		if err == nil {
			_ = a.Release(ctx)
		}
	}
	log := waitLog(t, buf, "calling_ae=STRICT")
	for _, want := range []string{
		"tls_policy=pq-preferred tls_policy_by_ae=\"[OLDMOD=compatible STRICT=pq-required]\" tls_handshake_policy=compatible",
		"calling_ae=MODALITY remote=",
		"reason=tls-policy detail=\"TLS policy pq-preferred does not accept key-exchange group x25519\" tls_group=x25519 tls_class=classical",
		"reason=tls-policy detail=\"TLS policy pq-preferred does not accept key-exchange group secp256r1\" tls_group=secp256r1 tls_class=classical",
		"reason=tls-policy detail=\"TLS policy pq-required does not accept key-exchange group secp384r1\"",
	} {
		if !strings.Contains(log, want) {
			t.Errorf("log missing %q", want)
		}
	}
	// Handshakes by group: OLDMOD and the refused MODALITY on x25519; the
	// mixed offer on secp384r1, like the P-384 offers.
	x, p := 0, 0
	for _, l := range strings.Split(log, "\n") {
		if strings.Contains(l, `msg="DICOM TLS connection"`) {
			if strings.Contains(l, "tls_group=x25519 ") {
				x++
			}
			if strings.Contains(l, "tls_group=secp384r1 ") {
				p++
			}
		}
	}
	if x != 2 || p != 3 {
		t.Errorf("TLS connections on x25519 %d, on secp384r1 %d; want 2 and 3", x, p)
	}
	if v := metricValue(t, gatherMetrics(t, n.reg), "libre_dcm_associations_tls_policy_rejected_total", nil); v != 3 {
		t.Errorf("tls-policy rejections counted %v, want 3", v)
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
		{"looser per-AE level with a bad node level", func(cfg *Config) {
			cfg.TLSPolicy = "pq-requred"
			cfg.TLSPolicyByAE = map[string]string{"OLDMOD": "compatible"}
		}, `dicom.tls_policy: TLS policy "pq-requred"`},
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

// TestDICOMTLSPolicyLooserAECNSA: a cnsa node with one compatible
// exception. The excepted AE connects with a Go client (which cannot limit
// TLS 1.3 to AES-256) even though its offer contains the cnsa group; any
// other AE with the same offer is refused at association time, audited.
// Verifies: DCM-SRS-106
func TestDICOMTLSPolicyLooserAECNSA(t *testing.T) {
	buf := &syncBuf{}
	logSink = buf
	t.Cleanup(func() { logSink = nil })
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	certFile, keyFile, pool := writeTestCert(t)
	n := startNode(t, ctx, nil, func(cfg *Config) {
		cfg.TLSCertFile, cfg.TLSKeyFile = certFile, keyFile
		cfg.TLSPolicy = "cnsa"
		cfg.TLSPolicyByAE = map[string]string{"OLDMOD": "compatible"}
	})
	if a, err := dialTLS(ctx, n.addr, "OLDMOD", pool, offerCNSAGroup); err != nil {
		t.Errorf("OLDMOD over SecP384r1MLKEM1024: %v, want accepted", err)
	} else {
		_ = a.Release(ctx)
	}
	if a, err := dialTLS(ctx, n.addr, "MODALITY", pool, offerCNSAGroup); err == nil {
		_ = a.Release(ctx)
		t.Errorf("MODALITY over SecP384r1MLKEM1024 with AES-128: accepted, want refused")
	}
	if log := waitLog(t, buf, "calling_ae=MODALITY"); !strings.Contains(log, `detail="TLS policy cnsa needs TLS_AES_256_GCM_SHA384`) {
		t.Errorf("audit record lacks the cnsa cipher refusal:\n%s", log)
	}
}

// TestCanMeet: a ClientHello meets a level only with one of its groups and,
// for pq-required and cnsa, TLS 1.3 (a TLS 1.2-only requestor listing a
// hybrid group must fall through to a looser level, not be refused).
// Verifies: DCM-SRS-106
func TestCanMeet(t *testing.T) {
	v13 := []uint16{tls.VersionTLS13, tls.VersionTLS12}
	v12 := []uint16{tls.VersionTLS12}
	for _, c := range []struct {
		groups   []tls.CurveID
		versions []uint16
		level    string
		want     bool
	}{
		{[]tls.CurveID{tls.X25519MLKEM768}, v13, "pq-required", true},
		{[]tls.CurveID{tls.X25519MLKEM768}, v12, "pq-required", false},
		{[]tls.CurveID{tls.X25519, tls.CurveP384}, v12, "pq-preferred", true},
		{[]tls.CurveID{tls.X25519, tls.CurveP256}, v13, "pq-preferred", false},
		{[]tls.CurveID{tls.X25519}, v12, "compatible", true},
	} {
		l, _ := tlspolicy.Parse(c.level)
		if got := canMeet(&tls.ClientHelloInfo{SupportedCurves: c.groups, SupportedVersions: c.versions}, l); got != c.want {
			t.Errorf("canMeet(%v, %x, %s) = %v, want %v", c.groups, c.versions, c.level, got, c.want)
		}
	}
}
