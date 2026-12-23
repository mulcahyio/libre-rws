"""LibreDVT 0.4 design spike, modality side (pynetdicom as in libre/dvt:0.3.0).
  scu.py mwl  HOST PORT AET
  scu.py mpps HOST PORT AET
  scu.py commit HOST PORT AET same|new   (listens as DVTMOD on 11115)"""
import sys, threading, time
from pydicom.dataset import Dataset
from pydicom.sequence import Sequence
from pynetdicom import AE, evt
from pynetdicom.sop_class import (ModalityPerformedProcedureStep as MPPS,
    ModalityWorklistInformationFind as MWL, StorageCommitmentPushModel as SC, CTImageStorage)

ARC = "1.3.6.1.4.1.67686.9.3.400"
op, host, port, aet = sys.argv[1], sys.argv[2], int(sys.argv[3]), sys.argv[4]


def st(s):
    if not s or "Status" not in s:
        return "NO RESPONSE"
    x = f"0x{s.Status:04X}"
    for k in ("ErrorComment", "ErrorID"):
        if k in s:
            v = s.get(k)
            x += f" {k}={v:#06x}" if isinstance(v, int) else f" {k}={v!r}"
    return x


def assoc(*cx, handlers=()):
    ae = AE("DVTMOD")
    for c in cx:
        ae.add_requested_context(c)
    a = ae.associate(host, port, ae_title=aet, evt_handlers=list(handlers))
    if not a.is_established:
        sys.exit("no association")
    return a


def query(station="", date="", modality="", rpid=""):
    q = Dataset()
    for k in ("PatientName", "PatientID", "PatientBirthDate", "PatientSex", "AccessionNumber",
              "StudyInstanceUID", "RequestedProcedureDescription", "RequestingPhysician",
              "ReferringPhysicianName", "RequestedProcedurePriority"):
        setattr(q, k, "")
    q.RequestedProcedureID = rpid
    s = Dataset()
    s.ScheduledStationAETitle, s.Modality = station, modality
    s.ScheduledProcedureStepStartDate, s.ScheduledProcedureStepStartTime = date, ""
    s.ScheduledPerformingPhysicianName = s.ScheduledProcedureStepDescription = s.ScheduledProcedureStepID = ""
    q.ScheduledProcedureStepSequence = Sequence([s])
    return q


def mwl():
    a = assoc(MWL)
    for name, kw in (("station+date+modality", dict(station="DVTMOD", date="20261223", modality="CT")),
                     ("date range", dict(date="20261223-20261224")),
                     ("no matching keys", {}),
                     ("no match", dict(station="NOBODY")),
                     ("optional key RequestedProcedureID=RP2", dict(rpid="RP2"))):
        rows, final = [], None
        want = query(**kw)
        for s, i in a.send_c_find(want, MWL):
            if s and s.Status in (0xFF00, 0xFF01):
                step = i.ScheduledProcedureStepSequence[0] if i.get("ScheduledProcedureStepSequence") else Dataset()
                miss = [e.keyword for e in want if e.keyword not in i] + \
                       [e.keyword for e in want.ScheduledProcedureStepSequence[0] if e.keyword not in step]
                extra = [e.keyword for e in i if e.keyword not in want]
                rows.append(f"{s.Status:04X} {i.get('PatientID')} SPSID={step.get('ScheduledProcedureStepID', '<absent>')!r}"
                            f" absent={miss} extra={extra}")
            else:
                final = st(s)
        print(f"MWL {name}: final {final}, {len(rows)} item(s)")
        for r in rows:
            print("   ", r)
    a.release()


def create(status="IN PROGRESS", drop=None):
    d = Dataset()
    x = Dataset()
    x.StudyInstanceUID, x.ReferencedStudySequence = ARC + ".1", Sequence()
    x.AccessionNumber, x.RequestedProcedureID, x.RequestedProcedureDescription = "LDVT1", "RP1", ""
    x.ScheduledProcedureStepID, x.ScheduledProcedureStepDescription = "SPS1", ""
    x.ScheduledProtocolCodeSequence = Sequence()
    d.ScheduledStepAttributesSequence = Sequence([x])
    d.PatientName, d.PatientID, d.PatientBirthDate, d.PatientSex = "LIBREDVT^TEST", "LIBREDVT-1", "", ""
    d.ReferencedPatientSequence = Sequence()
    d.PerformedProcedureStepID, d.PerformedStationAETitle = "PPS1", "DVTMOD"
    d.PerformedStationName = d.PerformedLocation = ""
    d.PerformedProcedureStepStartDate, d.PerformedProcedureStepStartTime = "20261223", "120000"
    d.PerformedProcedureStepStatus = status
    d.PerformedProcedureStepDescription = d.PerformedProcedureTypeDescription = ""
    d.ProcedureCodeSequence = Sequence()
    d.PerformedProcedureStepEndDate = d.PerformedProcedureStepEndTime = ""
    d.Modality, d.StudyID = "CT", "1"
    d.PerformedProtocolCodeSequence = Sequence()
    d.PerformedSeriesSequence = Sequence()
    if drop:
        delattr(d, drop)
    return d


