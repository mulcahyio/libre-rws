//go:build engines

// Checks the DICOM Conformance Statement against the code: the worker's
// requests and lists (worker/testdata/dcs_facts.py), the settings, and the
// identity of a build. Runs in the LibreDVT test image only.

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mulcahyio/libre-rws/modules/dvt/internal/engine"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/plan"
	"github.com/mulcahyio/libre-rws/modules/dvt/internal/store"
)

type dcsContext struct {
	Abstract string
	Syntaxes []string
}

type dcsRequest struct {
	Contexts         []dcsContext
	MaxPDU           int `json:"max_pdu"`
	Timeouts         []float64
	NegotiationItems int `json:"negotiation_items"`
}

type dcsAttribute struct {
	Name, Tag, Value string
	Empty            bool
	Nested           []dcsAttribute
	Fixed            []string // attributes of a coded entry or a reference
}

type dcsFacts struct {
	Requests map[string]dcsRequest
	Acceptor struct {
		Contexts        []dcsContext
		MaxPDU          int      `json:"max_pdu"`
		MaxAssociations int      `json:"max_associations"`
		CalledChecked   bool     `json:"called_checked"`
		CallingAccepted []string `json:"calling_accepted"`
	}
	ApplicationContext string `json:"application_context"`
	Files              [][2]string
	MatchingKeys       map[string]dcsAttribute `json:"matching_keys"`
	Worklist           []dcsAttribute
	WorklistRAD5       []dcsAttribute `json:"worklist_rad5"`
	MPPSCreate         []dcsAttribute `json:"mpps_create"`
	MPPSCreateNoCodes  []dcsAttribute `json:"mpps_create_no_codes"`
	MPPSFinal          []dcsAttribute `json:"mpps_final"`
	Names              map[string]string

	settings map[string][2]string // yaml key: environment variable, default
}

// dcsNames are SOP classes missing from pydicom's dictionary (PS3.6 2026d).
var dcsNames = map[string]string{
	"1.2.840.10008.5.1.4.1.1.66.7":    "Label Map Segmentation Storage",
	"1.2.840.10008.5.1.4.1.1.66.8":    "Height Map Segmentation Storage",
	"1.2.840.10008.5.1.4.1.1.9.100.1": "Waveform Presentation State Storage",
	"1.2.840.10008.5.1.4.1.1.9.100.2": "Waveform Acquisition Presentation State Storage",
}

// dcsAbstract are the short names of Table 7-2.
var dcsAbstract = map[string]string{
	"Verification":                      "1.2.840.10008.1.1",
	"Study Root - FIND":                 "1.2.840.10008.5.1.4.1.2.2.1",
	"Study Root - MOVE":                 "1.2.840.10008.5.1.4.1.2.2.2",
	"Modality Worklist - FIND":          "1.2.840.10008.5.1.4.31",
	"Modality Performed Procedure Step": "1.2.840.10008.3.1.2.3.3",
}

// dcsOtherSettings have nothing to do with DICOM on the network. A new
// setting must be put here or in Table 6-1.
var dcsOtherSettings = []string{"listen", "data_dir", "plans_dir", "-", "admin_password_file", "session_idle",
	"secure_cookies", "tls_cert", "tls_key", "secrets_dir", "engines.dciodvfy", "engines.dcentvfy", "engines.python",
	"engines.worker", "engines.standard_path", "engines.edition", "engines.timeout"}

