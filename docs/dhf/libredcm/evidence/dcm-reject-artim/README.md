# Evidence: ANOM-015, LibreDCM waits for the requestor's close after an A-ASSOCIATE-RJ

**DRAFT.** Written 2026-12-13 by Hermes (Claude). Investigation of issue #59
(LibreDVT's v0.1 `reject` step intermittently fails against LibreDCM).

| File | What it shows |
|---|---|
| `cap.sh` | Repeats LibreDVT's reject step against one LibreDCM container with `tcpdump` on LibreDCM's side |
| `03-capture-libredcm-ci.txt` | `libre/dcm:ci` (before the fix), LibreDVT 0.2.0, 25 runs, 2 failed. All 25 connections identical: RQ (280 bytes), RJ (10 bytes) acknowledged by the client, then LibreDCM's FIN, then the client's. The RJ arrives every time |
| `04-capture-libredcm-artim.txt` | `libre/dcm:artim` (with the fix), 50 runs: the client now closes first in every connection; **LibreDVT 0.2.0 still failed 6 of 50** |
| `pynetdicom-repeat.py` | pynetdicom 3.0.4 alone (in `libre/dvt:0.2.0`), 60 rejected associations against the fixed LibreDCM: 10 not reported as rejected. Its debug log shows `INCOMING A-ASSOCIATE-RJ PDU … Rejected (Permanent)` followed by `MainThread Aborting Association`: a race inside pynetdicom |
| `01-artim-tests-before-fix.log` | `ae/artim_test.go` against the unfixed fork: the three wait tests fail ("SCP closed the connection straight after the RJ") |
| `02-artim-tests-after-fix.log` | Same tests with the fix, `-race`: all pass |

Conclusion: LibreDCM's immediate close is a PS3.8 deviation (ANOM-015) but
**not** the cause of #59. The cause is pynetdicom; LibreDVT's reject step
moves off pynetdicom (issue #61).