def final(status):
    d = Dataset()
    d.PerformedProcedureStepStatus = status
    d.PerformedProcedureStepEndDate, d.PerformedProcedureStepEndTime = "20261223", "121000"
    s = Dataset()
    s.PerformingPhysicianName = s.OperatorsName = s.SeriesDescription = s.RetrieveAETitle = ""
    s.ProtocolName, s.SeriesInstanceUID = "TEST", ARC + ".1.1"
    r = Dataset()
    r.ReferencedSOPClassUID, r.ReferencedSOPInstanceUID = CTImageStorage, ARC + ".1.1.1"
    s.ReferencedImageSequence, s.ReferencedNonImageCompositeSOPInstanceSequence = Sequence([r]), Sequence()
    d.PerformedSeriesSequence = Sequence([s])
    return d


def mpps():
    a = assoc(MPPS)
    u = f"{ARC}.8.{int(time.time())}"
    for name, f in (
        ("N-CREATE IN PROGRESS", lambda: a.send_n_create(create(), MPPS, u + ".1")),
        ("N-CREATE same UID again", lambda: a.send_n_create(create(), MPPS, u + ".1")),
        ("N-CREATE with status COMPLETED", lambda: a.send_n_create(create("COMPLETED"), MPPS, u + ".2")),
        ("N-CREATE without Modality (Type 1)", lambda: a.send_n_create(create(drop="Modality"), MPPS, u + ".3")),
        ("N-SET unknown UID", lambda: a.send_n_set(final("COMPLETED"), MPPS, u + ".99")),
        ("N-SET COMPLETED", lambda: a.send_n_set(final("COMPLETED"), MPPS, u + ".1")),
        ("N-SET after COMPLETED", lambda: a.send_n_set(final("DISCONTINUED"), MPPS, u + ".1"))):
        print(f"MPPS {name}: {st(f()[0])}")
    a.release()


def commit(mode):
    got, done = [], threading.Event()

    def on_report(e):
        i = e.event_information
        got.append((round(time.time() - t0, 2), e.assoc.is_requestor, e.assoc.requestor.ae_title, e.event_type,
                    str(i.get("TransactionUID")),
                    [str(x.ReferencedSOPInstanceUID)[-5:] for x in i.get("ReferencedSOPSequence") or []],
                    [(str(x.ReferencedSOPInstanceUID)[-5:], f"{x.FailureReason:04X}") for x in i.get("FailedSOPSequence") or []]))
        done.set()
        return 0x0000, None

    def on_acc(e):
        r = e.assoc.requestor.role_selection
        print("   incoming association from", e.assoc.requestor.ae_title, "roles",
              {k.name: (v.scu_role, v.scp_role) for k, v in r.items()})

    h = [(evt.EVT_N_EVENT_REPORT, on_report)]
    lst = AE("DVTMOD")
    lst.add_supported_context(SC, scu_role=True, scp_role=True)
    srv = lst.start_server(("0.0.0.0", 11115), block=False, evt_handlers=h + [(evt.EVT_ACCEPTED, on_acc)])
    for label, uids in (("one stored", ["1.1.1"]), ("one stored, one unknown", ["1.1.1", "1.1.77"])):
        got.clear(); done.clear()
        d = Dataset()
        d.TransactionUID = f"{ARC}.7.{int(time.time() * 1000)}"
        d.ReferencedSOPSequence = Sequence()
        for x in uids:
            r = Dataset()
            r.ReferencedSOPClassUID, r.ReferencedSOPInstanceUID = CTImageStorage, f"{ARC}.{x}"
            d.ReferencedSOPSequence.append(r)
        a = assoc(SC, handlers=h)
        t0 = time.time()
        s, _ = a.send_n_action(d, 1, SC, "1.2.840.10008.1.20.1.1")
        print(f"COMMIT {label} ({mode}): N-ACTION {st(s)}")
        if mode == "new":
            a.release()
        ok = done.wait(15)
        time.sleep(0.5)
        for g in got:
            print(f"   report after {g[0]}s on {'the same' if g[1] else 'a new'} association, requestor {g[2]},"
                  f" event type {g[3]}, transaction {'matches' if g[4] == d.TransactionUID else 'DIFFERS'},"
                  f" referenced {g[5]}, failed {g[6]}")
        if not ok:
            print("   NO REPORT in 15 s")
        if a.is_established:
            a.release()
    srv.shutdown()


{"mwl": mwl, "mpps": mpps}.get(op, lambda: commit(sys.argv[5]))()
