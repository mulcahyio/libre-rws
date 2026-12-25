package runner

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mulcahyio/libre-rws/modules/dvt/internal/engine"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/report"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/result"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/store"
)

const mwlFields = "station_aet: DVTMOD, start_date: 20261223, "

func mwlSrc(fields string) string {
	return "name: q\ntarget: t\nsteps:\n  - {id: q, type: mwl, " + fields + "}\n"
}

// mwlOK is the worker's record of n complete, matching items for q.
func mwlOK(q engine.MwlRequest, n int) engine.MwlResult {
	a := exch(1, "dimse", engine.OpAssociate, result.ExchangeCompleted)
	a.Association = &result.AssociationInfo{Result: "accepted", Released: true}
	rq := exch(2, "dimse", engine.OpFind, result.ExchangeCompleted)
	rq.Direction = result.DirOut
	r := engine.MwlResult{Masked: q.Mask, Associated: true, Ended: engine.MwlFinal, Received: n, FinalStatus: ip(0),
		Exchanges: []result.Exchange{a, rq}}
	respond := func(status string) {
		x := exch(len(r.Exchanges)+1, "dimse", engine.OpFind, result.ExchangeCompleted)
		x.Direction, x.DIMSEStatus, x.DIMSE = result.DirIn, status, &result.DIMSEInfo{MessageID: 1, Status: status}
		r.Exchanges = append(r.Exchanges, x)
	}
	sent := map[string]bool{}
	for _, k := range q.Keys() {
		sent[k.Name] = true
	}
	for i := 1; i <= n; i++ {
		respond("0xFF00")
		it := engine.MwlItem{Index: i, Identifier: engine.MwlIdentOK, SPSCount: 1}
		if q.Profile != "" {
			it.RAD5 = &engine.MwlRAD5{RequestedProcedureCodes: engine.MwlCodes{Items: 1, WithMeaning: 1}, ProtocolCodes: engine.MwlCodes{Items: 1, WithMeaning: 1}}
		}
		for _, k := range engine.MwlKeys {
			at := result.WorklistAttribute{Name: k.Name, Present: true, Empty: k.Type == engine.MwlType2}
			if sent[k.Name] {
				m := true
				at.Matched = &m
			}
			if !q.Mask && !at.Empty {
				at.Value = "SYNTHETIC"
			}
			it.Attributes = append(it.Attributes, at)
		}
		r.Items = append(r.Items, it)
	}
	respond("0x0000")
	r.Exchanges = append(r.Exchanges, exch(len(r.Exchanges)+1, "dimse", engine.OpRelease, result.ExchangeCompleted))
	return r
}

func runMwl(t *testing.T, fields string, class string, n int, mod func(*engine.MwlResult)) (result.Step, *result.Run, *fake) {
	t.Helper()
	f := &fake{mwl: func(q engine.MwlRequest) engine.MwlResult {
		r := mwlOK(q, n)
		if mod != nil {
			mod(&r)
		}
		return r
	}}
	tg := lab()
	tg.Class = class
	r := run(t, f, setup(t, mwlSrc(fields)), tg)
	return r.Steps[0], r, f
}

func mwlAttr(r *engine.MwlResult, item int, name string) *result.WorklistAttribute {
	for i := range r.Items[item].Attributes {
		if a := &r.Items[item].Attributes[i]; a.Name == name {
			return a
		}
	}
	panic(name)
}

// mwlFailedAssertions is failedIDs without the problems.
func mwlFailedAssertions(ev *result.Evidence) string {
	var ids []string
	for _, a := range ev.Assertions {
		if a.Outcome != result.AssertPass {
			ids = append(ids, a.Outcome+":"+a.ID)
		}
	}
	return strings.Join(ids, ",")
}

func problemKinds(ev *result.Evidence) string {
	var k []string
	for _, p := range ev.Errors {
		k = append(k, p.Kind)
	}
	return strings.Join(k, ",")
}

