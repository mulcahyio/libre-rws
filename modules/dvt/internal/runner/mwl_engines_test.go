//go:build engines

// Modality Worklist positive controls with the real Python worker
// (pynetdicom) against LibreDVT's Go test peer, which has its own encoder.
// Runs in the LibreDVT test image only. Synthetic data only.

package runner

import (
	"bytes"
	"crypto/tls"
	"encoding/binary"
	"encoding/json"
	"os/exec"
	"strings"
	"testing"

	"github.com/mulcahyio/libre-rws/modules/dvt/internal/engine"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/fakepeer"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/report"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/result"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/store"
)

type elems map[uint32]string

// wlItem is a complete worklist item; the changes replace values, and
// "-" leaves an element out. Tags above 0x00400000 up to 0x00400011 and
// Modality belong to the scheduled step.
func wlItem(ch elems) []byte {
	top := elems{0x00080050: "LDVT1", 0x00080090: "", 0x00100010: "LIBREDVT^TEST", 0x00100020: "LIBREDVT-1", 0x00100030: "",
		0x00100040: "", 0x00101030: "", 0x00102000: "", 0x00102110: "", 0x001021C0: "", 0x0020000D: "1.3.6.1.4.1.67686.9.3.1000.1",
		0x00321032: "", 0x00321060: "TEST", 0x00380010: "", 0x00380050: "", 0x00380300: "", 0x00380500: "",
		0x00401001: "RP1", 0x00401003: "", 0x00401004: "", 0x00403001: "", 0x00081110: "", 0x00081120: "", 0x00321064: ""}
	step := elems{0x00080060: "CT", 0x00400001: "DVTMOD", 0x00400002: "20261223", 0x00400003: "090000", 0x00400006: "",
		0x00400007: "TEST STEP", 0x00400008: "", 0x00400009: "SPS1", 0x00400010: "", 0x00400011: ""}
	for k, v := range ch {
		if _, ok := step[k]; ok {
			step[k] = v
		} else {
			top[k] = v
		}
	}
	list := func(m elems) []fakepeer.Elem {
		var out []fakepeer.Elem
		for k, v := range m {
			if v != "-" {
				out = append(out, fakepeer.Elem{Tag: k, Value: v})
			}
		}
		return out
	}
	return fakepeer.Dataset(append(list(top), fakepeer.Elem{Tag: 0x00400100, Items: [][]fakepeer.Elem{list(step)}}))
}

func pending(b []byte) fakepeer.FindResponse {
	return fakepeer.FindResponse{Status: fakepeer.Pending, Identifier: b}
}

var wlDone = fakepeer.FindResponse{}

func realMwl(t *testing.T, fields, class string, s fakepeer.FindScript) (*result.Run, *fakepeer.Peer) {
	t.Helper()
	p := startPeer(t, nil, fakepeer.Script{Find: &s})
	tg := peerTarget(p, nil)
	tg.Class = class
	src := strings.Replace(mwlSrc(fields), "target: t\n", "target: t\ntimeout: 3s\n", 1)
	return runReal(t, src, tg, engine.SCP{}), p
}

// queryTags lists the tags of an implicit VR identifier, nested ones
// after their sequence, with their value.
func queryTags(t *testing.T, b []byte, out elems) {
	t.Helper()
	for len(b) > 0 {
		if len(b) < 8 {
			t.Fatal("query identifier is truncated")
		}
		tag := uint32(binary.LittleEndian.Uint16(b))<<16 | uint32(binary.LittleEndian.Uint16(b[2:]))
		n := binary.LittleEndian.Uint32(b[4:])
		b = b[8:]
		switch tag {
		case 0xFFFEE000, 0xFFFEE00D, 0xFFFEE0DD:
			continue
		case 0x00400100, 0x00081110, 0x00081120, 0x00321064, 0x00400008, 0x0040100A:
			out[tag] = ""
			continue
		}
		if int(n) > len(b) {
			t.Fatalf("element %08X runs past the identifier", tag)
		}
		out[tag] = strings.TrimRight(string(b[:n]), " \x00")
		b = b[n:]
	}
}

