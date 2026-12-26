package runner

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/mulcahyio/libre-rws/modules/dvt/internal/engine"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/plan"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/report"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/result"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/store"
)

// scp answers a request by its case; a nil status is no answer.
type scp func(kind, uid string) (status *int, answer result.DIMSEInfo)

func aid(v int) *int { return &v }

// goodSCP is a target that does what PS3.4 F.7.2 says.
func goodSCP(kind, uid string) (*int, result.DIMSEInfo) {
	switch kind {
	case engine.MppsDuplicate:
		return ip(0x0111), result.DIMSEInfo{}
	case engine.MppsNotInProgress:
		return ip(0x0106), result.DIMSEInfo{}
	case engine.MppsAfterFinal:
		return ip(0x0110), result.DIMSEInfo{ErrorID: aid(0xA710)}
	}
	return ip(0), result.DIMSEInfo{SOPInstanceUID: uid}
}

// but is goodSCP with one case answered by a status.
func but(kind string, status int) scp {
	return func(k, uid string) (*int, result.DIMSEInfo) {
		if k == kind {
			return ip(status), result.DIMSEInfo{}
		}
		return goodSCP(k, uid)
	}
}

// mute is goodSCP without an answer to one case.
func mute(kind string) scp {
	return func(k, uid string) (*int, result.DIMSEInfo) {
		if k == kind {
			return nil, result.DIMSEInfo{}
		}
		return goodSCP(k, uid)
	}
}

// simulate is the worker's record of q against an SCP.
func simulate(q engine.MppsRequest, answer scp) engine.MppsResult {
	a := exch(1, "dimse", engine.OpAssociate, result.ExchangeCompleted)
	a.Association = &result.AssociationInfo{Result: "accepted", Released: true}
	r := engine.MppsResult{Associated: true, References: len(q.Files), Exchanges: []result.Exchange{a}}
	send := func(kind, op, uid string) *int {
		r.Sent = append(r.Sent, kind)
		n := len(r.Sent)
		out := exch(len(r.Exchanges)+1, "dimse", op, result.ExchangeCompleted)
		out.Direction, out.DIMSE = result.DirOut, &result.DIMSEInfo{MessageID: n, SOPClassUID: engine.MPPSClass, SOPInstanceUID: uid}
		in := exch(len(r.Exchanges)+2, "dimse", op, result.ExchangeCompleted)
		in.Direction = result.DirIn
		st, d := answer(kind, uid)
		if st == nil {
			in.Outcome, in.Error = result.ExchangeError, &result.Problem{Kind: result.ProblemTimeout, Message: "no response"}
		} else {
			d.MessageID, d.Status = n, statusText(st)
			in.DIMSE, in.DIMSEStatus = &d, d.Status
		}
		r.Exchanges = append(r.Exchanges, out, in)
		return st
	}
	func() {
		if q.Phase == engine.MppsCleanup {
			for _, u := range q.Cleanup {
				if send(engine.MppsCleanupSet, engine.OpSet, u) == nil {
					return
				}
			}
			return
		}
		if q.Phase != engine.MppsFinish && !engine.Performed(send(engine.MppsCreate, engine.OpCreate, q.UID)) || q.Phase == engine.MppsStart {
			return
		}
		if q.Refusals && (send(engine.MppsDuplicate, engine.OpCreate, q.UID) == nil || send(engine.MppsNotInProgress, engine.OpCreate, q.WrongUID) == nil) {
			return
		}
		if engine.Performed(send(engine.MppsFinal, engine.OpSet, q.UID)) && q.Refusals {
			send(engine.MppsAfterFinal, engine.OpSet, q.UID)
		}
	}()
	if r.Exchanges[len(r.Exchanges)-1].Error == nil {
		r.Exchanges = append(r.Exchanges, exch(len(r.Exchanges)+1, "dimse", engine.OpRelease, result.ExchangeCompleted))
	}
	return r
}

func mppsSrc(steps ...string) string {
	return "name: q\ntarget: t\nsteps:\n  - {" + strings.Join(steps, "}\n  - {") + "}\n"
}

const oneMPPS = "id: m, type: mpps"