// Verifies: DVT-SRS-196, DVT-SRS-198, DVT-SRS-200
func TestMwlPassAndEvidence(t *testing.T) {
	s, r, f := runMwl(t, mwlFields+"min_items: 2", store.Lab, 2, nil)
	if s.Status != result.StepPassed || s.Verdict != result.Pass || strings.Join(f.calls, ",") != "mwl" {
		t.Fatalf("%s %s %v %v", s.Status, s.Verdict, f.calls, s.Messages)
	}
	w := s.Evidence.Worklist
	if w == nil || w.Masked || len(w.Items) != 2 || len(w.Keys) != 2 || w.Keys[0].Value != "DVTMOD" || s.Details != nil {
		t.Fatalf("worklist evidence %+v, details %v", w, s.Details)
	}
	html, err := report.HTML(r)
	if err != nil {
		t.Fatal(err)
	}
	junit, err := report.JUnit(r)
	if err != nil {
		t.Fatal(err)
	}
	js, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	for name, b := range map[string][]byte{"HTML": html, "JUnit": junit} {
		for _, want := range []string{result.WorkflowStatement, "C-FIND (out)", "C-FIND (in)", "0xFF00", "mwl.item.matches", "mwl.item.return_keys", "mwl.final_status", "DVTMOD"} {
			if !strings.Contains(string(b), want) {
				t.Errorf("%s report lacks %q", name, want)
			}
		}
	}
	for _, want := range []string{`"direction":"in"`, `"dimse":{"message_id":1,"status":"0xFF00"}`, `"worklist":{"keys":`} {
		if !strings.Contains(string(js), want) {
			t.Errorf("JSON lacks %s", want)
		}
	}
}

