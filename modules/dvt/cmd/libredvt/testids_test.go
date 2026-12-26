package main

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mulcahyio/libre-rws/modules/dvt/internal/runner"
)

// Verifies: DVT-SRS-226, DVT-SRS-228
func TestTestIDConfiguration(t *testing.T) {
	load := func(yaml string) (Config, error) {
		p := filepath.Join(t.TempDir(), "c.yaml")
		if err := os.WriteFile(p, []byte(yaml), 0o600); err != nil {
			t.Fatal(err)
		}
		return loadConfig(flag.NewFlagSet("x", flag.ContinueOnError), []string{"-config", p})
	}
	if c, err := load(""); err != nil || c.TestIDs != runner.DefaultTestIDs() {
		t.Errorf("defaults: %+v %v", c.TestIDs, err)
	}
	const file = "test_ids: {prefix: QA-, first: 0500, last: 0999, uid_arc: 1.2.826.0.1.3680043.10.99999}\n"
	want := runner.TestIDs{Prefix: "QA-", First: 500, Last: 999, UIDArc: "1.2.826.0.1.3680043.10.99999"} // 0500 is not octal
	c, err := load(file)
	if err != nil || c.TestIDs != want {
		t.Errorf("file: %+v %v", c.TestIDs, err)
	}
	if rn := c.runner("w", ""); rn.TestIDs != want || rn.DataDir != c.DataDir || rn.DataDir == "" {
		t.Errorf("runner: %+v", rn)
	}
	for name, src := range map[string]string{"prefix": "test_ids: {prefix: '12'}", "number": "test_ids: {first: 0x10}", "range": "test_ids: {first: 9, last: 8}", "arc": "test_ids: {uid_arc: 1.2.TEST}"} {
		if _, err := load(src); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	t.Setenv("LIBRE_DVT_TEST_ID_PREFIX", "ENV")
	t.Setenv("LIBRE_DVT_TEST_ID_FIRST", "0100")
	t.Setenv("LIBRE_DVT_TEST_ID_LAST", "0200")
	t.Setenv("LIBRE_DVT_TEST_UID_ARC", "1.2.3")
	if c, err := load(file); err != nil || c.TestIDs != (runner.TestIDs{Prefix: "ENV", First: 100, Last: 200, UIDArc: "1.2.3"}) {
		t.Errorf("environment: %+v %v", c.TestIDs, err)
	}
	// Every command refuses to start.
	t.Setenv("LIBRE_DVT_TEST_ID_PREFIX", strings.Repeat("T", 14))
	for name, cmd := range map[string]func([]string) int{"serve": serve, "run": runCmd, "validate": validateCmd} {
		if code := cmd([]string{"x"}); code != 2 {
			t.Errorf("%s: exit %d, want 2", name, code)
		}
	}
}
