package engine

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"

	"github.com/mulcahyio/libre-rws/modules/dvt/internal/result"
)

// MwlType is how a worklist return key is checked (PS3.4 Table K.6-1,
// DVT-SRS-202).
type MwlType int

const (
	MwlType1 MwlType = 1 // present with a value
	MwlType2 MwlType = 2 // present, may be empty
	MwlPair  MwlType = 3 // one of a description/code pair must have a value
)

// MwlKey is one return key every query asks for.
type MwlKey struct {
	Name string // DICOM keyword; keys of the scheduled step start with MwlStep
	Type MwlType
}

// MwlStep is the prefix of the Scheduled Procedure Step Sequence's keys.
const MwlStep = "ScheduledProcedureStepSequence."

// MwlKeys are the return keys of an mwl step, in the worker's order
// (MWL_TOP and MWL_SPS in libredvt_worker.py).
var MwlKeys = []MwlKey{
	{"PatientName", MwlType1}, {"PatientID", MwlType1}, {"PatientBirthDate", MwlType2}, {"PatientSex", MwlType2},
	{"PatientWeight", MwlType2}, {"ConfidentialityConstraintOnPatientDataDescription", MwlType2},
	{"PatientState", MwlType2}, {"PregnancyStatus", MwlType2}, {"MedicalAlerts", MwlType2}, {"Allergies", MwlType2},
	{"SpecialNeeds", MwlType2}, {"AccessionNumber", MwlType2}, {"RequestingPhysician", MwlType2},
	{"ReferringPhysicianName", MwlType2}, {"AdmissionID", MwlType2}, {"CurrentPatientLocation", MwlType2},
	{"ReferencedPatientSequence", MwlType2}, {"ReferencedStudySequence", MwlType2}, {"StudyInstanceUID", MwlType1},
	{"RequestedProcedureID", MwlType1}, {"RequestedProcedureDescription", MwlPair},
	{"RequestedProcedureCodeSequence", MwlPair}, {"RequestedProcedurePriority", MwlType2},
	{"PatientTransportArrangements", MwlType2},
	{MwlStep + "ScheduledStationAETitle", MwlType1}, {MwlStep + "ScheduledProcedureStepStartDate", MwlType1},
	{MwlStep + "ScheduledProcedureStepStartTime", MwlType1}, {MwlStep + "Modality", MwlType1},
	{MwlStep + "ScheduledPerformingPhysicianName", MwlType2}, {MwlStep + "ScheduledProcedureStepDescription", MwlPair},
	{MwlStep + "ScheduledProtocolCodeSequence", MwlPair}, {MwlStep + "ScheduledStationName", MwlType2},
	{MwlStep + "ScheduledProcedureStepLocation", MwlType2}, {MwlStep + "ScheduledProcedureStepID", MwlType1},
}

// mwlReferences are the sequences whose items need both UIDs (Type 1) when
// the sequence is not empty.
var mwlReferences = map[string]bool{"ReferencedPatientSequence": true, "ReferencedStudySequence": true}

// mwlNested are the keys of an item of a mwlReferences sequence.
var mwlNested = []string{"ReferencedSOPClassUID", "ReferencedSOPInstanceUID"}

// The profile ihe-rad-5 (DVT-SRS-207): the return keys the IHE Radiology
// Technical Framework requires of the RAD-5 responder beyond PS3.4 Table
// K.6-1. Decided in decision-log entries 63-65. The worker asks for the
// same keys (RAD5_REASON and _MEANING in libredvt_worker.py):
//
//   - Accession Number has a value (R+, note IHE-3: when it was requested,
//     and LibreDVT always requests it);
//   - Code Meaning is present in every returned item of the three code
//     sequences of MwlRAD5 (R+; Type 3 in DICOM, so it may be empty);
//   - a Referenced Study Sequence that is not empty holds one reference, to
//     the Study Instance UID (note IHE-6).
const (
	MwlProfileRAD5 = "ihe-rad-5"
	MwlRAD5Source  = "IHE RAD TF-2 Rev. 23.0, Final Text, 2025-08-08, transaction RAD-5, Table 4.5-3"
)

// MwlCodes counts the returned items of a code sequence.
type MwlCodes struct {
	Items       int `json:"items"`
	WithMeaning int `json:"with_meaning"` // items that hold Code Meaning, also when empty
}