// Verifies: DVT-SRS-201, DVT-SRS-202, DVT-SRS-203, DVT-SRS-204, DVT-SRS-205, DVT-SRS-206
func TestMwlFailures(t *testing.T) {
	step := engine.MwlStep
	cases := []struct {
		name, expect string
		mod          func(*engine.MwlResult)
		failed       string // failed assertions
		problems     string
	}{
		{"failure status", "min_items: 1", func(r *engine.MwlResult) { r.FinalStatus = ip(0xA700) }, "fail:mwl.final_status", ""},
		{"cancel status", "min_items: 1", func(r *engine.MwlResult) { r.FinalStatus = ip(0xFE00) }, "fail:mwl.final_status", ""},
		{"no final response", "min_items: 1", func(r *engine.MwlResult) {
			r.Ended, r.FinalStatus, r.Exchanges = engine.MwlClosed, nil, r.Exchanges[:3]
		}, "fail:mwl.final_status", "connection_closed"},
		{"timeout", "min_items: 1", func(r *engine.MwlResult) {
			r.Ended, r.FinalStatus, r.Exchanges = engine.MwlTimeout, nil, r.Exchanges[:3]
		}, "fail:mwl.final_status", "timeout"},
		{"identifier with the final response", "min_items: 1", func(r *engine.MwlResult) { r.FinalIdentifier = true }, "", "protocol"},
		{"pending without identifier", "min_items: 1", func(r *engine.MwlResult) {
			r.Items[0] = engine.MwlItem{Index: 1, Identifier: engine.MwlIdentMissing}
		}, "fail:mwl.item.identifier", ""},
		{"identifier does not decode", "min_items: 1", func(r *engine.MwlResult) {
			r.Items[0] = engine.MwlItem{Index: 1, Identifier: engine.MwlIdentUndecodable}
		}, "fail:mwl.item.identifier", ""},
		{"two scheduled steps", "min_items: 1", func(r *engine.MwlResult) { r.Items[0].SPSCount = 2 }, "fail:mwl.item.scheduled_steps", ""},
		{"no scheduled step", "min_items: 1", func(r *engine.MwlResult) { r.Items[0].SPSCount = 0 }, "fail:mwl.item.scheduled_steps", ""},
		{"Type 1 key empty", "min_items: 1", func(r *engine.MwlResult) { mwlAttr(r, 0, "StudyInstanceUID").Empty = true }, "fail:mwl.item.return_keys", ""},
		{"Type 2 key absent", "min_items: 1", func(r *engine.MwlResult) { mwlAttr(r, 0, "PatientBirthDate").Present = false }, "fail:mwl.item.return_keys", ""},
		{"pair without a value", "min_items: 1", func(r *engine.MwlResult) {
			mwlAttr(r, 0, step+"ScheduledProcedureStepDescription").Empty = true
			mwlAttr(r, 0, step+"ScheduledProtocolCodeSequence").Empty = true
		}, "fail:mwl.item.return_keys", ""},
		{"one of a pair is enough", "min_items: 1", func(r *engine.MwlResult) {
			*mwlAttr(r, 0, "RequestedProcedureCodeSequence") = result.WorklistAttribute{Name: "RequestedProcedureCodeSequence", Empty: true}
		}, "", ""},
		{"another station", "min_items: 1", func(r *engine.MwlResult) { *mwlAttr(r, 0, step+"ScheduledStationAETitle").Matched = false }, "fail:mwl.item.matches", ""},
		{"character set", "min_items: 1", func(r *engine.MwlResult) {
			r.Items[0].CharsetErrors = []engine.MwlCharsetError{{Name: "PatientName", Reason: "missing"}}
		}, "fail:mwl.item.character_set", ""},
		{"fewer than the minimum", "min_items: 2", nil, "fail:mwl.min_items", ""},
		{"items although none expected", "expect_none: true", nil, "fail:mwl.expect_none", ""},
		{"expected item missing", "expect_items: [{sps_id: S1}, {sps_id: S2}]", func(r *engine.MwlResult) { r.Items[0].Expected = []int{1} }, "fail:mwl.expected_item", ""},
		{"expected item found", "expect_items: [{sps_id: S1}]", func(r *engine.MwlResult) { r.Items[0].Expected = []int{0} }, "", ""},
		{"not released", "min_items: 1", func(r *engine.MwlResult) {
			x := &r.Exchanges[len(r.Exchanges)-1]
			x.Outcome, x.Error = result.ExchangeError, &result.Problem{Kind: result.ProblemProtocol, Message: "m"}
		}, "warn:mwl.release", ""},
	}
	for _, c := range cases {
		s, _, _ := runMwl(t, mwlFields+c.expect, store.Lab, 1, c.mod)
		if got := mwlFailedAssertions(s.Evidence); got != c.failed || problemKinds(s.Evidence) != c.problems {
			t.Errorf("%s: assertions %q problems %q, want %q %q", c.name, got, problemKinds(s.Evidence), c.failed, c.problems)
		}
		pass := !strings.Contains(c.failed, "fail:") && c.problems == ""
		if (s.Status == result.StepPassed) != pass {
			t.Errorf("%s: status %s", c.name, s.Status)
		}
	}
	// An item returned twice, and the limit.
	s, _, _ := runMwl(t, mwlFields+"expect_items: [{sps_id: S1}]", store.Lab, 2, func(r *engine.MwlResult) {
		r.Items[0].Expected, r.Items[1].Expected = []int{0}, []int{0}
	})
	if failedIDs(s.Evidence) != "fail:mwl.expected_item" {
		t.Errorf("item returned twice: %v", s.Messages)
	}
	s, _, _ = runMwl(t, mwlFields+"max_items: 1, min_items: 1", store.Lab, 1, func(r *engine.MwlResult) {
		x := exch(0, "dimse", engine.OpCancel, result.ExchangeCompleted)
		x.Direction = result.DirOut
		r.Received, r.Cancelled = 2, true
		last := len(r.Exchanges) - 1
		r.Exchanges = append(append(append([]result.Exchange{}, r.Exchanges[:last]...), x), r.Exchanges[last])
		for i := range r.Exchanges {
			r.Exchanges[i].Seq = i + 1
		}
	})
	if s.Status != result.StepFailed || problemKinds(s.Evidence) != "limit" || !strings.Contains(strings.Join(s.Messages, " "), "max_items (1)") {
		t.Errorf("limit: %s %v", s.Status, s.Messages)
	}
}

