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

// openMPPS is an instance that a step with phase start created.
type openMPPS struct {
	q engine.MppsRequest
}

// usesWorklist reports whether a later step takes its order from step id.
func usesWorklist(p *plan.Plan, id string) bool {
	for _, s := range p.Steps {
		if s.Type == plan.MPPS && s.FromWorklist == id {
			return true
		}
	}
	return false
}

// syntheticOrder is the order of a step without a worklist item. A new study
// also gets the test ID as its Accession Number and Study ID; a stored study
// has its own, so there they stay empty (DVT-SRS-227).
func (rn *Runner) syntheticOrder(st *sent, fromStore bool) (engine.WorkOrder, error) {
	id, err := rn.TestIDs.next(rn.DataDir)
	o := engine.WorkOrder{PatientName: testMarker + "^TEST", PatientID: id, Modality: "OT"}
	if fromStore && len(st.list) > 0 {
		o.StudyInstanceUID = st.list[0].Study
	} else {
		o.StudyInstanceUID, o.AccessionNumber, o.StudyID = rn.TestIDs.newUID(), id, id
	}
	return o, err
}

// pickOrder selects the one item a step may use (DVT-SRS-194), or says why
// there is none. The text names no value of the worklist.
func pickOrder(items []engine.WorkOrder, sel *plan.MwlExpectedItem) (engine.WorkOrder, string) {
	var found []engine.WorkOrder
	for _, o := range items {
		if hasMarker(o.PatientName) && (sel == nil ||
			(sel.AccessionNumber == "" || sel.AccessionNumber == o.AccessionNumber) && (sel.SPSID == "" || sel.SPSID == o.SPSID)) {
			found = append(found, o)
		}
	}
	switch {
	case len(found) == 0:
		return engine.WorkOrder{}, "no such worklist item has the test marker (Patient's Name with family name " + testMarker + ")"
	case len(found) > 1:
		return engine.WorkOrder{}, fmt.Sprintf("%d worklist items with the test marker fit; name one with item", len(found))
	case found[0].StudyInstanceUID == "" || found[0].Modality == "":
		return engine.WorkOrder{}, "the worklist item has no Study Instance UID or no Modality"
	}
	return found[0], ""
}

// mppsRequest builds the step's request, or says why nothing may be sent.
func (rn *Runner) mppsRequest(ps plan.Step, t *store.Target, st *sent) (engine.MppsRequest, string) {
	if err := rn.TestIDs.Check(); err != nil {
		return engine.MppsRequest{}, err.Error()
	}
	now := time.Now()
	q := engine.MppsRequest{Phase: ps.Phase, UID: rn.TestIDs.newUID(), PPSID: "DVT" + randomDigits(40), StationAET: t.CallingAET}
	if ps.Phase == engine.MppsFinish {
		o := st.open[ps.Start]
		if o == nil {
			return q, fmt.Sprintf("step %s created no instance", ps.Start)
		}
		q = o.q
		q.Phase = ps.Phase
	} else if ps.FromWorklist != "" {
		var why string
		if q.Order, why = pickOrder(st.orders[ps.FromWorklist], ps.Item); why != "" {
			return q, why
		}
	} else {
		var err error
		if q.Order, err = rn.syntheticOrder(st, ps.FromStore); err != nil {
			return q, err.Error()
		}
		q.TestID = q.Order.PatientID
	}
	q.WrongUID, q.SeriesUID = rn.TestIDs.newUID(), rn.TestIDs.newUID()
	q.Date, q.Time = now.Format("20060102"), now.Format("150405")
	q.Final, q.Refusals = strings.ToUpper(ps.Final), *ps.Refusals
	if ps.Phase != engine.MppsStart && ps.FromStore {
		for _, x := range st.list {
			q.Files = append(q.Files, engine.MppsFile{File: x.File, Series: x.Series, Instance: x.SOP})
		}
	}
	return q, ""
}