// Verifies: DVT-SRS-200, DVT-SRS-191
func TestRealMwlRequest(t *testing.T) {
	r, p := realMwl(t, "station_aet: DVTMOD, start_date: 20261223-20261224, start_time: 080000-170000, modality: CT, min_items: 1", store.Production,
		fakepeer.FindScript{Responses: []fakepeer.FindResponse{pending(wlItem(nil)), wlDone}})
	if r.Verdict != result.Pass {
		t.Fatalf("%s %s", r.Verdict, msgs(r))
	}
	c := p.Conns()
	if len(c) != 1 || len(c[0].Commands) != 1 || c[0].Commands[0] != 0x0020 || len(c[0].RQ.Contexts) != 1 || c[0].RQ.Contexts[0].AbstractSyntax != fakepeer.MWLClass {
		t.Fatalf("peer saw %+v", c)
	}
	got := elems{}
	queryTags(t, c[0].FindQuery, got)
	want := elems{0x00400001: "DVTMOD", 0x00400002: "20261223-20261224", 0x00400003: "080000-170000", 0x00080060: "CT",
		0x00080100: "", 0x00080102: "", 0x00081150: "", 0x00081155: "", 0x00400100: ""}
	for _, tag := range []uint32{0x00080050, 0x00080090, 0x00100010, 0x00100020, 0x00100030, 0x00100040, 0x00101030, 0x00102000,
		0x00102110, 0x001021C0, 0x0020000D, 0x00321032, 0x00321060, 0x00380010, 0x00380050, 0x00380300, 0x00380500, 0x00401001,
		0x00401003, 0x00401004, 0x00403001, 0x00081110, 0x00081120, 0x00321064, 0x00400006, 0x00400007, 0x00400008, 0x00400009,
		0x00400010, 0x00400011} {
		want[tag] = ""
	}
	for k, v := range want {
		if g, ok := got[k]; !ok || g != v {
			t.Errorf("%08X: got %q (%t), want %q", k, g, ok, v)
		}
	}
	for k := range got {
		if _, ok := want[k]; !ok {
			t.Errorf("%08X was requested but is not on the list", k)
		}
	}
}