// Verifies: DVT-SRS-191
func TestMwlProductionGuard(t *testing.T) {
	for name, c := range map[string]struct {
		fields string
		why    string // "" is sent; the reason must be the one of the broken rule, not of a later check
	}{
		"narrow":           {"station_aet: CT1, start_date: 20261220-20261226, max_items: 100, min_items: 1", ""},
		"today":            {"station_aet: CT1, start_date: today, min_items: 1", ""},
		"no station":       {"start_date: 20261223, min_items: 1", "station_aet is required"},
		"no date":          {"station_aet: CT1, min_items: 1", "start_date is required"},
		"eight days":       {"station_aet: CT1, start_date: 20261220-20261227, min_items: 1", "at most 7 days"},
		"patient id":       {"station_aet: CT1, start_date: 20261223, patient_id: P1, min_items: 1", "patient_id and patient_name are not allowed"},
		"patient name":     {"station_aet: CT1, start_date: 20261223, patient_name: A^B, min_items: 1", "patient_id and patient_name are not allowed"},
		"more than 100":    {"station_aet: CT1, start_date: 20261223, max_items: 101, min_items: 1", "max_items must be at most 100"},
		"unknown is not a": {"start_date: 20261223, min_items: 1", "station_aet is required"},
	} {
		sent := c.why == ""
		class := store.Production
		if strings.HasPrefix(name, "unknown") {
			class = "" // a target without a class is treated as production
		}
		s, _, f := runMwl(t, c.fields, class, 1, nil)
		if (len(f.calls) == 1) != sent || (s.Status == result.StepPassed) != sent || !strings.Contains(strings.Join(s.Messages, " "), c.why) {
			t.Errorf("%s: calls %v status %s %v", name, f.calls, s.Status, s.Messages)
		}
		if !sent && (problemKinds(s.Evidence) != result.ProblemGuard || len(s.Evidence.Exchanges) != 0) {
			t.Errorf("%s: %+v", name, s.Evidence)
		}
	}
}

// Verifies: DVT-SRS-192
func TestMwlProductionValuesRefused(t *testing.T) {
	const planted = "ZQX^PLANTED"
	artefacts := func(r *result.Run) string {
		h, err1 := report.HTML(r)
		j, err2 := report.JUnit(r)
		b, err3 := json.Marshal(r)
		if err1 != nil || err2 != nil || err3 != nil {
			t.Fatal(err1, err2, err3)
		}
		return string(h) + string(j) + string(b)
	}
	leaks := map[string]func(*engine.MwlResult){
		"value":         func(r *engine.MwlResult) { mwlAttr(r, 0, "PatientName").Value = planted },
		"not masked":    func(r *engine.MwlResult) { r.Masked = false; mwlAttr(r, 0, "PatientName").Value = planted },
		"error comment": func(r *engine.MwlResult) { r.Exchanges[2].DIMSE.ErrorComment = planted },
		"charset name": func(r *engine.MwlResult) {
			r.Items[0].CharsetErrors = []engine.MwlCharsetError{{Name: planted, Reason: "missing"}}
		},
		"attribute name": func(r *engine.MwlResult) { r.Items[0].Attributes[3].Name = planted },
	}
	for name, mod := range leaks {
		s, r, _ := runMwl(t, mwlFields+"min_items: 1", store.Production, 1, mod)
		if s.Status != result.StepFailed || problemKinds(s.Evidence) != result.ProblemEngine || s.Evidence.Worklist != nil {
			t.Errorf("%s: %s %v", name, s.Status, s.Messages)
		}
		if strings.Contains(artefacts(r), planted) {
			t.Errorf("%s: the value is in an artefact", name)
		}
	}
	// The search finds a value a lab run keeps, and a clean masked run passes.
	_, r, _ := runMwl(t, mwlFields+"min_items: 1", store.Lab, 1, leaks["value"])
	if !strings.Contains(artefacts(r), planted) {
		t.Error("negative control: the search does not find a kept value")
	}
	s, _, _ := runMwl(t, mwlFields+"min_items: 1", store.Production, 1, nil)
	if s.Status != result.StepPassed || !s.Evidence.Worklist.Masked {
		t.Errorf("masked run: %v", s.Messages)
	}
	// A failed check of a masked run names attributes only.
	s, _, _ = runMwl(t, mwlFields+"min_items: 1", store.Production, 1, func(r *engine.MwlResult) { mwlAttr(r, 0, "PatientID").Empty = true })
	if !strings.Contains(strings.Join(s.Messages, " "), "PatientID empty") {
		t.Errorf("%v", s.Messages)
	}
}