// mpps runs an mpps step (DVT-SRS-220…-225): the worker sends the messages
// and reports the answers, the checks and the verdict are here and in
// result.DecideStep.
func (rn *Runner) mpps(ctx context.Context, p *plan.Plan, ps plan.Step, t *store.Target, st *sent, s *result.Step) {
	ev := result.NewEvidence(t.Info())
	defer func() {
		s.ApplyEvidence(ev)
		addTLSNote(s, ev.Exchanges)
	}()
	q, why := rn.mppsRequest(ps, t, st)
	if why != "" {
		ev.Problemf(result.ProblemConfig, "nothing was sent: %s", why)
		return
	}
	ev.MPPS = &result.MPPS{SOPInstanceUID: q.UID, TestID: q.TestID}
	if q.Phase != engine.MppsStart {
		ev.MPPS.Final = q.Final
		ev.MPPS.References = len(q.Files)
	}
	delete(st.open, ps.Start) // whatever happens now, this step ends it
	res, _, err := rn.Engines.MPPS(ctx, rn.peer(p, t), q)
	var ms []engine.MppsMessage
	if err == nil {
		ms, err = res.Messages(q, t.TLS != nil)
	}
	if err != nil { // the request may have been sent: nothing is known about the target
		ev.Problemf(result.ProblemEngine, "engine error: %v", err)
		open := []string{q.UID}
		if q.Phase != engine.MppsStart && q.Refusals {
			open = append(open, q.WrongUID)
		}
		rn.closeOpen(ctx, p, t, q, open, ev)
		return
	}
	ev.Exchanges = res.Exchanges
	for _, x := range ev.Exchanges {
		if x.Error != nil && x.Operation != engine.OpRelease {
			ev.Problemf(x.Error.Kind, "%s: %s", x.Operation, x.Error.Message)
		}
	}
	if !res.Associated {
		ev.AssertIf("mpps.association", t.Endpoint(), "accepted with the Modality Performed Procedure Step context", associationText(ev.Exchanges), false, "")
	} else if x := findExchange(ev.Exchanges, engine.OpRelease); x != nil && x.Error != nil {
		ev.Warn("mpps.release", t.Endpoint(), "released", "not released", "")
	}
	if open := checkMpps(ev, q, ms); len(open) > 0 {
		rn.closeOpen(ctx, p, t, q, open, ev)
	} else if q.Phase == engine.MppsStart && len(ms) == 1 && engine.Performed(ms[0].Status) {
		st.open[ps.ID] = &openMPPS{q: q}
	}
	if q.Phase == engine.MppsFinish && !res.Associated {
		rn.closeOpen(ctx, p, t, q, []string{q.UID}, ev)
	}
}

// associationText says how the association request ended.
func associationText(xs []result.Exchange) string {
	got := "no association"
	if x := findExchange(xs, engine.OpAssociate); x != nil && x.Association != nil {
		got = x.Association.Result
		if len(x.Association.Contexts) == 1 && x.Association.Contexts[0].Reason != "" {
			got += ": " + x.Association.Contexts[0].Reason
		}
	}
	return got
}

// mppsRules are the statuses a correct SCP refuses the wrong requests with.
var mppsRules = map[string]struct {
	status int
	what   string
}{
	engine.MppsDuplicate:     {0x0111, "N-CREATE with a UID that exists (PS3.7 10.1.5.1.6)"},
	engine.MppsNotInProgress: {0x0106, "N-CREATE with a status other than IN PROGRESS (PS3.4 F.7.2.1.3)"},
	engine.MppsAfterFinal:    {0x0110, "N-SET after the final state (PS3.4 F.7.2.2.3)"},
}

// noLongerUpdatable is the Error ID of PS3.4 Table F.7.2-2.
const noLongerUpdatable = 0xA710

func isFinalRefusal(m engine.MppsMessage) bool {
	return m.Status != nil && *m.Status == 0x0110 && m.Answer.ErrorID != nil && *m.Answer.ErrorID == noLongerUpdatable
}