// Verifies: DVT-SRS-201, DVT-SRS-202, DVT-SRS-203, DVT-SRS-204, DVT-SRS-206
func TestRealMwlPositiveControls(t *testing.T) {
	const keys = "station_aet: DVTMOD, start_date: 20261223, modality: CT, patient_id: LIBREDVT-1, patient_name: \"libredvt^*\", "
	good := pending(wlItem(nil))
	one := func(ch elems) fakepeer.FindScript {
		return fakepeer.FindScript{Responses: []fakepeer.FindResponse{pending(wlItem(ch)), wlDone}}
	}
	status := func(s uint16) fakepeer.FindScript {
		return fakepeer.FindScript{Responses: []fakepeer.FindResponse{good, {Status: s}}}
	}
	for name, c := range map[string]struct {
		script fakepeer.FindScript
		want   string // assertion ID or problem kind that fails; "" passes
	}{
		"complete item":         {one(nil), ""},
		"0xFF01":                {fakepeer.FindScript{Responses: []fakepeer.FindResponse{{Status: 0xFF01, Identifier: good.Identifier}, wlDone}}, ""},
		"no items":              {fakepeer.FindScript{Responses: []fakepeer.FindResponse{wlDone}}, "mwl.min_items"},
		"0xA700":                {status(0xA700), "mwl.final_status"},
		"0xA900":                {status(0xA900), "mwl.final_status"},
		"0xC001":                {status(0xC001), "mwl.final_status"},
		"0xFE00":                {status(0xFE00), "mwl.final_status"},
		"abort":                 {fakepeer.FindScript{Responses: []fakepeer.FindResponse{good}, Abort: true}, result.ProblemConnectionClosed},
		"no final response":     {fakepeer.FindScript{Responses: []fakepeer.FindResponse{good}}, result.ProblemTimeout},
		"pending without item":  {fakepeer.FindScript{Responses: []fakepeer.FindResponse{{Status: fakepeer.Pending}, wlDone}}, "mwl.item.identifier"},
		"broken identifier":     {fakepeer.FindScript{Responses: []fakepeer.FindResponse{pending(good.Identifier[:len(good.Identifier)-3]), wlDone}}, "mwl.item.identifier"},
		"identifier at the end": {fakepeer.FindScript{Responses: []fakepeer.FindResponse{good, {Identifier: good.Identifier}}}, result.ProblemProtocol},
		"no step ID":            {one(elems{0x00400009: "-"}), "mwl.item.return_keys"},
		"empty study UID":       {one(elems{0x0020000D: ""}), "mwl.item.return_keys"},
		"no birth date":         {one(elems{0x00100030: "-"}), "mwl.item.return_keys"},
		"no step description":   {one(elems{0x00400007: ""}), "mwl.item.return_keys"},
		"other station":         {one(elems{0x00400001: "OTHER"}), "mwl.item.matches"},
		"other modality":        {one(elems{0x00080060: "MR"}), "mwl.item.matches"},
		"day after":             {one(elems{0x00400002: "20261224"}), "mwl.item.matches"},
		"other patient":         {one(elems{0x00100020: "LIBREDVT-2"}), "mwl.item.matches"},
		"no character set":      {one(elems{0x00100010: "LIBREDVT^J\xf6rg"}), "mwl.item.character_set"},
		"Latin-1":               {one(elems{0x00080005: "ISO_IR 100", 0x00100010: "LIBREDVT^J\xf6rg"}), ""},
		"UTF-8":                 {one(elems{0x00080005: "ISO_IR 192", 0x00100010: "LIBREDVT^J\u00f6rg"}), ""},
		"Latin-1 as UTF-8":      {one(elems{0x00080005: "ISO_IR 192", 0x00100010: "LIBREDVT^J\xf6rg"}), "mwl.item.character_set"},
		"JIS X 0208":            {one(elems{0x00080005: "\\ISO 2022 IR 87", 0x00100010: "LIBREDVT^TEST=\x1b$B;3ED\x1b(B"}), ""},
	} {
		r, _ := realMwl(t, keys+"min_items: 1", store.Lab, c.script)
		s := r.Steps[0]
		if (s.Status == result.StepPassed) != (c.want == "") || !strings.Contains(failedIDs(s.Evidence), c.want) {
			t.Errorf("%s: %s, failed %q, want %q: %v", name, s.Status, failedIDs(s.Evidence), c.want, s.Messages)
		}
	}
}

// sq is the value of a sequence for wlItem.
func sq(items ...[]fakepeer.Elem) string {
	return string(fakepeer.Dataset([]fakepeer.Elem{{Tag: 0x00081110, Items: items}})[8:])
}