// Verifies: DVT-SRS-150, DVT-SRS-200
func TestMwlResultSchemaFailsClosed(t *testing.T) {
	for name, mod := range map[string]func(*engine.MwlResult){
		"empty":              func(r *engine.MwlResult) { *r = engine.MwlResult{} },
		"item missing":       func(r *engine.MwlResult) { r.Items = nil },
		"index":              func(r *engine.MwlResult) { r.Items[0].Index = 2 },
		"return key missing": func(r *engine.MwlResult) { r.Items[0].Attributes = r.Items[0].Attributes[1:] },
		"extra attribute": func(r *engine.MwlResult) {
			r.Items[0].Attributes = append(r.Items[0].Attributes, result.WorklistAttribute{Name: "X"})
		},
		"key without match":       func(r *engine.MwlResult) { mwlAttr(r, 0, engine.MwlStep+"ScheduledStationAETitle").Matched = nil },
		"reference without UIDs":  func(r *engine.MwlResult) { mwlAttr(r, 0, "ReferencedStudySequence").Empty = false },
		"unknown identifier":      func(r *engine.MwlResult) { r.Items[0].Identifier = "fine" },
		"unknown end":             func(r *engine.MwlResult) { r.Ended = "" },
		"final without status":    func(r *engine.MwlResult) { r.FinalStatus = nil },
		"two requests":            func(r *engine.MwlResult) { r.Exchanges[2].Direction = result.DirOut },
		"no request":              func(r *engine.MwlResult) { r.Exchanges[1] = r.Exchanges[2]; r.Exchanges[1].Seq = 2 },
		"cancel not recorded":     func(r *engine.MwlResult) { r.Cancelled = true },
		"unknown expected item":   func(r *engine.MwlResult) { r.Items[0].Expected = []int{0} },
		"not associated, results": func(r *engine.MwlResult) { r.Associated = false },
	} {
		s, _, _ := runMwl(t, mwlFields+"min_items: 1", store.Lab, 1, mod)
		if s.Status != result.StepFailed || !strings.Contains(problemKinds(s.Evidence), result.ProblemEngine) {
			t.Errorf("%s: %s %v", name, s.Status, s.Messages)
		}
	}
}

// Verifies: DVT-SRS-204
func TestMwlEmptyWorklist(t *testing.T) {
	if s, _, _ := runMwl(t, mwlFields+"min_items: 1", store.Lab, 0, nil); s.Status != result.StepFailed {
		t.Error("no items passed min_items: 1")
	}
	if s, _, _ := runMwl(t, mwlFields+"expect_none: true", store.Lab, 0, nil); s.Status != result.StepPassed {
		t.Errorf("no items failed expect_none: %v", s.Messages)
	}
}

const rad5Fields = mwlFields + "min_items: 1, profile: ihe-rad-5"

// withAccession gives the fake item the value the profile needs.
func withAccession(r *engine.MwlResult) {
	mwlAttr(r, 0, "AccessionNumber").Empty = false
}

// withReference gives the fake item n study references.
func withReference(r *engine.MwlResult, n int, matches bool) {
	it := &r.Items[0]
	for i, a := range it.Attributes {
		if a.Name != "ReferencedStudySequence" {
			continue
		}
		it.Attributes[i].Empty = false
		rest := append([]result.WorklistAttribute{
			{Name: a.Name + ".ReferencedSOPClassUID", Present: true}, {Name: a.Name + ".ReferencedSOPInstanceUID", Present: true},
		}, it.Attributes[i+1:]...)
		it.Attributes = append(it.Attributes[:i+1:i+1], rest...)
		break
	}
	it.RAD5.StudyReferences, it.RAD5.StudyReferenceMatches = n, matches
}

