"""Synthetic worklists for the W1 cross-check (no patient data).

Writes to /w/wl/dcmtk/WLM (wlmscpfs) and /w/wl/orthanc. Every value a report
of a production target must not hold contains ZQX. UIDs are in LibreDVT's
arc for run-time synthetic data (QMS-REG-001).
"""
import os

from pydicom.dataset import Dataset, FileMetaDataset
from pydicom.sequence import Sequence
from pydicom.uid import ExplicitVRLittleEndian

ARC = "1.3.6.1.4.1.67686.9.3.1000"
MWL = "1.2.840.10008.5.1.4.31"

# number, station AE, modality, date
ITEMS = ((1, "DVTMOD", "CT", "20261223"), (2, "DVTMOD", "CT", "20261224"), (3, "OTHER", "MR", "20261223"))

for n, ae, modality, date in ITEMS:
    d = Dataset()
    d.SpecificCharacterSet = "ISO_IR 100"
    d.PatientName, d.PatientID = f"LIBREDVT^ZQXJ\u00f6rg{n}", f"ZQXID{n}"
    d.PatientBirthDate, d.PatientSex, d.PatientWeight = "19010203", "O", None
    d.AccessionNumber, d.StudyInstanceUID = f"ZQXA{n}", f"{ARC}.{n}"
    d.RequestingPhysician = d.ReferringPhysicianName = "LIBREDVT^ZQXDOC"
    d.RequestedProcedureID, d.RequestedProcedureDescription = f"ZQXR{n}", "ZQX PROCEDURE"
    s = Dataset()
    s.ScheduledStationAETitle, s.Modality = ae, modality
    s.ScheduledProcedureStepStartDate, s.ScheduledProcedureStepStartTime = date, "090000"
    s.ScheduledPerformingPhysicianName = ""
    s.ScheduledProcedureStepDescription, s.ScheduledProcedureStepID = "ZQX STEP", f"ZQXS{n}"
    d.ScheduledProcedureStepSequence = Sequence([s])
    m = FileMetaDataset()
    m.MediaStorageSOPClassUID, m.MediaStorageSOPInstanceUID = MWL, f"{ARC}.9.{n}"
    m.TransferSyntaxUID, m.ImplementationClassUID = ExplicitVRLittleEndian, ARC + ".0"
    d.file_meta = m
    for sub in ("dcmtk/WLM", "orthanc"):
        os.makedirs(f"/w/wl/{sub}", exist_ok=True)
        d.save_as(f"/w/wl/{sub}/{n}.wl", enforce_file_format=True)
open("/w/wl/dcmtk/WLM/lockfile", "w").close()
