//go:build engines

// MPPS positive controls with the real Python worker (pynetdicom) against
// LibreDVT's Go test peer, which has its own reader. Runs in the LibreDVT
// test image only. Synthetic data only.

package runner

import (
	"crypto/tls"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/mulcahyio/libre-rws/modules/dvt/internal/engine"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/fakepeer"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/result"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/store"
)

func mppsPeer(change func(fakepeer.NMessage, *fakepeer.NReply) *fakepeer.NReply) fakepeer.Script {
	good := fakepeer.MPPSSCP(map[string]string{})
	return fakepeer.Script{MPPS: func(m fakepeer.NMessage) *fakepeer.NReply {
		r := good(m)
		if change != nil {
			r = change(m, r)
		}
		return r
	}}
}

func realMpps(t *testing.T, src string, s fakepeer.Script) (*result.Run, *fakepeer.Peer, []fakepeer.NMessage) {
	t.Helper()
	p := startPeer(t, nil, s)
	r := runReal(t, strings.Replace(src, "target: t\n", "target: t\ntimeout: 2s\n", 1), peerTarget(p, nil), engine.SCP{})
	var ms []fakepeer.NMessage
	for _, c := range p.Conns() {
		ms = append(ms, c.NMessages...)
	}
	return r, p, ms
}

func flat(t *testing.T, m fakepeer.NMessage) []fakepeer.Flat {
	t.Helper()
	fs, err := fakepeer.Flatten(m.Data)
	if err != nil {
		t.Fatal(err)
	}
	return fs
}

