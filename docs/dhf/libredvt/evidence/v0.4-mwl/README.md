# Evidence: Modality Worklist step (card W1, issue #107)

**DRAFT for approval.** Written 2026-12-24 by Claude. Shows that DVT-SRS-191,
-192 and -200 to -206 are met by the code in this folder's commit; they are
`Active` since this card. DVT-SRS-207 (`profile: ihe-rad-5`) is not built and
stays `Draft`: see [`rad-5-return-keys.md`](rad-5-return-keys.md). Tool
hazards DVT-HAZ-010, -015 and -019 (`risk-management.md` §2.3).

All data is synthetic. The runs used images built from the uncommitted tree
on top of `3bb6fad`; the code did not change during or after them.

| Image | ID | Use |
|---|---|---|
| `libre/dvt:w1-mwl-test` (test stage of `Dockerfile.dvt`) | `sha256:07fdd7c1…` | engine tests, mutants |
| `libre/dvt:w1-mwl` | `sha256:7bcd1833…` | cross-check, packet capture |
| `libre/dvt:w1-mwl-final` | `sha256:1b95f501…` | comparison with 0.3.0; program, worker and plans byte-identical to `w1-mwl` (`08-image-equivalence.log`), rebuilt because test files had changed |
| `libre/dvt:0.3.0` (released) | `sha256:11a7e808…` | baseline of the comparison |

Peers: DCMTK 3.6.9 (`dvt-rc-dcmtk-trixie`, from
`../v0.3-rc/scripts/dcmtk-trixie.Dockerfile`), Orthanc 26.11.1 (pinned by
digest), and those named in `06-system-compare.log`. Full IDs are in the logs.

## Results

| File | What it shows |
|---|---|
| `05-mutation.log` | `scripts/mutation-mwl.py all`: **63 of 63 mutants killed** (30 worker rules, 27 Go, 6 worker mutants that need pynetdicom), 0 survived, 0 invalid |
| `02-return-keys.log` | `scripts/check-return-keys.py`: the keys LibreDVT asks for, with their types, against PS3.4 **2026e** Table K.6-1, read by the script from NEMA's page: 38 keys (13 Type 1, 21 Type 2, 4 in a pair), **0 differences**; four changed tables are each noticed |
| `03-engine-tests.log` | Test stage of the image (`go test -tags engines ./modules/dvt/...`, real worker, real sockets): 10 packages ok, **195 tests passed, 0 failed, 0 skipped**. Every test tagged with one of the nine requirements is among them |
| `04-crosscheck.log`, `crosscheck/` | `scripts/cross-check.sh`: **12 of 12 runs** against DCMTK `wlmscpfs` and Orthanc's worklist plugin ended as stated beforehand, passes and failures |
| `06-system-compare.log`, `compare-run/` | `scripts/system-compare.sh`: all six plans bundled with 0.3.0, 12 runs, released 0.3.0 against this build: **0 differences** in verdicts, step status and assertions; a planted difference is reported; no secret in 125 artefacts |
| `07-wire-check.log`, `wire/` | `scripts/wire-check.sh`: packet capture decoded by Wireshark (tshark 4.6.9) against LibreDVT's report, three runs: messages, all 43 query elements and 170 returned attributes agree, **0 differences**; four changed reports are each noticed |
| `first-run/` | the runs that found something, see below, and an earlier run of 23 of the worker-rule mutants (`01-mutation-rules.log`) |

**Production targets (DVT-SRS-191, -192).** The peers served items with
planted values. None is in any artefact of a production run: with scripted
peers (`TestRealMwlProductionKeepsNoValue`, also for unreadable items and error comments), with
DCMTK and Orthanc (`04-…`), and by comparison with the capture, where 34
values are on the wire and none in the report (`07-…`). The same search finds
the values in lab runs. A query with a patient key is refused with nothing
sent.

**Orthanc** fails the return-key check, as decision 60 intends: it leaves out
14 Type 2 keys that its worklist file does not hold. They are named in the log.

## What the first runs found

1. **DCMTK returns text without its character set unless told to.**
   `wlmscpfs` drops Specific Character Set by default (`-cs0`), so a name
   with "ö" arrives undeclared. PS3.4 K.4.1.1.3.2 requires the attribute.
   LibreDVT failed the four runs that expected a pass
   (`first-run/04-crosscheck.log`); the expectation was wrong, not LibreDVT. The
   server now runs with `-csk`, and the default start is a run that must
   fail. Users will see this finding with DCMTK-based worklist servers.
2. **Two mutants survived, two did not compile** (`first-run/05-mutation.log`).
   G04 (no start date): the query was still refused, by the 7-day rule; the
   test now checks the reason. N03 (error comment kept by the worker): Go's
   second check still refused the result, so nothing leaked; the test now
   also requires that the worker itself dropped it. G22 and G27 were
   rewritten.
3. **DVT-SRS-203 asks for a mutant per key**; station, modality, patient ID,
   performing physician and start date had none. R24 to R30 were added; the
   existing tests kill them.
4. **The comparison script stopped with an error** on `tls_pq` steps, which
   no earlier comparison had (`first-run/06-system-compare.log`, with local
   folder names removed), and its
   wrapper still ended with status 0. Both are corrected in this folder's
   copies. The copies in the v0.3 folders are records and were not changed;
   their logs show `compare exit 0`.

## Limits and open points

- **DVT-SRS-207** needs three answers from Patrick Mulcahy
  (`rad-5-return-keys.md`).
- DVT-SRS-195 to -198 cover all workflow steps. Their `mwl` part is tested
  here; they stay `Draft` until MPPS, Storage Commitment and the emulators are
  built.
- LibreDVT sends Specific Character Set only when a matching key needs it.
  A server that chooses its answer's character set from the query is
  therefore tested in its default.
- No real hospital worklist server was tested.
- Tool validation (SOP-DEV-QMS-0011) is done for the 0.4 release candidate,
  not per card.
