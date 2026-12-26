package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/mulcahyio/libre-rws/modules/dvt/internal/result"
)

// MPPSClass is the Modality Performed Procedure Step SOP Class.
const MPPSClass = "1.2.840.10008.3.1.2.3.3"

// Operations of an mpps step.
const (
	OpCreate = "N-CREATE"
	OpSet    = "N-SET"
)

// Phases of an mpps request. MppsCleanup is LibreDVT's own (DVT-SRS-225).
const (
	MppsBoth    = "both"
	MppsStart   = "start"
	MppsFinish  = "finish"
	MppsCleanup = "cleanup"
)

// Cases: what each request is for. The last three are requests a correct
// SCP must refuse (DVT-SRS-222).
const (
	MppsCreate        = "create"
	MppsFinal         = "final"
	MppsCleanupSet    = "cleanup"
	MppsDuplicate     = "duplicate"
	MppsNotInProgress = "not_in_progress"
	MppsAfterFinal    = "after_final"
)

// WorkCode is one coded entry of a worklist item.
type WorkCode struct {
	Kind    string `json:"kind"` // CodeValue, LongCodeValue or URNCodeValue
	Value   string `json:"value"`
	Scheme  string `json:"scheme"`
	Version string `json:"version"`
	Meaning string `json:"meaning"`
}

// WorkRef references a SOP instance.
type WorkRef struct {
	Class    string `json:"class"`
	Instance string `json:"instance"`
}

// WorkOrder holds the patient and order attributes a step sends: copied from
// a worklist item with the test marker, or made up (DVT-SRS-193, -194).
type WorkOrder struct {
	PatientName                   string     `json:"patient_name"`
	PatientID                     string     `json:"patient_id"`
	PatientBirthDate              string     `json:"patient_birth_date"`
	PatientSex                    string     `json:"patient_sex"`
	StudyInstanceUID              string     `json:"study_instance_uid"`
	AccessionNumber               string     `json:"accession_number"`
	StudyID                       string     `json:"study_id"` // only of a study LibreDVT makes up
	RequestedProcedureID          string     `json:"requested_procedure_id"`
	RequestedProcedureDescription string     `json:"requested_procedure_description"`
	SPSID                         string     `json:"sps_id"`
	SPSDescription                string     `json:"sps_description"`
	Modality                      string     `json:"modality"`
	ReferencedStudy               []WorkRef  `json:"referenced_study"`
	ReferencedPatient             []WorkRef  `json:"referenced_patient"`
	RequestedProcedureCodes       []WorkCode `json:"requested_procedure_codes"`
	ProtocolCodes                 []WorkCode `json:"protocol_codes"`
}

// MppsFile is a stored instance the final N-SET references.
type MppsFile struct {
	File     string `json:"file"`
	Series   string `json:"series"`
	Instance string `json:"instance"`
}

// MppsRequest is what the worker gets on standard input: patient attributes
// never go on a command line.
type MppsRequest struct {
	Phase      string     `json:"phase"`
	UID        string     `json:"uid"`
	WrongUID   string     `json:"wrong_uid"`  // of the N-CREATE that is not IN PROGRESS
	SeriesUID  string     `json:"series_uid"` // of the series without instances
	Final      string     `json:"final"`      // COMPLETED or DISCONTINUED
	Refusals   bool       `json:"refusals"`
	PPSID      string     `json:"pps_id"`
	StationAET string     `json:"station_aet"`
	Date       string     `json:"date"`
	Time       string     `json:"time"`
	Order      WorkOrder  `json:"order"`
	Files      []MppsFile `json:"files"`
	Cleanup    []string   `json:"cleanup"`
	TestID     string     `json:"-"` // of a made-up order, for the evidence (DVT-SRS-227)
}

// MppsResult is the worker's record. Sent names the case of each request, in
// order; the messages themselves are in Exchanges.
type MppsResult struct {
	Associated bool              `json:"associated"`
	Sent       []string          `json:"sent"`
	References int               `json:"references"`
	Exchanges  []result.Exchange `json:"exchanges"`
}

// MppsMessage is one request with its answer.
type MppsMessage struct {
	Case   string
	UID    string // SOP Instance UID of the request
	Status *int   // nil: no usable answer
	Answer *result.DIMSEInfo
}

// MPPS runs one phase of an mpps step on one association.
func (c Config) MPPS(ctx context.Context, p Peer, q MppsRequest) (MppsResult, string, error) {
	var r MppsResult
	for _, refs := range []*[]WorkRef{&q.Order.ReferencedStudy, &q.Order.ReferencedPatient} {
		if *refs == nil {
			*refs = []WorkRef{}
		}
	}
	for _, codes := range []*[]WorkCode{&q.Order.RequestedProcedureCodes, &q.Order.ProtocolCodes} {
		if *codes == nil {
			*codes = []WorkCode{}
		}
	}
	if q.Files == nil {
		q.Files = []MppsFile{}
	}
	in, err := json.Marshal(q)
	if err != nil {
		return r, "", err
	}
	raw, err := c.workerCallStrictInput(ctx, p.processTimeout(6+len(q.Cleanup)), in, &r, c.peerArgs(p, "mpps")...)
	return r, raw, err
}

// Performed reports whether a status says the operation was performed:
// Success, or a warning (PS3.7 Annex C).
func Performed(st *int) bool { return st != nil && (*st == 0 || Warning(st)) }

// Warning reports a PS3.7 warning status.
func Warning(st *int) bool {
	return st != nil && (*st == 0x0001 || *st == 0x0107 || *st == 0x0116 || *st>>12 == 0xB)
}

