# Evidence: LibreDVT 0.4.0, release image built from the signed tag

Written 2026-12-31 by Hermes (Claude). Tag `libredvt-v0.4.0` (tag object `05605c2`, commit
`7a9e0be`), signed by Patrick Mulcahy on 2026-12-31. The signature was checked before the push and
again in a fresh clone from GitHub.

**Result:** every system check passed on the release image. One LibreDCM test failed in one of two
full runs of the Go tests: the known anomaly
[#99](https://github.com/mulcahyio/libre-rws/issues/99), accepted for 0.4.0 (decision-log entry 102).

## Release image

| Item | Value |
|---|---|
| Image | `libre/dvt:0.4.0`, `sha256:49687f9d3ddf4ee13efd43df18066a4052e51e7bb9c33ae1599770520d261a91` |
| Saved image (`docker save`, gzip) | SHA-256 `f36cc422ccafc8669c4b9c80a6986a5e616951fe93d9fb3bbffd7484861760db`, kept on the build computer |
| Built | 2026-12-31 from a clean clone at the tag, `Dockerfile.dvt`, `VERSION=0.4.0` (`image-build.log`) |
| Same program as the validated build | Yes. `libredvt` (`dcb35982…`) and `libredvt_worker.py` (`a40146bb…`) are byte-identical to those of the [final build](../v0.4-final/README.md) |
| SBOM | 99 components, names and versions equal to the final build |

The engine tests and the fault injection were not repeated, because the program is byte-identical.

## Checks on this image

Run on the build computer (amd64) with `scripts/system.sh`, a changed copy of
`../v0.4-final/scripts/system.sh`. It uses the release image instead of building one, and
compares with the released 0.3.0 image instead of a rebuild. Every line of `system/summary.txt` has exit 0.

| Check | Result |
|---|---|
| Version, identity (`LIBREDVT_0_4`), works without a network | as required |
| Comparison with the released 0.3.0 | 12 plan runs, 0 differences; 0 leaks in 125 artefacts |
| `tls_pq` against the wire | 18 probes, 0 mismatches; controls caught; 0 leaks |
| `mwl`, wire check, RAD-5 profile; `mpps` | all as stated in the scripts |
| Client certificates | 320 runs, C1 to C9 met |
| Post-quantum servers | 156 runs, D1 to D6 met |
| Known risks: document and warning in a browser | 15 risks shown |
| Server that rejects at once | 180 of 180 shown as rejected |
| Trivy, the blocking rule of CI | 0 |

Go tests on the tag (`go-tests.tar.xz`):

| Check | Result |
|---|---|
| CI on the tagged commit, run 52833731486 | passed |
| `go vet`, `govulncheck` | passed; no vulnerabilities found |
| `go test`, first full run | **1 failure:** `TestDICOMTLSPolicyLevels`, "counted 1 refused handshakes, want 2" (#99). All LibreDVT packages passed |
| `go test`, second full run | passed |
| The same test alone, 40 times | 0 failures |

## Vulnerability scan of 2026-12-31

255 entries: 54 HIGH (17 vulnerabilities), 107 MEDIUM, 71 LOW, 23 not rated. None has a fix in Debian 13.
Changes since the final build, all in the Debian package `libsqlite3-0`:

| Vulnerability | Change | Assessment |
|---|---|---|
| CVE-2026-162442 | new, not rated | Needs a crafted database or SQL. LibreDVT does not use SQLite |
| CVE-2026-162672 | new, not rated | Needs SQL that creates tables and triggers. LibreDVT does not use SQLite |
| CVE-2026-159452 | now HIGH, was not rated (accepted in entry 98) | Needs a crafted full-text index. LibreDVT does not use SQLite |

Accepted for 0.4.0 by Patrick Mulcahy on 2026-12-31 (decision-log entry 112). LibreDVT's own code and
worker contain no use of SQLite. Which libraries LibreDVT loads was checked for rc.3 and not repeated,
because the program and packages are the same.

## Watch items (decision-log entry 44), looked up on 2026-12-31

| Item | State | Effect on 0.4.0 |
|---|---|---|
| `draft-ietf-tls-mlkem` | In the RFC Editor's queue ([IETF history](https://datatracker.ietf.org/doc/draft-ietf-tls-mlkem/history/)). The hold of September ended on 2026-10-05, a second one on 2026-12-01. Not an RFC | None |
| DICOM Supplement 254 | Draft for public comment ([text](https://www.dicomstandard.org/news-dir/current/docs/sups/sup254.pdf)). It covers digital signatures and media storage, not TLS, so it is not the right item for the TLS question | None |
| CISA minimum elements for a CBOM | No publication found by web search; due by March 2027 | None |
