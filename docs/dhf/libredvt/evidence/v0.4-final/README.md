# Evidence: LibreDVT 0.4.0, final build before the tag

**Approved 2026-12-30** (PR #142, decision-log entry 104). Written 2026-12-30 by Claude. Requested by Patrick Mulcahy
on 2026-12-30: build 0.4.0 from `master`, repeat the rc.3 validation and add the
checks of the release checklist. Nothing is tagged, signed or released.

**Result:** every LibreDVT test, system check and injected fault gave the required
result. **One check of the release checklist failed:** a LibreDCM test, in the run
with the race detector. The cause is in the test, not in a product (finding 1).

## What was tested

Code: `master` `746f7d8` (merge of PR #141). Since rc.3 (`79c4526`) no program code of
LibreDVT changed, only its manual and the known-risks document.

| Item | Value |
|---|---|
| Image `libre/dvt:0.4.0`, used by every system check | `sha256:36c1319fcf5f1928fd0c22816e82edadb7b517caddbf68becead03011f87acfc` |
| Saved image (`docker save`, gzip) | SHA-256 in [`image.sha256`](image.sha256) |
| Go version of the program | 1.27.5 |
| [Run 52795745563](https://github.com/mulcahyio/libre-rws/actions/runs/52795745563) | 2026-12-30, 16:50 to 17:53 UTC |

This image is **not** the release. The release image is built from the signed tag, gets
another ID and is checked again. The run built it on a branch that adds only the
workflow and scripts; its first step compares the code with `746f7d8`.

The image left the build machine encrypted, because anyone can download results of a
public repository. It was decrypted afterwards; its checksum, program and worker match
those of the tested image.

## Results

| Check | Result | File |
|---|---|---|
| Engine tests | 247 distinct tests passed, 0 failed, 0 skipped; the same tests as rc.3 | `01-engine-tests.log` |
| Requirements | 148 of 148 active. Control: one PASS line removed, 3 rows flagged | `02-…md`, `02a-…md` |
| Fault injection, all groups | 517 of 517 caught; every verdict line equal to rc.3 | `mutation/` |
| Version and identity; works without a network | as required | `system/02-identity.log` |
| Comparison with 0.3.0 (rebuilt), six bundled plans | 12 plan runs, 0 differences; 0 leaks in 125 artefacts | `system/03-compare-0.3.0.log` |
| `tls_pq` against the wire | probes agree; controls caught; 0 leaks | `system/04-pq-wire.log` |
| `mwl`, wire check, RAD-5 profile | all as stated; controls caught | `system/05-…` to `07-…` |
| `mpps`, wire and stored files | all as stated; controls caught | `system/08-mpps.log` |
| Client certificates | 320 runs, C1 to C9 met | `system/09-client-certificates.log` |
| Post-quantum servers | 156 runs, D1 to D6 met | `system/10-pq-servers.log` |
| Known risks: document in the image, warning in a real browser | 15 risks shown, for version 0.4.0 | `system/12-known-risks.log`, `12-popup.png` |
| Server that rejects at once, processor overloaded | 180 of 180 shown as rejected | `system/13-fast-refusal.log` |
| Trivy, the blocking rule of CI | 0 | `system/11-trivy-blocking.log` |
| Trivy, everything | 253 entries, see below | `system/11-trivy-full.log` |
| SBOM | 99 components, names and versions equal to rc.3 | `system/libredvt-0.4.0-image-sbom.cdx.json` |

Checks of the release checklist, whole repository (`checklist/`):

| Check | Result |
|---|---|
| `go vet`, `go test` | passed |
| `go test -race` | **failed**: one LibreDCM test (finding 1). All LibreDVT packages passed |
| `govulncheck` | no vulnerabilities found |
| `trace.py`, `needs.py` | 148 of 148 active requirements verified; 17 user needs, 0 requirements without one |
| CBOM, conformance statement, document links, QMS tools | passed, 0 problems |

The fault scripts are those of rc.3 with the same notes: 15 faults are caught in the script that
aims them again, M18 never applied, and "card 3" counts from `mutation-v02-card3`.

## Finding 1: a LibreDCM test reads a counter too early

`TestDICOMTLSPolicyLevels/level=cnsa`: "counted 5 refused handshakes, want 6". It is the known
anomaly [#99](https://github.com/mulcahyio/libre-rws/issues/99), seen twice before. The
same test passed in the `master` checks of the same commit. The job was not repeated.

**Cause, now proven:** LibreDCM refuses the client first and counts the refusal a moment
later. The test reads the counter at once. Shown in a temporary copy (`finding/`):

| Version | Result |
|---|---|
| Unchanged, processor overloaded | 13 of 120 runs failed, always with one refusal too few |
| 50 ms delay added before counting | 5 of 5 runs failed |
| Same delay, test waits for the counter | 5 of 5 runs passed |

**Effect:** every connection was refused as required; only the counter lags. LibreDVT does
not contain this code. **Accepted** as an open anomaly for 0.4.0
(decision-log entry 102); the test is corrected later (#99).

## rc.3, F1: the engine-test failure with an unknown cause

It did not come back. The seven builds of this run that contain the engine tests all passed, and each
kept its full log (`mutation/test-builds.tar.xz`). F1 stays open as accepted (decision-log entry 89).

## Vulnerability scan

Accepted for 0.4.0 are the 16 vulnerabilities rated HIGH (entry 84) and the 180 other
entries of rc.3 (entry 98). Both entries ask for a new scan and assessment at each release.

| | rc.3 | This build |
|---|---|---|
| HIGH | 53 entries, 16 vulnerabilities | the same |
| MEDIUM / LOW / not rated | 83 / 68 / 29 | 87 / 71 / 42 |
| With a fix in Debian 13 | 0 | 0 |

The packages did not change; the list of known vulnerabilities did. **12 are new**, none rated yet.
Eight others were only rated: seven of sqlite MEDIUM, and CVE-2026-120664 (OpenSSL) LOW instead of MEDIUM.

The 12 are accepted for 0.4.0 (decision-log entry 103).

| New | Package | Assessment |
|---|---|---|
| CVE-2026-161338, -161339, -162305, -162306, -162307, -162312 | sqlite | LibreDVT does not use it |
| CVE-2026-147836, -147837 | perl | LibreDVT does not use it. The publisher gives no description yet |
| CVE-2026-107495, -72896 | OpenSSL | Need a program that calls CCM encryption itself in an unusual way. Not reachable through TLS |
| CVE-2026-133887 | OpenSSL | Needs RSA signatures with X9.31 padding. LibreDVT does not select it |
| CVE-2026-136763 | OpenSSL | Needs a server with the GOST engine. The image has none |

All 200 entries not rated HIGH: [`scan-assessment-table.md`](scan-assessment-table.md), made by
`scripts/assess.py`. The assessment uses the publishers' descriptions and the rc.3 check of which
libraries LibreDVT loads; that check was not repeated, because the code and packages are the same.

## Limits

- The full logs of the runs are packed (`*.tar.xz`).
- The system checks ran on one machine type (GitHub runner, amd64).
- LibreDVT was not attacked with the listed vulnerabilities.
