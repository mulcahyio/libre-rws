package plan

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const good = `
name: LibreDCM conformance
target: lab
steps:
  - id: v
    type: validate
    files: [fixtures/*.dcm]
  - id: echo
    type: echo
    verifies: [DCM-SRS-001]
  - id: reject
    type: reject
    called_aet: WRONG
  - id: store
    type: store
    files: [fixtures/*.dcm]
  - id: find
    type: find
    from_store: true
  - id: move
    type: move
    from_store: true
    compare_pixels: true
    verifies: [DCM-SRS-010]
`

// Verifies: DVT-SRS-040
func TestParseGoodPlan(t *testing.T) {
	p, err := Parse([]byte(good), "/plans")
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "LibreDCM conformance" || len(p.Steps) != 6 || p.Steps[5].Verifies[0] != "DCM-SRS-010" || !p.Steps[5].ComparePixels {
		t.Fatalf("%+v", p)
	}
	if len(p.SHA256) != 64 || p.Timeout.Seconds() != 30 {
		t.Fatalf("sha %q timeout %s", p.SHA256, p.Timeout)
	}
}

// Verifies: DVT-SRS-040
func TestParseRejectsMistakesBeforeRunning(t *testing.T) {
	cases := map[string]string{
		"typo in key":              strings.Replace(good, "verifies: [DCM-SRS-001]", "verfies: [DCM-SRS-001]", 1),
		"unknown step type":        strings.Replace(good, "type: echo", "type: ehco", 1),
		"bad requirement ID":       strings.Replace(good, "DCM-SRS-001", "DCM-001", 1),
		"duplicate id":             strings.Replace(good, "id: echo", "id: v", 1),
		"no name":                  strings.Replace(good, "name: LibreDCM conformance", "", 1),
		"no target":                strings.Replace(good, "target: lab", "", 1),
		"field for wrong type":     strings.Replace(good, "    type: echo\n", "    type: echo\n    compare_pixels: true\n", 1),
		"from_store first":         "name: x\ntarget: t\nsteps:\n  - id: f\n    type: find\n    from_store: true\n",
		"move without expectation": "name: x\ntarget: t\nsteps:\n  - id: m\n    type: move\n    studies: [1.2.3]\n",
		"bad UID":                  "name: x\ntarget: t\nsteps:\n  - id: f\n    type: find\n    studies: [abc]\n",
		"bad AE":                   strings.Replace(good, "called_aet: WRONG", "called_aet: WAY-TOO-LONG-AE-TITLE", 1),
		"no steps":                 "name: x\nsteps: []\n",
		"two documents":            good + "\n---\nname: y\n",
		"empty":                    "",
	}
	for name, src := range cases {
		if _, err := Parse([]byte(src), "/plans"); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// Verifies: DVT-SRS-040
func TestResolveFilesEveryPatternMustMatch(t *testing.T) {
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "fx"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "fx", "a.dcm"), []byte("x"), 0o644)
	p := &Plan{Dir: dir}
	got, err := p.ResolveFiles([]string{"fx/*.dcm", "fx/a.dcm"})
	if err != nil || len(got) != 1 {
		t.Fatalf("%v %v", got, err)
	}
	if _, err := p.ResolveFiles([]string{"fx/*.dcm", "missing/*.dcm"}); err == nil {
		t.Fatal("a pattern that matches nothing must be an error")
	}
}

func TestValidAET(t *testing.T) {
	for _, ok := range []string{"A", "LIBREDCM", "1234567890123456", "MY AE"} {
		if !ValidAET(ok) {
			t.Errorf("%q rejected", ok)
		}
	}
	for _, bad := range []string{"", "   ", "12345678901234567", "A\\B", "A\nB"} {
		if ValidAET(bad) {
			t.Errorf("%q accepted", bad)
		}
	}
}

func mwlPlan(fields string) error {
	_, err := Parse([]byte("name: q\ntarget: t\nsteps:\n  - {id: q, type: mwl, "+fields+"}\n"), "/plans")
	return err
}

