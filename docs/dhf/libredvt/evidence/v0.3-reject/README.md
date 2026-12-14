# Evidence: v0.1 reject step on LibreDVT's own engine (issue #61, fixes #59)

**DRAFT for approval.** Written 2026-12-13 by Hermes (Claude). Requirement
DVT-SRS-027 (unchanged). Decision 31 (decision log). Tool hazard
DVT-HAZ-001 (a false pass would hide a target that accepts associations it
should refuse); DVT-HAZ-013 (comparison with the released version).

## Problem (issue #59)

LibreDVT's v0.1 `reject` step failed now and then against LibreDCM ("no
association rejection received") although LibreDCM had rejected correctly:
2 of 12, 2 of 25 and 6 of 50 runs, in LibreDVT 0.2.0 as in the 0.3 builds.
Investigation (`docs/dhf/libredcm/evidence/dcm-reject-artim/`):

- Packet captures: the A-ASSOCIATE-RJ reaches the client in every
  connection, failed or not.
- Changing LibreDCM to wait for the client's close (PS3.8 ARTIM) did not
  help (6 of 50).
- pynetdicom 3.0.4 alone: 10 of 60 rejected associations not reported as
  rejected; its debug log shows the incoming RJ and then
  `MainThread Aborting Association`. The race is inside pynetdicom.

## Change

`cmd_reject` in the worker now uses the worker's own upper-layer code (as
`associate` and `tls-probe` already do): it sends the A-ASSOCIATE-RQ with
the same Verification contexts pynetdicom proposed, reads exactly one PDU and
reports it. Go (`runner.go`) passes the step only on an A-ASSOCIATE-RJ with
its fields, and the pass message names them (result, source, reason). An
accepted association (released), A-ABORT, close, malformed or unexpected PDU,
no answer, or a TLS failure fails, each with its reason. No pass that was
not a pass before.

## Results

| File | What it shows |
|---|---|
| `01-engine-tests.log` | Engine-test stage of the image (real worker, real peers): **145 distinct tests passed, 0 failed**, including `TestRealV01RejectReadsTheRJ`, `TestRealTLSReject` and `TestNetworkPositiveControls` (`ok` reject passes, `accept-any` reject fails) |
| `02-repetition.log`, `scripts/repeat-reject.sh` | The step repeated against the unchanged LibreDCM (`libre/dcm:ci`): LibreDVT 0.2.0 failed 2 of 25; **this build failed 0 of 50 and 0 of 100** |
| `03-mutation.log`, `scripts/mutation-reject.py` | 9 mutants of the worker and the runner rule (abort, close, AC, malformed/unexpected PDU counted as a rejection; RJ fields dropped or swapped; checks removed): **9 of 9 killed**, none invalid, files restored byte-identical (mutant W6 is named "garbage answer" but changes the unexpected-PDU branch; the garbage case goes through the malformed-PDU path). First run in `first-run/` |
| `04-system-compare.log`, `system-run/` | DVT-SRS-161 comparison, `libre/dvt:0.2.0` vs this build: **9 runs, 0 differences**, no INFO changes; secret check 0 leaks in 101 artefacts. The v0.1 conformance plan's reject step now says "rejected as expected (A-ASSOCIATE-RJ result 1, source 1, reason 7)" |

`TestRealV01RejectReadsTheRJ` (engines): a peer that sends the RJ and closes
at once is reported as rejected 50 times out of 50, with its fields; accepted,
abort, close, garbage, a well-formed but wrong PDU (A-RELEASE-RP) and silence
each fail with their own message. `TestEchoAndRejectFailures` (unit) checks
the failure messages, so a removed check cannot hide behind a later one.

## Notes

- The first mutation run left 3 mutants alive (W6: the "unexpected PDU"
  branch was not reached by the garbage test; G1, G3: the unit test checked
  only the verdict, and a later check still failed the step). Added the
  `WrongPDU` fake-peer answer and message checks; the whole set was re-run.
- The repetition, comparison and the mutation's worker runs used images and
  snapshots of the uncommitted tree; the code under test did not change
  between them except tests and the fake peer (`07-image-equivalence.log`).
- The repetition with N=100 ran at the same time as the comparison; the
  comparison log has no container-name conflicts.
