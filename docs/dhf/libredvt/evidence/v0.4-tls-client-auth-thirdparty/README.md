# Evidence: `tls_pq` against third-party DICOM servers that require a client certificate

**DRAFT for approval.** Written 2026-12-27 by Claude. Closes the gap left by
`../v0.4-tls-client-auth/`, which used Go and OpenSSL test servers only.
TEST certificates and synthetic data only.

- Plan, committed before the first run: `test-plan.md`
- All attempts, with causes and changes: `attempts.md`, `attempt-01.log` to `attempt-04.log`

## Result

**Attempt 4 passed: 320 runs, all criteria met.** LibreDVT under test: commit
`d9f5d10` (`master` `d9550ee` and the fix below).

| Server | TLS | Trusted certificate | Untrusted, expired or no certificate |
|---|---|---|---|
| DCMTK 3.7.0 `storescp` | OpenSSL 3.5.10 | passes, 10 of 10 | fails, 30 of 30 |
| Orthanc 26.11.1, DICOM TLS | OpenSSL 3.5.9 | passes, 10 of 10 | fails, 30 of 30 |
| Orthanc 26.11.1, DICOMweb | OpenSSL 3.5.9 | passes, 10 of 10 | fails, 30 of 30 |
| dcm4che 5.35.1 `storescp` | Java 21 (Corretto 21.0.12.1) | passes, 10 of 10 | fails, 30 of 30 |

DCMTK and dcm4che servers that do not ask for a certificate: passes, 40 of 40.
Every verdict agrees with `echoscu` or `curl`, with the step that uses the
connection, and with the server's log. The passes are "pass with warnings",
because all these servers accept classical key exchange.

The build before the fix of issue #104 (`742ddf2`) passed 9 of 20 runs against
Orthanc DICOM TLS with an untrusted or expired certificate, so this test does
detect that defect.

## Defect found and fixed

With a **trusted** certificate, `tls_pq` failed against dcm4che. Java 21 knows
no post-quantum group and answers such an offer with TLS alert 10
(`unexpected_message`) instead of 40. LibreDVT took that for a fault. The
defect has nothing to do with client certificates: any Java 21 server without
post-quantum groups would fail at every level.

Alert 10 now counts as a refusal of the `pq` and `cnsa` offers only, and only
when the target sent nothing else (DVT-SRS-173). Refusing those offers never
earns a pass. Unit tests use the recorded answer; `mutation.log`: 13 of 13
mutants killed.

## Not covered

- The released LibreDVT image. This was the same code on the base image's
  OpenSSL 3.5.9 (`scripts/dvt.Dockerfile`), because the test machine cannot
  reach the hosts the full build needs. CI runs the engine tests in that image.
- Commercial PACS and hardware devices, and Java versions other than 21.
- A Java server that accepts only post-quantum groups. If it answers a
  classical offer with alert 10, `pq-required` and `cnsa` fail although the
  server is right. That is the safe direction, and is left so on purpose.
- Revoked client certificates.
- A server that never sends a session ticket (`not rejected`); all four
  servers here sent one.

## Running it again

    CGO_ENABLED=0 go build -o CTX/libredvt ./modules/dvt/cmd/libredvt   # and copy modules/dvt/worker/{requirements.txt,libredvt_worker.py} to CTX
    docker build -t dvt-xc:new -f scripts/dvt.Dockerfile CTX            # dvt-xc:old: the same from commit 742ddf2
    docker build -t dvt-xc-dcmtk - < scripts/dcmtk.Dockerfile
    python3 scripts/cross-check.py OUTDIR