// MwlRAD5 are the facts of one item for the profile. It has no field that
// could hold a returned value (DVT-SRS-192).
type MwlRAD5 struct {
	RequestedProcedureCodes MwlCodes `json:"requested_procedure_codes"`
	ProtocolCodes           MwlCodes `json:"protocol_codes"`
	ReasonCodes             MwlCodes `json:"reason_codes"`
	StudyReferences         int      `json:"study_references"`
	StudyReferenceMatches   bool     `json:"study_reference_matches"`
}

// MwlExpect identifies an expected item by exactly one of its fields.
type MwlExpect struct {
	AccessionNumber string
	SPSID           string
}

// MwlRequest is one Modality Worklist query (DVT-SRS-200).
type MwlRequest struct {
	StationAET, StartDate, StartTime, Modality  string
	PatientID, PatientName, PerformingPhysician string

	MaxItems int
	Expect   []MwlExpect
	Mask     bool   // the worker drops every returned value (DVT-SRS-192)
	Profile  string // "" or MwlProfileRAD5
	Orders   bool   // report each item's order for a later mpps step; never with Mask
}

// Keys are the matching keys that are sent, by return-key name.
func (q MwlRequest) Keys() []result.WorklistKey {
	var out []result.WorklistKey
	for _, k := range []result.WorklistKey{
		{Name: MwlStep + "ScheduledStationAETitle", Value: q.StationAET},
		{Name: MwlStep + "ScheduledProcedureStepStartDate", Value: q.StartDate},
		{Name: MwlStep + "ScheduledProcedureStepStartTime", Value: q.StartTime},
		{Name: MwlStep + "Modality", Value: q.Modality},
		{Name: "PatientID", Value: q.PatientID},
		{Name: "PatientName", Value: q.PatientName},
		{Name: MwlStep + "ScheduledPerformingPhysicianName", Value: q.PerformingPhysician},
	} {
		if k.Value != "" {
			out = append(out, k)
		}
	}
	return out
}

// How the exchange of an established association ended.
const (
	MwlFinal   = "final"
	MwlTimeout = "timeout"
	MwlClosed  = "closed"
	MwlError   = "error"
)

// Identifier states of a pending response (DVT-SRS-201).
const (
	MwlIdentOK          = "ok"
	MwlIdentMissing     = "missing"
	MwlIdentUndecodable = "undecodable"
	MwlIdentTooLarge    = "too_large"
)

// MwlCharsetError names an attribute whose text does not fit the item's
// Specific Character Set (DVT-SRS-206), never its value.
type MwlCharsetError struct {
	Name   string `json:"name"`
	Reason string `json:"reason"` // undecodable or missing (no character set given)
}

// MwlItem is the worker's record of one pending response.
type MwlItem struct {
	Index         int                        `json:"index"`
	Identifier    string                     `json:"identifier"`
	SPSCount      int                        `json:"sps_count"`
	Attributes    []result.WorklistAttribute `json:"attributes"`
	CharsetErrors []MwlCharsetError          `json:"charset_errors"`
	Expected      []int                      `json:"expected"` // indexes into MwlRequest.Expect
	RAD5          *MwlRAD5                   `json:"rad5"`     // readable items of a query with MwlProfileRAD5 only
	Order         *WorkOrder                 `json:"order"`    // readable items of a query with Orders only
}

// MwlResult is the worker's record of a query. The runner decides.
type MwlResult struct {
	Masked          bool              `json:"masked"`
	Associated      bool              `json:"associated"`
	Ended           string            `json:"ended"`
	Received        int               `json:"received"` // pending responses, also those after the limit
	Cancelled       bool              `json:"cancelled"`
	FinalStatus     *int              `json:"final_status"`
	FinalIdentifier bool              `json:"final_identifier"` // the final response carried a data set
	Items           []MwlItem         `json:"items"`
	Exchanges       []result.Exchange `json:"exchanges"`
}

// Operations of a worklist query.
const (
	OpFind   = "C-FIND"
	OpCancel = "C-CANCEL"
)

var mwlOps = map[string]string{OpTLS: "tls", OpAssociate: "dimse", OpFind: "dimse", OpCancel: "dimse", OpRelease: "dimse"}

