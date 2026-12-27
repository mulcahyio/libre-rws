# LibreDVT DICOM Conformance Statement

| | |
|---|---|
| Document | DHF-DVT-DCS |
| Status | Versions 0.1 to 0.4 approved by Patrick Mulcahy on 2026-12-27 ([decision log](decision-log.md), entries 78 and 80). **Version 0.5 is a draft and waits for approval.** Not a released labeling document |
| Product | **LibreDVT** (binary `libredvt`), the DICOM validation and test tool of Libre RWS, version **0.4** (release 0.4.0) |
| Manufacturer | Libre Systems (being formed) |
| Date | 2026-12-27 |
| Standard | DICOM PS3.2 2026d, Annex N (normative template), and the other parts of DICOM 2026d |
| Written by | Claude, from the code and from a recorded run of LibreDVT. A human reviews and approves |
| Issue | [#120](https://github.com/mulcahyio/libre-rws/issues/120) |
| Related | [SRS](SRS.md), [plan and target schema](plan-schema.md), [cybersecurity](cybersecurity.md), [UID registry](../../qms/uid-registry.md), [evidence](evidence/v0.4-dcs/README.md) |

## 1 Overview

LibreDVT tests other DICOM systems. An operator writes a test plan and runs it
against one **target**: LibreDVT then acts as an ordinary DICOM or DICOMweb
client and reports whether the target answered correctly. It is not a
modality, archive or workstation, does not display images, and is not a
medical device.

LibreDVT only connects while a plan runs. It accepts connections only during
a `move` step, when its built-in Storage SCP receives what the target sends.

```
  LibreDVT (AE title LIBREDVT by default)               Target
  +--------------------------------------+
  | Verification SCU                     | -- C-ECHO ------------------>
  | Storage SCU                          | -- C-STORE ----------------->
  | Query/Retrieve SCU (Study Root)      | -- C-FIND, C-MOVE ---------->
  | Storage SCP (only during `move`)     | <- C-STORE ------------------
  | Modality Worklist SCU                | -- C-FIND ------------------>
  | Modality Performed Procedure Step SCU| -- N-CREATE, N-SET --------->
  | DICOMweb user agent                  | -- QIDO-RS, WADO-RS, STOW-RS >
  +--------------------------------------+
```

**Some steps break the rules on purpose**, to see whether the target refuses:
wrong AE titles (`reject`), clear text or TLS 1.0/1.1 (`tls_reject`), and
MPPS requests a correct SCP must refuse (`mpps`). Section 3.3.2 lists them.

### 1.1 Content and Transfer

As an SCU, LibreDVT sends the objects the operator gives it, each in the
transfer syntax of its file. It does not convert pixel data. It proposes the
SOP class and transfer syntax of the file, whatever they are, so Tables 1-1
and 1-2 do not limit what it can send. As an SCP it accepts every class of
Table 1-1 in every transfer syntax of Table 1-2. "Accepts" means it receives
the object to compare it with the one sent; it does not interpret it.

**Table 1-1. Storage SOP Classes**

<!-- dvt-dcs:begin storage-sop-classes -->
| SOP Class | UID | SCU | SCP |
|---|---|---|---|
| Computed Radiography Image Storage | `1.2.840.10008.5.1.4.1.1.1` | Y | Y |
| Digital X-Ray Image Storage - For Presentation | `1.2.840.10008.5.1.4.1.1.1.1` | Y | Y |
| Digital X-Ray Image Storage - For Processing | `1.2.840.10008.5.1.4.1.1.1.1.1` | Y | Y |
| Digital Mammography X-Ray Image Storage - For Presentation | `1.2.840.10008.5.1.4.1.1.1.2` | Y | Y |
| Digital Mammography X-Ray Image Storage - For Processing | `1.2.840.10008.5.1.4.1.1.1.2.1` | Y | Y |
| Digital Intra-Oral X-Ray Image Storage - For Presentation | `1.2.840.10008.5.1.4.1.1.1.3` | Y | Y |
| Digital Intra-Oral X-Ray Image Storage - For Processing | `1.2.840.10008.5.1.4.1.1.1.3.1` | Y | Y |
| Encapsulated PDF Storage | `1.2.840.10008.5.1.4.1.1.104.1` | Y | Y |
| Encapsulated CDA Storage | `1.2.840.10008.5.1.4.1.1.104.2` | Y | Y |
| Encapsulated STL Storage | `1.2.840.10008.5.1.4.1.1.104.3` | Y | Y |
| Encapsulated OBJ Storage | `1.2.840.10008.5.1.4.1.1.104.4` | Y | Y |
| Encapsulated MTL Storage | `1.2.840.10008.5.1.4.1.1.104.5` | Y | Y |
| Grayscale Softcopy Presentation State Storage | `1.2.840.10008.5.1.4.1.1.11.1` | Y | Y |
| Segmented Volume Rendering Volumetric Presentation State Storage | `1.2.840.10008.5.1.4.1.1.11.10` | Y | Y |
| Multiple Volume Rendering Volumetric Presentation State Storage | `1.2.840.10008.5.1.4.1.1.11.11` | Y | Y |
| Variable Modality LUT Softcopy Presentation State Storage | `1.2.840.10008.5.1.4.1.1.11.12` | Y | Y |
| Color Softcopy Presentation State Storage | `1.2.840.10008.5.1.4.1.1.11.2` | Y | Y |
| Pseudo-Color Softcopy Presentation State Storage | `1.2.840.10008.5.1.4.1.1.11.3` | Y | Y |
| Blending Softcopy Presentation State Storage | `1.2.840.10008.5.1.4.1.1.11.4` | Y | Y |
| XA/XRF Grayscale Softcopy Presentation State Storage | `1.2.840.10008.5.1.4.1.1.11.5` | Y | Y |
| Grayscale Planar MPR Volumetric Presentation State Storage | `1.2.840.10008.5.1.4.1.1.11.6` | Y | Y |
| Compositing Planar MPR Volumetric Presentation State Storage | `1.2.840.10008.5.1.4.1.1.11.7` | Y | Y |
| Advanced Blending Presentation State Storage | `1.2.840.10008.5.1.4.1.1.11.8` | Y | Y |
| Volume Rendering Volumetric Presentation State Storage | `1.2.840.10008.5.1.4.1.1.11.9` | Y | Y |
| X-Ray Angiographic Image Storage | `1.2.840.10008.5.1.4.1.1.12.1` | Y | Y |
| Enhanced XA Image Storage | `1.2.840.10008.5.1.4.1.1.12.1.1` | Y | Y |
| X-Ray Radiofluoroscopic Image Storage | `1.2.840.10008.5.1.4.1.1.12.2` | Y | Y |
| Enhanced XRF Image Storage | `1.2.840.10008.5.1.4.1.1.12.2.1` | Y | Y |
| Positron Emission Tomography Image Storage | `1.2.840.10008.5.1.4.1.1.128` | Y | Y |
| Legacy Converted Enhanced PET Image Storage | `1.2.840.10008.5.1.4.1.1.128.1` | Y | Y |
| X-Ray 3D Angiographic Image Storage | `1.2.840.10008.5.1.4.1.1.13.1.1` | Y | Y |
| X-Ray 3D Craniofacial Image Storage | `1.2.840.10008.5.1.4.1.1.13.1.2` | Y | Y |
| Breast Tomosynthesis Image Storage | `1.2.840.10008.5.1.4.1.1.13.1.3` | Y | Y |
| Breast Projection X-Ray Image Storage - For Presentation | `1.2.840.10008.5.1.4.1.1.13.1.4` | Y | Y |
| Breast Projection X-Ray Image Storage - For Processing | `1.2.840.10008.5.1.4.1.1.13.1.5` | Y | Y |
| Enhanced PET Image Storage | `1.2.840.10008.5.1.4.1.1.130` | Y | Y |
| Basic Structured Display Storage | `1.2.840.10008.5.1.4.1.1.131` | Y | Y |
| Intravascular Optical Coherence Tomography Image Storage - For Presentation | `1.2.840.10008.5.1.4.1.1.14.1` | Y | Y |
| Intravascular Optical Coherence Tomography Image Storage - For Processing | `1.2.840.10008.5.1.4.1.1.14.2` | Y | Y |
| CT Image Storage | `1.2.840.10008.5.1.4.1.1.2` | Y | Y |
| Enhanced CT Image Storage | `1.2.840.10008.5.1.4.1.1.2.1` | Y | Y |
| Legacy Converted Enhanced CT Image Storage | `1.2.840.10008.5.1.4.1.1.2.2` | Y | Y |
| Nuclear Medicine Image Storage | `1.2.840.10008.5.1.4.1.1.20` | Y | Y |
| CT Performed Procedure Protocol Storage | `1.2.840.10008.5.1.4.1.1.200.2` | Y | Y |
| XA Performed Procedure Protocol Storage | `1.2.840.10008.5.1.4.1.1.200.8` | Y | Y |
| Ultrasound Multi-frame Image Storage | `1.2.840.10008.5.1.4.1.1.3.1` | Y | Y |
| Parametric Map Storage | `1.2.840.10008.5.1.4.1.1.30` | Y | Y |
| MR Image Storage | `1.2.840.10008.5.1.4.1.1.4` | Y | Y |
| Enhanced MR Image Storage | `1.2.840.10008.5.1.4.1.1.4.1` | Y | Y |
| MR Spectroscopy Storage | `1.2.840.10008.5.1.4.1.1.4.2` | Y | Y |
| Enhanced MR Color Image Storage | `1.2.840.10008.5.1.4.1.1.4.3` | Y | Y |
| Legacy Converted Enhanced MR Image Storage | `1.2.840.10008.5.1.4.1.1.4.4` | Y | Y |
| RT Image Storage | `1.2.840.10008.5.1.4.1.1.481.1` | Y | Y |
| RT Physician Intent Storage | `1.2.840.10008.5.1.4.1.1.481.10` | Y | Y |
| RT Segment Annotation Storage | `1.2.840.10008.5.1.4.1.1.481.11` | Y | Y |
| RT Radiation Set Storage | `1.2.840.10008.5.1.4.1.1.481.12` | Y | Y |
| C-Arm Photon-Electron Radiation Storage | `1.2.840.10008.5.1.4.1.1.481.13` | Y | Y |
| Tomotherapeutic Radiation Storage | `1.2.840.10008.5.1.4.1.1.481.14` | Y | Y |
| Robotic-Arm Radiation Storage | `1.2.840.10008.5.1.4.1.1.481.15` | Y | Y |
| RT Radiation Record Set Storage | `1.2.840.10008.5.1.4.1.1.481.16` | Y | Y |
| RT Radiation Salvage Record Storage | `1.2.840.10008.5.1.4.1.1.481.17` | Y | Y |
| Tomotherapeutic Radiation Record Storage | `1.2.840.10008.5.1.4.1.1.481.18` | Y | Y |
| C-Arm Photon-Electron Radiation Record Storage | `1.2.840.10008.5.1.4.1.1.481.19` | Y | Y |
| RT Dose Storage | `1.2.840.10008.5.1.4.1.1.481.2` | Y | Y |
| Robotic Radiation Record Storage | `1.2.840.10008.5.1.4.1.1.481.20` | Y | Y |
| RT Radiation Set Delivery Instruction Storage | `1.2.840.10008.5.1.4.1.1.481.21` | Y | Y |
| RT Treatment Preparation Storage | `1.2.840.10008.5.1.4.1.1.481.22` | Y | Y |
| Enhanced RT Image Storage | `1.2.840.10008.5.1.4.1.1.481.23` | Y | Y |
| Enhanced Continuous RT Image Storage | `1.2.840.10008.5.1.4.1.1.481.24` | Y | Y |
| RT Patient Position Acquisition Instruction Storage | `1.2.840.10008.5.1.4.1.1.481.25` | Y | Y |
| RT Structure Set Storage | `1.2.840.10008.5.1.4.1.1.481.3` | Y | Y |
| RT Beams Treatment Record Storage | `1.2.840.10008.5.1.4.1.1.481.4` | Y | Y |
| RT Plan Storage | `1.2.840.10008.5.1.4.1.1.481.5` | Y | Y |
| RT Brachy Treatment Record Storage | `1.2.840.10008.5.1.4.1.1.481.6` | Y | Y |
| RT Treatment Summary Record Storage | `1.2.840.10008.5.1.4.1.1.481.7` | Y | Y |
| RT Ion Plan Storage | `1.2.840.10008.5.1.4.1.1.481.8` | Y | Y |
| RT Ion Beams Treatment Record Storage | `1.2.840.10008.5.1.4.1.1.481.9` | Y | Y |
| Ultrasound Image Storage | `1.2.840.10008.5.1.4.1.1.6.1` | Y | Y |
| Enhanced US Volume Storage | `1.2.840.10008.5.1.4.1.1.6.2` | Y | Y |
| Photoacoustic Image Storage | `1.2.840.10008.5.1.4.1.1.6.3` | Y | Y |
| Raw Data Storage | `1.2.840.10008.5.1.4.1.1.66` | Y | Y |
| Spatial Registration Storage | `1.2.840.10008.5.1.4.1.1.66.1` | Y | Y |
| Spatial Fiducials Storage | `1.2.840.10008.5.1.4.1.1.66.2` | Y | Y |
| Deformable Spatial Registration Storage | `1.2.840.10008.5.1.4.1.1.66.3` | Y | Y |
| Segmentation Storage | `1.2.840.10008.5.1.4.1.1.66.4` | Y | Y |
| Surface Segmentation Storage | `1.2.840.10008.5.1.4.1.1.66.5` | Y | Y |
| Tractography Results Storage | `1.2.840.10008.5.1.4.1.1.66.6` | Y | Y |
| Label Map Segmentation Storage | `1.2.840.10008.5.1.4.1.1.66.7` | Y | Y |
| Height Map Segmentation Storage | `1.2.840.10008.5.1.4.1.1.66.8` | Y | Y |
| Real World Value Mapping Storage | `1.2.840.10008.5.1.4.1.1.67` | Y | Y |
| Surface Scan Mesh Storage | `1.2.840.10008.5.1.4.1.1.68.1` | Y | Y |
| Surface Scan Point Cloud Storage | `1.2.840.10008.5.1.4.1.1.68.2` | Y | Y |
| Secondary Capture Image Storage | `1.2.840.10008.5.1.4.1.1.7` | Y | Y |
| Multi-frame Single Bit Secondary Capture Image Storage | `1.2.840.10008.5.1.4.1.1.7.1` | Y | Y |
| Multi-frame Grayscale Byte Secondary Capture Image Storage | `1.2.840.10008.5.1.4.1.1.7.2` | Y | Y |
| Multi-frame Grayscale Word Secondary Capture Image Storage | `1.2.840.10008.5.1.4.1.1.7.3` | Y | Y |
| Multi-frame True Color Secondary Capture Image Storage | `1.2.840.10008.5.1.4.1.1.7.4` | Y | Y |
| VL Endoscopic Image Storage | `1.2.840.10008.5.1.4.1.1.77.1.1` | Y | Y |
| Video Endoscopic Image Storage | `1.2.840.10008.5.1.4.1.1.77.1.1.1` | Y | Y |
| VL Microscopic Image Storage | `1.2.840.10008.5.1.4.1.1.77.1.2` | Y | Y |
| Video Microscopic Image Storage | `1.2.840.10008.5.1.4.1.1.77.1.2.1` | Y | Y |
| VL Slide-Coordinates Microscopic Image Storage | `1.2.840.10008.5.1.4.1.1.77.1.3` | Y | Y |
| VL Photographic Image Storage | `1.2.840.10008.5.1.4.1.1.77.1.4` | Y | Y |
| Video Photographic Image Storage | `1.2.840.10008.5.1.4.1.1.77.1.4.1` | Y | Y |
| Ophthalmic Photography 8 Bit Image Storage | `1.2.840.10008.5.1.4.1.1.77.1.5.1` | Y | Y |
| Ophthalmic Photography 16 Bit Image Storage | `1.2.840.10008.5.1.4.1.1.77.1.5.2` | Y | Y |
| Stereometric Relationship Storage | `1.2.840.10008.5.1.4.1.1.77.1.5.3` | Y | Y |
| Ophthalmic Tomography Image Storage | `1.2.840.10008.5.1.4.1.1.77.1.5.4` | Y | Y |
| Wide Field Ophthalmic Photography Stereographic Projection Image Storage | `1.2.840.10008.5.1.4.1.1.77.1.5.5` | Y | Y |
| Wide Field Ophthalmic Photography 3D Coordinates Image Storage | `1.2.840.10008.5.1.4.1.1.77.1.5.6` | Y | Y |
| Ophthalmic Optical Coherence Tomography En Face Image Storage | `1.2.840.10008.5.1.4.1.1.77.1.5.7` | Y | Y |
| Ophthalmic Optical Coherence Tomography B-scan Volume Analysis Storage | `1.2.840.10008.5.1.4.1.1.77.1.5.8` | Y | Y |
| VL Whole Slide Microscopy Image Storage | `1.2.840.10008.5.1.4.1.1.77.1.6` | Y | Y |
| Dermoscopic Photography Image Storage | `1.2.840.10008.5.1.4.1.1.77.1.7` | Y | Y |
| Confocal Microscopy Image Storage | `1.2.840.10008.5.1.4.1.1.77.1.8` | Y | Y |
| Confocal Microscopy Tiled Pyramidal Image Storage | `1.2.840.10008.5.1.4.1.1.77.1.9` | Y | Y |
| Lensometry Measurements Storage | `1.2.840.10008.5.1.4.1.1.78.1` | Y | Y |
| Autorefraction Measurements Storage | `1.2.840.10008.5.1.4.1.1.78.2` | Y | Y |
| Keratometry Measurements Storage | `1.2.840.10008.5.1.4.1.1.78.3` | Y | Y |
| Subjective Refraction Measurements Storage | `1.2.840.10008.5.1.4.1.1.78.4` | Y | Y |
| Visual Acuity Measurements Storage | `1.2.840.10008.5.1.4.1.1.78.5` | Y | Y |
| Spectacle Prescription Report Storage | `1.2.840.10008.5.1.4.1.1.78.6` | Y | Y |
| Ophthalmic Axial Measurements Storage | `1.2.840.10008.5.1.4.1.1.78.7` | Y | Y |
| Intraocular Lens Calculations Storage | `1.2.840.10008.5.1.4.1.1.78.8` | Y | Y |
| Macular Grid Thickness and Volume Report Storage | `1.2.840.10008.5.1.4.1.1.79.1` | Y | Y |
| Ophthalmic Visual Field Static Perimetry Measurements Storage | `1.2.840.10008.5.1.4.1.1.80.1` | Y | Y |
| Ophthalmic Thickness Map Storage | `1.2.840.10008.5.1.4.1.1.81.1` | Y | Y |
| Corneal Topography Map Storage | `1.2.840.10008.5.1.4.1.1.82.1` | Y | Y |
| Basic Text SR Storage | `1.2.840.10008.5.1.4.1.1.88.11` | Y | Y |
| Enhanced SR Storage | `1.2.840.10008.5.1.4.1.1.88.22` | Y | Y |
| Comprehensive SR Storage | `1.2.840.10008.5.1.4.1.1.88.33` | Y | Y |
| Comprehensive 3D SR Storage | `1.2.840.10008.5.1.4.1.1.88.34` | Y | Y |
| Extensible SR Storage | `1.2.840.10008.5.1.4.1.1.88.35` | Y | Y |
| Procedure Log Storage | `1.2.840.10008.5.1.4.1.1.88.40` | Y | Y |
| Mammography CAD SR Storage | `1.2.840.10008.5.1.4.1.1.88.50` | Y | Y |
| Key Object Selection Document Storage | `1.2.840.10008.5.1.4.1.1.88.59` | Y | Y |
| Chest CAD SR Storage | `1.2.840.10008.5.1.4.1.1.88.65` | Y | Y |
| X-Ray Radiation Dose SR Storage | `1.2.840.10008.5.1.4.1.1.88.67` | Y | Y |
| Radiopharmaceutical Radiation Dose SR Storage | `1.2.840.10008.5.1.4.1.1.88.68` | Y | Y |
| Colon CAD SR Storage | `1.2.840.10008.5.1.4.1.1.88.69` | Y | Y |
| Implantation Plan SR Storage | `1.2.840.10008.5.1.4.1.1.88.70` | Y | Y |
| Acquisition Context SR Storage | `1.2.840.10008.5.1.4.1.1.88.71` | Y | Y |
| Simplified Adult Echo SR Storage | `1.2.840.10008.5.1.4.1.1.88.72` | Y | Y |
| Patient Radiation Dose SR Storage | `1.2.840.10008.5.1.4.1.1.88.73` | Y | Y |
| Planned Imaging Agent Administration SR Storage | `1.2.840.10008.5.1.4.1.1.88.74` | Y | Y |
| Performed Imaging Agent Administration SR Storage | `1.2.840.10008.5.1.4.1.1.88.75` | Y | Y |
| Enhanced X-Ray Radiation Dose SR Storage | `1.2.840.10008.5.1.4.1.1.88.76` | Y | Y |
| Waveform Annotation SR Storage | `1.2.840.10008.5.1.4.1.1.88.77` | Y | Y |
| 12-lead ECG Waveform Storage | `1.2.840.10008.5.1.4.1.1.9.1.1` | Y | Y |
| General ECG Waveform Storage | `1.2.840.10008.5.1.4.1.1.9.1.2` | Y | Y |
| Ambulatory ECG Waveform Storage | `1.2.840.10008.5.1.4.1.1.9.1.3` | Y | Y |
| General 32-bit ECG Waveform Storage | `1.2.840.10008.5.1.4.1.1.9.1.4` | Y | Y |
| Waveform Presentation State Storage | `1.2.840.10008.5.1.4.1.1.9.100.1` | Y | Y |
| Waveform Acquisition Presentation State Storage | `1.2.840.10008.5.1.4.1.1.9.100.2` | Y | Y |
| Hemodynamic Waveform Storage | `1.2.840.10008.5.1.4.1.1.9.2.1` | Y | Y |
| Cardiac Electrophysiology Waveform Storage | `1.2.840.10008.5.1.4.1.1.9.3.1` | Y | Y |
| Basic Voice Audio Waveform Storage | `1.2.840.10008.5.1.4.1.1.9.4.1` | Y | Y |
| General Audio Waveform Storage | `1.2.840.10008.5.1.4.1.1.9.4.2` | Y | Y |
| Arterial Pulse Waveform Storage | `1.2.840.10008.5.1.4.1.1.9.5.1` | Y | Y |
| Respiratory Waveform Storage | `1.2.840.10008.5.1.4.1.1.9.6.1` | Y | Y |
| Multi-channel Respiratory Waveform Storage | `1.2.840.10008.5.1.4.1.1.9.6.2` | Y | Y |
| Routine Scalp Electroencephalogram Waveform Storage | `1.2.840.10008.5.1.4.1.1.9.7.1` | Y | Y |
| Electromyogram Waveform Storage | `1.2.840.10008.5.1.4.1.1.9.7.2` | Y | Y |
| Electrooculogram Waveform Storage | `1.2.840.10008.5.1.4.1.1.9.7.3` | Y | Y |
| Sleep Electroencephalogram Waveform Storage | `1.2.840.10008.5.1.4.1.1.9.7.4` | Y | Y |
| Body Position Waveform Storage | `1.2.840.10008.5.1.4.1.1.9.8.1` | Y | Y |
| Content Assessment Results Storage | `1.2.840.10008.5.1.4.1.1.90.1` | Y | Y |
| Microscopy Bulk Simple Annotations Storage | `1.2.840.10008.5.1.4.1.1.91.1` | Y | Y |
| RT Brachy Application Setup Delivery Instruction Storage | `1.2.840.10008.5.1.4.34.10` | Y | Y |
| RT Beams Delivery Instruction Storage | `1.2.840.10008.5.1.4.34.7` | Y | Y |
<!-- dvt-dcs:end storage-sop-classes -->

**Table 1-2. Transfer Syntaxes**

<!-- dvt-dcs:begin transfer-syntaxes -->
| Transfer Syntax | UID |
|---|---|
| Implicit VR Little Endian | `1.2.840.10008.1.2` |
| Explicit VR Little Endian | `1.2.840.10008.1.2.1` |
| Deflated Explicit VR Little Endian | `1.2.840.10008.1.2.1.99` |
| Explicit VR Big Endian | `1.2.840.10008.1.2.2` |
| JPEG Baseline (Process 1) | `1.2.840.10008.1.2.4.50` |
| JPEG Extended (Process 2 and 4) | `1.2.840.10008.1.2.4.51` |
| JPEG Lossless, Non-Hierarchical (Process 14) | `1.2.840.10008.1.2.4.57` |
| JPEG Lossless, Non-Hierarchical, First-Order Prediction (Process 14 [Selection Value 1]) | `1.2.840.10008.1.2.4.70` |
| JPEG-LS Lossless Image Compression | `1.2.840.10008.1.2.4.80` |
| JPEG-LS Lossy (Near-Lossless) Image Compression | `1.2.840.10008.1.2.4.81` |
| JPEG 2000 Image Compression (Lossless Only) | `1.2.840.10008.1.2.4.90` |
| JPEG 2000 Image Compression | `1.2.840.10008.1.2.4.91` |
| JPEG 2000 Part 2 Multi-component Image Compression (Lossless Only) | `1.2.840.10008.1.2.4.92` |
| JPEG 2000 Part 2 Multi-component Image Compression | `1.2.840.10008.1.2.4.93` |
| JPIP Referenced | `1.2.840.10008.1.2.4.94` |
| JPIP Referenced Deflate | `1.2.840.10008.1.2.4.95` |
| MPEG2 Main Profile / Main Level | `1.2.840.10008.1.2.4.100` |
| Fragmentable MPEG2 Main Profile / Main Level | `1.2.840.10008.1.2.4.100.1` |
| MPEG2 Main Profile / High Level | `1.2.840.10008.1.2.4.101` |
| Fragmentable MPEG2 Main Profile / High Level | `1.2.840.10008.1.2.4.101.1` |
| MPEG-4 AVC/H.264 High Profile / Level 4.1 | `1.2.840.10008.1.2.4.102` |
| Fragmentable MPEG-4 AVC/H.264 High Profile / Level 4.1 | `1.2.840.10008.1.2.4.102.1` |
| MPEG-4 AVC/H.264 BD-compatible High Profile / Level 4.1 | `1.2.840.10008.1.2.4.103` |
| Fragmentable MPEG-4 AVC/H.264 BD-compatible High Profile / Level 4.1 | `1.2.840.10008.1.2.4.103.1` |
| MPEG-4 AVC/H.264 High Profile / Level 4.2 For 2D Video | `1.2.840.10008.1.2.4.104` |
| Fragmentable MPEG-4 AVC/H.264 High Profile / Level 4.2 For 2D Video | `1.2.840.10008.1.2.4.104.1` |
| MPEG-4 AVC/H.264 High Profile / Level 4.2 For 3D Video | `1.2.840.10008.1.2.4.105` |
| Fragmentable MPEG-4 AVC/H.264 High Profile / Level 4.2 For 3D Video | `1.2.840.10008.1.2.4.105.1` |
| MPEG-4 AVC/H.264 Stereo High Profile / Level 4.2 | `1.2.840.10008.1.2.4.106` |
| Fragmentable MPEG-4 AVC/H.264 Stereo High Profile / Level 4.2 | `1.2.840.10008.1.2.4.106.1` |
| HEVC/H.265 Main Profile / Level 5.1 | `1.2.840.10008.1.2.4.107` |
| HEVC/H.265 Main 10 Profile / Level 5.1 | `1.2.840.10008.1.2.4.108` |
| JPEG XL Lossless | `1.2.840.10008.1.2.4.110` |
| JPEG XL JPEG Recompression | `1.2.840.10008.1.2.4.111` |
| JPEG XL | `1.2.840.10008.1.2.4.112` |
| High-Throughput JPEG 2000 Image Compression (Lossless Only) | `1.2.840.10008.1.2.4.201` |
| High-Throughput JPEG 2000 with RPCL Options Image Compression (Lossless Only) | `1.2.840.10008.1.2.4.202` |
| High-Throughput JPEG 2000 Image Compression | `1.2.840.10008.1.2.4.203` |
| JPIP HTJ2K Referenced | `1.2.840.10008.1.2.4.204` |
| JPIP HTJ2K Referenced Deflate | `1.2.840.10008.1.2.4.205` |
| RLE Lossless | `1.2.840.10008.1.2.5` |
| SMPTE ST 2110-20 Uncompressed Progressive Active Video | `1.2.840.10008.1.2.7.1` |
| SMPTE ST 2110-20 Uncompressed Interlaced Active Video | `1.2.840.10008.1.2.7.2` |
| SMPTE ST 2110-30 PCM Digital Audio | `1.2.840.10008.1.2.7.3` |
| Deflated Image Frame Compression | `1.2.840.10008.1.2.8.1` |
<!-- dvt-dcs:end transfer-syntaxes -->

### 1.2 DIMSE Services

**Table 1-3. DIMSE Services**

| Service | SOP Class | UID | SCU | SCP | Plan step |
|---|---|---|---|---|---|
| Verification | Verification | `1.2.840.10008.1.1` | Y | N | `echo`; also `reject` and `associate` |
| Storage | Table 1-1 | Table 1-1 | Y | Y (`move` only) | `store`, `move` |
| Query/Retrieve | Study Root Q/R Information Model - FIND | `1.2.840.10008.5.1.4.1.2.2.1` | Y | N | `find` |
| Query/Retrieve | Study Root Q/R Information Model - MOVE | `1.2.840.10008.5.1.4.1.2.2.2` | Y | N | `move` |
| Workflow Management | Modality Worklist Information Model - FIND | `1.2.840.10008.5.1.4.31` | Y | N | `mwl` |
| Workflow Management | Modality Performed Procedure Step | `1.2.840.10008.3.1.2.3.3` | Y | N | `mpps` |

Not supported: Patient Root, C-GET, Storage Commitment, Instance Availability
Notification, Unified Procedure Step, Print, and the MPPS Retrieve and
Notification SOP Classes. Storage Commitment is planned for LibreDVT 0.5.

### 1.3 DICOM Web Services

**Table 1-4. DICOMweb Services**

| Service | User agent | Origin server | Plan step |
|---|---|---|---|
| QIDO-RS (Search) | Y | N | `qido` |
| WADO-RS (Retrieve: study, series, instance, metadata) | Y | N | `wado` |
| STOW-RS (Store) | Y | N | `stow` |

### 1.4 Media Services - N/A

N/A. LibreDVT reads DICOM files but does not claim a media application profile.

### 1.5 Real-Time Video Service - N/A

N/A.

### 1.6 De-identification Profiles - N/A

N/A. Use test data only.

### 1.7 Specific Character Sets

Section 5.7.

## 2 Table of Contents

1. [Overview](#1-overview)
2. [Table of Contents](#2-table-of-contents)
3. [Introduction](#3-introduction)
4. [Implementation Model](#4-implementation-model)
5. [Service and Interoperability Description](#5-service-and-interoperability-description)
6. [Configuration](#6-configuration)
7. [Network and Media Communication Details](#7-network-and-media-communication-details)
8. [Security](#8-security)
9. [Information Object Definitions](#9-information-object-definitions)
10. [Structured Report Content Encoding](#10-structured-report-content-encoding---na)
11. [Security Details](#11-security-details)
12. [Mapping of Attributes](#12-mapping-of-attributes)

## 3 Introduction

### 3.1 Revision History

| Version | Date | Product version | Change |
|---|---|---|---|
| 0.1 | 2026-12-27 | LibreDVT 0.4 (development) | First version (issue #120). Wording approved by Patrick Mulcahy on 2026-12-27 |
| 0.2 | 2026-12-27 | LibreDVT 0.4 (development) | The Storage SCP checks the Called AE Title; development builds with a version number are told apart from the release (sections 3.3.1, 5.2.5, 7.1, 7.2.2) |
| 0.3 | 2026-12-27 | LibreDVT 0.4 (development) | Checked against the code on every change (section 3.3.3). Attributes in Tables 5-2, 12-1 and 12-2 are written with their full names. No change to what LibreDVT does |
| 0.4 | 2026-12-27 | LibreDVT 0.4.0 | Scope of release 0.4.0 (decision log, entry 79): Storage Commitment and the emulators are planned for 0.5 (sections 1.2, 3.3, 5.2.6). No change to what LibreDVT does |
| 0.5 | 2026-12-27 | LibreDVT 0.4.0 | `tls_pq` makes up to ten TLS handshakes, before seven (section 3.3.2) |

### 3.2 Audience

People who prepare a system to be tested with LibreDVT, plan or review such a
test, or connect LibreDVT to a PACS, RIS or modality in a lab. The reader
should know DICOM networking (PS3.4, PS3.7, PS3.8, PS3.18).

### 3.3 Remarks

- This statement describes LibreDVT 0.4.0. That version is released only when
  the signed tag `libredvt-v0.4.0` exists. The `mwl` and `mpps` steps are not
  in LibreDVT 0.3.0. The TLS checks also
  differ (see the [manual](../../../modules/dvt/README.md)).
- It describes what LibreDVT does on the network. It says nothing about the
  systems LibreDVT tests, and a passed test is not proof that a target
  conforms to DICOM.
- LibreDVT 0.4 does not act as a PACS, RIS or modality emulator. That is
  planned for 0.5, like Storage Commitment.
- LibreDVT makes **no IHE claims**. The `ihe-rad-5` profile of the `mwl` step
  checks the return keys of a *target* against IHE RAD-5; it does not make
  LibreDVT an IHE actor.

#### 3.3.1 Known deviations and limitations

| # | Deviation or limitation | Effect for the peer |
|---|---|---|
| 1 | **The Storage SCP chooses the transfer syntax by its own order** (Table 1-2), not by the proposer's. If one presentation context offers compressed and uncompressed syntaxes, it takes an uncompressed one | The target may decompress. Offer one transfer syntax per presentation context to send an object as stored |
| 2 | **The Storage SCP does not answer C-ECHO** and ignores a role selection proposal | A connection test from the target fails, even during a `move` step |
| 3 | **C-FIND and C-MOVE work at STUDY level only**, with one Study Instance UID per request | Other levels and keys of the target are not tested |
| 4 | **LibreDVT's own connections do not offer SecP384r1MLKEM1024** (section 11.2.5) | It cannot connect to a target that accepts only that group |

#### 3.3.2 Requests that are wrong on purpose

| Step | What is sent | Expected answer |
|---|---|---|
| `reject` | An association request with a Called or Calling AE Title the target should not know | A-ASSOCIATE-RJ |
| `associate` | Whatever contexts, roles and asynchronous operations window the plan lists | As the plan states |
| `mpps` | N-CREATE with an existing UID; N-CREATE that is not IN PROGRESS; N-SET after the final state. `refusals: false` turns this off | 0111H; 0106H; 0110H with Error ID A710H |
| `tls_reject` | A clear-text A-ASSOCIATE-RQ or HTTP request to a TLS port, a TLS 1.0 or 1.1 handshake, or TLS without a client certificate | Refused |
| `tls_pq` | Up to ten TLS handshakes with chosen key-exchange groups; no DICOM message or HTTP request | Depends on the level |

#### 3.3.3 Verification of this statement

The network behaviour in sections 5 and 7 was recorded on 2026-12-27: LibreDVT
ran every DIMSE step and every DICOMweb request type against a recording peer
that reads the PDUs with its own parser
([evidence](evidence/v0.4-dcs/README.md)). The Called AE Title check
and the identity of development builds were recorded again after their fix
([evidence](evidence/v0.4-scp-aet-dev-identity/README.md)).

On every change, the CI test `TestConformanceStatementMatchesCode` runs
LibreDVT's own code and fails when Tables 1-1, 1-2, 5-1, 5-2, 6-1, 6-2, 7-1,
7-2, 12-1 or 12-2, or the SOP Classes in Table 1-3, differ from it, or when a
section of the PS3.2 Annex N template is missing (DVT-SRS-159). The other text
is not checked this way; statements about TLS and the limits come from the
code and earlier evidence.

### 3.4 Terms and Definitions

- **Target**: the system under test, registered with address and AE titles.
  Its class is `lab` or `production`; without a class it is `production`.
- **Plan**: a file with the steps to run. **Step**: one test.

Other terms are used as in DICOM PS3.1 to PS3.20.

### 3.5 Abbreviations

AE Application Entity; MPPS Modality Performed Procedure Step; MWL Modality
Worklist; PDU Protocol Data Unit; SCP Service Class Provider; SCU Service
Class User; SOP Service-Object Pair; SPS Scheduled Procedure Step; TLS
Transport Layer Security; UID Unique Identifier.

### 3.6 References

- DICOM PS3.2, PS3.4, PS3.5, PS3.6, PS3.7, PS3.8, PS3.15, PS3.18, edition
  2026d (<https://dicom.nema.org/medical/dicom/current/>).
- RFC 8446 (TLS 1.3), RFC 5246 (TLS 1.2).
- IHE Radiology Technical Framework, Volume 2, Revision 23.0, RAD-5.

## 4 Implementation Model

### 4.1 Application Entities and Data Flow

LibreDVT has one Application Entity, called **LIBREDVT** here. The Calling AE
Title is set per target (`calling_aet`, default `LIBREDVT`). The Storage SCP's
AE title, used as Move Destination, is one setting for the installation
(`scp_ae_title`, default `LIBREDVT`).

| Local real-world activity | Remote real-world activity |
|---|---|
| The operator runs a plan | The target answers C-ECHO, C-STORE, C-FIND, C-MOVE, N-CREATE, N-SET or DICOMweb requests |
| A `move` step waits for objects | The target sends C-STORE to LibreDVT's Storage SCP |

#### 4.1.1 Functional Definition of LIBREDVT

LibreDVT runs the steps in the order of the plan, one at a time. Every step
opens its own association, or its own HTTP connection per request.
`store`, `move`, `mpps`, `qido`, `wado` and `stow` run only against a target of
class `lab`; the others also run against `production`. The Storage SCP listens
only while a `move` step runs.

## 5 Service and Interoperability Description

### 5.1 Mapping of Services to Application Entities

All services of Tables 1-3 and 1-4 belong to the one AE, LIBREDVT.

### 5.2 DIMSE Services

#### 5.2.1 Basic Worklist Management Service (SCU)

One C-FIND-RQ per step, with at least one matching key. Transfer syntaxes
proposed: Implicit and Explicit VR Little Endian.

**Table 5-1. Matching keys**

| Attribute | Tag | Matching | Plan field |
|---|---|---|---|
| Scheduled Station AE Title | (0040,0001) | single value | `station_aet` |
| Scheduled Procedure Step Start Date | (0040,0002) | single value or range | `start_date` |
| Scheduled Procedure Step Start Time | (0040,0003) | range, only with a date | `start_time` |
| Modality | (0008,0060) | single value | `modality` |
| Scheduled Performing Physician's Name | (0040,0006) | single value or wild card | `performing_physician` |
| Patient's Name | (0010,0010) | single value or wild card | `patient_name` |
| Patient ID | (0010,0020) | single value | `patient_id` |

**Table 5-2. Return keys requested**

| Level | Attributes |
|---|---|
| Item | Patient's Name, Patient ID, Patient's Birth Date, Patient's Sex, Patient's Weight, Confidentiality Constraint on Patient Data Description, Patient State, Pregnancy Status, Medical Alerts, Allergies, Special Needs, Accession Number, Requesting Physician, Referring Physician's Name, Admission ID, Current Patient Location, Referenced Patient Sequence, Referenced Study Sequence, Study Instance UID, Requested Procedure ID, Requested Procedure Description, Requested Procedure Code Sequence, Requested Procedure Priority, Patient Transport Arrangements |
| Scheduled Procedure Step Sequence | Scheduled Station AE Title, Scheduled Procedure Step Start Date, Scheduled Procedure Step Start Time, Modality, Scheduled Performing Physician's Name, Scheduled Procedure Step Description, Scheduled Protocol Code Sequence, Scheduled Station Name, Scheduled Procedure Step Location, Scheduled Procedure Step ID |
| Only with `profile: ihe-rad-5` | Reason for Requested Procedure Code Sequence, and Code Meaning in the code sequences |

- Against a `production` target the step needs a station AE title and a date
  or range of at most 7 days, allows no patient key, and keeps no returned value.
- When more than `max_items` items arrive (default 100), LibreDVT sends
  C-CANCEL and the step fails.

#### 5.2.2 Modality Performed Procedure Step Service (SCU)

N-CREATE with status IN PROGRESS, then N-SET to COMPLETED or DISCONTINUED,
normally on one association. A plan can split them around a `store` step.
Section 12 lists the attributes. LibreDVT supplies the SOP Instance UID.

If a step fails after the instance was created, LibreDVT tries once, on a new
association, to set it to DISCONTINUED, and reports any instance the target
may still hold open.

#### 5.2.3 Unified Worklist and Procedure Step Service - N/A

N/A.

#### 5.2.4 Instance Availability Notification Service - N/A

N/A.

#### 5.2.5 Storage Service

**SCU.** One presentation context for each pair of SOP class and transfer
syntax in the files, with that one transfer syntax; at most 128. The files go
one after the other over one association. A file whose context is not accepted
is not sent, and counts as failed.

**SCP** (only during `move`). Accepts associations whose Calling AE Title is the
target's Called AE Title and whose Called AE Title is `scp_ae_title`. Every object received is written to a file as
received and answered with 0000H. After the step, LibreDVT checks that exactly
the expected objects arrived and, with `compare_pixels`, that their pixel data
is unchanged.

#### 5.2.6 Storage Commitment Service - N/A

N/A. Planned for LibreDVT 0.5.

#### 5.2.7 Query/Retrieve Service Class (SCU)

Study Root only. The identifier holds two keys: Query/Retrieve Level (`STUDY`)
and Study Instance UID (one value). One C-FIND-RQ or C-MOVE-RQ per study; all
requests of a step share one association. The Move Destination is
`scp_ae_title`. No C-GET, no relational queries.

#### 5.2.8 Print Management Service - N/A

N/A.

### 5.3 DICOM Web Services

One request at a time, each on a new connection (HTTP/1.1, `Connection:
close`, `User-Agent: LibreDVT-worker/<version>`). Redirects are not followed.

| Request | Resource, under the target's base URL | `Accept` / content |
|---|---|---|
| Search | `GET` on `/studies`, `/series`, `/instances`, `/studies/{study}/series`, `/studies/{study}/instances` or `/studies/{study}/series/{series}/instances`; attribute parameters as in the plan, `includefield`, `fuzzymatching`, `limit`, `offset` | `application/dicom+json` |
| Retrieve | `GET` on a study, series or instance | `multipart/related; type="application/dicom"`, with `transfer-syntax=` when the plan sets it |
| Retrieve metadata | the same resource with `/metadata` | `application/dicom+json` |
| Store | `POST /studies` or `/studies/{study}` | sends `multipart/related; type="application/dicom"`, 10 objects per request by default; `Accept: application/dicom+json` |

Not supported: rendered resources, frames, bulk data, WADO-URI, UPS-RS and
delete. The Retrieve URL in a store response is recorded, never requested.

### 5.4 Media Services - N/A

N/A.

### 5.5 Real-Time Video Services - N/A

N/A.

### 5.6 Cross Service Considerations

A plan can use the result of one step in a later one: `find` and `move` ask for
the studies an earlier `store` sent, and `mpps` can take its patient and order
from an `mwl` item and refer to the objects stored. It uses only worklist items
whose Patient's Name has the family name `LIBREDVT`, the test marker.

### 5.7 Specific Character Sets

- **Sent.** Stored files keep their own character set. Worklist queries and MPPS
  messages use the default repertoire; if a value needs more, they use
  `ISO_IR 192` (UTF-8).
- **Received worklist items.** Decoded with the Specific Character Set of the
  item. A value that cannot be decoded, or text outside the default repertoire
  without a character set, fails the step. Tested with ISO_IR 100, ISO_IR 192
  and ISO 2022 IR 87.

## 6 Configuration

### 6.1 General Configuration Parameters

**Table 6-1. Installation**

| Setting | Environment | Default |
|---|---|---|
| `scp_ae_title` | `LIBRE_DVT_SCP_AE` | `LIBREDVT` |
| `scp_port` | `LIBRE_DVT_SCP_PORT` | 11115 |
| `scp_tls_cert`, `scp_tls_key` | `LIBRE_DVT_SCP_TLS_CERT`, `LIBRE_DVT_SCP_TLS_KEY` | none; needed for a `move` with a TLS target |
| `test_ids.prefix` | `LIBRE_DVT_TEST_ID_PREFIX` | `TEST-` |
| `test_ids.first`, `test_ids.last` | `LIBRE_DVT_TEST_ID_FIRST`, `LIBRE_DVT_TEST_ID_LAST` | 1, 99999999 |
| `test_ids.uid_arc` | `LIBRE_DVT_TEST_UID_ARC` | `1.3.6.1.4.1.67686.9.3.1000` |

**Table 6-2. Per target and plan**

| Setting | Default |
|---|---|
| Host, port, Called AE Title; or DICOMweb base URL | none, required |
| `calling_aet` | `LIBREDVT` |
| `class` | `production` |
| `tls` (section 11.2.5) | off |
| `timeout` (per network operation, 1 s to 30 min) | 30 s |

All fields are in the [plan and target schema](plan-schema.md).

### 6.2 What the target needs

- LibreDVT's Calling AE Title, if the target checks it.
- For `move`: `scp_ae_title` as a Move Destination, with LibreDVT's address and
  `scp_port`.

## 7 Network and Media Communication Details

### 7.1 General

**Table 7-1. General Association Parameters**

| Name | Value |
|---|---|
| Application Context Name | `1.2.840.10008.3.1.1.1` |
| Implementation Class UID | `1.3.6.1.4.1.67686.1.3.1.<major>.<minor>` (0.4: `1.3.6.1.4.1.67686.1.3.1.0.4`; development builds: `1.3.6.1.4.1.67686.1.3.1.0.0`) |
| Implementation Version Name | `LIBREDVT_<major>_<minor>` (0.4: `LIBREDVT_0_4`; development builds, such as `dev` or `0.4.0-dev`: `LIBREDVT_DEV`) |
| Maximum PDU length received | 16382 bytes; 16384 in the `reject`, `associate` and `tls_reject` steps |
| Timeout for connection, association, DIMSE response and network | `timeout`, default 30 s |
| Simultaneous associations as initiator | 1 per run |
| Simultaneous associations as acceptor | 10 |
| Asynchronous operations window | Not negotiated (one outstanding operation), except when an `associate` step proposes one |

### 7.2 Specifications

#### 7.2.1 Association Initiation

**Table 7-2. Proposed presentation contexts**

| Step | Abstract syntax | Transfer syntaxes, in this order |
|---|---|---|
| `echo`, `reject` | Verification | Implicit VR Little Endian, Explicit VR Little Endian, Deflated Explicit VR Little Endian, Explicit VR Big Endian |
| `find` | Study Root - FIND | the same four |
| `move` | Study Root - MOVE | the same four |
| `mwl` | Modality Worklist - FIND | Implicit VR Little Endian, Explicit VR Little Endian |
| `mpps` | Modality Performed Procedure Step | Implicit VR Little Endian, Explicit VR Little Endian |
| `store` | SOP class of each file | transfer syntax of the file |
| `tls_reject` | Verification | Implicit VR Little Endian |
| `associate` | as the plan lists | as the plan lists |

No role selection (except in `associate`), no extended negotiation and no user
identity is sent. Requests have priority LOW (0002H). LibreDVT does not retry.

#### 7.2.2 Association Acceptance

Only during a `move` step, on `scp_port`:

- Calling AE Title not the target's Called AE Title: rejected (result 1, source
  1, reason 3).
- Called AE Title not `scp_ae_title`: rejected (result 1, source 1, reason 7),
  and the step fails when the caller used the target's AE title.
- Abstract syntaxes of Table 1-1: accepted. Others, Verification included:
  refused with result 3.
- Transfer syntax: the first of Table 1-2 that the proposer offers. None:
  refused with result 4.
- Role selection is not answered.
- With a TLS target the SCP accepts TLS only, never clear text.

### 7.3 Status Codes

**Table 7-3. How LibreDVT treats DIMSE status codes as an SCU**

| Request | Passes | Everything else |
|---|---|---|
| C-ECHO, C-STORE | 0000H | fails, warnings included |
| C-FIND (Study Root) | FF00H or FF01H for each match, then 0000H | fails |
| C-FIND (Worklist) | FF00H or FF01H, each with an identifier, then 0000H | fails |
| C-MOVE | 0000H, and the expected objects received | fails |
| N-CREATE, N-SET | 0000H; a PS3.7 warning status passes with a warning | fails |
| MPPS requests that must be refused | 0111H, 0106H, or 0110H with Error ID A710H; another failure status passes with a warning | an accepted request fails |

As an SCP, LibreDVT answers every C-STORE-RQ with 0000H.

**Table 7-4. HTTP status codes**

| Request | Passes |
|---|---|
| Search | 200, or 204 for no match |
| Retrieve, metadata | 200 |
| Store | 200; 202 only with `allow_warnings` and when no object failed |

**Failures.** A timeout, rejection, abort or lost connection fails the step and
is in the report. The remaining steps still run.

## 8 Security

### 8.1 Introduction

LibreDVT can use TLS for all DIMSE and DICOMweb connections. The threat model is
in [cybersecurity.md](cybersecurity.md). Use LibreDVT only on systems you have
permission to test, and with test data only.

### 8.2 Network ports

| Port | Use | Open |
|---|---|---|
| 11115 (`scp_port`) | Storage SCP, clear text or TLS as the target is set | only during a `move` step |
| 8095 (`listen`) | Web user interface; not DICOM | while the web service runs |

With `revocation_lookups: allowed`, LibreDVT also asks the CRL and OCSP
addresses named in the target's certificate. The default is off.

### 8.3 Secure Transport Connection Profiles

TLS 1.2 and 1.3 are supported (section 11.2.5). LibreDVT does not claim a
PS3.15 Secure Transport Connection Profile in this version.

### 8.4 User Identity and Web Authentication

DIMSE: no user identity is sent. DICOMweb: none, or a bearer token read from a
file. LibreDVT sends the token only to the base URL's own origin, and over
clear-text HTTP only to the local machine.

### 8.5 Other profiles - N/A

N/A: audit trail messages, digital signatures, media security and attribute
confidentiality.

## 9 Information Object Definitions

LibreDVT creates no images or other composite objects, uses no private SOP
classes, transfer syntaxes or attributes, and does not change the objects it
sends. MPPS instances are described in section 12. Files written by the Storage
SCP carry LibreDVT's Implementation Class UID and Version Name in the file meta
information.

## 10 Structured Report Content Encoding - N/A

N/A.

## 11 Security Details

### 11.1 External Network Requirement Details

LibreDVT uses the clock of its host. It has no NTP, DHCP, LDAP or DNS service
discovery functions of its own.

### 11.2 DICOM Security Profile Details

#### 11.2.5 Secure Transport Connection Details

| Item | Value |
|---|---|
| TLS versions | 1.2 and 1.3, or 1.3 only (`min_version`). TLS 1.0 and 1.1 are used only by `tls_reject`, to check that they are refused |
| Key-exchange groups offered | OpenSSL 3.5 defaults: X25519MLKEM768 and x25519 (with key shares), secp256r1, x448, secp384r1, secp521r1, ffdhe2048, ffdhe3072. `tls_pq` probes offer other lists |
| Cipher suites offered | TLS 1.3: AES-256-GCM, ChaCha20-Poly1305, AES-128-GCM. TLS 1.2: ECDHE and DHE suites with AES-GCM, ChaCha20-Poly1305 (ECDHE only) or AES-CBC with SHA-2. `legacy_ciphers: allow` adds RSA key transport with AES |
| Target's certificate | Always checked: chain (`ca_file` or the system's store), validity and name (subjectAltName only). This cannot be turned off |
| Revocation | CRL files, stapled OCSP and, if allowed, lookups (`revocation`, default `check`) |
| Client certificate | Sent when configured (`client_cert_file`, `client_key_file`) |
| Storage SCP | TLS 1.2 or later with `scp_tls_cert`. Asks for the target's client certificate and checks it against `ca_file`; required unless `move_client_cert: optional` |

## 12 Mapping of Attributes

**Table 12-1. MPPS N-CREATE**

| Attribute | Value |
|---|---|
| Scheduled Step Attributes Sequence (one item): Study Instance UID, Referenced Study Sequence, Accession Number, Requested Procedure ID, Requested Procedure Description, Scheduled Procedure Step ID, Scheduled Procedure Step Description, Scheduled Protocol Code Sequence | From the worklist item (`from_worklist`). Without one: the Study Instance UID of the stored study, or a new one with a test ID as Accession Number; the rest empty |
| > Requested Procedure Code Sequence | Only when the worklist item has one |
| Patient's Name, Patient ID, Patient's Birth Date, Patient's Sex, Referenced Patient Sequence | From the worklist item. Without one: `LIBREDVT^TEST`, and a test ID (prefix and number) as Patient ID; the rest empty |
| Procedure Code Sequence | The Requested Procedure Code Sequence of the order; else empty |
| Performed Procedure Step ID | Made by LibreDVT |
| Performed Station AE Title | Calling AE Title |
| Performed Procedure Step Start Date, Performed Procedure Step Start Time | Time of the run |
| Performed Procedure Step Status | `IN PROGRESS` |
| Modality | From the worklist item; else `OT` |
| Study ID | A test ID for a new study made without a worklist item; else empty |
| Performed Station Name, Performed Location, Performed Procedure Step Description, Performed Procedure Type Description, Performed Procedure Step End Date, Performed Procedure Step End Time, Performed Protocol Code Sequence, Performed Series Sequence | Empty |

**Table 12-2. MPPS N-SET**

| Attribute | Value |
|---|---|
| Performed Procedure Step Status | `COMPLETED` or `DISCONTINUED` |
| Performed Procedure Step End Date, Performed Procedure Step End Time | Time of the run |
| Performed Series Sequence: Series Instance UID | One item per stored series; one made-up series when nothing was stored |
| > Protocol Name | `LIBREDVT TEST` |
| > Referenced Image Sequence, Referenced Non-Image Composite SOP Instance Sequence | The objects the target accepted earlier in the plan |
| > Performing Physician's Name, Operators' Name, Series Description, Retrieve AE Title | Empty |
