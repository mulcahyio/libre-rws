package runtime

// Verification of the control API's TLS policy (issue #81, PQC plan L2).

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func adminTestCert(t *testing.T) (certFile, keyFile string, pool *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour),
		NotAfter: time.Now().Add(time.Hour), IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	kb, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	certFile, keyFile = filepath.Join(dir, "a.crt"), filepath.Join(dir, "a.key")
	if err := os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb}), 0o600); err != nil {
		t.Fatal(err)
	}
	c, _ := x509.ParseCertificate(der)
	pool = x509.NewCertPool()
	pool.AddCert(c)
	return certFile, keyFile, pool
}

func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}

// TestAdminTLSPolicy: the admin HTTPS endpoint applies its TLS policy level,
// and logs and counts each connection with its negotiated group (refused
// handshakes too).
// Verifies: DCM-SRS-105, DCM-SRS-108
func TestAdminTLSPolicy(t *testing.T) {
	certFile, keyFile, pool := adminTestCert(t)
	cfg := DefaultAdmin()
	cfg.Addr, cfg.TLSCertFile, cfg.TLSKeyFile, cfg.TLSPolicy = freeAddr(t), certFile, keyFile, "pq-preferred"
	cfg.LogFormat = "text"
	r := New("test", "1.0", cfg)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- r.Run(ctx) }()
	defer func() { cancel(); <-done }()

	get := func(groups []tls.CurveID) error {
		c := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
			TLSClientConfig: &tls.Config{RootCAs: pool, CurvePreferences: groups}, DisableKeepAlives: true}}
		var err error
		for i := 0; i < 50; i++ { // wait for the listener
			var resp *http.Response
			if resp, err = c.Get("https://" + cfg.Addr + "/healthz"); err == nil {
				_ = resp.Body.Close()
				return nil
			}
			if !strings.Contains(err.Error(), "connection refused") {
				return err
			}
			time.Sleep(50 * time.Millisecond)
		}
		return err
	}
	if err := get([]tls.CurveID{tls.X25519MLKEM768}); err != nil {
		t.Fatalf("hybrid client: %v", err)
	}
	if err := get([]tls.CurveID{tls.CurveP384}); err != nil {
		t.Fatalf("P-384 client: %v", err)
	}
	if err := get([]tls.CurveID{tls.CurveP256}); err == nil {
		t.Fatal("P-256-only client accepted at pq-preferred")
	}

	var lines []string
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		lines = lines[:0]
		es, _ := r.Logs.Select(LogRingSize, nil)
		for _, e := range es {
			lines = append(lines, string(e.Line))
		}
		if strings.Contains(strings.Join(lines, "\n"), "admin TLS handshake refused") {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	log := strings.Join(lines, "\n")
	for _, want := range []string{`"tls_policy":"pq-preferred"`, `"msg":"admin TLS connection"`,
		`"tls_group":"X25519MLKEM768","tls_class":"hybrid","tls_version":"TLSv1.3"`,
		`"tls_group":"secp384r1","tls_class":"classical"`, `"msg":"admin TLS handshake refused or failed"`} {
		if !strings.Contains(log, want) {
			t.Errorf("log missing %s", want)
		}
	}
	mfs, err := r.Registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]float64{}
	for _, mf := range mfs {
		if mf.GetName() != "libre_tls_connections_total" {
			continue
		}
		for _, m := range mf.GetMetric() {
			l := map[string]string{}
			for _, lp := range m.GetLabel() {
				l[lp.GetName()] = lp.GetValue()
			}
			got[l["endpoint"]+"/"+l["group"]+"/"+l["class"]] = m.GetCounter().GetValue()
		}
	}
	for k, v := range map[string]float64{"control/X25519MLKEM768/hybrid": 1, "control/secp384r1/classical": 1, "control/none/refused": 1} {
		if got[k] != v {
			t.Errorf("%s = %v, want %v (all: %v)", k, got[k], v, got)
		}
	}
}

// An unknown admin.tls_policy stops the module instead of serving with a
// weaker policy.
// Verifies: DCM-SRS-107
func TestAdminTLSPolicyInvalid(t *testing.T) {
	certFile, keyFile, _ := adminTestCert(t)
	cfg := DefaultAdmin()
	cfg.Addr, cfg.TLSCertFile, cfg.TLSKeyFile, cfg.TLSPolicy = freeAddr(t), certFile, keyFile, "quantum-safe"
	cfg.LogLevel = "error"
	err := New("test", "1.0", cfg).Run(context.Background())
	if err == nil || !strings.Contains(err.Error(), `admin.tls_policy: TLS policy "quantum-safe"`) {
		t.Fatalf("Run = %v", err)
	}
}