// Each return key the profile adds, left out by the peer: the step fails
// with the profile and passes without it.
// Verifies: DVT-SRS-207, DVT-SRS-192
func TestRealMwlProfileRAD5(t *testing.T) {
	code := []fakepeer.Elem{{Tag: 0x00080100, Value: "C1"}, {Tag: 0x00080102, Value: "99LDVT"}}
	named := append([]fakepeer.Elem{{Tag: 0x00080104, Value: "ZQXMEANING"}}, code...)
	study := func(uid string) []fakepeer.Elem {
		return []fakepeer.Elem{{Tag: 0x00081150, Value: "1.2.840.10008.3.1.2.3.1"}, {Tag: 0x00081155, Value: uid}}
	}
	same, other := study("1.3.6.1.4.1.67686.9.3.1000.1"), study("1.3.6.1.4.1.67686.9.3.1000.2")
	full := elems{0x00321064: sq(named), 0x00400008: sq(named), 0x0040100A: sq(named), 0x00081110: sq(same)}
	for name, c := range map[string]struct {
		change elems
		want   string // "" passes with the profile
	}{
		"complete":            {nil, ""},
		"no optional content": {elems{0x00321064: "", 0x00400008: "", 0x0040100A: "-", 0x00081110: ""}, ""},
		"accession number":    {elems{0x00080050: ""}, "AccessionNumber has no value"},
		"procedure code":      {elems{0x00321064: sq(code)}, "RequestedProcedureCodeSequence: CodeMeaning absent in 1 of 1 items"},
		"protocol code":       {elems{0x00400008: sq(named, code)}, "ScheduledProtocolCodeSequence: CodeMeaning absent in 1 of 2 items"},
		"reason code":         {elems{0x0040100A: sq(code)}, "ReasonForRequestedProcedureCodeSequence: CodeMeaning absent in 1 of 1 items"},
		"two references":      {elems{0x00081110: sq(same, same)}, "ReferencedStudySequence holds 2 references"},
		"another study":       {elems{0x00081110: sq(other)}, "ReferencedStudySequence does not refer to the StudyInstanceUID"},
	} {
		ch := elems{}
		for _, m := range []elems{full, c.change} {
			for k, v := range m {
				ch[k] = v
			}
		}
		script := fakepeer.FindScript{Responses: []fakepeer.FindResponse{pending(wlItem(ch)), wlDone}}
		for _, class := range []string{store.Lab, store.Production} {
			r, p := realMwl(t, mwlFields+"min_items: 1, profile: ihe-rad-5", class, script)
			s := r.Steps[0]
			text := strings.Join(s.Messages, " ")
			if c.want == "" && s.Status != result.StepPassed ||
				c.want != "" && (failedIDs(s.Evidence) != "fail:mwl.item.profile" || !strings.Contains(text, c.want)) {
				t.Errorf("%s, %s: %s, failed %q: %v", name, class, s.Status, failedIDs(s.Evidence), s.Messages)
			}
			if s.Evidence.Worklist == nil || s.Evidence.Worklist.Profile != engine.MwlRAD5Source {
				t.Errorf("%s, %s: no framework revision in the evidence", name, class)
			}
			got := elems{}
			q := p.Conns()[0].FindQuery
			queryTags(t, q, got)
			if _, ok := got[0x0040100A]; !ok || bytes.Count(q, []byte{8, 0, 4, 1, 0, 0, 0, 0}) != 3 {
				t.Errorf("%s: Code Meaning was not requested in the three code sequences", name)
			}
			if b, err := json.Marshal(r); err != nil || strings.Contains(string(b), "ZQX") {
				t.Errorf("%s, %s: a returned Code Meaning is in the result (%v)", name, class, err)
			}
		}
		if r, _ := realMwl(t, mwlFields+"min_items: 1", store.Lab, script); r.Steps[0].Status != result.StepPassed {
			t.Errorf("%s: fails without the profile: %v", name, r.Steps[0].Messages)
		}
	}
}

// Verifies: DVT-SRS-205
func TestRealMwlLimit(t *testing.T) {
	for _, deaf := range []bool{false, true} {
		r, p := realMwl(t, mwlFields+"max_items: 3, min_items: 1", store.Lab,
			fakepeer.FindScript{Responses: []fakepeer.FindResponse{pending(wlItem(nil))}, Endless: true, Deaf: deaf})
		s := r.Steps[0]
		c := p.Conns()
		if s.Status != result.StepFailed || !strings.Contains(failedIDs(s.Evidence), "problem:limit") || len(s.Evidence.Worklist.Items) != 3 {
			t.Errorf("deaf %t: %s %v", deaf, s.Status, s.Messages)
		}
		if len(c) != 1 || len(c[0].Commands) != 2 || c[0].Commands[1] != 0x0FFF {
			t.Errorf("deaf %t: the peer saw commands %x, want one C-FIND and one C-CANCEL", deaf, c[0].Commands)
		}
	}
}

