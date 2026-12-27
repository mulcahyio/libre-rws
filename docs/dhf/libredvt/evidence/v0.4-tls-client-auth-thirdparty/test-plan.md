# Test plan: `tls_pq` against third-party DICOM servers that require a client certificate

**DRAFT for approval.** Written 2026-12-27 by Claude, before the first run.
Requested by Patrick Mulcahy on 2026-12-27: "Develop a test plan for the
identified gap that remains: tls_pq hasn't been tested against a third-party
DICOM server that requires client certificates."

## 1. Purpose

DVT-SRS-171 (a rejected client certificate fails `tls_pq`) and DVT-SRS-172
(reports name the configured certificate) were verified against Go and
OpenSSL test servers only (`../v0.4-tls-client-auth/`). This test repeats the
check against DICOM products of other vendors, with three independent TLS
integrations. Related hazards: DVT-HAZ-006, DVT-HAZ-011.

## 2. Items under test

| Item | Version |
|---|---|
| LibreDVT | `master` `d9550ee`, or that commit plus any fix this test leads to; built by `scripts/dvt.Dockerfile` (OpenSSL 3.5.9) |
| Comparison | LibreDVT `742ddf2`, the last commit before the fix of issue #104 |

## 3. Servers

All use TLS 1.2 and 1.3 and trust only TEST CA A for clients.

| Name | Product | TLS | Client certificate |
|---|---|---|---|
| `dcmtk` | DCMTK 3.7.0 `storescp`, conda-forge | OpenSSL 3.5.10 | required (`-rc`) |
| `orthanc` | Orthanc 26.11.1, DICOM TLS | OpenSSL 3.5.9 in the program | required (`DicomTlsRemoteCertificateRequired`) |
| `orthanc-web` | Orthanc 26.11.1 DICOMweb, HTTPS | same | required (`SslVerifyPeers`) |
| `dcm4che` | dcm4che 5.35.1 `storescp` | Java 21 (JSSE), no OpenSSL | required (default) |
| `dcmtk-open` | as `dcmtk` | same | not asked for (`-ic`) |
| `dcm4che-open` | as `dcm4che` | same | not asked for (`--tls-noauth`) |

## 4. Cases

Client certificates, all P-384 TEST certificates made for the run:
**trusted** (TEST CA A), **untrusted** (TEST CA B), **expired** (TEST CA A, validity over)
and **none** configured.

- The four servers that require a certificate: all four cases, 10 runs each (160 runs).
- The two open servers: `untrusted` and `none`, 10 runs each (40 runs).
- Comparison with `742ddf2`: the four requiring servers with `untrusted`,
  `expired` and `none`, 10 runs each (120 runs).

Each run is a plan with two steps: `tls_pq` (`level: compatible`, because
Java 21 offers no post-quantum group) and one that really uses the
connection: `echo` for DIMSE, `qido` for DICOMweb.

## 5. Independent references

1. A client that shares no code with LibreDVT connects once per case with the same
   certificate: DCMTK `echoscu` (DIMSE), `curl` (DICOMweb).
2. The second step of each run (`echo` or `qido`).
3. The server's own log.

## 6. Pass criteria

| ID | Criterion |
|---|---|
| C1 | Server requires, `trusted`: `tls_pq` passes, no probe is `rejected`, and every completed probe states an answer (`accepted` or `not rejected`) |
| C2 | Server requires, any other case: `tls_pq` fails; no probe is `accepted`, `not rejected` or completed without an answer; the `default` probe is `rejected`; the failed assertions are only `tls_pq.client_certificate` |
| C3 | Open server: `tls_pq` passes and no probe is `rejected` |
| C4 | The 10 runs of a case give the same verdict and the same answer for every offer |
| C5 | References 1 and 2 succeed exactly when `tls_pq` passes |
| C6 | The group each TLS 1.3 offer negotiates is the same in all four cases of a server |
| C7 | JSON, HTML and JUnit name the configured certificate's subject, and nothing for `none`; no line of a private key is in any output file |
| C8 | The comparison build passes `tls_pq` in at least one run where it should fail. Otherwise this test could not have found the defect |
| C9 | The server's log shows it rejected the client in C2 cases (at least one certificate error per case) and shows none in the `trusted` case. `orthanc-web` logs no TLS error at any log level (found in attempt 3), so for that server only: its log shows no HTTP request served in a C2 case and at least one per run in the `trusted` case |

The test passes when C1 to C9 all hold in one attempt.

## 7. Attempts

An attempt is one complete run of `scripts/cross-check.py`. If a criterion is
not met, the cause is found and written in the attempt log, whether it is in LibreDVT,
in the test set-up or in this plan; it is fixed, and the whole test is run again. At most
10 attempts. A criterion is never relaxed to get a pass: if one turns out to
be wrong, the log says why and the change is visible in git.

Set-up done before this plan: building and pulling the images and reading the
servers' option lists. No `tls_pq` step was run.

## 8. Limits known in advance

- Not the released LibreDVT image: this machine cannot reach the Debian and
  NEMA hosts its build needs. The CI engine tests cover that image.
- No commercial PACS, and no hardware device.
- Synthetic data and TEST certificates only; no production system.
