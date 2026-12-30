# LibreDVT 0.4.0 test report

| | |
|---|---|
| Status | **DRAFT, not signed.** Written 2026-12-30 by Claude |
| Tested | LibreDVT 0.4.0, `master` `746f7d8`, image ID `sha256:36c1319fcf5f1928fd0c22816e82edadb7b517caddbf68becead03011f87acfc` |
| When and where | 2026-12-30, 16:50 to 17:53 UTC, [run 52795745563](https://github.com/mulcahyio/libre-rws/actions/runs/52795745563) |
| Evidence | [`v0.4-final`](../dhf/libredvt/evidence/v0.4-final/README.md) |
| Classification | Tool of the quality system, high risk (SOP-DEV-QMS-0011). Not a medical device |

## Purpose

Shows that LibreDVT 0.4.0 meets its requirements before the tag is signed. The scope is
that of the [release record](libredvt-v0.4.0-record.md).

## Results

| Test | Required | Result | |
|---|---|---|---|
| Engine tests with real DICOM software | all pass | 247 of 247 | Pass |
| Active requirements with a passed test or manual record | 148 | 148 | Pass |
| Injected faults caught | all | 517 of 517 | Pass |
| Comparison with 0.3.0 | no unexpected difference | 0 in 12 plan runs | Pass |
| `tls_pq` compared with recorded network traffic | probes agree | 0 mismatches | Pass |
| `mwl` and `mpps`, network traffic included | as stated in the scripts | 0 deviations | Pass |
| Client certificates | criteria C1 to C9 | all met, 320 runs | Pass |
| Post-quantum servers | criteria D1 to D6 | all met, 156 runs | Pass |
| Server that rejects at once | always shown as rejected | 180 of 180 | Pass |
| Known-risks document and warning | shown, for version 0.4.0 | as required | Pass |
| Secrets in the results | none | 0 | Pass |
| Vulnerabilities with a fix (`govulncheck`, Trivy) | none | 0 | Pass |
| All Go tests of the repository | all pass | all passed | Pass |
| The same with the race detector | all pass | 1 LibreDCM test failed | **Fail**, see below |

## Deviations and open points

1. **Failed LibreDCM test** (`TestDICOMTLSPolicyLevels`, issue
   [#99](https://github.com/mulcahyio/libre-rws/issues/99)). The test reads a counter before
   LibreDCM has updated it. The cause is proven, and no product fault was found. LibreDVT does not
   contain this code. Accepted for 0.4.0 on 2026-12-30
   (decision-log entry 102); the test is corrected afterwards.
2. **Engine-test failure of rc.3 with an unknown cause** (F1). It did not come back in seven
   complete runs. It stays open as accepted (decision-log entry 89).
3. **12 new vulnerabilities without a fix** in packages of the image. None can be reached
   through LibreDVT according to the assessment in the evidence. Accepted on 2026-12-30 (entry 103).

The other open anomalies are in the [release record](libredvt-v0.4.0-record.md).

## Limits

The release image is built from the signed tag. It is another build of the same code and must
be checked again before the release.

## Conclusion (proposed)

LibreDVT 0.4.0 meets its requirements and is fit for release, once the open points
above are accepted.

## Signature

| Role | Name | Date | Signature |
|---|---|---|---|
| Approved by | Patrick Mulcahy | | |
