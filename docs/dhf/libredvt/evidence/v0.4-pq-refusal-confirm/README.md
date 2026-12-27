# Evidence: a refused classical offer is confirmed before it counts

**DRAFT for approval.** Written 2026-12-27 by Claude. TEST certificates and
synthetic data only.

- Plan, committed before the first run: `test-plan.md`
- Attempts: `attempts.md`; logs: `reproduction.log` (before the change),
  `attempt-01.log`, `attempt-01-thirdparty.log`; unit-test mutants: `mutation.log`

## Defects found (all also in 0.3.0)

| # | Defect | Seen on |
|---|---|---|
| 1 | `pq-required` passes although the server accepts classical key exchange | OpenSSL `s_server` that also accepts X448 (a correct server); a made-up faulty server that accepts P-256 only when the client starts with it |
| 2 | `pq-required` and `cnsa` fail although the server accepts only post-quantum groups | dcm4che `storescp` 5.35.1 and dcm4chee-arc-light 5.36.0, Java 25 and 27 |
| 3 | Every step that uses TLS fails with "no Certificate message" | the same servers on Java 27, whatever groups they accept |

Cause of 2: Java answers "no common group" with TLS alert 10 instead of 40 or
71. Cause of 3: Java 27 compresses its certificate (RFC 8879) for a client that
allows it; the revocation check reads the plain message only.

## Result after the fixes

**Attempt 1 passed: 380 runs, D1 to D6 met; the earlier third-party test
passed again (D8: 320 runs).** D7 was met before the change (96 runs).
LibreDVT under test: commit `3cb112d`.

| Java server | Java | `compatible` | `pq-preferred` | `pq-required` | `cnsa` |
|---|---|---|---|---|---|
| Java's default groups | 21 | pass | fail | fail | fail |
| Java's default groups | 25, 27, 28 early access | pass | pass | fail | fail |
| post-quantum groups only | 25, 27, 28 early access | pass | pass | pass | pass |
| SecP384r1MLKEM1024 only | 25, 27, 28 early access | fail | fail | fail | pass |

`storescp` and dcm4chee-arc-light gave the same verdicts (dcm4chee was not run
on Java 28). The faulty servers (alerts 40, 71 and 10) and the X448 server
fail `pq-required` and `cnsa`. No server that passed one of these two levels
accepted any of the seven classical reference clients.

**dcm4chee-arc-light 5.36.0 runs on Java 25 and 27:** it starts without an
error and answers a DICOM echo with and without TLS. Nothing else of it was
tested on those versions. It ships with Java 21.

## Limits

- Not the released LibreDVT image; no commercial PACS; no hardware device.
- The faulty servers are made up. No product that behaves so is known.
- Not detected: classical groups outside RFC 8446 (brainpool), a server that
  needs a key share for X448 or a finite-field group, and a group accepted on
  TLS 1.2 only that the `tls12` offer does not name.
- LibreDVT's own DICOM client does not offer SecP384r1MLKEM1024. It cannot
  connect to a server that accepts only that group, so an `echo` step fails
  there while `tls_pq` at `cnsa` passes. Not changed here.

## Repeating it

Images: see the head of `scripts/check.py`; `python3 scripts/check.py reproduce
OUTDIR` for D7, `full` for D1 to D6, from the repository root.
