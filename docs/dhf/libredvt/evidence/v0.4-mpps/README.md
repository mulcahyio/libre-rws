# Evidence: Modality Performed Procedure Step, card W2 (issue #112)

**DRAFT for approval.** Written 2026-12-25 by Claude. Shows that the `mpps`
plan step meets DVT-SRS-220 to -225, which are `Active` since this change, and
the `mpps` part of DVT-SRS-190, -193, -194, -195, -196, -197 and -198. Those
stay `Draft` until the later steps they also cover exist.

All data is synthetic. The images were built from the uncommitted tree on top
of `1420a86`; the code did not change during or after the runs.

## Results

| File | What it shows |
|---|---|
| `design-check.md` | The design inputs against PS3.4 F.7.2 and PS3.7, and what dcm4che's source shows, written before the code |
| `01-engine-tests.log` | Test stage of the image, real worker, real sockets: 10 packages ok, **217 tests passed, 0 failed, 0 skipped** |
| `02-mutation.log` | `scripts/mutation-mpps.py all`: **151 of 151 mutants killed**, 61 of them for this step, the rest from the `mwl` step whose association code is now shared. The first run ended with exit 1 because Q07 no longer found its text; the rerun at the end of the log, on the same code, kills it |
| `03-crosscheck.log` | `scripts/cross-check-mpps.sh`: **7 of 7 runs** against dcm4che 5.35.1 `mppsscp` ended as stated. In 5 runs against the strict server the report, the packet capture (tshark) and the stored files agree: 0 differences |
| `04-attributes.log` | `scripts/check-attributes.py`: every accepted message on the wire against Table F.7.2-1 of PS3.4 2026e, read by script: 10 messages, 0 problems |
| `05-system-compare.log` | All six plans bundled with 0.3.0, released 0.3.0 against this build: 12 runs, **0 differences**; no secret in 125 artefacts |

**Positive controls that are not ours.** `mppsscp --no-validate` accepts an
N-CREATE that is not IN PROGRESS, and with `--ignore` it accepts everything.
LibreDVT fails both, on exactly the rules they break.

## What was found on the way

1. **The refusal requests must be valid otherwise.** dcm4che checks the
   content of a request before it looks for a known UID or a final state. A
   sloppy request would have been refused for another reason and counted.
2. **A refused start was remembered as open.** A step with `phase: start`
   whose N-CREATE was refused would have let its `finish` step go on. Found by
   review, fixed, test and mutant M21 added.
3. **A test compared the UID arc with the constant it was to check.** Mutant
   M29 survived; the test now holds the registered arc itself.
4. **Two approved rules disagreed.** DCM-SRS-100 forbids the test-data arc in
   shipped code; decision 58 lets LibreDVT make UIDs under
   `1.3.6.1.4.1.67686.9.3.1000` while it runs. The architecture test now
   allows that one constant in one LibreDVT file. Another file, a second
   constant and another value were each tried and still fail. The new wording
   of DCM-SRS-100 and QMS-REG-001 §6 **waits for Patrick's confirmation**.

## Limits

- The stored content is not read back; every report says so. The comparison
  with the stored files above was made outside LibreDVT.
- `from_worklist` and references to stored images were tested with the real
  worker against LibreDVT's own Go peer only. A plan has one target (decision
  61), and none of the independent peers offers these services together.
- LibreDVT breaks two SCU rules on purpose (N-CREATE that is not IN PROGRESS,
  N-SET after the final state), only against `lab` targets. `refusals: false`
  leaves them out.
- A response without a status is reported as a closed connection, because
  pynetdicom drops it. The step fails either way.
- The worker also withholds a worklist item's order when values are masked.
  No test covers that second guard on its own: the runner never asks for an
  order from a production target, and one that arrives unasked is refused
  (`TestMwlOrderNotAskedFor`).
- No real hospital RIS or PACS was tested.
