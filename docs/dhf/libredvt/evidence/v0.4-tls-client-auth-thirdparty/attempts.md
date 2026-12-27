# Attempt log

| Attempt | Result | Cause | Change |
|---|---|---|---|
| 1 (`attempt-01.log`) | stopped before any LibreDVT run | Test set-up: the Orthanc image does not start with its web interface open and no user declared | `AuthenticationEnabled: false` for the DIMSE Orthanc, as already set for `orthanc-web` |
| 2 (`attempt-02.log`) | stopped by an error in the test script, and one LibreDVT defect seen | **Script:** an `echo` step has a `status` and no `verdict` in the JSON; the script expected a `verdict`. **LibreDVT:** `dcm4che` with the trusted certificate failed `tls_pq` ("probe pq: the target sent TLS alert 10"). Java 21 knows no post-quantum group and answers the `pq` and `cnsa` offers with alert 10 (`unexpected_message`, server log: "Unexpected key_share extension in HelloRetryRequest"); LibreDVT knew only alert 40 as a refusal. Not related to client certificates: the same happens with any classical-only Java 21 server | Script reads `status`. LibreDVT: alert 10 counts as a refusal of the `pq` and `cnsa` offers only, when nothing else was sent (DVT-SRS-173) |
