# DVT-SRS-195 comparison: libre/dvt:0.3.0 (a) vs the build with the mwl step (b)

| Run | Verdict a | Verdict b | Steps | Passed a | Passed b | Assertions | Result |
|---|---|---|---|---|---|---|---|
| pqc-dicomweb-orthanc | fail | fail | 4 | 3 | 3 | 8 | same |
| pqc-dimse-dcmtk-tls | fail | fail | 6 | 5 | 5 | 12 | same |
| pqc-dimse-libredcm | fail | fail | 6 | 5 | 5 | 11 | same |
| rc-dicom-tls-audit-libredcm | pass | pass | 5 | 5 | 5 | 6 | same |
| rc-dicomweb-audit | pass | pass | 8 | 8 | 8 | 120 | same |
| rc-libredcm-conformance-v01 | pass | pass | 5 | 5 | 5 | 0 | same |
| rc-libredcm-smoke | pass | pass | 5 | 5 | 5 | 9 | same |
| sample-dicom-tls-audit | pass | pass | 5 | 5 | 5 | 6 | same |
| xc-audit-dcmtk-aes | fail | fail | 5 | 1 | 1 | 3 | same |
| xc-audit-dcmtk-plain | fail | fail | 5 | 2 | 2 | 3 | same |
| xc-audit-dcmtk-tls | pass | pass | 5 | 5 | 5 | 6 | same |
| xc-audit-dcmtk-wrong-host | fail | fail | 5 | 3 | 3 | 3 | same |

**Runs compared: 12. Differences in verdicts, step status or assertion outcomes: 0.**

## Differences (FAIL)

none

## Evidence that changed without changing any outcome (INFO, for review)

none