func tagList(fs []fakepeer.Flat) []string {
	seen := map[string]bool{}
	var out []string
	for _, f := range fs {
		if k := fmt.Sprintf("%08X", f.Tag); !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

func value(t *testing.T, fs []fakepeer.Flat, tag uint32) string {
	t.Helper()
	v := fakepeer.Values(fs, tag)
	if len(v) != 1 {
		t.Errorf("%08X: %d values", tag, len(v))
		return ""
	}
	return v[0]
}

// The messages hold what PS3.4 Table F.7.2-1 requires, and the N-SET
// nothing the table does not allow there.
// Verifies: DVT-SRS-220, DVT-SRS-222, DVT-SRS-193, DVT-SRS-227
func TestRealMppsMessages(t *testing.T) {
	for _, final := range []string{"COMPLETED", "DISCONTINUED"} {
		r, p, ms := realMpps(t, mppsSrc(oneMPPS+", final: "+strings.ToLower(final)), mppsPeer(nil))
		if r.Verdict != result.Pass || len(p.Conns()) != 1 || len(ms) != 5 {
			t.Fatalf("%s: %s, %d messages: %s", final, r.Verdict, len(ms), msgs(r))
		}
		if rq := p.Conns()[0].RQ; len(rq.Contexts) != 1 || rq.Contexts[0].AbstractSyntax != fakepeer.MPPSClass {
			t.Errorf("contexts %+v", rq.Contexts)
		}
		uid := r.Steps[0].Evidence.MPPS.SOPInstanceUID
		var fs [][]fakepeer.Flat
		for i, m := range ms {
			fs = append(fs, flat(t, m))
			if m.Class != fakepeer.MPPSClass || m.ID != uint16(i+1) || (m.UID == uid) == (i == 2) || !strings.HasPrefix(m.UID, runtimeArc+".") {
				t.Errorf("message %d: %+v", i+1, m)
			}
		}
		create := []string{"00080050", "00080060", "00081032", "00081110", "00081120", "00100010", "00100020", "00100030", "00100040",
			"0020000D", "00200010", "00321060", "00400007", "00400008", "00400009", "00400241", "00400242", "00400243", "00400244", "00400245",
			"00400250", "00400251", "00400252", "00400253", "00400254", "00400255", "00400260", "00400270", "00400340", "00401001"}
		set := []string{"00080054", "0008103E", "00081050", "00081070", "00081140", "00181030", "0020000E", "00400220", "00400250", "00400251", "00400252", "00400340"}
		for i, want := range [][]string{create, create, create, set, set} {
			if got := tagList(fs[i]); !reflect.DeepEqual(got, want) {
				t.Errorf("%s message %d: attributes %v, want %v", final, i+1, got, want)
			}
		}
		for _, tag := range []uint32{0x00080060, 0x0020000D, 0x00400241, 0x00400244, 0x00400245, 0x00400252, 0x00400253, 0x00100010, 0x00100020} {
			if value(t, fs[0], tag) == "" {
				t.Errorf("%08X is empty in the N-CREATE", tag)
			}
		}
		for _, tag := range []uint32{0x00181030, 0x0020000E, 0x00400250, 0x00400251} { // Type 1 in the final state
			if value(t, fs[3], tag) == "" {
				t.Errorf("%08X is empty in the final N-SET", tag)
			}
		}
		other := map[string]string{"COMPLETED": "DISCONTINUED", "DISCONTINUED": "COMPLETED"}[final]
		for i, want := range []string{"IN PROGRESS", "IN PROGRESS", "COMPLETED", final, other} {
			if got := value(t, fs[i], 0x00400252); got != want {
				t.Errorf("message %d: status %q, want %q", i+1, got, want)
			}
		}
		// The wrong requests differ from a valid one in the thing they test only.
		if !reflect.DeepEqual(fs[0], fs[1]) {
			t.Error("the duplicate N-CREATE is not a copy of the first")
		}
		fs[2][indexOf(fs[2], 0x00400252)].Value = "IN PROGRESS"
		if !reflect.DeepEqual(fs[0], fs[2]) {
			t.Error("the N-CREATE that is not IN PROGRESS differs in more than its status")
		}
		for _, tag := range []uint32{0x00100020, 0x00080050, 0x00200010} { // DVT-SRS-227
			if got := value(t, fs[0], tag); got != "TEST-00000001" || got != r.Steps[0].Evidence.MPPS.TestID {
				t.Errorf("%08X: %q, not the step's test ID", tag, got)
			}
		}
		if value(t, fs[0], 0x00100010) != "LIBREDVT^TEST" {
			t.Error("no test marker")
		}
	}
	_, _, ms := realMpps(t, mppsSrc(oneMPPS+", refusals: false"), mppsPeer(nil))
	if len(ms) != 2 || !ms[0].Create || ms[1].Create {
		t.Errorf("refusals: false sent %d messages", len(ms))
	}
}

func indexOf(fs []fakepeer.Flat, tag uint32) int {
	for i, f := range fs {
		if f.Tag == tag {
			return i
		}
	}
	panic(tag)
}

// Verifies: DVT-SRS-221, DVT-SRS-222, DVT-SRS-223, DVT-SRS-225
func TestRealMppsPositiveControls(t *testing.T) {
	// change the answer to the n-th message of the run
	nth := func(n int, f func(r *fakepeer.NReply) *fakepeer.NReply) func(fakepeer.NMessage, *fakepeer.NReply) *fakepeer.NReply {
		i := 0
		return func(_ fakepeer.NMessage, r *fakepeer.NReply) *fakepeer.NReply {
			if i++; i == n {
				return f(r)
			}
			return r
		}
	}
	status := func(st uint16) func(*fakepeer.NReply) *fakepeer.NReply {
		return func(*fakepeer.NReply) *fakepeer.NReply { return &fakepeer.NReply{Status: st} }
	}
	none := func(*fakepeer.NReply) *fakepeer.NReply { return nil }
	edit := func(f func(*fakepeer.NReply)) func(*fakepeer.NReply) *fakepeer.NReply {
		return func(r *fakepeer.NReply) *fakepeer.NReply { f(r); return r }
	}
	for name, c := range map[string]struct {
		n        int
		answer   func(*fakepeer.NReply) *fakepeer.NReply
		abort    bool
		want     string // failedIDs
		verdict  result.Verdict
		messages int // sent in all, with the clean-up
	}{
		"0x0110 on N-CREATE":      {1, status(0x0110), false, "fail:mpps.create", result.Fail, 1},
		"0x0116 on N-CREATE":      {1, status(0x0116), false, "warn:mpps.create", result.PassWithWarnings, 5},
		"no answer to N-CREATE":   {1, none, false, "fail:mpps.create,problem:timeout", result.Fail, 2},
		"closed after N-CREATE":   {1, none, true, "fail:mpps.create,problem:connection_closed", result.Fail, 2},
		"another UID":             {1, edit(func(r *fakepeer.NReply) { r.UID = "1.2.3" }), false, "fail:mpps.response_uid", result.Fail, 5},
		"another message ID":      {1, edit(func(r *fakepeer.NReply) { r.ID = 77 }), false, "problem:protocol", result.Fail, 2},
		"N-SET response":          {1, edit(func(r *fakepeer.NReply) { r.Command = 0x8120 }), false, "problem:protocol", result.Fail, 2},
		"no status":               {1, edit(func(r *fakepeer.NReply) { r.NoStatus = true }), false, "fail:mpps.create,problem:connection_closed", result.Fail, 2},
		"duplicate accepted":      {2, status(0), false, "fail:mpps.refused.duplicate", result.Fail, 5},
		"completed accepted":      {3, status(0), false, "fail:mpps.refused.not_in_progress", result.Fail, 6},
		"completed, 0x0110":       {3, status(0x0110), false, "warn:mpps.refused.not_in_progress", result.PassWithWarnings, 5},
		"0x0112 on N-SET":         {4, status(0x0112), false, "fail:mpps.final", result.Fail, 5},
		"no answer to N-SET":      {4, none, false, "fail:mpps.final,problem:timeout", result.Fail, 5},
		"after final accepted":    {5, status(0), false, "fail:mpps.refused.after_final", result.Fail, 5},
		"after final, no ErrorID": {5, status(0x0110), false, "warn:mpps.refused.after_final", result.PassWithWarnings, 5},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := mppsPeer(nth(c.n, c.answer))
			s.MPPSAbort = c.abort
			r, p, ms := realMpps(t, mppsSrc(oneMPPS), s)
			ev := r.Steps[0].Evidence
			got := failedIDs(ev)
			if strings.HasPrefix(c.want, "problem:protocol") { // the valid request has no usable answer either
				got = strings.TrimPrefix(got, "fail:mpps.create,")
			}
			if got != c.want || r.Verdict != c.verdict || len(ms) != c.messages {
				t.Fatalf("%s %q, %d messages; want %s %q, %d: %s", r.Verdict, got, len(ms), c.verdict, c.want, c.messages, msgs(r))
			}
			if len(ev.MPPS.LeftOpen) != 0 {
				t.Errorf("left open: %v", ev.MPPS.LeftOpen)
			}
			if len(p.Conns()) == 2 { // the clean-up
				last := ms[len(ms)-1]
				if last.Create || value(t, flat(t, last), 0x00400252) != "DISCONTINUED" || !strings.Contains(fmt.Sprint(ev.Assertions), "mpps.cleanup") {
					t.Errorf("clean-up %+v", last)
				}
			}
		})
	}
}