// dcsSections are the sections of the PS3.2 (2026d) Annex N template.
var dcsSections = []string{"1 Overview", "1.1 Content and Transfer", "1.2 DIMSE Services", "1.3 DICOM Web Services",
	"1.4 Media Services", "1.5 Real-Time Video Service", "1.6 De-identification Profiles", "1.7 Specific Character Sets",
	"2 Table of Contents", "3 Introduction", "3.1 Revision History", "3.2 Audience", "3.3 Remarks",
	"3.4 Terms and Definitions", "3.5 Abbreviations", "3.6 References", "4 Implementation Model",
	"4.1 Application Entities and Data Flow", "5 Service and Interoperability Description",
	"5.1 Mapping of Services to Application Entities", "5.2 DIMSE Services", "5.3 DICOM Web Services", "5.4 Media Services",
	"5.5 Real-Time Video Services", "5.6 Cross Service Considerations", "5.7 Specific Character Sets", "6 Configuration",
	"6.1 General Configuration Parameters", "7 Network and Media Communication Details", "7.1 General", "7.2 Specifications",
	"7.3 Status Codes", "8 Security", "8.1 Introduction", "9 Information Object Definitions",
	"10 Structured Report Content Encoding", "11 Security Details", "11.1 External Network Requirement Details",
	"11.2 DICOM Security Profile Details", "12 Mapping of Attributes"}

func dcsSettings(v reflect.Value, prefix string, out map[string][2]string) {
	for i := 0; i < v.NumField(); i++ {
		f := v.Type().Field(i)
		key := prefix + strings.Split(f.Tag.Get("yaml"), ",")[0]
		if f.Type.Kind() == reflect.Struct {
			dcsSettings(v.Field(i), key+".", out)
			continue
		}
		out[key] = [2]string{f.Tag.Get("env"), fmt.Sprint(v.Field(i).Interface())}
	}
}

// dcsTable returns the rows of the table with this title (without its
// header), each cell without backticks around it.
func dcsTable(doc, title string) [][]string {
	_, rest, ok := strings.Cut(doc, "\n**Table "+title+".")
	if !ok {
		return nil
	}
	var rows [][]string
	for _, l := range strings.Split(rest, "\n")[1:] {
		switch {
		case strings.HasPrefix(l, "|"):
			var row []string
			for _, c := range strings.Split(strings.Trim(l, "|"), "|") {
				row = append(row, strings.TrimSpace(c))
			}
			rows = append(rows, row)
		case len(rows) > 0 && !strings.HasPrefix(l, "<!--"), strings.HasPrefix(l, "#"), strings.HasPrefix(l, "**Table"):
			if len(rows) < 3 {
				return nil
			}
			return rows[2:]
		}
	}
	return nil
}

func dcsNamesOf(as []dcsAttribute) (out []string) {
	for _, a := range as {
		out = append(out, a.Name)
	}
	return out
}