// runMpps runs a plan against an SCP and returns the requests the worker got.
func runMpps(t *testing.T, src string, answer scp, f *fake) (*result.Run, []engine.MppsRequest) {
	t.Helper()
	if f == nil {
		f = &fake{}
	}
	var qs []engine.MppsRequest
	if f.mppsFn == nil {
		f.mppsFn = func(q engine.MppsRequest) (engine.MppsResult, error) {
			qs = append(qs, q)
			return simulate(q, answer), nil
		}
	}
	return run(t, f, setup(t, src), lab()), qs
}

// Verifies: DVT-SRS-196, DVT-SRS-198, DVT-SRS-220, DVT-SRS-222
func TestMppsPassAndEvidence(t *testing.T) {
	r, qs := runMpps(t, mppsSrc(oneMPPS), goodSCP, nil)
	s := r.Steps[0]
	if s.Verdict != result.Pass || len(qs) != 1 || qs[0].Phase != engine.MppsBoth || qs[0].Final != "COMPLETED" || !qs[0].Refusals {
		t.Fatalf("%s %v %+v", s.Verdict, s.Messages, qs)
	}
	m := s.Evidence.MPPS
	if m.SOPInstanceUID != qs[0].UID || m.Final != "COMPLETED" || m.References != 0 || len(m.Refusals) != 3 || len(m.LeftOpen) != 0 || s.Details != nil {
		t.Fatalf("%+v, details %v", m, s.Details)
	}
	for _, x := range m.Refusals {
		if !x.Credited || x.Status != x.ExpectedStatus {
			t.Errorf("%+v", x)
		}
	}
	html, err1 := report.HTML(r)
	junit, err2 := report.JUnit(r)
	js, err3 := json.Marshal(r)
	if err1 != nil || err2 != nil || err3 != nil {
		t.Fatal(err1, err2, err3)
	}
	for name, b := range map[string][]byte{"HTML": html, "JUnit": junit} {
		text := strings.ReplaceAll(strings.ReplaceAll(string(b), "&#39;", "'"), "&apos;", "'")
		for _, want := range []string{result.WorkflowStatement, result.MPPSStatement, "N-CREATE (out)", "N-CREATE (in)", "N-SET (out)", "N-SET (in)",
			"mpps.create", "mpps.final", "mpps.refused.duplicate", "mpps.refused.not_in_progress", "mpps.refused.after_final", "0x0111", "0x0106", "0x0110", m.SOPInstanceUID} {
			if !strings.Contains(text, want) {
				t.Errorf("%s report lacks %q", name, want)
			}
		}
	}
	if !strings.Contains(string(js), `"mpps":{"sop_instance_uid":`) || !strings.Contains(string(js), `"error_id":42768`) {
		t.Error("JSON lacks the mpps evidence or the Error ID")
	}
}