// checkMpps judges the answers (DVT-SRS-221, -222, -223) and returns the
// instances the target may hold open although the step is over.
func checkMpps(ev *result.Evidence, q engine.MppsRequest, ms []engine.MppsMessage) (open []string) {
	valid := map[string]bool{engine.MppsCreate: q.Phase == engine.MppsFinish, engine.MppsFinal: false}
	for _, m := range ms {
		if a := m.Answer; a != nil && (a.SOPInstanceUID != "" && a.SOPInstanceUID != m.UID || a.SOPClassUID != "" && a.SOPClassUID != engine.MPPSClass) {
			ev.AssertIf("mpps.response_uid", m.Case, m.UID, strings.TrimSpace(a.SOPInstanceUID+" "+a.SOPClassUID), false, "Affected SOP Instance UID and SOP Class UID of the response")
		}
		if _, ok := valid[m.Case]; !ok {
			continue
		}
		valid[m.Case] = engine.Performed(m.Status)
		if engine.Warning(m.Status) {
			ev.Warn("mpps."+m.Case, m.UID, "0x0000", statusText(m.Status), m.Answer.ErrorComment)
		} else {
			ev.Assert("mpps."+m.Case, m.UID, "0x0000", statusText(m.Status), answerComment(m))
		}
	}
	for _, m := range ms {
		rule, ok := mppsRules[m.Case]
		if !ok {
			continue
		}
		credit := valid[engine.MppsCreate] && valid[engine.MppsFinal] && engine.Failure(m.Status)
		ev.MPPS.Refusals = append(ev.MPPS.Refusals, result.MPPSRefusal{Case: m.Case, ExpectedStatus: statusText(&rule.status), Status: statusText(m.Status), Credited: credit})
		id, want := "mpps.refused."+m.Case, statusText(&rule.status)
		if m.Case == engine.MppsAfterFinal {
			want += " with Error ID 0xA710"
		}
		got := statusText(m.Status)
		if m.Answer != nil && m.Answer.ErrorID != nil {
			got += fmt.Sprintf(" with Error ID 0x%04X", *m.Answer.ErrorID)
		}
		switch exact := m.Status != nil && *m.Status == rule.status && (m.Case != engine.MppsAfterFinal || isFinalRefusal(m)); {
		case !engine.Failure(m.Status):
			ev.AssertIf(id, m.UID, want, got, false, "not refused: "+rule.what)
		case !credit: // DVT-SRS-223: the step has failed already, and this proves nothing
		case exact:
			ev.AssertIf(id, m.UID, want, got, true, rule.what)
		default:
			ev.Warn(id, m.UID, want, got, "refused, but not with the status the standard gives: "+rule.what)
		}
	}
	if q.Phase == engine.MppsStart {
		if len(ms) == 1 && ms[0].Status == nil {
			open = append(open, q.UID)
		}
		return open
	}
	created := q.Phase == engine.MppsFinish && len(ms) > 0
	for _, m := range ms {
		switch m.Case {
		case engine.MppsCreate:
			created = m.Status == nil || engine.Performed(m.Status)
		case engine.MppsNotInProgress:
			if m.Status == nil || !engine.Failure(m.Status) {
				open = append(open, m.UID)
			}
		}
	}
	if created && !valid[engine.MppsFinal] {
		open = append([]string{q.UID}, open...)
	}
	return open
}

func answerComment(m engine.MppsMessage) string {
	if m.Answer == nil {
		return "no usable answer"
	}
	return m.Answer.ErrorComment
}

// closeOpen tries once, on a new association, to set each instance to
// DISCONTINUED and lists those the target may still hold open
// (DVT-SRS-225). It runs also after the run was cancelled. A clean-up can
// add a warning, never turn a failure into a pass.
func (rn *Runner) closeOpen(ctx context.Context, p *plan.Plan, t *store.Target, q engine.MppsRequest, uids []string, ev *result.Evidence) {
	now := time.Now()
	q.Phase, q.Cleanup, q.Files, q.SeriesUID = engine.MppsCleanup, uids, nil, rn.TestIDs.newUID()
	q.Date, q.Time = now.Format("20060102"), now.Format("150405")
	ctx = context.WithoutCancel(ctx) // the worker has its own time limit
	res, _, err := rn.Engines.MPPS(ctx, rn.peer(p, t), q)
	var ms []engine.MppsMessage
	if err == nil {
		ms, err = res.Messages(q, t.TLS != nil)
	}
	if err == nil {
		for _, x := range res.Exchanges {
			x.Seq = len(ev.Exchanges) + 1
			ev.Exchanges = append(ev.Exchanges, x)
		}
	}
	for i, uid := range uids {
		got, closed := "no answer", false
		if i < len(ms) && ms[i].Status != nil {
			m := ms[i]
			got = statusText(m.Status)
			switch {
			case engine.Performed(m.Status):
				closed = true
			case *m.Status == 0x0112:
				got, closed = got+": no such instance", true
			case isFinalRefusal(m):
				got, closed = got+": already in a final state", true
			}
		}
		if closed {
			ev.AssertIf("mpps.cleanup", uid, "not left IN PROGRESS", got, true, "clean-up N-SET to DISCONTINUED")
			continue
		}
		ev.Warn("mpps.cleanup", uid, "not left IN PROGRESS", got, "the target may still hold this instance open")
		ev.MPPS.LeftOpen = append(ev.MPPS.LeftOpen, uid)
	}
}

// closeUnfinished cleans up after steps with phase start whose finish step
// did not run, and adds what happened to the start step.
func (rn *Runner) closeUnfinished(ctx context.Context, p *plan.Plan, t *store.Target, st *sent, r *result.Run) {
	for i := range r.Steps {
		s := &r.Steps[i]
		o := st.open[s.ID]
		if o == nil || s.Evidence == nil {
			continue
		}
		delete(st.open, s.ID)
		n := len(s.Evidence.Assertions)
		rn.closeOpen(ctx, p, t, o.q, []string{o.q.UID}, s.Evidence)
		added := s.Evidence.Assertions[n:]
		s.Evidence.Assertions = s.Evidence.Assertions[:n:n]
		for j := range added {
			s.AmendEvidence(&added[j], nil)
		}
	}
}