// Verifies: DVT-SRS-190
func TestRealMppsProductionSendsNothing(t *testing.T) {
	p := startPeer(t, nil, mppsPeer(nil))
	tg := peerTarget(p, nil)
	tg.Class = store.Production
	r := runReal(t, mppsSrc(oneMPPS), tg, engine.SCP{})
	if r.Verdict != result.Fail || len(p.Conns()) != 0 {
		t.Errorf("%s, %d connections", r.Verdict, len(p.Conns()))
	}
}

// Verifies: DVT-SRS-220
func TestRealMppsNoContext(t *testing.T) {
	s := mppsPeer(nil)
	s.Contexts = func(fakepeer.RQContext) fakepeer.ContextReply { return fakepeer.ContextReply{Result: 3} }
	r, _, ms := realMpps(t, mppsSrc(oneMPPS), s)
	if failedIDs(r.Steps[0].Evidence) != "fail:mpps.association" || !strings.Contains(msgs(r), "Modality Performed Procedure Step context not accepted") || len(ms) != 0 {
		t.Errorf("%s %d", msgs(r), len(ms))
	}
}

// Verifies: DVT-SRS-197
func TestRealMppsOverTLS(t *testing.T) {
	k := newTestPKI(t)
	src := strings.Replace(mppsSrc(oneMPPS), "target: t\n", "target: t\ntimeout: 3s\n", 1)
	p := startPeer(t, srv(k.good, tls.VersionTLS12, 0), mppsPeer(nil))
	r := runReal(t, src, peerTarget(p, &store.TLS{CAFile: k.Root.File}), engine.SCP{})
	if r.Verdict != result.Pass || findExchange(r.Steps[0].Evidence.Exchanges, engine.OpTLS) == nil {
		t.Fatalf("trusted peer: %s %s", r.Verdict, msgs(r))
	}
	p = startPeer(t, srv(k.wrongHost, tls.VersionTLS12, 0), mppsPeer(nil))
	r = runReal(t, src, peerTarget(p, &store.TLS{CAFile: k.Root.File}), engine.SCP{})
	if r.Verdict != result.Fail || !strings.Contains(failedIDs(r.Steps[0].Evidence), "problem:"+result.ProblemTLS) {
		t.Errorf("wrong host: %s %s", r.Verdict, msgs(r))
	}
	for _, c := range p.Conns() {
		if len(c.NMessages) != 0 {
			t.Error("a request reached a peer whose certificate failed")
		}
	}
}