// Verifies: DVT-SRS-221, DVT-SRS-222, DVT-SRS-223
func TestMppsVerdicts(t *testing.T) {
	uid := func(kind string, d result.DIMSEInfo) scp {
		return func(k, u string) (*int, result.DIMSEInfo) {
			st, a := goodSCP(k, u)
			if k == kind {
				a.SOPInstanceUID, a.SOPClassUID = d.SOPInstanceUID, d.SOPClassUID
			}
			return st, a
		}
	}
	for name, c := range map[string]struct {
		scp     scp
		want    string // failedIDs
		verdict result.Verdict
		credits int
	}{
		"correct":                       {goodSCP, "", result.Pass, 3},
		"create refused":                {but("create", 0x0110), "fail:mpps.create", result.Fail, 0},
		"create pending":                {but("create", 0xFF00), "fail:mpps.create", result.Fail, 0},
		"final refused":                 {but("final", 0x0112), "fail:mpps.final", result.Fail, 0},
		"create with warning":           {but("create", 0x0116), "warn:mpps.create", result.PassWithWarnings, 3},
		"create attribute list warning": {but("create", 0x0107), "warn:mpps.create", result.PassWithWarnings, 3},
		"final with warning":            {but("final", 0xB000), "warn:mpps.final", result.PassWithWarnings, 3},
		"another UID on create":         {uid("create", result.DIMSEInfo{SOPInstanceUID: "1.2.3"}), "fail:mpps.response_uid", result.Fail, 3},
		"another UID on final":          {uid("final", result.DIMSEInfo{SOPInstanceUID: "1.2.3"}), "fail:mpps.response_uid", result.Fail, 3},
		"another class on final":        {uid("final", result.DIMSEInfo{SOPClassUID: "1.2.3"}), "fail:mpps.response_uid", result.Fail, 3},
		"no UID in the response":        {uid("create", result.DIMSEInfo{}), "", result.Pass, 3},
		"duplicate accepted":            {but("duplicate", 0), "fail:mpps.refused.duplicate", result.Fail, 2},
		"duplicate with warning":        {but("duplicate", 0x0107), "fail:mpps.refused.duplicate", result.Fail, 2},
		"after final accepted":          {but("after_final", 0), "fail:mpps.refused.after_final", result.Fail, 2},
		"duplicate, other status":       {but("duplicate", 0x0110), "warn:mpps.refused.duplicate", result.PassWithWarnings, 3},
		"not in progress, 0x0110":       {but("not_in_progress", 0x0110), "warn:mpps.refused.not_in_progress", result.PassWithWarnings, 3},
		"not in progress, 0xC001":       {but("not_in_progress", 0xC001), "warn:mpps.refused.not_in_progress", result.PassWithWarnings, 3},
		"after final, no Error ID":      {but("after_final", 0x0110), "warn:mpps.refused.after_final", result.PassWithWarnings, 3},
		"after final, other status":     {but("after_final", 0x0106), "warn:mpps.refused.after_final", result.PassWithWarnings, 3},
		"no answer after final":         {mute("after_final"), "fail:mpps.refused.after_final,problem:timeout", result.Fail, 2},
		"refuses everything":            {func(string, string) (*int, result.DIMSEInfo) { return ip(0x0110), result.DIMSEInfo{} }, "fail:mpps.create", result.Fail, 0},
	} {
		r, _ := runMpps(t, mppsSrc(oneMPPS), c.scp, nil)
		s := r.Steps[0]
		got := strings.TrimSuffix(strings.ReplaceAll(failedIDs(s.Evidence), "warn:mpps.cleanup", ""), ",")
		if got != c.want || s.Verdict != c.verdict {
			t.Errorf("%s: %s %q, want %s %q (%v)", name, s.Verdict, got, c.verdict, c.want, s.Messages)
		}
		n := 0
		for _, x := range s.Evidence.MPPS.Refusals {
			if x.Credited {
				n++
			}
		}
		if n != c.credits {
			t.Errorf("%s: %d refusals credited, want %d", name, n, c.credits)
		}
	}
}

// A target that refuses the valid N-SET gets no credit for its refusals.
// Verifies: DVT-SRS-223
func TestMppsNoCreditWithoutValidRequests(t *testing.T) {
	r, _ := runMpps(t, mppsSrc(oneMPPS), but("final", 0x0110), nil)
	ev := r.Steps[0].Evidence
	if len(ev.MPPS.Refusals) != 2 {
		t.Fatalf("%+v", ev.MPPS.Refusals)
	}
	for _, a := range ev.Assertions {
		if strings.HasPrefix(a.ID, "mpps.refused.") {
			t.Errorf("%s is reported as %s", a.ID, a.Outcome)
		}
	}
}

