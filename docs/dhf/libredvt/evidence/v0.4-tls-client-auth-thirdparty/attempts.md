# Attempt log

| Attempt | Result | Cause | Change |
|---|---|---|---|
| 1 (`attempt-01.log`) | stopped before any LibreDVT run | Test set-up: the Orthanc image does not start with its web interface open and no user declared | `AuthenticationEnabled: false` for the DIMSE Orthanc, as already set for `orthanc-web` |
