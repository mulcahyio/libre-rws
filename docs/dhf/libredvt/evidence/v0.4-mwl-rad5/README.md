# Evidence: IHE RAD-5 profile of the `mwl` step (DVT-SRS-207, issue #107)

**DRAFT for approval.** Written 2026-12-24 by Claude. Shows that
`profile: ihe-rad-5` asks for and checks the return keys decided in
decision-log entries 63–65; the list and its source are in
[`rad-5-return-keys.md`](rad-5-return-keys.md). DVT-SRS-207 is `Active` since
this change. The rest of the `mwl` step is in [`../v0.4-mwl/`](../v0.4-mwl/README.md).

All data is synthetic. The runs used images built from the uncommitted tree
on top of `9cd278f`; the code did not change during or after them. Images:
`libre/dvt:rad5-test` (`sha256:aeae0fef…`, engine tests and mutants) and
`libre/dvt:rad5` (`sha256:198e9a62…`, cross-check and comparison).

## Results

| File | What it shows |
|---|---|
| `01-engine-tests.log` | Test stage of the image, real worker, real sockets: 10 packages ok, **197 tests passed, 0 failed, 0 skipped**. `TestRealMwlProfileRAD5` leaves out each listed key in turn: the step fails with the profile, names the rule, and passes without the profile |
| `02-mutation.log` | `scripts/mutation-rad5.py all`: **90 of 90 mutants killed**: 28 for the profile and all others of the `mwl` step again |
| `03-crosscheck.log` | `scripts/cross-check-rad5.sh`: **30 of 30 runs** against Orthanc 26.11.1 and DCMTK 3.6.9 `wlmscpfs` ended as stated. Orthanc serves one item per rule: each fails with the profile and passes without it |
| `03-query-as-dcmtk-decoded-it.txt` | the query with the profile, decoded by DCMTK: Code Meaning in all three code sequences. Without the profile none of it is asked for |
| `04-system-compare.log` | `scripts/system-compare.sh`: all six plans bundled with 0.3.0, 12 runs, released 0.3.0 against this build: **0 differences**; no secret in 125 artefacts |

**Production targets (DVT-SRS-192).** For the profile the worker passes on
only counts and one match result; no field can hold a returned value. Planted
values are in no artefact of the four production runs, and the same search
finds them in a lab run.

## What the first runs found

1. **`wlmscpfs` cannot show three of the rules.** It returns a requested Code
   Meaning that its file lacks as an empty element, which the rule allows, and
   it does not support the Reason for Requested Procedure Code Sequence and
   leaves it out. Two of these cases had been expected to fail; DCMTK's own
   `findscu` shows the same answers, so the expectation was corrected, not
   LibreDVT. Orthanc and the test peer cover the three rules.
2. **The first comparison compared nothing**: its new wrapper gave the
   container a wrong folder, 0 runs were compared, and the script ended with
   status 1. The wrapper was corrected and the comparison run again.
3. Mutant P14 did not compile at first; it was rewritten and all mutants were
   run again.

## Limits

- The profile covers what Table 4.5-3 asks of the responder's return keys. It
  is not a test of IHE conformance, and every report says so (DVT-SRS-198).
- An empty Code Meaning passes, as §2.2 of the framework allows.
- No packet capture was made for the profile. The query was read from
  DCMTK's log instead; the capture in `../v0.4-mwl/` covers the step itself.
- No real hospital worklist server was tested.
