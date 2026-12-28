package dvt

import (
	"strings"
	"testing"
)

// Verifies: DVT-SRS-280
func TestKnownRisksDocument(t *testing.T) {
	d, err := ParseKnownRisks(KnownRisksText)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, b := range d.Blocks {
		n += len(b.Risks)
	}
	if rows := strings.Count(KnownRisksText, "\n| KR-"); n == 0 || n != rows {
		t.Errorf("%d risks read, the file has %d", n, rows)
	}
	for _, level := range []string{"**High:**", "**Medium:**", "**Low:**"} {
		if !strings.Contains(KnownRisksText, level) {
			t.Errorf("level %s is not explained", level)
		}
	}

	row := "| KR-01 | Low | What | Later |"
	good := "# T\n\nApplies to: LibreDVT 1.2.3\n\n" + riskHeader + "\n|---|---|---|---|\n" + row + "\n"
	if _, err := ParseKnownRisks(good); err != nil {
		t.Fatalf("control: %v", err)
	}
	for name, bad := range map[string]string{
		"no title":       strings.Replace(good, "# T", "", 1),
		"no version":     strings.Replace(good, "Applies to: LibreDVT 1.2.3", "", 1),
		"vague version":  strings.Replace(good, "1.2.3", "1.2", 1),
		"no risk":        strings.Replace(good, row, "", 1),
		"no level":       strings.Replace(good, "| Low |", "|  |", 1),
		"unknown level":  strings.Replace(good, "Low", "Minor", 1),
		"no description": strings.Replace(good, "What", "", 1),
		"no mitigation":  strings.Replace(good, "Later", "", 1),
		"missing column": strings.Replace(good, "| What ", "", 1),
		"wrong ID":       strings.Replace(good, "KR-01", "1", 1),
		"ID used twice":  good + row + "\n",
		"other table":    strings.Replace(good, "Risk level", "Level", 1),
	} {
		if _, err := ParseKnownRisks(bad); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// Verifies: DVT-SRS-283
func TestKnownRisksBelongToTheRelease(t *testing.T) {
	d := &KnownRisks{Version: "1.2.3"}
	for v, ok := range map[string]bool{
		"1.2.3": true, "1.2.3-rc.4": true, "1.2.4": false, "1.2.4-rc.1": false, "11.2.3": false,
		"dev": true, "ci": true, "1.3.0-dev": true,
	} {
		if err := d.CheckRelease(v); (err == nil) != ok {
			t.Errorf("%s: %v", v, err)
		}
	}
}
