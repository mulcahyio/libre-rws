# Evidence: LibreDVT 0.4.0 release candidate 2

**DRAFT, waiting for approval.** Written 2026-12-28 by Claude. Requested by
Patrick Mulcahy on 2026-12-28 ("Merge #129, build rc.2"). Nothing is tagged or
released.

**Result:** every engine test and system check passed, and no new finding came up.
All 489 faults of the fault injection are now caught: 24 repeated here, 465
carried over from rc.1.

## What was tested

Code: `master` `63a01fd` (merge of PR #129). Compared with rc.1 (`aafd738`), two
files differ in the code: `deploy/docker/Dockerfile.dvt` (`pip` removed, glibc
2.41-12+deb13u6) and one test. The set-up is that of
[rc.1](../v0.4-rc/README.md); `scripts/system.sh` names the changes.

| Item | Value |
|---|---|
| Image `libre/dvt:0.4.0-rc.2`, used by every system check | `sha256:55e200d7bc10a95635d2eecf27fed0bbd823e155652da8d0fa9b990f17041e0e` |
| Run | [52313630643](https://github.com/mulcahyio/libre-rws/actions/runs/52313630643), 2026-12-28 14:18 to 14:50 UTC |
| Packages (SBOM) | as rc.1, without `pip`, with the newer `libc6` and `libc-bin`; no other difference |
| Program and worker | worker file identical to rc.1. The program's hash differs: another version and commit are built in |

The image was not published and is gone with the runner. An image built later
from the tag gets another ID.

## Results

| Check | Result | File |
|---|---|---|
| Engine tests | 240 distinct tests passed, 0 failed, 0 skipped | `01-engine-tests.log` |
| Requirements | 144 of 144 active. Control: one PASS line removed, 3 rows flagged | `02-…md`, `02a-…md` |
| Fault injection, refusal confirmation | 24 of 24 caught; rc.1: 22 (F1) | `03-mutation-refusal.log` |
| Version and identity; works without a network | as required | `system/02-identity.log` |
| `pip` gone, glibc fixed, no CP1255 locale | confirmed | `system/libc.txt`, `locale.txt` |
| Comparison with 0.3.0 (rebuilt), six bundled plans | 12 plan runs, 0 differences; 0 leaks in 125 artefacts | `system/03-compare-0.3.0.log` |
| `tls_pq` against the wire | 18 of 18 probes agree; controls caught; 0 leaks | `system/04-pq-wire.log` |
| `mwl`, wire check, RAD-5 profile | all as stated; 0 differences; controls caught | `system/05-…` to `07-…` |
| `mpps`, wire and stored files | all as stated; 0 differences; controls caught | `system/08-mpps.log` |
| Client certificates | 320 runs, C1 to C9 met | `system/09-client-certificates.log` |
| Post-quantum servers | 156 runs, D1 to D6 met | `system/10-pq-servers.log` |
| Trivy, the blocking rule of CI | 0 | `system/11-trivy-blocking.log` |
| Trivy, everything | 233 entries (rc.1: 253): 53 HIGH, none with a fix; 0 for `pip` | `system/11-trivy-full.log` |

`govulncheck` and the CBOM check ran in CI on the same commit
([run 52313588738](https://github.com/mulcahyio/libre-rws/actions/runs/52313588738)):
no vulnerabilities, 0 problems.

## Not repeated

The other 14 fault-injection groups (465 faults). They change LibreDVT's code and
run its tests; that code is the same as in rc.1.

## Open

The 53 HIGH entries are the 16 CVEs of rc.1, F2. They are assessed in
[`cybersecurity.md`](../../cybersecurity.md); accepting them is Patrick Mulcahy's
decision.