// dcsProblems compares the statement with the facts.
func dcsProblems(doc string, f dcsFacts) (problems []string) {
	bad := func(format string, a ...any) { problems = append(problems, fmt.Sprintf(format, a...)) }
	table := func(title string, columns int) [][]string {
		rows := dcsTable(doc, title)
		if rows == nil {
			bad("Table %s: missing or empty", title)
		}
		for _, r := range rows {
			if len(r) != columns {
				bad("Table %s: row with %d columns, not %d: %v", title, len(r), columns, r)
				return nil
			}
		}
		return rows
	}
	// same compares two lists in any order; a value listed twice differs too.
	same := func(what string, got, want []string) {
		for _, g := range got {
			if !slices.Contains(want, g) {
				bad("%s: in the statement but not in the code: %s", what, g)
			}
		}
		for _, w := range want {
			if !slices.Contains(got, w) {
				bad("%s: in the code but not in the statement: %s", what, w)
			}
		}
		for i, g := range got {
			if slices.Contains(got[:i], g) {
				bad("%s: twice in the statement: %s", what, g)
			}
		}
	}
	tick := func(s string) string { return "`" + s + "`" }
	name := func(uid string) string {
		if n := dcsNames[uid]; n != "" {
			return n
		}
		return f.Names[uid]
	}

	// Sections.
	var heads []string
	for _, l := range strings.Split(doc, "\n") {
		if strings.HasPrefix(l, "##") {
			heads = append(heads, strings.TrimSpace(strings.TrimLeft(l, "#")))
		}
	}
	for _, s := range dcsSections {
		if !slices.ContainsFunc(heads, func(h string) bool { return h == s || strings.HasPrefix(h, s+" ") }) {
			bad("section missing: %s", s)
		}
	}

	// Tables 1-1 and 1-2: what the Storage SCP accepts. The order of the
	// transfer syntaxes is the SCP's order of choice.
	var got, want, syntaxes []string
	for _, r := range table("1-1", 4) {
		got = append(got, strings.Join(r, " | "))
	}
	for i, c := range f.Acceptor.Contexts {
		want = append(want, name(c.Abstract)+" | "+tick(c.Abstract)+" | Y | Y")
		if i > 0 && !slices.Equal(c.Syntaxes, f.Acceptor.Contexts[0].Syntaxes) {
			bad("Table 1-2: the Storage SCP accepts other transfer syntaxes for %s", c.Abstract)
		}
	}
	same("Table 1-1", got, want)
	for _, r := range table("1-2", 2) {
		syntaxes = append(syntaxes, strings.Join(r, " | "))
	}
	want = nil
	if len(f.Acceptor.Contexts) > 0 {
		for _, t := range f.Acceptor.Contexts[0].Syntaxes {
			want = append(want, name(t)+" | "+tick(t))
		}
	}
	same("Table 1-2", syntaxes, want)
	if !slices.Equal(syntaxes, want) {
		bad("Table 1-2: order differs from the code")
	}

	// Table 1-3: every SOP class but the storage ones, and its main step.
	used := map[string][]string{}
	for step, r := range f.Requests {
		for _, c := range r.Contexts {
			if step != "store" {
				used[c.Abstract] = append(used[c.Abstract], step)
			}
		}
	}
	got, want = nil, nil
	for _, r := range table("1-3", 6) {
		if r[2] == "Table 1-1" {
			continue
		}
		uid := strings.Trim(r[2], "`")
		got = append(got, uid)
		if r[3] != "Y" || r[4] != "N" {
			bad("Table 1-3: %s: LibreDVT is an SCU only", uid)
		}
		if step := strings.Split(r[5], "`"); len(step) < 2 || !slices.Contains(used[uid], step[1]) {
			bad("Table 1-3: %s: step %s does not use it", uid, r[5])
		}
	}
	for uid := range used {
		want = append(want, uid)
	}
	same("Table 1-3", got, want)

	// Tables 5-1 and 5-2: worklist keys.
	got, want = nil, nil
	for _, r := range table("5-1", 4) {
		got = append(got, r[0]+" | "+r[1]+" | "+r[3])
	}
	for field, a := range f.MatchingKeys {
		want = append(want, a.Name+" | "+a.Tag+" | "+tick(field))
	}
	same("Table 5-1", got, want)
	const steps = "Scheduled Procedure Step Sequence"
	keys := func(as []dcsAttribute) (item, step, codes []string) {
		for _, a := range as {
			if a.Name == steps {
				step = dcsNamesOf(a.Nested)
				for _, n := range a.Nested {
					codes = append(codes, n.Fixed...)
				}
				continue
			}
			item = append(item, a.Name)
			codes = append(codes, a.Fixed...)
		}
		return item, step, codes
	}
	item, step, codes := keys(f.Worklist)
	item5, step5, codes5 := keys(f.WorklistRAD5)
	if rows := table("5-2", 2); len(rows) == 3 {
		same("Table 5-2, item", strings.Split(rows[0][1], ", "), item)
		same("Table 5-2, "+steps, strings.Split(rows[1][1], ", "), step)
		var extra []string
		for _, n := range item5 {
			if !slices.Contains(item, n) {
				extra = append(extra, n)
			}
		}
		if len(item5) != len(item)+len(extra) || !slices.Equal(step, step5) {
			bad("Table 5-2: the profile changes other keys than the statement says")
		}
		w := strings.Join(extra, ", ")
		if slices.Contains(codes5, "Code Meaning") && !slices.Contains(codes, "Code Meaning") {
			w += ", and Code Meaning in the code sequences"
		}
		if rows[2][1] != w {
			bad("Table 5-2, profile: %q, the code asks for %q", rows[2][1], w)
		}
	} else {
		bad("Table 5-2: %d rows, not 3", len(rows))
	}

	// Table 6-1: installation settings; 6-2: defaults per target and plan.
	documented := map[string]bool{}
	for _, r := range table("6-1", 3) {
		names, envs, defaults := strings.Split(r[0], ", "), strings.Split(r[1], ", "), strings.Split(r[2], ", ")
		for i, n := range names {
			key := strings.Trim(n, "`")
			s, ok := f.settings[key]
			if !ok {
				bad("Table 6-1: %s is not a setting", key)
				continue
			}
			documented[key] = true
			if len(envs) != len(names) || envs[i] != tick(s[0]) {
				bad("Table 6-1: %s: environment variable %s, code %s", key, r[1], s[0])
			}
			d := ""
			switch {
			case strings.HasPrefix(r[2], "none"):
			case len(defaults) == len(names):
				d = strings.Trim(defaults[i], "`")
			default:
				d = r[2]
			}
			if d != s[1] {
				bad("Table 6-1: %s: default %q, code %q", key, d, s[1])
			}
		}
	}
	for key := range f.settings {
		if documented[key] == slices.Contains(dcsOtherSettings, key) {
			bad("setting %s: must be either in Table 6-1 or in dcsOtherSettings", key)
		}
	}
	perPlan := map[string]string{}
	for _, r := range table("6-2", 2) {
		perPlan[r[0]] = r[1]
	}
	ts, err := store.ParseTargetsFile([]byte("targets:\n  - {name: t, host: h, port: 104, called_aet: PEER}\n"))
	p, perr := plan.Parse([]byte("name: p\ntarget: t\nsteps:\n  - {id: e, type: echo}\n"), ".")
	if err != nil || perr != nil {
		bad("Table 6-2: %v %v", err, perr)
		return problems
	}
	limit := func(d string) bool {
		_, err := plan.Parse([]byte("name: p\ntarget: t\ntimeout: "+d+"\nsteps:\n  - {id: e, type: echo}\n"), ".")
		return err == nil
	}
	if !limit("1s") || limit("999ms") || !limit("30m") || limit("30m1s") {
		bad("Table 6-2: the timeout limits are not 1 s to 30 min")
	}
	seconds := func(d time.Duration) string { return fmt.Sprintf("%g s", d.Seconds()) }
	for row, w := range map[string]string{
		"`calling_aet`": tick(ts[0].CallingAET), "`class`": tick(ts[0].Class),
		"`timeout` (per network operation, 1 s to 30 min)": seconds(p.Timeout),
	} {
		if perPlan[row] != w {
			bad("Table 6-2: %s: %q, code %q", row, perPlan[row], w)
		}
	}

	// Table 7-1: association parameters.
	params := map[string]string{}
	for _, r := range table("7-1", 2) {
		params[r[0]] = r[1]
	}
	m := regexp.MustCompile(`(?m)^\| Product \|.* version \*\*(\d+\.\d+)\*\*`).FindStringSubmatch(doc)
	if m == nil {
		bad("no product version")
		return problems
	}
	uid, version := engine.Implementation(m[1] + ".0")
	devUID, devVersion := engine.Implementation("dev")
	if _, v := engine.Implementation(m[1] + ".0-dev"); v != devVersion {
		bad("Table 7-1: %s.0-dev does not identify itself as %s", m[1], devVersion)
	}
	var pdu, rawPDU []int
	var extended []string
	for step, r := range f.Requests {
		if step == "reject" || step == "tls_reject" {
			rawPDU = append(rawPDU, r.MaxPDU)
		} else {
			pdu = append(pdu, r.MaxPDU)
			for _, t := range r.Timeouts {
				if t != 7 { // the timeout dcs_facts.py asks for
					bad("Table 7-1: %s does not use the timeout of the plan", step)
				}
			}
		}
		if r.NegotiationItems != 0 {
			extended = append(extended, step)
		}
	}
	slices.Sort(pdu)
	slices.Sort(rawPDU)
	pdu, rawPDU = slices.Compact(append(pdu, f.Acceptor.MaxPDU)), slices.Compact(rawPDU)
	if len(pdu) != 1 || len(rawPDU) != 1 {
		bad("Table 7-1: the maximum PDU length differs between steps: %v, %v", pdu, rawPDU)
		return problems
	}
	if len(extended) != 0 {
		bad("Table 7-1: %v propose an extended negotiation", extended)
	}
	base := strings.TrimSuffix(uid, m[1])
	for row, w := range map[string]string{
		"Application Context Name":                                        tick(f.ApplicationContext),
		"Implementation Class UID":                                        fmt.Sprintf("`%s<major>.<minor>` (%s: `%s`; development builds: `%s`)", base, m[1], uid, devUID),
		"Implementation Version Name":                                     fmt.Sprintf("`LIBREDVT_<major>_<minor>` (%s: `%s`; development builds, such as `dev` or `%s.0-dev`: `%s`)", m[1], version, m[1], devVersion),
		"Maximum PDU length received":                                     fmt.Sprintf("%d bytes; %d in the `reject`, `associate` and `tls_reject` steps", pdu[0], rawPDU[0]),
		"Timeout for connection, association, DIMSE response and network": "`timeout`, default " + seconds(p.Timeout),
		"Simultaneous associations as acceptor":                           fmt.Sprint(f.Acceptor.MaxAssociations),
	} {
		if params[row] != w {
			bad("Table 7-1: %s: %q, code gives %q", row, params[row], w)
		}
	}
	if !f.Acceptor.CalledChecked || !slices.Equal(f.Acceptor.CallingAccepted, []string{"PEER"}) {
		bad("section 7.2.2: the Storage SCP does not check both AE titles")
	}

	// Table 7-2: proposed presentation contexts.
	proposals := map[string]string{} // step: abstract syntax and transfer syntaxes
	four := ""
	for _, r := range table("7-2", 3) {
		if r[2] == "the same four" {
			r[2] = four
		} else if four == "" {
			four = r[2]
		}
		for _, s := range strings.Split(r[0], ", ") {
			proposals[strings.Trim(s, "`")] = r[1] + " | " + r[2]
		}
	}
	for step, r := range f.Requests {
		w := ""
		if step == "store" {
			var pairs [][2]string
			for _, c := range r.Contexts {
				if len(c.Syntaxes) == 1 {
					pairs = append(pairs, [2]string{c.Abstract, c.Syntaxes[0]})
				}
			}
			if len(pairs) == len(r.Contexts) && slices.Equal(pairs, f.Files) {
				w = "SOP class of each file | transfer syntax of the file"
			}
		} else if len(r.Contexts) == 1 {
			var ts []string
			for _, t := range r.Contexts[0].Syntaxes {
				ts = append(ts, name(t))
			}
			for n, u := range dcsAbstract {
				if u == r.Contexts[0].Abstract {
					w = n + " | " + strings.Join(ts, ", ")
				}
			}
		}
		if proposals[step] != w {
			bad("Table 7-2: %s: %q, code proposes %q", step, proposals[step], w)
		}
		delete(proposals, step)
	}
	delete(proposals, "associate") // proposes what the plan lists
	for step := range proposals {
		bad("Table 7-2: %s proposes no presentation context", step)
	}

	// Tables 12-1 and 12-2: MPPS attributes. "A > B" is B in the sequence A.
	mpps := func(title string, as, without []dcsAttribute) {
		flat := func(as []dcsAttribute) map[string]dcsAttribute {
			out := map[string]dcsAttribute{}
			for _, a := range as {
				if len(a.Nested) == 0 {
					out[a.Name] = a
				}
				for _, n := range a.Nested {
					out[a.Name+" > "+n.Name] = n
				}
			}
			return out
		}
		all, always := flat(as), flat(without)
		var got, want []string
		seq := ""
		for _, r := range table(title, 2) {
			cell, prefix := r[0], ""
			if c, ok := strings.CutPrefix(cell, "> "); ok {
				cell, prefix = c, seq+" > "
			} else if s, c, ok := strings.Cut(cell, ": "); ok {
				seq = strings.TrimSuffix(s, " (one item)")
				cell, prefix = c, seq+" > "
			}
			for _, n := range strings.Split(cell, ", ") {
				n = prefix + n
				got = append(got, n)
				a, ok := all[n]
				if !ok {
					continue // reported below
				}
				if a.Empty != (r[1] == "Empty") {
					bad("Table %s: %s: %q, but empty in the code: %t", title, n, r[1], a.Empty)
				}
				if _, ok := always[n]; ok == strings.HasPrefix(r[1], "Only when") {
					bad("Table %s: %s: %q, but always sent by the code: %t", title, n, r[1], ok)
				}
				if v := strings.Split(r[1], "`"); len(v) > 1 && v[0] == "" && !slices.Contains(v, a.Value) {
					bad("Table %s: %s: %s, code sends %q", title, n, r[1], a.Value)
				}
			}
		}
		for n := range all {
			want = append(want, n)
		}
		same("Table "+title, got, want)
	}
	mpps("12-1", f.MPPSCreate, f.MPPSCreateNoCodes)
	mpps("12-2", f.MPPSFinal, f.MPPSFinal)
	return problems
}