// Verifies: DVT-SRS-225
func TestMppsCleanup(t *testing.T) {
	and := func(a, b scp, kind string) scp { // b answers kind, a the rest
		return func(k, uid string) (*int, result.DIMSEInfo) {
			if k == kind {
				return b(k, uid)
			}
			return a(k, uid)
		}
	}
	finalState := func(string, string) (*int, result.DIMSEInfo) {
		return ip(0x0110), result.DIMSEInfo{ErrorID: aid(0xA710)}
	}
	const own, wrong = "own", "wrong"
	for name, c := range map[string]struct {
		scp     scp
		cleaned []string
		left    []string
	}{
		"nothing to do":                   {goodSCP, nil, nil},
		"create refused":                  {but("create", 0x0110), nil, nil},
		"final refused":                   {but("final", 0x0110), []string{own}, nil},
		"final not answered":              {mute("final"), []string{own}, nil},
		"create not answered":             {mute("create"), []string{own}, nil},
		"duplicate not answered":          {mute("duplicate"), []string{own}, nil},
		"wrong request accepted":          {but("not_in_progress", 0), []string{wrong}, nil},
		"wrong request not answered":      {mute("not_in_progress"), []string{own, wrong}, nil},
		"clean-up refused":                {and(but("final", 0x0110), but("cleanup", 0x0110), "cleanup"), []string{own}, []string{own}},
		"clean-up not answered":           {and(mute("not_in_progress"), mute("cleanup"), "cleanup"), []string{own, wrong}, []string{own, wrong}},
		"clean-up: no such instance":      {and(mute("create"), but("cleanup", 0x0112), "cleanup"), []string{own}, nil},
		"clean-up: already a final state": {and(but("final", 0x0110), finalState, "cleanup"), []string{own}, nil},
	} {
		r, qs := runMpps(t, mppsSrc(oneMPPS), c.scp, nil)
		s := r.Steps[0]
		uids := func(names []string) string {
			return strings.NewReplacer(own, qs[0].UID, wrong, qs[0].WrongUID).Replace(strings.Join(names, ","))
		}
		var cleaned string
		if len(qs) > 1 {
			cleaned = strings.Join(qs[1].Cleanup, ",")
		}
		if len(qs) > 2 || cleaned != uids(c.cleaned) || strings.Join(s.Evidence.MPPS.LeftOpen, ",") != uids(c.left) {
			t.Errorf("%s: %d calls, cleaned %q, left open %v", name, len(qs), cleaned, s.Evidence.MPPS.LeftOpen)
		}
		if (len(c.cleaned) > 0) != (s.Verdict == result.Fail) && name != "create refused" {
			t.Errorf("%s: %s", name, s.Verdict)
		}
	}
}

// Without a usable worker result nothing is known, so both instances are
// cleaned up and the step fails.
// Verifies: DVT-SRS-225
func TestMppsWorkerFailure(t *testing.T) {
	for name, first := range map[string]func(engine.MppsRequest) (engine.MppsResult, error){
		"crash": func(engine.MppsRequest) (engine.MppsResult, error) {
			return engine.MppsResult{}, errors.New("worker crashed")
		},
		"other instance": func(q engine.MppsRequest) (engine.MppsResult, error) {
			r := simulate(q, goodSCP)
			r.Exchanges[1].DIMSE.SOPInstanceUID = "1.2.3"
			return r, nil
		},
		"refusal left out": func(q engine.MppsRequest) (engine.MppsResult, error) {
			q.Refusals = false
			return simulate(q, goodSCP), nil
		},
		"last request left out": func(q engine.MppsRequest) (engine.MppsResult, error) {
			r := simulate(q, goodSCP)
			n := len(r.Exchanges)
			r.Sent, r.Exchanges = r.Sent[:len(r.Sent)-1], append(r.Exchanges[:n-3:n-3], r.Exchanges[n-1])
			r.Exchanges[n-3].Seq = n - 2
			return r, nil
		},
		"reference left out": func(q engine.MppsRequest) (engine.MppsResult, error) {
			r := simulate(q, goodSCP)
			r.References++
			return r, nil
		},
		"status and details differ": func(q engine.MppsRequest) (engine.MppsResult, error) {
			r := simulate(q, goodSCP)
			r.Exchanges[2].DIMSEStatus = "0x0116"
			return r, nil
		},
	} {
		var qs []engine.MppsRequest
		f := &fake{mppsFn: func(q engine.MppsRequest) (engine.MppsResult, error) {
			qs = append(qs, q)
			if len(qs) == 1 {
				return first(q)
			}
			return simulate(q, goodSCP), nil
		}}
		r, _ := runMpps(t, mppsSrc(oneMPPS), nil, f)
		s := r.Steps[0]
		if s.Verdict != result.Fail || problemKinds(s.Evidence) != result.ProblemEngine || len(qs) != 2 || strings.Join(qs[1].Cleanup, ",") != qs[0].UID+","+qs[0].WrongUID {
			t.Errorf("%s: %s, %d calls, %v", name, s.Verdict, len(qs), s.Messages)
		}
	}
}

const startFinish = "id: a, type: mpps, phase: start}\n  - {id: st, type: store, files: [\"fx/*.dcm\"]}\n  - {id: z, type: mpps, phase: finish, start: a"

