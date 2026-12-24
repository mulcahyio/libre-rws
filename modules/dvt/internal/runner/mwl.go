package runner

import (
	"context"
	"fmt"
	"strings"

	"github.com/mulcahyio/libre-rws/modules/dvt/internal/engine"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/plan"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/result"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/store"
)

func (rn *Runner) runFind(ctx context.Context, p *plan.Plan, ps plan.Step, t *store.Target, st *sent, s *result.Step) {
	studies := ps.Studies
	if ps.FromStore {
		studies = keys(st.instances)
	}
	if len(studies) == 0 {
		s.Failf("no studies to query (no earlier store step succeeded)")
		return
	}
	res, raw, err := rn.Engines.Find(ctx, rn.peer(p, t), studies)
	s.Details = rawJSON(raw)
	if err != nil {
		s.Failf("engine error: " + err.Error())
		return
	}
	if !v01TLS(s, t, res.TLS, res.TLSError) || !res.Associated {
		if s.Status != result.StepFailed {
			s.Failf("association not established: " + res.Error)
		}
		return
	}
	byStudy := map[string]engine.FindQuery{}
	for _, q := range res.Queries {
		byStudy[q.Study] = q
	}
	for _, uid := range studies {
		q, ok := byStudy[uid]
		switch {
		case !ok:
			s.Failf(uid + ": no result from engine")
		case !isSuccess(q.FinalStatus):
			s.Failf(fmt.Sprintf("%s: final C-FIND status %s", uid, statusText(q.FinalStatus)))
		case !contains(q.Matches, uid):
			s.Failf(uid + ": study not returned")
		default:
			s.Messages = append(s.Messages, fmt.Sprintf("%s: found (%d match(es))", uid, len(q.Matches)))
		}
	}
}

// Values are requested in lab runs; production runs ask the worker to mask
// them and retain only presence, emptiness and matching facts (DVT-SRS-192).
func (rn *Runner) runMWL(ctx context.Context, p *plan.Plan, ps plan.Step, t *store.Target, s *result.Step) {
	q := engine.MwlRequest{
		StationAET: ps.StationAET, StartDate: ps.StartDate, StartTime: ps.StartTime,
		Modality: ps.Modality, PatientID: ps.PatientID, PatientName: ps.PatientName,
		PerformingPhysician: ps.PerformingPhysician,
		MaskValues:          t.Class == store.Production,
	}
	if len(ps.MwlExpectItems) == 1 {
		q.ExpectAccession = ps.MwlExpectItems[0].AccessionNumber
		q.ExpectSPS = ps.MwlExpectItems[0].SPSID
	}
	res, raw, err := rn.Engines.MWL(ctx, rn.peer(p, t), q)
	s.Details = rawJSON(raw)
	if err != nil {
		s.Failf("engine error: " + err.Error())
		return
	}
	if !v01TLS(s, t, res.TLS, res.TLSError) || !res.Associated {
		if s.Status != result.StepFailed {
			s.Failf("association not established: " + res.Error)
		}
		return
	}
	if res.FinalStatus == nil {
		s.Failf("missing final C-FIND status")
		return
	}
	if !isSuccess(res.FinalStatus) {
		s.Failf("C-FIND final status " + statusText(res.FinalStatus))
		return
	}
	max := 100
	if ps.MaxItems != nil {
		max = *ps.MaxItems
	}
	if len(res.Items) > max {
		s.Failf(fmt.Sprintf("C-FIND returned %d items, exceeding max_items %d", len(res.Items), max))
		return
	}
	if res.Pending != len(res.Items) {
		s.Failf(fmt.Sprintf("worker reported %d pending responses but %d items", res.Pending, len(res.Items)))
		return
	}
	if ps.ExpectNone && len(res.Items) != 0 {
		s.Failf(fmt.Sprintf("expected no worklist items, received %d", len(res.Items)))
		return
	}
	if ps.MinItems != nil && len(res.Items) < *ps.MinItems {
		s.Failf(fmt.Sprintf("expected at least %d worklist items, received %d", *ps.MinItems, len(res.Items)))
		return
	}
	for i, item := range res.Items {
		if !item.Identifier {
			s.Failf(fmt.Sprintf("pending response %d had no identifier", i+1))
			continue
		}
		if item.SPSCount != 1 {
			s.Failf(fmt.Sprintf("item %d Scheduled Procedure Step Sequence has %d items, want exactly 1", i+1, item.SPSCount))
		}
		for _, a := range item.Attributes {
			if !a.Present {
				// Type 2 keys may be absent only when an SCP failed to return a requested key;
				// every requested key is checked, so this is always a failure.
				s.Failf(fmt.Sprintf("item %d missing return key %s", i+1, a.Name))
			}
		}
		for _, a := range item.SPS {
			if !a.Present {
				s.Failf(fmt.Sprintf("item %d missing SPS return key %s", i+1, a.Name))
			}
		}
		for key, matched := range item.Matches {
			if !matched {
				s.Failf(fmt.Sprintf("item %d does not match requested key %s", i+1, key))
			}
		}
		for _, a := range append(append([]engine.MwlAttribute{}, item.Attributes...), item.SPS...) {
			if a.Name == "PatientName" || a.Name == "PatientID" || a.Name == "ScheduledStationAETitle" || a.Name == "Modality" {
				continue
			}
			if a.Present && !a.Empty && strings.TrimSpace(a.Value) == "" && !res.Masked {
				s.Failf(fmt.Sprintf("item %d return key %s contains only spaces", i+1, a.Name))
			}
		}
	}
	for i, expected := range ps.MwlExpectItems {
		if len(ps.MwlExpectItems) == 1 {
			if len(res.Items) == 0 || (expected.AccessionNumber != "" && (res.Items[0].ExpectedAccession == nil || !*res.Items[0].ExpectedAccession)) || (expected.SPSID != "" && (res.Items[0].ExpectedSPS == nil || !*res.Items[0].ExpectedSPS)) {
				s.Failf(fmt.Sprintf("expected worklist item %d was not returned", i+1))
			}
		}
	}
	if s.Status != result.StepFailed {
		s.Messages = append(s.Messages, fmt.Sprintf("MWL C-FIND Success: %d pending item(s), values %s", len(res.Items), map[bool]string{true: "masked", false: "retained for lab evidence"}[res.Masked]))
	}
}
