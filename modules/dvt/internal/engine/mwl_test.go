package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const mwlLeak = `{"masked":true,"associated":false,"ended":"","received":0,"cancelled":false,"final_status":null,"final_identifier":false,"items":[],"exchanges":[]`

// A masked call returns neither the worker's output nor its error text.
// Verifies: DVT-SRS-192
func TestMwlMaskedCallWithholdsWorkerText(t *testing.T) {
	q := MwlRequest{StationAET: "CT1", StartDate: "20261223", MaxItems: 10, Mask: true}
	for name, out := range map[string]string{
		"error text":    "#!echo 'ValueError: ZQX' >&2; exit 1",
		"unknown field": mwlLeak + `,"ZQX":1}`,
		"wrong type":    strings.Replace(mwlLeak, `"received":0`, `"received":"ZQX"`, 1) + "}",
		"not JSON":      "ZQX",
		"readable":      mwlLeak + "}",
	} {
		c, _ := jsonWorker(t, out)
		_, raw, err := c.MWL(context.Background(), testPeer, q)
		if raw != "" || (err == nil) != (name == "readable") || (err != nil && strings.Contains(err.Error(), "ZQX")) {
			t.Errorf("%s: raw %q err %v", name, raw, err)
		}
	}
}

// Verifies: DVT-SRS-192, DVT-SRS-200, DVT-SRS-207
func TestMwlArguments(t *testing.T) {
	argv := func(q MwlRequest) string {
		c, dir := jsonWorker(t, mwlLeak+"}")
		if _, _, err := c.MWL(context.Background(), testPeer, q); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(filepath.Join(dir, "argv"))
		return string(b)
	}
	got := argv(MwlRequest{PatientName: "-A^B", Modality: "CT", MaxItems: 7, Expect: []MwlExpect{{AccessionNumber: "A1"}, {SPSID: "S1"}}})
	for _, want := range []string{"mwl\n", "--patient-name=-A^B\n", "--modality=CT\n", "--max-items=7\n", "--expect=accession_number=A1\n", "--expect=sps_id=S1\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("argv lacks %q:\n%s", want, got)
		}
	}
	if !strings.Contains(argv(MwlRequest{Modality: "CT", MaxItems: 1, Profile: MwlProfileRAD5}), "--profile=ihe-rad-5\n") || strings.Contains(got, "--profile") {
		t.Error("--profile does not follow the request")
	}
	if strings.Contains(got, "--mask-values") || strings.Contains(got, "--station-aet") {
		t.Errorf("argv holds options nobody asked for:\n%s", got)
	}
	if !strings.Contains(argv(MwlRequest{StationAET: "CT1", MaxItems: 1, Mask: true}), "--mask-values\n") {
		t.Error("masked query without --mask-values")
	}
}