// Verifies: DVT-SRS-220, DVT-SRS-224, DVT-SRS-225
func TestMppsPhases(t *testing.T) {
	r, qs := runMpps(t, mppsSrc(startFinish), goodSCP, nil)
	if r.Verdict != result.Pass || len(qs) != 2 || qs[0].Phase != "start" || qs[1].Phase != "finish" || qs[0].UID != qs[1].UID || len(qs[0].Files) != 0 {
		t.Fatalf("%s %+v", r.Verdict, qs)
	}
	if len(qs[1].Files) != 2 || qs[1].Files[0].Instance != "1.2.a.dcm" || qs[1].Files[1].Instance != "1.2.b.dcm" || qs[1].Order.PatientID != qs[0].Order.PatientID {
		t.Errorf("finish: %+v", qs[1])
	}
	if r.Steps[0].Evidence.MPPS.Final != "" || r.Steps[2].Evidence.MPPS.References != 2 {
		t.Errorf("%+v %+v", r.Steps[0].Evidence.MPPS, r.Steps[2].Evidence.MPPS)
	}
	// Only what the target accepted is referenced.
	f := &fake{storeFn: func(files []string) engine.StoreResult {
		return engine.StoreResult{Associated: true, Files: []engine.StoreFile{
			{File: files[0], Status: ip(0), SOPInstanceUID: "1.2.1", StudyInstanceUID: "9", SeriesInstanceUID: "9.1"},
			{File: files[1], Status: ip(0xA700), SOPInstanceUID: "1.2.2", StudyInstanceUID: "9", SeriesInstanceUID: "9.1"}}}
	}}
	if _, qs = runMpps(t, mppsSrc(startFinish), goodSCP, f); len(qs[1].Files) != 1 || qs[1].Files[0].Instance != "1.2.1" || qs[1].Files[0].Series != "9.1" {
		t.Errorf("refused instance referenced: %+v", qs[1].Files)
	}
	_, qs = runMpps(t, mppsSrc("id: st, type: store, files: [\"fx/*.dcm\"]", oneMPPS+", from_store: false"), goodSCP, nil)
	if len(qs[0].Files) != 0 || !strings.HasPrefix(qs[0].Order.StudyInstanceUID, runtimeArc+".") {
		t.Errorf("from_store: false: %+v", qs[0])
	}
	_, qs = runMpps(t, mppsSrc("id: st, type: store, files: [\"fx/*.dcm\"]", oneMPPS), goodSCP, nil)
	if len(qs[0].Files) != 2 || qs[0].Order.StudyInstanceUID != "9.9" {
		t.Errorf("the step does not belong to the stored study: %+v", qs[0])
	}
	// The start step was refused: the finish step sends nothing.
	r, qs = runMpps(t, mppsSrc(startFinish), but("create", 0x0110), nil)
	if len(qs) != 1 || r.Steps[0].Verdict != result.Fail || r.Steps[2].Verdict != result.Fail || problemKinds(r.Steps[2].Evidence) != result.ProblemConfig {
		t.Errorf("after a refused start: %d calls, %v", len(qs), r.Steps[2].Messages)
	}
}

// Verifies: DVT-SRS-225
func TestMppsUnfinishedStart(t *testing.T) {
	r, qs := runMpps(t, mppsSrc("id: a, type: mpps, phase: start"), goodSCP, nil)
	s := r.Steps[0]
	if s.Verdict != result.Pass || len(qs) != 2 || strings.Join(qs[1].Cleanup, "") != qs[0].UID || !strings.Contains(strings.Join(s.Messages, " "), "2 assertion(s) checked") {
		t.Errorf("%s %+v %v", s.Verdict, qs, s.Messages)
	}
	r, qs = runMpps(t, mppsSrc("id: a, type: mpps, phase: start"), but("cleanup", 0x0110), nil)
	if s = r.Steps[0]; r.Verdict != result.PassWithWarnings || failedIDs(s.Evidence) != "warn:mpps.cleanup" || strings.Join(s.Evidence.MPPS.LeftOpen, "") != qs[0].UID {
		t.Errorf("%s %v", r.Verdict, s.Messages)
	}
	// Cancelled between start and finish: the clean-up still runs.
	ctx, cancel := context.WithCancel(context.Background())
	var phases []string
	f := &fake{mppsFn: func(q engine.MppsRequest) (engine.MppsResult, error) {
		phases = append(phases, q.Phase)
		cancel()
		return simulate(q, goodSCP), nil
	}}
	rn := &Runner{Engines: f, WorkDir: t.TempDir(), Version: "test", TestIDs: DefaultTestIDs(), DataDir: t.TempDir()}
	r = rn.Run(ctx, "id", setup(t, mppsSrc(startFinish)), lab(), nil)
	if strings.Join(phases, ",") != "start,cleanup" || r.Verdict != result.Fail || r.Steps[2].Status != result.StepNotRun || len(r.Steps[0].Evidence.MPPS.LeftOpen) != 0 {
		t.Errorf("cancelled: %v %s %+v", phases, r.Verdict, r.Steps)
	}
}

