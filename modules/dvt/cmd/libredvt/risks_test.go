package main

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/mulcahyio/libre-rws/modules/dvt"
)

// Verifies: DVT-SRS-281, DVT-SRS-283
func TestRisksCommand(t *testing.T) {
	defer func(v string) { version = v }(version)
	run := func(v string, args ...string) (int, string, string) {
		version = v
		var out, errs bytes.Buffer
		c := risksCmd(args, &out, &errs)
		return c, out.String(), errs.String()
	}
	if c, out, _ := run("dev"); c != 0 || out != dvt.KnownRisksText {
		t.Errorf("printing the document: exit %d", c)
	}
	d, err := dvt.ParseKnownRisks(dvt.KnownRisksText)
	if err != nil {
		t.Fatal(err)
	}
	if c, _, e := run(d.Version+"-rc.9", "-check"); c != 0 {
		t.Errorf("own version refused: %s", e)
	}
	if c, _, e := run("99.0.0", "-check"); c != 1 || !strings.Contains(e, "review it") {
		t.Errorf("a release with the document of another version: exit %d, %q", c, e)
	}
	if c, _, _ := run("dev", "-chek"); c != 2 {
		t.Errorf("unknown argument: exit %d", c)
	}
}

// The image holds the document, and its build stops on a wrong version.
//
// Verifies: DVT-SRS-281, DVT-SRS-283
func TestImageHoldsKnownRisks(t *testing.T) {
	b, err := os.ReadFile("../../../../deploy/docker/Dockerfile.dvt")
	if err != nil {
		t.Fatal(err)
	}
	_, runtime, ok := strings.Cut(string(b), "# ---- runtime")
	if !ok {
		t.Fatal("no runtime stage")
	}
	for _, want := range []string{
		"\nCOPY modules/dvt/KNOWN-RISKS.md /opt/libredvt/KNOWN-RISKS.md\n",
		"\nRUN [\"/usr/local/bin/libredvt\", \"risks\", \"-check\"]\n",
	} {
		if !strings.Contains(runtime, want) {
			t.Errorf("runtime stage lacks %q", want)
		}
	}
}