func loadDCS(t *testing.T) (string, []byte) {
	t.Helper()
	assets := os.Getenv("LIBRE_DVT_TEST_ASSETS")
	if assets == "" {
		t.Skip("LIBRE_DVT_TEST_ASSETS not set")
	}
	doc, err := os.ReadFile("../../../../docs/dhf/libredvt/dicom-conformance-statement.md")
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(assets, "plans/fixtures/*.dcm"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no fixtures: %v", err)
	}
	cmd := exec.Command("python3", append([]string{"-B", "../../worker/testdata/dcs_facts.py", "../../worker"}, files...)...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("dcs_facts.py: %v\n%s", err, stderr.String())
	}
	return string(doc), out
}

func decodeDCS(t *testing.T, raw []byte) dcsFacts {
	t.Helper()
	var f dcsFacts
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	f.settings = map[string][2]string{}
	dcsSettings(reflect.ValueOf(defaults()), "", f.settings)
	return f
}

// Verifies: DVT-SRS-159
func TestConformanceStatementMatchesCode(t *testing.T) {
	doc, raw := loadDCS(t)
	for _, p := range dcsProblems(doc, decodeDCS(t, raw)) {
		t.Error(p)
	}
}

// Positive controls: every kind of difference, in the statement or in the
// code, must be found.
// Verifies: DVT-SRS-159
func TestConformanceStatementCheckFindsDifferences(t *testing.T) {
	doc, raw := loadDCS(t)
	if p := dcsProblems(doc, decodeDCS(t, raw)); len(p) != 0 {
		t.Fatalf("the unchanged statement already differs: %v", p)
	}
	drop := func(line string) [2]string { return [2]string{"\n" + line, ""} }
	for name, c := range map[string]struct {
		edit [2]string // in the statement
		code func(f *dcsFacts)
		want string
	}{
		"SOP class removed": {edit: drop("| CT Image Storage | `1.2.840.10008.5.1.4.1.1.2` | Y | Y |"), want: "Table 1-1"},
		"SOP class twice":   {edit: [2]string{"| CT Image Storage | `1.2.840.10008.5.1.4.1.1.2` | Y | Y |", "| CT Image Storage | `1.2.840.10008.5.1.4.1.1.2` | Y | Y |\n| CT Image Storage | `1.2.840.10008.5.1.4.1.1.2` | Y | Y |"}, want: "Table 1-1: twice"},
		"SOP class renamed": {edit: [2]string{"| MR Image Storage |", "| MR Storage |"}, want: "Table 1-1"},
		"SOP class new in code": {code: func(f *dcsFacts) {
			f.Acceptor.Contexts = append(f.Acceptor.Contexts, dcsContext{"1.2.3", f.Acceptor.Contexts[0].Syntaxes})
		}, want: "Table 1-1"},
		"transfer syntax removed": {edit: drop("| RLE Lossless | `1.2.840.10008.1.2.5` |"), want: "Table 1-2"},
		"transfer syntax order": {code: func(f *dcsFacts) {
			for _, c := range f.Acceptor.Contexts {
				slices.Reverse(c.Syntaxes)
			}
		}, want: "Table 1-2: order"},
		"service removed":         {edit: [2]string{"| `1.2.840.10008.5.1.4.31` | Y | N | `mwl` |", "| `1.2.840.10008.5.1.4.32` | Y | N | `mwl` |"}, want: "Table 1-3"},
		"service of another step": {edit: [2]string{"| Y | N | `mpps` |", "| Y | N | `mwl` |"}, want: "Table 1-3"},
		"service as SCP":          {edit: [2]string{"| Y | N | `mpps` |", "| Y | Y | `mpps` |"}, want: "Table 1-3"},
		"service new in code": {code: func(f *dcsFacts) {
			f.Requests["commit"] = dcsRequest{Contexts: []dcsContext{{"1.2.840.10008.1.20.1", nil}}, MaxPDU: 16382}
		}, want: "Table 1-3"},
		"matching key removed":    {edit: drop("| Patient ID | (0010,0020) | single value | `patient_id` |"), want: "Table 5-1"},
		"matching key tag":        {edit: [2]string{"| Modality | (0008,0060) |", "| Modality | (0008,0061) |"}, want: "Table 5-1"},
		"return key removed":      {edit: [2]string{"Pregnancy Status, ", ""}, want: "Table 5-2"},
		"return key new in code":  {code: func(f *dcsFacts) { f.Worklist = append(f.Worklist, dcsAttribute{Name: "Study ID"}) }, want: "Table 5-2"},
		"step return key removed": {edit: [2]string{"Scheduled Station Name, ", ""}, want: "Table 5-2"},
		"profile key":             {edit: [2]string{", and Code Meaning in the code sequences", ""}, want: "Table 5-2, profile"},
		"setting default":         {edit: [2]string{"| `LIBRE_DVT_SCP_PORT` | 11115 |", "| `LIBRE_DVT_SCP_PORT` | 11112 |"}, want: "Table 6-1: scp_port"},
		"setting environment":     {edit: [2]string{"| `LIBRE_DVT_SCP_AE` |", "| `LIBRE_DVT_AE` |"}, want: "Table 6-1: scp_ae_title"},
		"setting removed":         {edit: drop("| `scp_port` | `LIBRE_DVT_SCP_PORT` | 11115 |"), want: "setting scp_port"},
		"setting new in code":     {code: func(f *dcsFacts) { f.settings["new"] = [2]string{"LIBRE_DVT_NEW", ""} }, want: "setting new"},
		"target default":          {edit: [2]string{"| `class` | `production` |", "| `class` | `lab` |"}, want: "Table 6-2"},
		"application context":     {edit: [2]string{"`1.2.840.10008.3.1.1.1`", "`1.2.840.10008.3.1.1.2`"}, want: "Table 7-1: Application"},
		"class UID":               {edit: [2]string{"(0.4: `1.3.6.1.4.1.67686.1.3.1.0.4`", "(0.4: `1.3.6.1.4.1.67686.1.3.1.0.3`"}, want: "Table 7-1: Implementation Class"},
		"version name":            {edit: [2]string{"(0.4: `LIBREDVT_0_4`", "(0.4: `LIBREDVT_0_3`"}, want: "Table 7-1: Implementation Version"},
		"product version":         {edit: [2]string{"version **0.4**", "version **0.5**"}, want: "Table 7-1"},
		"maximum PDU":             {edit: [2]string{"| 16382 bytes;", "| 16384 bytes;"}, want: "Table 7-1: Maximum PDU"},
		"maximum PDU of one step": {code: func(f *dcsFacts) { r := f.Requests["mwl"]; r.MaxPDU = 0; f.Requests["mwl"] = r }, want: "Table 7-1: the maximum PDU"},
		"acceptor associations":   {code: func(f *dcsFacts) { f.Acceptor.MaxAssociations = 1 }, want: "Table 7-1: Simultaneous"},
		"timeout not used":        {code: func(f *dcsFacts) { f.Requests["find"].Timeouts[0] = 30 }, want: "Table 7-1: find"},
		"extended negotiation":    {code: func(f *dcsFacts) { r := f.Requests["mwl"]; r.NegotiationItems = 1; f.Requests["mwl"] = r }, want: "extended negotiation"},
		"called AE title":         {code: func(f *dcsFacts) { f.Acceptor.CalledChecked = false }, want: "7.2.2"},
		"proposed syntax order":   {edit: [2]string{"| Modality Worklist - FIND | Implicit VR Little Endian, Explicit VR Little Endian |", "| Modality Worklist - FIND | Explicit VR Little Endian, Implicit VR Little Endian |"}, want: "Table 7-2: mwl"},
		"proposal new in code": {code: func(f *dcsFacts) {
			r := f.Requests["find"]
			r.Contexts = append(r.Contexts, dcsContext{"1.2.3", nil})
			f.Requests["find"] = r
		}, want: "Table 7-2: find"},
		"store with more syntaxes": {code: func(f *dcsFacts) { f.Requests["store"].Contexts[0].Syntaxes = []string{"1", "2"} }, want: "Table 7-2: store"},
		"MPPS attribute removed":   {edit: drop("| Performed Station AE Title | Calling AE Title |"), want: "Table 12-1"},
		"MPPS nested attribute":    {edit: [2]string{"Accession Number, Requested Procedure ID, Requested Procedure Description, Scheduled Procedure Step ID", "Accession Number, Requested Procedure ID, Scheduled Procedure Step ID"}, want: "Table 12-1"},
		"MPPS value not empty": {code: func(f *dcsFacts) {
			for i := range f.MPPSCreate {
				f.MPPSCreate[i].Empty = false
			}
		}, want: "empty in the code: false"},
		"MPPS fixed value":       {edit: [2]string{"| `LIBREDVT TEST` |", "| `TEST` |"}, want: "Table 12-2"},
		"MPPS condition":         {code: func(f *dcsFacts) { f.MPPSCreateNoCodes = f.MPPSCreate }, want: "always sent by the code: true"},
		"MPPS N-SET new in code": {code: func(f *dcsFacts) { f.MPPSFinal = append(f.MPPSFinal, dcsAttribute{Name: "Study ID"}) }, want: "Table 12-2"},
		"section missing":        {edit: [2]string{"\n## 8 Security\n", "\n## 8 Safety\n"}, want: "section missing: 8 Security"},
		"subsection missing":     {edit: [2]string{"\n### 5.7 Specific", "\n### 5.7 Special"}, want: "section missing: 5.7"},
		"table missing":          {edit: [2]string{"**Table 12-2.", "**Table 12-3."}, want: "Table 12-2: missing"},
	} {
		d, f := doc, decodeDCS(t, raw)
		if c.code != nil {
			c.code(&f)
		} else {
			if strings.Count(doc, c.edit[0]) != 1 {
				t.Errorf("%s: %q is in the statement %d times", name, c.edit[0], strings.Count(doc, c.edit[0]))
				continue
			}
			d = strings.Replace(doc, c.edit[0], c.edit[1], 1)
		}
		if p := dcsProblems(d, f); !strings.Contains(strings.Join(p, "\n"), c.want) {
			t.Errorf("%s: not found (want %q), got %q", name, c.want, p)
		}
	}
	if p := dcsProblems("", decodeDCS(t, raw)); len(p) == 0 {
		t.Error("an empty statement passes")
	}
}
