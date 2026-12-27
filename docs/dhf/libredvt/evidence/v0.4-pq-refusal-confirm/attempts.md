# Attempt log

| Attempt | Result | Cause | Change |
|---|---|---|---|
| D7, before the change (`reproduction.log`) | met, 96 runs | A first start was stopped after two runs: the plans held an `echo` step for the made-up servers, which speak no DICOM, so each run waited for its timeout | No `echo` step for made-up servers |
| 1 (`attempt-01.log`, `attempt-01-thirdparty.log`) | **passed**: 380 runs, D1 to D6 met; D8: 320 runs, C1 to C9 met | A first start ended before any test because the output folder existed | None |

Defect 3 of `README.md` was found during the D7 run: `echo` failed on Java 27.
It was fixed before attempt 1.