// Verifies: DVT-SRS-195, DVT-SRS-200, DVT-SRS-204
func TestMWLPlanFields(t *testing.T) {
	for _, ok := range []string{
		"station_aet: CT1, start_date: today, min_items: 1",
		"start_date: 20261223-20270102, start_time: 220000-060000, expect_none: true",
		"start_date: 20261223, start_time: 080000-170000, modality: CT, max_items: 1000, min_items: 1000",
		`patient_id: "0012", patient_name: "LIBREDVT^*", performing_physician: "D?C*", expect_items: [{accession_number: A1}, {sps_id: S1}]`,
		"modality: MR, profile: ihe-rad-5, min_items: 1",
	} {
		if err := mwlPlan(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for name, bad := range map[string]string{
		"no matching key":            "min_items: 1",
		"no expectation":             "modality: CT",
		"expect_none false only":     "modality: CT, expect_none: false",
		"none and minimum":           "modality: CT, expect_none: true, min_items: 1",
		"none and items":             "modality: CT, expect_none: true, expect_items: [{sps_id: S1}]",
		"empty key":                  `modality: CT, station_aet: "", min_items: 1`,
		"wild card station":          `station_aet: "CT*", min_items: 1`,
		"wild card patient id":       `patient_id: "1*", min_items: 1`,
		"name that matches all":      `patient_name: "*", min_items: 1`,
		"two values":                 `patient_id: 'A\B', min_items: 1`,
		"not a date":                 "start_date: 20261324, min_items: 1",
		"dates in the wrong order":   "start_date: 20261224-20261223, min_items: 1",
		"open range":                 `start_date: "20261224-", min_items: 1`,
		"time without date":          "start_time: 080000-090000, min_items: 1",
		"not a time":                 "start_date: today, start_time: 080000-250000, min_items: 1",
		"time in the wrong order":    "start_date: today, start_time: 090000-080000, min_items: 1",
		"limit 0":                    "modality: CT, max_items: 0, min_items: 1",
		"limit 1001":                 "modality: CT, max_items: 1001, min_items: 1",
		"minimum 0":                  "modality: CT, min_items: 0",
		"minimum above the limit":    "modality: CT, min_items: 101",
		"other profile":              "modality: CT, profile: swf, min_items: 1",
		"item with both":             "modality: CT, expect_items: [{accession_number: A1, sps_id: S1}]",
		"item with none":             "modality: CT, expect_items: [{}]",
		"item twice":                 "modality: CT, expect_items: [{sps_id: S1}, {sps_id: S1}]",
		"unknown field in an item":   "modality: CT, expect_items: [{patient_id: P1}]",
		"field of another step type": "modality: CT, min_items: 1, studies: [1.2.3]",
	} {
		if mwlPlan(bad) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	p, err := Parse([]byte("name: q\ntarget: t\nsteps:\n  - {id: q, type: mwl, modality: CT, min_items: 1}\n"), "/plans")
	if err != nil {
		t.Fatal(err)
	}
	if p.CheckTarget("t", ProtocolDIMSE, false) != nil || p.CheckTarget("t", ProtocolDICOMweb, true) == nil {
		t.Error("mwl must run against DIMSE targets only")
	}
}

func TestDateRangeDays(t *testing.T) {
	for s, want := range map[string]int{"today": 1, "20261223": 1, "20261228-20270103": 7, "20261228-20270104": 8, "": 0, "x": 0, "20270103-20261228": 0} {
		if got := DateRangeDays(s); got != want {
			t.Errorf("%q: %d days, want %d", s, got, want)
		}
	}
}

// Verifies: DVT-SRS-195
func TestMppsSchema(t *testing.T) {
	const w = "  - {id: w, type: mwl, station_aet: X, min_items: 1}\n"
	const a = "  - {id: a, type: mpps, phase: start}\n"
	for src, want := range map[string]string{ // "" is valid
		"  - {id: m, type: mpps}\n": "",
		"  - {id: m, type: mpps, final: discontinued, from_store: false, refusals: false, phase: both}\n":          "",
		w + "  - {id: m, type: mpps, from_worklist: w, item: {sps_id: S1}}\n":                                      "",
		a + "  - {id: z, type: mpps, phase: finish, start: a, final: discontinued}\n":                              "",
		"  - {id: m, type: mpps, final: done}\n":                                                                   "final must be",
		"  - {id: m, type: mpps, final: \"\"}\n":                                                                   "final must be",
		"  - {id: m, type: mpps, phase: middle}\n":                                                                 "phase must be",
		"  - {id: m, type: mpps, station_aet: X}\n":                                                                "station_aet is not allowed",
		"  - {id: m, type: mpps, colour: red}\n":                                                                   "colour",
		"  - {id: m, type: mpps, start: a}\n":                                                                      "start is not allowed with phase both",
		"  - {id: m, type: mpps, phase: start, refusals: false}\n":                                                 "refusals is not allowed with phase start",
		"  - {id: m, type: mpps, phase: start, final: completed}\n":                                                "final is not allowed with phase start",
		"  - {id: m, type: mpps, phase: start, from_store: true}\n":                                                "from_store is not allowed with phase start",
		"  - {id: z, type: mpps, phase: finish}\n":                                                                 "start must name",
		"  - {id: z, type: mpps, phase: finish, start: z}\n":                                                       "start must name",
		"  - {id: m, type: mpps}\n  - {id: z, type: mpps, phase: finish, start: m}\n":                              "start must name",
		a + "  - {id: z, type: mpps, phase: finish, start: a}\n  - {id: y, type: mpps, phase: finish, start: a}\n": "already finishes a",
		w + a + "  - {id: z, type: mpps, phase: finish, start: a, from_worklist: w}\n":                             "from_worklist is not allowed with phase finish",
		"  - {id: m, type: mpps, from_worklist: w}\n" + w:                                                          "from_worklist must name",
		a + "  - {id: m, type: mpps, from_worklist: a}\n":                                                          "from_worklist must name",
		"  - {id: m, type: mpps, item: {sps_id: S1}}\n":                                                            "item needs from_worklist",
		w + "  - {id: m, type: mpps, from_worklist: w, item: {}}\n":                                                "item needs exactly one",
		w + "  - {id: m, type: mpps, from_worklist: w, item: {sps_id: S, accession_number: A}}\n":                  "item needs exactly one",
	} {
		p, err := Parse([]byte("name: x\ntarget: t\nsteps:\n"+src), ".")
		if want == "" {
			if err != nil {
				t.Errorf("%s: %v", src, err)
			} else if err := p.CheckTarget("t", ProtocolDICOMweb, false); err == nil {
				t.Errorf("%s: accepted for a dicomweb target", src)
			}
		} else if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", src, err, want)
		}
	}
	p, err := Parse([]byte("name: x\ntarget: t\nsteps:\n  - {id: m, type: mpps}\n"), ".")
	if err != nil {
		t.Fatal(err)
	}
	if s := p.Steps[0]; s.Phase != "both" || s.Final != "completed" || !s.FromStore || s.Refusals == nil || !*s.Refusals {
		t.Errorf("defaults: %+v", s)
	}
}
