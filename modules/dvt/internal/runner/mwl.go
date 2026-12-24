package runner

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mulcahyio/libre-rws/modules/dvt/internal/engine"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/plan"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/result"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/store"
)

const (
	mwlMaxItems          = 100 // default, and the most a production target allows
	mwlMaxProductionDays = 7
)

// mwlGuard returns why an mwl step may not run against a target that is not
// a lab system, or "" (DVT-SRS-191).
func mwlGuard(ps plan.Step) string {
	switch {
	case ps.PatientID != "" || ps.PatientName != "":
		return "patient_id and patient_name are not allowed"
	case ps.StationAET == "":
		return "station_aet is required"
	case ps.StartDate == "":
		return "start_date is required"
	case plan.DateRangeDays(ps.StartDate) < 1 || plan.DateRangeDays(ps.StartDate) > mwlMaxProductionDays:
		return fmt.Sprintf("start_date must cover at most %d days", mwlMaxProductionDays)
	case ps.MaxItems != nil && *ps.MaxItems > mwlMaxItems:
		return fmt.Sprintf("max_items must be at most %d", mwlMaxItems)
	}
	return ""
}

// mwl runs an mwl step (DVT-SRS-200…-207): the worker reports what came
// back, the checks and the verdict are here and in result.DecideStep.
func (rn *Runner) mwl(ctx context.Context, p *plan.Plan, ps plan.Step, t *store.Target, s *result.Step) {
	ev := result.NewEvidence(t.Info())
	defer func() {
		s.ApplyEvidence(ev)
		addTLSNote(s, ev.Exchanges)
	}()
	q := engine.MwlRequest{
		StationAET: ps.StationAET, StartDate: ps.StartDate, StartTime: ps.StartTime, Modality: ps.Modality,
		PatientID: ps.PatientID, PatientName: ps.PatientName, PerformingPhysician: ps.PerformingPhysician,
		MaxItems: mwlMaxItems, Mask: t.Class != store.Lab, Profile: ps.Profile,
	}
	if q.StartDate == "today" {
		q.StartDate = time.Now().Format("20060102")
	}
	if ps.MaxItems != nil {
		q.MaxItems = *ps.MaxItems
	}
	for _, e := range ps.MwlExpectItems {
		q.Expect = append(q.Expect, engine.MwlExpect{AccessionNumber: e.AccessionNumber, SPSID: e.SPSID})
	}
	res, _, err := rn.Engines.MWL(ctx, rn.peer(p, t), q)
	if err == nil {
		err = res.Check(q, t.TLS != nil)
	}
	if err != nil { // nothing of an unusable result is kept
		ev.Problemf(result.ProblemEngine, "engine error: %v", err)
		return
	}
	ev.Exchanges = res.Exchanges
	for _, x := range ev.Exchanges {
		if x.Error != nil && x.Operation != engine.OpRelease {
			ev.Problemf(x.Error.Kind, "%s: %s", x.Operation, x.Error.Message)
		}
	}
	if !res.Associated {
		got := "no association"
		if x := findExchange(ev.Exchanges, engine.OpAssociate); x != nil && x.Association != nil {
			got = x.Association.Result
			if len(x.Association.Contexts) == 1 && x.Association.Contexts[0].Reason != "" {
				got += ": " + x.Association.Contexts[0].Reason
			}
		}
		ev.AssertIf("mwl.association", t.Endpoint(), "accepted with the Modality Worklist context", got, false, "")
		return
	}
	ev.Worklist = &result.Worklist{Keys: q.Keys(), Masked: q.Mask}
	if q.Profile != "" {
		ev.Worklist.Profile = engine.MwlRAD5Source
	}
	for _, it := range res.Items {
		ev.Worklist.Items = append(ev.Worklist.Items, result.WorklistItem{Index: it.Index, Attributes: it.Attributes})
	}
	checkMwlEnd(ev, res, q, p.Timeout)
	for _, it := range res.Items {
		checkMwlItem(ev, it, q)
	}
	checkMwlExpect(ev, ps, res)
	if res.Ended == engine.MwlFinal {
		if x := findExchange(ev.Exchanges, engine.OpRelease); x == nil || x.Error != nil {
			ev.Warn("mwl.release", t.Endpoint(), "released", "not released", "")
		}
	}
}

// checkMwlEnd judges how the query ended (DVT-SRS-201, -205).
func checkMwlEnd(ev *result.Evidence, res engine.MwlResult, q engine.MwlRequest, timeout time.Duration) {
	if res.Received > q.MaxItems {
		ev.Problemf(result.ProblemLimit, "more than max_items (%d) worklist items arrived; C-CANCEL sent: %t", q.MaxItems, res.Cancelled)
	}
	switch res.Ended {
	case engine.MwlTimeout:
		ev.Problemf(result.ProblemTimeout, "no final C-FIND response within %s", timeout)
	case engine.MwlClosed:
		ev.Problemf(result.ProblemConnectionClosed, "the association ended without a final C-FIND response")
	case engine.MwlError:
		ev.Problemf(result.ProblemEngine, "the worker did not finish the query")
	}
	ev.Assert("mwl.final_status", "", "0x0000", statusText(res.FinalStatus), "")
	if res.FinalIdentifier {
		ev.Problemf(result.ProblemProtocol, "the final C-FIND response carried an identifier")
	}
}

