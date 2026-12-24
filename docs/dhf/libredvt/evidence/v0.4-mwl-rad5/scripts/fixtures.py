"""Synthetic worklists for the RAD-5 cross-check (no patient data).

One item per station AE title: RAD5OK is complete, each other one breaks one
rule of the profile (DVT-SRS-207). Every file holds all Type 2 keys, so an
Orthanc that returns only what its file holds can pass. Values a report of a
production target must not hold contain ZQX. UIDs: QMS-REG-001 run-time arc.
"""
import os

from pydicom.dataset import Dataset, FileMetaDataset
from pydicom.sequence import Sequence
from pydicom.uid import ExplicitVRLittleEndian

ARC = "1.3.6.1.4.1.67686.9.3.1000"
CASES = ("RAD5OK", "RAD5ACC", "RAD5REQ", "RAD5PROT", "RAD5REAS", "RAD5TWO", "RAD5OTHER")


def code(meaning=True):
    c = Dataset()
    c.CodeValue, c.CodingSchemeDesignator = "ZQXC", "99LDVT"
    if meaning:
        c.CodeMeaning = "ZQX MEANING"
    return Sequence([c])


def study(uid):
    r = Dataset()
    r.ReferencedSOPClassUID, r.ReferencedSOPInstanceUID = "1.2.840.10008.3.1.2.3.1", uid
    return r


for n, case in enumerate(CASES, 1):
    d = Dataset()
    uid = f"{ARC}.{n}"
    for k in ("PatientBirthDate", "PatientSex", "PatientWeight", "ConfidentialityConstraintOnPatientDataDescription", "PatientState",
              "PregnancyStatus", "MedicalAlerts", "Allergies", "SpecialNeeds", "RequestingPhysician", "ReferringPhysicianName",
              "AdmissionID", "CurrentPatientLocation", "RequestedProcedurePriority", "PatientTransportArrangements"):
        setattr(d, k, None)
    d.ReferencedPatientSequence = Sequence([])
    d.PatientName, d.PatientID, d.StudyInstanceUID = f"LIBREDVT^ZQX{n}", f"ZQXID{n}", uid
    d.AccessionNumber = "" if case == "RAD5ACC" else f"ZQXA{n}"
    d.RequestedProcedureID, d.RequestedProcedureDescription = f"ZQXR{n}", "ZQX PROCEDURE"
    d.RequestedProcedureCodeSequence = code(case != "RAD5REQ")
    d.ReasonForRequestedProcedureCodeSequence = code(case != "RAD5REAS")
    d.ReferencedStudySequence = Sequence([study(uid + ".7" if case == "RAD5OTHER" else uid)] * (2 if case == "RAD5TWO" else 1))
    s = Dataset()
    s.ScheduledStationAETitle, s.Modality = case, "CT"
    s.ScheduledProcedureStepStartDate, s.ScheduledProcedureStepStartTime = "20261223", "090000"
    s.ScheduledPerformingPhysicianName = s.ScheduledStationName = s.ScheduledProcedureStepLocation = None
    s.ScheduledProcedureStepDescription, s.ScheduledProcedureStepID = "ZQX STEP", f"ZQXS{n}"
    s.ScheduledProtocolCodeSequence = code(case != "RAD5PROT")
    d.ScheduledProcedureStepSequence = Sequence([s])
    m = FileMetaDataset()
    m.MediaStorageSOPClassUID, m.MediaStorageSOPInstanceUID = "1.2.840.10008.5.1.4.31", f"{ARC}.9.{n}"
    m.TransferSyntaxUID, m.ImplementationClassUID = ExplicitVRLittleEndian, ARC + ".0"
    d.file_meta = m
    for sub in ("dcmtk/WLM", "orthanc"):
        os.makedirs(f"/w/wl/{sub}", exist_ok=True)
        d.save_as(f"/w/wl/{sub}/{n}.wl", enforce_file_format=True)
open("/w/wl/dcmtk/WLM/lockfile", "w").close()