// Failure reports a PS3.7 failure status: Axxx, Cxxx, 01xx and 02xx without
// the warnings.
func Failure(st *int) bool {
	if st == nil || Warning(st) {
		return false
	}
	return *st>>12 == 0xA || *st>>12 == 0xC || *st>>8 == 0x01 || *st>>8 == 0x02
}

// want returns the case, operation and instance of the request that must
// follow the messages so far; "" when nothing may follow.
func (q MppsRequest) want(ms []MppsMessage) (kind, op, uid string) {
	if q.Phase == MppsCleanup {
		if len(ms) < len(q.Cleanup) {
			return MppsCleanupSet, OpSet, q.Cleanup[len(ms)]
		}
		return "", "", ""
	}
	last := ""
	var st *int
	if len(ms) > 0 {
		last, st = ms[len(ms)-1].Case, ms[len(ms)-1].Status
	}
	switch {
	case last == "" && q.Phase != MppsFinish:
		return MppsCreate, OpCreate, q.UID
	case last == MppsCreate && (q.Phase == MppsStart || !Performed(st)):
		return "", "", ""
	case last == "" || last == MppsCreate:
		if q.Refusals {
			return MppsDuplicate, OpCreate, q.UID
		}
		return MppsFinal, OpSet, q.UID
	case last == MppsDuplicate:
		return MppsNotInProgress, OpCreate, q.WrongUID
	case last == MppsNotInProgress:
		return MppsFinal, OpSet, q.UID
	case last == MppsFinal && q.Refusals && Performed(st):
		return MppsAfterFinal, OpSet, q.UID
	}
	return "", "", ""
}

var mppsOps = map[string]string{OpTLS: "tls", OpAssociate: "dimse", OpCreate: "dimse", OpSet: "dimse", OpRelease: "dimse"}

// Messages holds the worker's result to its schema and returns the requests
// with their answers. Requests, order and UIDs must be what q asks for;
// anything else is an engine error, never a pass.
func (r MppsResult) Messages(q MppsRequest, tls bool) ([]MppsMessage, error) {
	fail := func(format string, a ...any) ([]MppsMessage, error) {
		return nil, fmt.Errorf("worker mpps: "+format, a...)
	}
	if err := checkExchanges(r.Exchanges, mppsOps); err != nil {
		return fail("%w", err)
	}
	xs, err := checkWorkflowStart(r.Exchanges, tls, r.Associated)
	if err != nil {
		return fail("%w", err)
	}
	if !r.Associated {
		if len(r.Sent) != 0 {
			return fail("requests without an association")
		}
		return nil, nil
	}
	if r.References != len(q.Files) {
		return fail("%d instances referenced, expected %d", r.References, len(q.Files))
	}
	var ms []MppsMessage
	broken := false // an exchange without a usable answer: nothing may follow
	for i, name := range r.Sent {
		if broken || len(xs) < 2 {
			return fail("request %d (%s) without its exchanges", i+1, name)
		}
		kind, op, uid := q.want(ms)
		out, in := xs[0], xs[1]
		xs = xs[2:]
		if name != kind || out.Operation != op || in.Operation != op || out.Direction != result.DirOut || in.Direction != result.DirIn {
			return fail("request %d is %s %q, expected %s %q", i+1, out.Operation, name, op, kind)
		}
		if out.DIMSE == nil || out.DIMSE.SOPInstanceUID != uid || out.DIMSE.SOPClassUID != MPPSClass || out.DIMSE.MessageID != i+1 {
			return fail("request %d (%s) is not for the expected instance", i+1, name)
		}
		m := MppsMessage{Case: name, UID: uid}
		if in.Error == nil {
			var st int
			if in.DIMSE == nil || in.DIMSE.Status != in.DIMSEStatus {
				return fail("answer %d without its details", i+1)
			}
			if n, err := fmt.Sscanf(in.DIMSEStatus, "0x%04X", &st); err != nil || n != 1 || statusHex(st) != in.DIMSEStatus {
				return fail("answer %d has status %q", i+1, in.DIMSEStatus)
			}
			m.Status, m.Answer = &st, in.DIMSE
		}
		broken = out.Error != nil || in.Error != nil
		ms = append(ms, m)
	}
	if len(xs) > 1 || (len(xs) == 1 && xs[0].Operation != OpRelease) {
		return fail("unexpected exchanges after the last request")
	}
	if kind, _, _ := q.want(ms); kind != "" && !broken && (len(xs) == 0 || xs[0].Error == nil) {
		return fail("the %s request was not sent", kind)
	}
	return ms, nil
}

func statusHex(st int) string { return fmt.Sprintf("0x%04X", st) }

// checkWorkflowStart checks [TLS] A-ASSOCIATE and returns what follows.
func checkWorkflowStart(xs []result.Exchange, tls, associated bool) ([]result.Exchange, error) {
	if len(xs) == 0 {
		return nil, errors.New("no exchange recorded")
	}
	if (xs[0].Operation == OpTLS) != tls {
		return nil, errors.New("TLS handshake does not fit the target")
	}
	if tls {
		if xs[0].Error != nil {
			if len(xs) != 1 || associated {
				return nil, errors.New("exchanges after a failed TLS handshake")
			}
			return nil, nil
		}
		if !xs[0].TLS.Verified || xs[0].TLS.Version == "" {
			return nil, errors.New("TLS connection not verified")
		}
		xs = xs[1:]
	}
	if len(xs) == 0 || xs[0].Operation != OpAssociate {
		return nil, errors.New("no A-ASSOCIATE exchange")
	}
	if xs[0].Association == nil && xs[0].Error == nil {
		return nil, errors.New("A-ASSOCIATE without association details")
	}
	if !associated && len(xs) != 1 {
		return nil, errors.New("exchanges without an association")
	}
	return xs[1:], nil
}