// checkMwlItem judges one returned item (DVT-SRS-201, -202, -203, -206).
// Texts name attributes, never values: they are the same for lab and
// production targets.
func checkMwlItem(ev *result.Evidence, it engine.MwlItem, q engine.MwlRequest) {
	subj := fmt.Sprintf("item %d", it.Index)
	if !ev.Assert("mwl.item.identifier", subj, engine.MwlIdentOK, it.Identifier, "") {
		return
	}
	ev.Assert("mwl.item.scheduled_steps", subj, "1", fmt.Sprint(it.SPSCount), "items in the Scheduled Procedure Step Sequence")

	by := map[string]result.WorklistAttribute{}
	for _, a := range it.Attributes {
		by[a.Name] = a
	}
	var bad []string
	need := func(name string, value bool) {
		switch a := by[name]; {
		case !a.Present:
			bad = append(bad, name+" absent")
		case value && a.Empty:
			bad = append(bad, name+" empty")
		}
	}
	for _, k := range engine.MwlKeys {
		if k.Type != engine.MwlPair {
			need(k.Name, k.Type == engine.MwlType1)
		}
	}
	for _, a := range it.Attributes { // UIDs of a returned reference are Type 1
		if strings.HasPrefix(a.Name, "Referenced") && strings.Contains(a.Name, ".") {
			need(a.Name, true)
		}
	}
	for _, pair := range [][2]string{
		{engine.MwlStep + "ScheduledProcedureStepDescription", engine.MwlStep + "ScheduledProtocolCodeSequence"},
		{"RequestedProcedureDescription", "RequestedProcedureCodeSequence"},
	} {
		if by[pair[0]].Empty && by[pair[1]].Empty {
			bad = append(bad, "neither "+pair[0]+" nor "+pair[1]+" has a value")
		}
	}
	ev.AssertIf("mwl.item.return_keys", subj, "every Type 1 key with a value, every Type 2 key present", listOr(bad, "complete"), len(bad) == 0, "PS3.4 Table K.6-1")

	var miss []string
	for _, k := range q.Keys() {
		if m := by[k.Name].Matched; m == nil || !*m {
			miss = append(miss, k.Name)
		}
	}
	got := "all keys match"
	if len(miss) > 0 {
		got = "no match for " + strings.Join(miss, ", ")
	}
	ev.AssertIf("mwl.item.matches", subj, "all keys match", got, len(miss) == 0, "")

	var text []string
	for _, c := range it.CharsetErrors {
		why := "cannot be decoded"
		if c.Reason == "missing" {
			why = "needs a Specific Character Set"
		}
		text = append(text, c.Name+" "+why)
	}
	ev.AssertIf("mwl.item.character_set", subj, "all text decodes", listOr(text, "all text decodes"), len(text) == 0, "")

	if it.RAD5 != nil {
		checkMwlRAD5(ev, subj, by, *it.RAD5)
	}
}

// checkMwlRAD5 judges the return keys of the profile ihe-rad-5
// (DVT-SRS-207; the rules are listed at engine.MwlProfileRAD5).
func checkMwlRAD5(ev *result.Evidence, subj string, by map[string]result.WorklistAttribute, f engine.MwlRAD5) {
	var bad []string
	if by["AccessionNumber"].Empty {
		bad = append(bad, "AccessionNumber has no value")
	}
	for _, s := range []struct {
		name string
		c    engine.MwlCodes
	}{
		{"RequestedProcedureCodeSequence", f.RequestedProcedureCodes},
		{engine.MwlStep + "ScheduledProtocolCodeSequence", f.ProtocolCodes},
		{"ReasonForRequestedProcedureCodeSequence", f.ReasonCodes},
	} {
		if n := s.c.Items - s.c.WithMeaning; n > 0 {
			bad = append(bad, fmt.Sprintf("%s: CodeMeaning absent in %d of %d items", s.name, n, s.c.Items))
		}
	}
	switch {
	case f.StudyReferences > 1:
		bad = append(bad, fmt.Sprintf("ReferencedStudySequence holds %d references", f.StudyReferences))
	case f.StudyReferences == 1 && !f.StudyReferenceMatches:
		bad = append(bad, "ReferencedStudySequence does not refer to the StudyInstanceUID")
	}
	ev.AssertIf("mwl.item.profile", subj, "the return keys that ihe-rad-5 adds", listOr(bad, "complete"), len(bad) == 0, engine.MwlRAD5Source)
}

func listOr(list []string, none string) string {
	if len(list) == 0 {
		return none
	}
	return strings.Join(list, "; ")
}

// checkMwlExpect applies the step's expectation (DVT-SRS-204). Expected
// items are named by their place in the plan, not by value.
func checkMwlExpect(ev *result.Evidence, ps plan.Step, res engine.MwlResult) {
	seen := make([]int, len(ps.MwlExpectItems))
	for _, it := range res.Items {
		for _, i := range it.Expected {
			seen[i]++
		}
	}
	for i, n := range seen {
		ev.Assert("mwl.expected_item", fmt.Sprintf("expect_items %d", i+1), "returned once", fmt.Sprintf("returned %s", times(n)), "")
	}
	if ps.MinItems != nil {
		ev.AssertIf("mwl.min_items", "", fmt.Sprintf("at least %d", *ps.MinItems), fmt.Sprint(res.Received), res.Received >= *ps.MinItems, "")
	}
	if ps.ExpectNone {
		ev.Assert("mwl.expect_none", "", "0", fmt.Sprint(res.Received), "")
	}
}

func times(n int) string {
	if n == 1 {
		return "once"
	}
	return fmt.Sprintf("%d times", n)
}
