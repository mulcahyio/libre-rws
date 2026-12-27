package engine

import (
	"strings"
	"testing"
)

// Verifies: DVT-SRS-158
func TestImplementationIdentification(t *testing.T) {
	cases := map[string][2]string{
		"0.1.0":         {"1.3.6.1.4.1.67686.1.3.1.0.1", "LIBREDVT_0_1"},
		"v0.2.0-beta.1": {"1.3.6.1.4.1.67686.1.3.1.0.2", "LIBREDVT_0_2"},
		"1.12.3":        {"1.3.6.1.4.1.67686.1.3.1.1.12", "LIBREDVT_1_12"},
		"0.4.0-rc.1":    {"1.3.6.1.4.1.67686.1.3.1.0.4", "LIBREDVT_0_4"},
		"999.999":       {"1.3.6.1.4.1.67686.1.3.1.999.999", "LIBREDVT_999_999"},
		"1.0":           {"1.3.6.1.4.1.67686.1.3.1.1.0", "LIBREDVT_1_0"},
		// Development builds (decision 2 of 2026-12-01): never a released name.
		"dev":    {"1.3.6.1.4.1.67686.1.3.1.0.0", "LIBREDVT_DEV"},
		"ci":     {"1.3.6.1.4.1.67686.1.3.1.0.0", "LIBREDVT_DEV"},
		"test":   {"1.3.6.1.4.1.67686.1.3.1.0.0", "LIBREDVT_DEV"},
		"":       {"1.3.6.1.4.1.67686.1.3.1.0.0", "LIBREDVT_DEV"},
		"1000.0": {"1.3.6.1.4.1.67686.1.3.1.0.0", "LIBREDVT_DEV"},
		"01.1":   {"1.3.6.1.4.1.67686.1.3.1.0.0", "LIBREDVT_DEV"},
		"0.1 x":  {"1.3.6.1.4.1.67686.1.3.1.0.0", "LIBREDVT_DEV"},
		"0.0.3":  {"1.3.6.1.4.1.67686.1.3.1.0.0", "LIBREDVT_DEV"},
		// A version number does not make a release: what follows it counts too.
		"0.4.0-dev":         {"1.3.6.1.4.1.67686.1.3.1.0.0", "LIBREDVT_DEV"},
		"0.4.0-dev-3cb112d": {"1.3.6.1.4.1.67686.1.3.1.0.0", "LIBREDVT_DEV"},
		"1.12.3-4-gabc":     {"1.3.6.1.4.1.67686.1.3.1.0.0", "LIBREDVT_DEV"},
		"0.4.0-rc.1-2-gabc": {"1.3.6.1.4.1.67686.1.3.1.0.0", "LIBREDVT_DEV"},
		"0.4.0+local":       {"1.3.6.1.4.1.67686.1.3.1.0.0", "LIBREDVT_DEV"},
		"0.4.0-dirty":       {"1.3.6.1.4.1.67686.1.3.1.0.0", "LIBREDVT_DEV"},
		"0.4-dev":           {"1.3.6.1.4.1.67686.1.3.1.0.0", "LIBREDVT_DEV"},
		"0.4.0-rc":          {"1.3.6.1.4.1.67686.1.3.1.0.0", "LIBREDVT_DEV"},
		"0.4.0\n":           {"1.3.6.1.4.1.67686.1.3.1.0.0", "LIBREDVT_DEV"},
		"v0.0.0-rc.1":       {"1.3.6.1.4.1.67686.1.3.1.0.0", "LIBREDVT_DEV"},
	}
	for v, want := range cases {
		uid, name := Implementation(v)
		if uid != want[0] || name != want[1] {
			t.Errorf("Implementation(%q) = %q, %q; want %q, %q", v, uid, name, want[0], want[1])
		}
		if len(uid) > 64 || len(name) > 16 {
			t.Errorf("%q: UID %d chars, name %d chars", v, len(uid), len(name))
		}
		if strings.HasSuffix(name, "_0_0") {
			t.Errorf("%q: version name %q uses the never-released 0.0", v, name)
		}
	}
	// Every network command passes the identification to the worker, for a
	// release and for a development build.
	p := Peer{Host: "h", Port: 104, CalledAET: "A", CallingAET: "B"}
	for version, want := range map[string]string{
		"0.1.0": " --impl-uid 1.3.6.1.4.1.67686.1.3.1.0.1 --impl-version LIBREDVT_0_1",
		"dev":   " --impl-uid 1.3.6.1.4.1.67686.1.3.1.0.0 --impl-version LIBREDVT_DEV",
	} {
		c := Config{Version: version}
		for _, cmd := range []string{"echo", "reject", "store", "find", "move"} {
			args := strings.Join(c.peerArgs(p, cmd), " ")
			if !strings.HasPrefix(args, cmd+" ") || strings.Count(args, want) != 1 {
				t.Errorf("%s (%s): worker arguments lack LibreDVT's identification: %s", cmd, version, args)
			}
		}
	}
}