// Verifies: DVT-SRS-190
func TestMppsLabOnly(t *testing.T) {
	for _, class := range []string{store.Production, ""} {
		f := &fake{}
		tg := lab()
		tg.Class = class
		r := run(t, f, setup(t, mppsSrc(oneMPPS, startFinish)), tg)
		for _, i := range []int{0, 1, 3} {
			if s := r.Steps[i]; s.Status != result.StepFailed || problemKinds(s.Evidence) != result.ProblemGuard || !strings.Contains(strings.Join(s.Messages, " "), "class lab") {
				t.Errorf("class %q, step %s: %s %v", class, s.ID, s.Status, s.Messages)
			}
		}
		if len(f.calls) != 0 {
			t.Errorf("class %q: calls %v", class, f.calls)
		}
	}
}

// Verifies: DVT-SRS-193
func TestMppsSyntheticValues(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 2; i++ {
		_, qs := runMpps(t, mppsSrc(oneMPPS, "id: n, type: mpps"), goodSCP, nil)
		for _, q := range qs {
			if !hasMarker(q.Order.PatientName) || !strings.HasPrefix(q.Order.PatientID, "TEST-") || len(q.PPSID) > 16 {
				t.Errorf("%+v", q)
			}
			for _, u := range []string{q.UID, q.WrongUID, q.SeriesUID, q.Order.StudyInstanceUID} {
				if seen[u] || !strings.HasPrefix(u, "1.3.6.1.4.1.67686.9.3.1000.") || !plan.ValidUID(u) { // the arc of QMS-REG-001
					t.Errorf("UID %s: used before %t", u, seen[u])
				}
				seen[u] = true
			}
		}
	}
	if len(seen) != 16 {
		t.Errorf("%d UIDs", len(seen))
	}
	for i := 0; i < 5000; i++ {
		if u := DefaultTestIDs().newUID(); seen[u] || !plan.ValidUID(u) || len(u) > 64 {
			t.Fatal(u)
		} else {
			seen[u] = true
		}
	}
	for name, want := range map[string]bool{"LIBREDVT^A": true, "libredvt ^A": true, "LIBREDVT": true, "LIBREDVTX^A": false, "DOE^LIBREDVT": false, "": false, "DOE=LIBREDVT": false} {
		if hasMarker(name) != want {
			t.Errorf("marker in %q: %t", name, !want)
		}
	}
}