// makeFiles writes two CT images of one series, and an SR of another.
func makeFiles(t *testing.T, dir string) {
	t.Helper()
	const code = `
import sys
from pydicom.dataset import Dataset, FileMetaDataset
A = "1.3.6.1.4.1.67686.9.3.1000.5"
for n, (cls, series, image) in enumerate((("1.2.840.10008.5.1.4.1.1.2", 1, True), ("1.2.840.10008.5.1.4.1.1.2", 1, True), ("1.2.840.10008.5.1.4.1.1.88.11", 2, False)), 1):
    d = Dataset()
    d.SOPClassUID, d.SOPInstanceUID = cls, f"{A}.{series}.{n}"
    d.StudyInstanceUID, d.SeriesInstanceUID = A, f"{A}.{series}"
    d.PatientName, d.PatientID, d.Modality = "LIBREDVT^TEST", "LIBREDVT-1", "CT" if image else "SR"
    if image:
        d.Rows = d.Columns = 1
    m = FileMetaDataset()
    m.MediaStorageSOPClassUID, m.MediaStorageSOPInstanceUID = d.SOPClassUID, d.SOPInstanceUID
    m.TransferSyntaxUID = "1.2.840.10008.1.2"
    d.file_meta = m
    d.save_as(f"{sys.argv[1]}/{n}.dcm", enforce_file_format=True)
`
	if out, err := exec.Command("python3", "-c", code, dir).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
}

// Verifies: DVT-SRS-220, DVT-SRS-224
func TestRealMppsAroundStore(t *testing.T) {
	dir := t.TempDir()
	makeFiles(t, dir)
	const refused = "1.3.6.1.4.1.67686.9.3.1000.5.1.2"
	s := mppsPeer(nil)
	s.Store = func(uid string) uint16 {
		if uid == refused {
			return 0xA700
		}
		return 0
	}
	src := mppsSrc("id: a, type: mpps, phase: start", `id: st, type: store, files: ["`+filepath.Join(dir, "*.dcm")+`"]`, "id: z, type: mpps, phase: finish, start: a")
	r, _, ms := realMpps(t, src, s)
	if len(ms) != 5 || r.Steps[0].Verdict != result.Pass || r.Steps[2].Verdict != result.Pass || r.Steps[1].Status != result.StepFailed {
		t.Fatalf("%d messages: %+v", len(ms), r.Steps)
	}
	fs := flat(t, ms[3])
	want := []string{"1.3.6.1.4.1.67686.9.3.1000.5.1.1", "1.3.6.1.4.1.67686.9.3.1000.5.2.3"}
	if got := fakepeer.Values(fs, 0x00081155); !reflect.DeepEqual(got, want) {
		t.Errorf("referenced %v, want %v", got, want)
	}
	if got := fakepeer.Values(fs, 0x0020000E); !reflect.DeepEqual(got, []string{"1.3.6.1.4.1.67686.9.3.1000.5.1", "1.3.6.1.4.1.67686.9.3.1000.5.2"}) {
		t.Errorf("series %v", got)
	}
	if got := fakepeer.Values(fs, 0x00081150); !reflect.DeepEqual(got, []string{"1.2.840.10008.5.1.4.1.1.2", "1.2.840.10008.5.1.4.1.1.88.11"}) {
		t.Errorf("classes %v", got)
	}
	// A file that changed after it was sent: nothing may be claimed about it.
	e := realEngines(t)
	peer := engine.Peer{Host: "127.0.0.1", Port: 1, CalledAET: "A", CallingAET: "B"}
	if err := os.Rename(filepath.Join(dir, "2.dcm"), filepath.Join(dir, "1.dcm")); err != nil {
		t.Fatal(err)
	}
	q := engine.MppsRequest{Phase: engine.MppsFinish, UID: DefaultTestIDs().newUID(), Final: "COMPLETED", Files: []engine.MppsFile{{File: filepath.Join(dir, "1.dcm"), Series: want[0][:len(want[0])-2], Instance: want[0]}}}
	if _, _, err := e.MPPS(t.Context(), peer, q); err == nil || !strings.Contains(err.Error(), "changed since it was sent") {
		t.Errorf("changed file: %v", err)
	}
}

