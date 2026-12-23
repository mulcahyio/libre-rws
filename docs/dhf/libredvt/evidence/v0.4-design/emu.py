"""LibreDVT 0.4 design spike: can pynetdicom play the PACS/RIS side for
independent modality clients? Prototype only, not product code.
AE DVTPACS on 11112; MODE=same|new|before chooses how the commitment
report is sent; new reports go to REPORT_HOST:REPORT_PORT."""
import os, threading, time
from pydicom import dcmread
from pydicom.dataset import Dataset
from pydicom.sequence import Sequence
from pynetdicom import AE, evt, build_role, AllStoragePresentationContexts, ALL_TRANSFER_SYNTAXES
from pynetdicom.sop_class import (ModalityPerformedProcedureStep as MPPS, Verification,
    ModalityWorklistInformationFind as MWL, StorageCommitmentPushModel as SC)

MODE, WK = os.environ.get("MODE", "new"), "1.2.840.10008.1.20.1.1"
stored, pps = {}, {}


def log(*a):
    print("EMU", *a, flush=True)


def on_find(e):
    log("C-FIND from", e.assoc.requestor.ae_title, "keys", len(e.identifier))
    for n in (1, 2):
        yield 0xFF00, dcmread(f"/w/wl/orthanc/{n}.wl")[0x00080005:]
    yield 0x0000, None


def on_create(e):
    uid, d = str(e.request.AffectedSOPInstanceUID), e.attribute_list
    log("N-CREATE", d.get("PerformedProcedureStepStatus"), "uid given:", e.request.AffectedSOPInstanceUID is not None)
    if d.get("PerformedProcedureStepStatus") != "IN PROGRESS":
        return 0x0106, None
    if uid in pps:
        return 0x0111, None
    pps[uid] = d
    return 0x0000, d


def on_set(e):
    uid, d = str(e.request.RequestedSOPInstanceUID), e.modification_list
    n = sum(len(s.get("ReferencedImageSequence") or []) for s in d.get("PerformedSeriesSequence") or [])
    log("N-SET", d.get("PerformedProcedureStepStatus"), "known:", uid in pps, "images:", n)
    if uid not in pps:
        return 0x0112, None
    pps[uid].update(d)
    return 0x0000, pps[uid]


def on_store(e):
    stored[str(e.request.AffectedSOPInstanceUID)] = 1
    log("C-STORE", str(e.request.AffectedSOPInstanceUID)[-8:])
    return 0x0000


def report(rq):
    d = Dataset()
    d.TransactionUID, d.ReferencedSOPSequence = rq.TransactionUID, Sequence()
    bad = Sequence()
    for i in rq.ReferencedSOPSequence:
        r = Dataset()
        r.ReferencedSOPClassUID, r.ReferencedSOPInstanceUID = i.ReferencedSOPClassUID, i.ReferencedSOPInstanceUID
        if str(i.ReferencedSOPInstanceUID) in stored:
            d.ReferencedSOPSequence.append(r)
        else:
            r.FailureReason = 0x0112
            bad.append(r)
    if bad:
        d.FailedSOPSequence = bad
    return d, 2 if bad else 1


def on_action(e):
    d, ev = report(e.action_information)
    who = e.assoc.requestor.ae_title
    log("N-ACTION from", who, "refs", len(e.action_information.ReferencedSOPSequence), "event type", ev)
    if MODE == "before":
        log("report before the N-ACTION response:", e.assoc.send_n_event_report(d, ev, SC, WK)[0])
    elif MODE == "same":
        def later(a=e.assoc):
            time.sleep(1)
            log("report, same association:", a.send_n_event_report(d, ev, SC, WK)[0] if a.is_established else "gone")
        threading.Thread(target=later).start()
    else:
        def later():
            time.sleep(1)
            ae = AE("DVTPACS")
            ae.add_requested_context(SC)
            a = ae.associate(os.environ["REPORT_HOST"], int(os.environ["REPORT_PORT"]), ae_title=who,
                             ext_neg=[build_role(SC, scp_role=True)])
            log("report, new association:", a.is_established and a.send_n_event_report(d, ev, SC, WK)[0])
            if a.is_established:
                a.release()
        threading.Thread(target=later).start()
    return 0x0000, None


ae = AE("DVTPACS")
ae.require_called_aet = True
for c in (Verification, MWL, MPPS, SC):
    ae.add_supported_context(c)
for c in AllStoragePresentationContexts:
    ae.add_supported_context(c.abstract_syntax, ALL_TRANSFER_SYNTAXES)
ae.start_server(("0.0.0.0", 11112), evt_handlers=[(evt.EVT_C_FIND, on_find), (evt.EVT_N_CREATE, on_create),
    (evt.EVT_N_SET, on_set), (evt.EVT_C_STORE, on_store), (evt.EVT_N_ACTION, on_action)])