// Verifies: DVT-SRS-192
func TestRealMwlProductionKeepsNoValue(t *testing.T) {
	ch := elems{0x00080050: "ZQX01", 0x00080090: "ZQX02^A", 0x00100010: "ZQX03^A", 0x00100020: "ZQX04", 0x00100030: "19010203",
		0x00102000: "ZQX05", 0x00102110: "ZQX06", 0x0020000D: "1.3.6.1.4.1.67686.9.3.1000.987654", 0x00321032: "ZQX07^A", 0x00321060: "ZQX08",
		0x00380010: "ZQX09", 0x00380050: "ZQX10", 0x00380300: "ZQX11", 0x00380500: "ZQX12", 0x00401001: "ZQX13", 0x00401003: "ZQX14",
		0x00401004: "ZQX15", 0x00403001: "ZQX16", 0x00400006: "ZQX17^A", 0x00400007: "ZQX18", 0x00400009: "ZQX19", 0x00400010: "ZQX20", 0x00400011: "ZQX21"}
	broken := wlItem(ch)
	missing := elems{}
	for k, v := range ch {
		missing[k] = v
	}
	missing[0x00400001] = "ZQXOTHER"
	missing[0x00100010] = "ZQX\xff"
	missing[0x00401004] = "-"
	for name, class := range map[string]string{"production": store.Production, "lab (negative control)": store.Lab} {
		for i, resp := range [][]fakepeer.FindResponse{
			{pending(wlItem(ch)), wlDone},
			{pending(wlItem(missing)), {Status: 0xA700, Comment: "ZQX COMMENT"}},
			{pending(broken[:len(broken)-5]), {Status: 0xA700, Comment: "ZQX COMMENT"}},
		} {
			r, _ := realMwl(t, mwlFields+"min_items: 1", class, fakepeer.FindScript{Responses: resp})
			// An engine error would mean that the worker kept a value and only
			// Go's check of its result caught it.
			if k := problemKinds(r.Steps[0].Evidence); strings.Contains(k, result.ProblemEngine) {
				t.Errorf("%s, case %d: %v", name, i, r.Steps[0].Messages)
			}
			h, err1 := report.HTML(r)
			j, err2 := report.JUnit(r)
			b, err3 := json.Marshal(r)
			if err1 != nil || err2 != nil || err3 != nil {
				t.Fatal(err1, err2, err3)
			}
			for what, a := range map[string][]byte{"HTML": h, "JUnit": j, "JSON": b} {
				held := strings.Contains(string(a), "ZQX") || strings.Contains(string(a), "19010203") || strings.Contains(string(a), "987654")
				if class == store.Production && held {
					t.Errorf("%s, case %d: a returned value is in the %s", name, i, what)
				}
				if class == store.Lab && what == "JSON" && !held {
					t.Errorf("%s, case %d: the search finds nothing", name, i)
				}
			}
		}
	}
}

// Verifies: DVT-SRS-197
func TestRealMwlOverTLS(t *testing.T) {
	k := newTestPKI(t)
	script := fakepeer.Script{Find: &fakepeer.FindScript{Responses: []fakepeer.FindResponse{pending(wlItem(nil)), wlDone}}}
	src := strings.Replace(mwlSrc(mwlFields+"min_items: 1"), "target: t\n", "target: t\ntimeout: 3s\n", 1)

	p := startPeer(t, srv(k.good, tls.VersionTLS12, 0), script)
	r := runReal(t, src, peerTarget(p, &store.TLS{CAFile: k.Root.File}), engine.SCP{})
	c := stepConns(t, r, p)
	if r.Verdict != result.Pass || len(c) != 1 || len(c[0].Commands) != 1 || findExchange(r.Steps[0].Evidence.Exchanges, engine.OpTLS) == nil {
		t.Fatalf("trusted peer: %s %s %+v", r.Verdict, msgs(r), c)
	}
	// A peer that fails verification receives no query.
	p = startPeer(t, srv(k.wrongHost, tls.VersionTLS12, 0), script)
	r = runReal(t, src, peerTarget(p, &store.TLS{CAFile: k.Root.File}), engine.SCP{})
	if r.Verdict != result.Fail || !strings.Contains(failedIDs(r.Steps[0].Evidence), "problem:"+result.ProblemTLS) {
		t.Errorf("wrong host: %s %s", r.Verdict, msgs(r))
	}
	for _, cn := range p.Conns() {
		if cn.RQ != nil || len(cn.Commands) != 0 {
			t.Error("a query reached a peer whose certificate failed")
		}
	}
}

// The worker's own rule tests (standard library only).
// Verifies: DVT-SRS-201, DVT-SRS-202, DVT-SRS-203, DVT-SRS-205, DVT-SRS-206, DVT-SRS-207
func TestWorkerMwlRules(t *testing.T) {
	out, err := exec.Command("python3", "-B", "../../worker/testdata/test_mwl.py").CombinedOutput()
	if err != nil || !strings.Contains(string(out), "OK") {
		t.Fatalf("%v\n%s", err, out)
	}
}
