"""Synthetic fixtures for the LibreDVT 0.4 design spike (no patient data).
Writes two CT-like instances and three worklist items to /w."""
import os
from pydicom.dataset import Dataset, FileMetaDataset
from pydicom.sequence import Sequence
from pydicom.uid import ExplicitVRLittleEndian

ARC = "1.3.6.1.4.1.67686.9.3.400"


def save(ds, path, cls, uid):
    m = FileMetaDataset()
    m.MediaStorageSOPClassUID, m.MediaStorageSOPInstanceUID = cls, uid
    m.TransferSyntaxUID = ExplicitVRLittleEndian
    m.ImplementationClassUID = ARC + ".0"
    ds.file_meta = m
    ds.save_as(path, enforce_file_format=True)


os.makedirs("/w/img", exist_ok=True)
for i in (1, 2):
    d = Dataset()
    d.SOPClassUID, d.SOPInstanceUID = "1.2.840.10008.5.1.4.1.1.2", f"{ARC}.1.1.{i}"
    d.StudyInstanceUID, d.SeriesInstanceUID = ARC + ".1", ARC + ".1.1"
    d.PatientName, d.PatientID, d.Modality = "LIBREDVT^TEST", "LIBREDVT-1", "CT"
    d.StudyDate, d.StudyTime, d.AccessionNumber, d.StudyID = "20261223", "120000", "LDVT1", "1"
    d.PatientBirthDate, d.PatientSex, d.ReferringPhysicianName = "", "", ""
    d.SeriesNumber, d.InstanceNumber = 1, i
    d.Rows = d.Columns = 8
    d.BitsAllocated, d.BitsStored, d.HighBit, d.PixelRepresentation = 16, 16, 15, 0
    d.SamplesPerPixel, d.PhotometricInterpretation = 1, "MONOCHROME2"
    d.PixelData = bytes(128)
    save(d, f"/w/img/{i}.dcm", d.SOPClassUID, d.SOPInstanceUID)

# n, station AE, modality, start date, SPS ID (Type 1 return key; item 3 has none)
for n, ae, mod, date, sps in ((1, "DVTMOD", "CT", "20261223", "SPS1"),
                              (2, "OTHER", "MR", "20261224", "SPS2"),
                              (3, "DVTMOD", "CT", "20261223", None)):
    d = Dataset()
    d.SpecificCharacterSet = "ISO_IR 100"
    d.PatientName, d.PatientID = f"LIBREDVT^TEST{n}", f"LIBREDVT-{n}"
    d.PatientBirthDate, d.PatientSex = "19700101", "O"
    d.AccessionNumber, d.StudyInstanceUID = f"LDVT{n}", f"{ARC}.{n}"
    d.RequestedProcedureID, d.RequestedProcedureDescription = f"RP{n}", "TEST PROCEDURE"
    s = Dataset()
    s.ScheduledStationAETitle, s.Modality = ae, mod
    s.ScheduledProcedureStepStartDate, s.ScheduledProcedureStepStartTime = date, "090000"
    s.ScheduledPerformingPhysicianName = ""
    s.ScheduledProcedureStepDescription = "TEST STEP"
    if sps:
        s.ScheduledProcedureStepID = sps
    d.ScheduledProcedureStepSequence = Sequence([s])
    for sub in ("dcmtk/WLM", "orthanc"):
        os.makedirs(f"/w/wl/{sub}", exist_ok=True)
        save(d, f"/w/wl/{sub}/{n}.wl", "1.2.840.10008.5.1.4.31", f"{ARC}.9.{n}")
open("/w/wl/dcmtk/WLM/lockfile", "w").close()