// Verifies: DVT-SRS-194
func TestMppsFromWorklist(t *testing.T) {
	order := func(name, acc, sps string) *engine.WorkOrder {
		return &engine.WorkOrder{PatientName: name, PatientID: "P-" + acc, AccessionNumber: acc, SPSID: sps, StudyInstanceUID: "1.2." + sps, Modality: "CT"}
	}
	marked, second, real := order("LIBREDVT^A", "A1", "1"), order("libredvt^B", "A2", "2"), order("DOE^JANE", "A3", "3")
	noStudy := order("LIBREDVT^C", "A4", "4")
	noStudy.StudyInstanceUID = ""
	for name, c := range map[string]struct {
		items []*engine.WorkOrder
		sel   string
		want  string // Patient ID that is sent; "" fails with nothing sent
	}{
		"one marked item":         {[]*engine.WorkOrder{marked}, "", "P-A1"},
		"one marked, one not":     {[]*engine.WorkOrder{real, marked}, "", "P-A1"},
		"only unmarked":           {[]*engine.WorkOrder{real}, "", ""},
		"unmarked selected":       {[]*engine.WorkOrder{real, marked}, ", item: {accession_number: A3}", ""},
		"two marked":              {[]*engine.WorkOrder{marked, second}, "", ""},
		"two marked, by number":   {[]*engine.WorkOrder{marked, second}, ", item: {accession_number: A2}", "P-A2"},
		"two marked, by step ID":  {[]*engine.WorkOrder{marked, second}, ", item: {sps_id: \"1\"}", "P-A1"},
		"selected item not there": {[]*engine.WorkOrder{marked}, ", item: {sps_id: \"9\"}", ""},
		"no study":                {[]*engine.WorkOrder{noStudy}, "", ""},
	} {
		orders := true
		f := &fake{mwl: func(q engine.MwlRequest) engine.MwlResult {
			orders = q.Orders
			r := mwlOK(q, len(c.items))
			for i := range r.Items {
				r.Items[i].Order = c.items[i]
			}
			return r
		}}
		r, qs := runMpps(t, mppsSrc("id: w, type: mwl, "+mwlFields+"min_items: 1", oneMPPS+", from_worklist: w"+c.sel), goodSCP, f)
		s := r.Steps[1]
		if !orders {
			t.Errorf("%s: the query did not ask for orders", name)
		}
		if c.want == "" && (len(qs) != 0 || s.Verdict != result.Fail || problemKinds(s.Evidence) != result.ProblemConfig || strings.Contains(strings.Join(s.Messages, " "), "DOE")) {
			t.Errorf("%s: sent %+v, %s %v", name, qs, s.Verdict, s.Messages)
		}
		if c.want != "" && (len(qs) != 1 || qs[0].Order.PatientID != c.want || s.Verdict != result.Pass) {
			t.Errorf("%s: sent %+v, %v", name, qs, s.Messages)
		}
	}
	// A worklist step that failed is not built on.
	f := &fake{mwl: func(q engine.MwlRequest) engine.MwlResult {
		r := mwlOK(q, 1)
		r.Items[0].Order = marked
		mwlAttr(&r, 0, "PatientID").Empty = true
		return r
	}}
	r, qs := runMpps(t, mppsSrc("id: w, type: mwl, "+mwlFields+"min_items: 1", oneMPPS+", from_worklist: w"), goodSCP, f)
	if r.Steps[0].Status != result.StepFailed || len(qs) != 0 || r.Steps[1].Verdict != result.Fail {
		t.Errorf("after a failed worklist: %+v %v", qs, r.Steps[1].Messages)
	}
	// Orders are asked for only when a step uses them, and never missing then.
	for _, uses := range []bool{false, true} {
		src := mppsSrc("id: w, type: mwl, " + mwlFields + "min_items: 1")
		if uses {
			src = mppsSrc("id: w, type: mwl, "+mwlFields+"min_items: 1", oneMPPS+", from_worklist: w")
		}
		var asked bool
		f := &fake{mwl: func(q engine.MwlRequest) engine.MwlResult { asked = q.Orders; return mwlOK(q, 1) }}
		r, _ := runMpps(t, src, goodSCP, f)
		if asked != uses || (r.Steps[0].Status == result.StepPassed) == uses {
			t.Errorf("used %t: asked %t, %s", uses, asked, r.Steps[0].Status)
		}
	}
}

// An order nobody asked for, above all one of a production target, is an
// engine error and is not kept.
// Verifies: DVT-SRS-192
func TestMwlOrderNotAskedFor(t *testing.T) {
	for _, class := range []string{store.Production, store.Lab} {
		s, r, _ := runMwl(t, mwlFields+"min_items: 1", class, 1, func(r *engine.MwlResult) {
			r.Items[0].Order = &engine.WorkOrder{PatientName: "ZQX^NAME"}
		})
		b, err := json.Marshal(r)
		if err != nil || problemKinds(s.Evidence) != result.ProblemEngine || strings.Contains(string(b), "ZQX") {
			t.Errorf("%s: %s %v", class, s.Status, s.Messages)
		}
	}
}

// Verifies: DVT-SRS-220
func TestMppsNoAssociation(t *testing.T) {
	f := &fake{mppsFn: func(q engine.MppsRequest) (engine.MppsResult, error) {
		a := exch(1, "dimse", engine.OpAssociate, result.ExchangeRefused)
		a.Association = &result.AssociationInfo{Result: "rejected"}
		return engine.MppsResult{Exchanges: []result.Exchange{a}}, nil
	}}
	r, _ := runMpps(t, mppsSrc(oneMPPS), nil, f)
	if s := r.Steps[0]; s.Verdict != result.Fail || failedIDs(s.Evidence) != "fail:mpps.association" || len(f.calls) != 1 {
		t.Errorf("%s %v %v", s.Verdict, f.calls, s.Messages)
	}
}