// MWL sends one Modality Worklist C-FIND request. For a masked query
// neither the worker's output nor its error text is returned, because
// either could hold a value the worker failed to drop (DVT-SRS-192).
func (c Config) MWL(ctx context.Context, p Peer, q MwlRequest) (MwlResult, string, error) {
	var r MwlResult
	args := c.peerArgs(p, "mwl")
	add := func(flag, value string) {
		if value != "" {
			args = append(args, flag+"="+value) // one argument: a value may start with "-"
		}
	}
	add("--station-aet", q.StationAET)
	add("--start-date", q.StartDate)
	add("--start-time", q.StartTime)
	add("--modality", q.Modality)
	add("--patient-id", q.PatientID)
	add("--patient-name", q.PatientName)
	add("--performing-physician", q.PerformingPhysician)
	add("--max-items", strconv.Itoa(q.MaxItems))
	for _, e := range q.Expect {
		if e.AccessionNumber != "" {
			add("--expect", "accession_number="+e.AccessionNumber)
		} else {
			add("--expect", "sps_id="+e.SPSID)
		}
	}
	add("--profile", q.Profile)
	if q.Mask {
		args = append(args, "--mask-values")
	}
	if q.Orders {
		args = append(args, "--orders")
	}
	raw, err := c.workerCallStrict(ctx, p.processTimeout(2), &r, args...)
	if q.Mask {
		raw = ""
		if err != nil {
			return MwlResult{}, "", errors.New("worker mwl: no usable result (details withheld for a production target)")
		}
	}
	return r, raw, err
}

var mwlNameRe = regexp.MustCompile(`^([A-Z][A-Za-z]{1,63}|\([0-9a-f]{4},[0-9a-f]{4}\))$`)

// Check holds the worker's result to its schema. Anything else is an engine
// error, never a pass; no error text holds a returned value. A masked
// result that holds one is refused (DVT-SRS-192).
func (r MwlResult) Check(q MwlRequest, tls bool) error {
	if r.Masked != q.Mask {
		return errors.New("worker mwl: values masked for the wrong kind of target")
	}
	if q.Mask {
		for _, it := range r.Items {
			for _, a := range it.Attributes {
				if a.Value != "" {
					return errors.New("worker mwl: a returned value was not dropped for a production target")
				}
			}
		}
		for _, x := range r.Exchanges {
			if x.DIMSE != nil && (x.DIMSE.ErrorComment != "" || x.DIMSE.ErrorID != nil) {
				return errors.New("worker mwl: a returned comment was not dropped for a production target")
			}
		}
	}
	if err := checkExchanges(r.Exchanges, mwlOps); err != nil {
		return fmt.Errorf("worker mwl: %w", err)
	}
	if err := r.checkOrder(tls); err != nil {
		return fmt.Errorf("worker mwl: %w", err)
	}
	if !r.Associated {
		if r.Received != 0 || len(r.Items) != 0 || r.FinalStatus != nil || r.Cancelled {
			return errors.New("worker mwl: responses without an association")
		}
		return nil
	}
	switch r.Ended {
	case MwlFinal, MwlTimeout, MwlClosed, MwlError:
	default:
		return errors.New("worker mwl: unknown end of the exchange")
	}
	if (r.Ended == MwlFinal) != (r.FinalStatus != nil) {
		return errors.New("worker mwl: final status does not fit the end of the exchange")
	}
	if want := min(r.Received, q.MaxItems); r.Ended != MwlError && len(r.Items) != want {
		return fmt.Errorf("worker mwl: %d items recorded, expected %d", len(r.Items), want)
	}
	if r.Cancelled && r.Received <= q.MaxItems {
		return errors.New("worker mwl: query cancelled below the limit")
	}
	for i, it := range r.Items {
		if it.Index != i+1 {
			return fmt.Errorf("worker mwl: item %d has index %d", i+1, it.Index)
		}
		if err := it.check(q); err != nil {
			return fmt.Errorf("worker mwl: item %d: %w", i+1, err)
		}
	}
	return nil
}