// Each rule of the profile, with the message that names it.
// Verifies: DVT-SRS-207
func TestMwlProfileRAD5(t *testing.T) {
	for name, c := range map[string]struct {
		mod  func(*engine.MwlResult)
		want string // "" passes
	}{
		"complete":            {func(r *engine.MwlResult) {}, ""},
		"no codes at all":     {func(r *engine.MwlResult) { *r.Items[0].RAD5 = engine.MwlRAD5{} }, ""},
		"one study reference": {func(r *engine.MwlResult) { withReference(r, 1, true) }, ""},
		"no accession number": {func(r *engine.MwlResult) { mwlAttr(r, 0, "AccessionNumber").Empty = true }, "AccessionNumber has no value"},
		"procedure code": {func(r *engine.MwlResult) { r.Items[0].RAD5.RequestedProcedureCodes.WithMeaning = 0 },
			"RequestedProcedureCodeSequence: CodeMeaning absent in 1 of 1 items"},
		"protocol code": {func(r *engine.MwlResult) { r.Items[0].RAD5.ProtocolCodes = engine.MwlCodes{Items: 2, WithMeaning: 1} },
			"ScheduledProtocolCodeSequence: CodeMeaning absent in 1 of 2 items"},
		"reason code": {func(r *engine.MwlResult) { r.Items[0].RAD5.ReasonCodes.Items = 1 },
			"ReasonForRequestedProcedureCodeSequence: CodeMeaning absent in 1 of 1 items"},
		"two references": {func(r *engine.MwlResult) { withReference(r, 2, true) }, "ReferencedStudySequence holds 2 references"},
		"another study":  {func(r *engine.MwlResult) { withReference(r, 1, false) }, "ReferencedStudySequence does not refer to the StudyInstanceUID"},
	} {
		s, r, _ := runMwl(t, rad5Fields, store.Lab, 1, func(r *engine.MwlResult) { withAccession(r); c.mod(r) })
		failed := mwlFailedAssertions(s.Evidence)
		if c.want == "" && (s.Status != result.StepPassed || failed != "") {
			t.Errorf("%s: %s %q %v", name, s.Status, failed, s.Messages)
		}
		if c.want != "" && (s.Status != result.StepFailed || failed != "fail:mwl.item.profile" || !strings.Contains(strings.Join(s.Messages, " "), c.want)) {
			t.Errorf("%s: %s %q %v, want %q", name, s.Status, failed, s.Messages, c.want)
		}
		html, err1 := report.HTML(r)
		junit, err2 := report.JUnit(r)
		if err1 != nil || err2 != nil {
			t.Fatal(err1, err2)
		}
		if w := s.Evidence.Worklist; w.Profile != engine.MwlRAD5Source || !strings.Contains(string(html), "<dt>Profile</dt><dd>IHE RAD TF-2 Rev. 23.0") ||
			!strings.Contains(string(junit), `name="worklist.profile" value="IHE RAD TF-2 Rev. 23.0`) {
			t.Errorf("%s: the framework revision is not in every report", name)
		}
	}
	// Without the profile nothing of it is checked or shown.
	s, _, _ := runMwl(t, mwlFields+"min_items: 1", store.Lab, 1, nil)
	for _, a := range s.Evidence.Assertions {
		if a.ID == "mwl.item.profile" {
			t.Error("the profile was judged without being asked for")
		}
	}
	if s.Status != result.StepPassed || s.Evidence.Worklist.Profile != "" {
		t.Errorf("without the profile: %s %+v", s.Status, s.Evidence.Worklist)
	}
}

// Facts that are missing or do not fit are an engine error, never a pass.
// Verifies: DVT-SRS-207
func TestMwlProfileFactsAreChecked(t *testing.T) {
	for name, mod := range map[string]func(*engine.MwlResult){
		"no facts":               func(r *engine.MwlResult) { r.Items[0].RAD5 = nil },
		"more meanings":          func(r *engine.MwlResult) { r.Items[0].RAD5.ReasonCodes.WithMeaning = 1 },
		"negative count":         func(r *engine.MwlResult) { r.Items[0].RAD5.ReasonCodes.WithMeaning = -1 },
		"reference not reported": func(r *engine.MwlResult) { r.Items[0].RAD5.StudyReferences = 1 },
		"facts, not readable": func(r *engine.MwlResult) {
			r.Items[0].Identifier, r.Items[0].Attributes = engine.MwlIdentUndecodable, nil
		},
	} {
		s, _, _ := runMwl(t, rad5Fields, store.Lab, 1, func(r *engine.MwlResult) { withAccession(r); mod(r) })
		if s.Status != result.StepFailed || problemKinds(s.Evidence) != result.ProblemEngine {
			t.Errorf("%s: %s %v", name, s.Status, s.Messages)
		}
	}
	s, _, _ := runMwl(t, mwlFields+"min_items: 1", store.Lab, 1, func(r *engine.MwlResult) { r.Items[0].RAD5 = &engine.MwlRAD5{} })
	if problemKinds(s.Evidence) != result.ProblemEngine {
		t.Errorf("facts nobody asked for: %s %v", s.Status, s.Messages)
	}
}
