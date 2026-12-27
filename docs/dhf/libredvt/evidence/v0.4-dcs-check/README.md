# Evidence: conformance statement checked against the code

Approved 2026-12-27 (decision-log entry 78). Recorded 2026-12-27 by Claude for DVT-SRS-159.

The Go test `TestConformanceStatementMatchesCode`
(`modules/dvt/cmd/libredvt/conformance_engines_test.go`) runs in the LibreDVT
test image, in the CI job `libredvt`, on every change. It runs the worker's own
commands with `modules/dvt/worker/testdata/dcs_facts.py`, which records each
association request instead of sending it, and compares the result, the
settings and the build identity with the statement.

| Check of the check | Result |
|---|---|
| `TestConformanceStatementCheckFindsDifferences`, in CI on every change | Every planted difference in the statement or in the recorded facts must be found |
| `code-changes.log`: 13 changes to LibreDVT's real code, one at a time | All 13 found |

**Not compared with the code:** the DICOMweb tables (1-4, 7-4), status codes
(7-3), TLS (11.2.5), the matching types in Table 5-1, and running text. The test
does not say whether the statement is right about the standard.