// checkOrder: [TLS] A-ASSOCIATE, one C-FIND request, then only its
// responses, at most one C-CANCEL and the release.
func (r MwlResult) checkOrder(tls bool) error {
	xs := r.Exchanges
	if len(xs) == 0 {
		return errors.New("no exchange recorded")
	}
	if (xs[0].Operation == OpTLS) != tls {
		return errors.New("TLS handshake does not fit the target")
	}
	if tls {
		if xs[0].Error != nil {
			if len(xs) != 1 || r.Associated {
				return errors.New("exchanges after a failed TLS handshake")
			}
			return nil
		}
		if !xs[0].TLS.Verified || xs[0].TLS.Version == "" {
			return errors.New("TLS connection not verified")
		}
		xs = xs[1:]
	}
	if len(xs) == 0 || xs[0].Operation != OpAssociate {
		return errors.New("no A-ASSOCIATE exchange")
	}
	if xs[0].Association == nil && xs[0].Error == nil {
		return errors.New("A-ASSOCIATE without association details")
	}
	requests, cancels := 0, 0
	for i, x := range xs[1:] {
		switch {
		case x.Operation == OpFind && x.Direction == result.DirOut:
			requests++
		case x.Operation == OpFind && x.Direction == result.DirIn && x.DIMSE != nil && x.DIMSEStatus != "":
		case x.Operation == OpFind && x.Error != nil:
		case x.Operation == OpCancel && x.Direction == result.DirOut:
			cancels++
		case x.Operation == OpRelease && i == len(xs)-2:
		default:
			return fmt.Errorf("unexpected %s exchange", x.Operation)
		}
	}
	if !r.Associated && len(xs) != 1 {
		return errors.New("exchanges without an association")
	}
	if r.Associated && requests != 1 {
		return fmt.Errorf("%d C-FIND requests recorded, expected 1", requests)
	}
	if cancels > 1 || (cancels == 1) != r.Cancelled {
		return errors.New("C-CANCEL exchanges do not fit the result")
	}
	return nil
}

func (it MwlItem) check(q MwlRequest) error {
	switch it.Identifier {
	case MwlIdentOK:
	case MwlIdentMissing, MwlIdentUndecodable, MwlIdentTooLarge:
		if len(it.Attributes) != 0 || it.RAD5 != nil || it.Order != nil {
			return errors.New("attributes without a readable identifier")
		}
		return nil
	default:
		return errors.New("unknown identifier state")
	}
	sent := map[string]bool{}
	for _, k := range q.Keys() {
		sent[k.Name] = true
	}
	i := 0
	next := func(name string) (result.WorklistAttribute, error) {
		if i >= len(it.Attributes) || it.Attributes[i].Name != name {
			return result.WorklistAttribute{}, fmt.Errorf("no record of return key %s", name)
		}
		a := it.Attributes[i]
		i++
		switch {
		case !a.Present && !a.Empty:
			return a, fmt.Errorf("%s: absent but not empty", name)
		case (a.Matched != nil) != sent[name]:
			return a, fmt.Errorf("%s: match result does not fit the keys sent", name)
		}
		return a, nil
	}
	for _, k := range MwlKeys {
		a, err := next(k.Name)
		if err != nil {
			return err
		}
		if mwlReferences[k.Name] && !a.Empty {
			for _, n := range mwlNested {
				if _, err := next(k.Name + "." + n); err != nil {
					return err
				}
			}
		}
	}
	if i != len(it.Attributes) {
		return errors.New("record of an attribute that was not requested")
	}
	for _, c := range it.CharsetErrors {
		if !mwlNameRe.MatchString(c.Name) || (c.Reason != "undecodable" && c.Reason != "missing") {
			return errors.New("malformed character set record")
		}
	}
	for _, e := range it.Expected {
		if e < 0 || e >= len(q.Expect) {
			return errors.New("unknown expected item")
		}
	}
	if (it.Order != nil) != q.Orders {
		return errors.New("order does not fit the query")
	}
	return it.checkRAD5(q)
}

// checkRAD5: the profile's facts are there exactly when it was asked for,
// and they fit each other and the attributes.
func (it MwlItem) checkRAD5(q MwlRequest) error {
	if (it.RAD5 != nil) != (q.Profile != "") {
		return errors.New("profile facts do not fit the query")
	}
	if it.RAD5 == nil {
		return nil
	}
	for _, c := range []MwlCodes{it.RAD5.RequestedProcedureCodes, it.RAD5.ProtocolCodes, it.RAD5.ReasonCodes} {
		if c.WithMeaning < 0 || c.WithMeaning > c.Items {
			return errors.New("malformed code sequence counts")
		}
	}
	for _, a := range it.Attributes {
		if a.Name == "ReferencedStudySequence" && a.Empty != (it.RAD5.StudyReferences == 0) {
			return errors.New("number of study references does not fit the sequence")
		}
	}
	return nil
}