// Patient, order and codes come from the worklist item, in its character
// set (DVT-SRS-194).
// Verifies: DVT-SRS-194, DVT-SRS-220
func TestRealMppsFromWorklist(t *testing.T) {
	code := []fakepeer.Elem{{Tag: 0x00080100, Value: "C1"}, {Tag: 0x00080102, Value: "99LDVT"}, {Tag: 0x00080104, Value: "MEANING"}}
	bare := code[:2]
	study := []fakepeer.Elem{{Tag: 0x00081150, Value: "1.2.840.10008.3.1.2.3.1"}, {Tag: 0x00081155, Value: "1.3.6.1.4.1.67686.9.3.1000.1"}}
	item := wlItem(elems{0x00080005: "ISO_IR 100", 0x00100010: "LIBREDVT^M\xdcLLER", 0x00321064: sq(code), 0x00400008: sq(code, bare), 0x00081110: sq(study), 0x00100030: "19700101", 0x00100040: "O"})
	s := mppsPeer(nil)
	s.Find = &fakepeer.FindScript{Responses: []fakepeer.FindResponse{pending(item), pending(wlItem(elems{0x00100010: "DOE^JANE"})), wlDone}}
	src := mppsSrc("id: w, type: mwl, "+mwlFields+"min_items: 1", oneMPPS+", from_worklist: w")
	r, _, ms := realMpps(t, src, s)
	if r.Verdict != result.Pass || len(ms) != 5 {
		t.Fatalf("%s %+v", r.Verdict, r.Steps)
	}
	fs := flat(t, ms[0])
	for tag, want := range map[uint32]string{0x00080005: "ISO_IR 192", 0x00100010: "LIBREDVT^MÜLLER", 0x00100020: "LIBREDVT-1", 0x00200010: "", 0x00100030: "19700101", 0x00100040: "O",
		0x0020000D: "1.3.6.1.4.1.67686.9.3.1000.1", 0x00080050: "LDVT1", 0x00401001: "RP1", 0x00321060: "TEST", 0x00400009: "SPS1", 0x00400007: "TEST STEP", 0x00080060: "CT",
		0x00081155: "1.3.6.1.4.1.67686.9.3.1000.1"} {
		if got := value(t, fs, tag); got != want {
			t.Errorf("%08X: %q, want %q", tag, got, want)
		}
	}
	// Requested procedure codes twice (request and performed procedure) and
	// two protocol codes; a code without a meaning gets its value.
	if got := fakepeer.Values(fs, 0x00080104); !reflect.DeepEqual(got, []string{"MEANING", "MEANING", "MEANING", "C1"}) {
		t.Errorf("code meanings %v", got)
	}
	if got := fakepeer.Values(flat(t, ms[3]), 0x00080005); len(got) != 0 {
		t.Errorf("the N-SET holds only default characters but names a character set: %v", got)
	}
}
