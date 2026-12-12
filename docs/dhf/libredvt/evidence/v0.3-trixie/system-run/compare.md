# DVT-SRS-161 comparison: libre/dvt:0.2.0 (a) vs 0.3 trixie build (b)

| Run | Verdict a | Verdict b | Steps | Passed a | Passed b | Assertions | Result |
|---|---|---|---|---|---|---|---|
| rc-dicom-tls-audit-libredcm | pass | pass | 5 | 5 | 5 | 6 | same |
| rc-dicomweb-audit | pass | pass | 8 | 8 | 8 | 120 | same |
| rc-libredcm-conformance-v01 | pass | pass | 5 | 5 | 5 | 0 | same |
| rc-libredcm-smoke | pass | pass | 5 | 5 | 5 | 9 | same |
| sample-dicom-tls-audit | pass | pass | 5 | 5 | 5 | 6 | same |
| xc-audit-dcmtk-aes | fail | fail | 5 | 1 | 1 | 3 | same |
| xc-audit-dcmtk-plain | fail | fail | 5 | 2 | 2 | 3 | same |
| xc-audit-dcmtk-tls | pass | pass | 5 | 5 | 5 | 6 | same |
| xc-audit-dcmtk-wrong-host | fail | fail | 5 | 3 | 3 | 3 | same |

**Runs compared: 9. Differences in verdicts, step status or assertion outcomes: 0.**

## Differences (FAIL)

none

## Evidence that changed without changing any outcome (INFO, for review)

none
