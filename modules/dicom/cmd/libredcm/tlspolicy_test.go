package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mulcahyio/libre-rws/platform/config"
)

// admin.tls_policy defaults to dicom.tls_policy; a value of its own (file
// or environment) wins.
// Verifies: DCM-SRS-105
func TestAdminTLSPolicyDefault(t *testing.T) {
	prev := config.Prefix
	config.Prefix = "LIBRE_DCM_" // as main sets it
	t.Cleanup(func() { config.Prefix = prev })
	dir := t.TempDir()
	write := func(body string) string {
		p := filepath.Join(dir, "c.yaml")
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	for _, c := range []struct {
		name, yaml, env, want string
	}{
		{"defaults", "dicom: {}\n", "", "pq-preferred"},
		{"follows dicom", "dicom:\n  tls_policy: pq-required\n", "", "pq-required"},
		{"own value", "admin:\n  tls_policy: compatible\ndicom:\n  tls_policy: cnsa\n", "", "compatible"},
		{"environment", "dicom:\n  tls_policy: cnsa\n", "pq-required", "pq-required"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("LIBRE_DCM_ADMIN_TLS_POLICY", c.env)
			cfg, err := loadConfig(write(c.yaml))
			if err != nil {
				t.Fatal(err)
			}
			adminTLSPolicyDefault(&cfg)
			if cfg.Admin.TLSPolicy != c.want {
				t.Errorf("admin.tls_policy = %q, want %q", cfg.Admin.TLSPolicy, c.want)
			}
		})
	}
}
