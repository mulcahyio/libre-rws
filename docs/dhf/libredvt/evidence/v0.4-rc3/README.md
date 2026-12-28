# Evidence: LibreDVT 0.4.0 release candidate 3

**Approved 2026-12-28** (PR #133, decision-log entry 90). Written 2026-12-28 by Claude. Requested by
Patrick Mulcahy on 2026-12-28 ("Upon completion, build and test LibreDVT 0.4.0
rc.3"). Nothing is tagged or released.

**Result:** every engine test, system check and injected fault gave the required
result in the runs that count. **One finding is open:** the engine tests failed
once in 76 complete runs, and the cause is not known (F1).

## What was tested

Code: `master` `79c4526` (merge of PR #132). New since rc.2 (`63a01fd`): the
known-risks document and warning (PR #131), and the worker keeps a target's fast
refusal (PR #132). The set-up is that of [rc.2](../v0.4-rc2/README.md);
`scripts/system.sh` names the changes.

| Item | Value |
|---|---|
| Image `libre/dvt:0.4.0-rc.3`, used by every system check | `sha256:390b8ca22740dacbb1dec8757cd71eab004af0a2c23ee8c8b8299b7d470aa9aa` |
| [Run 52343858255](https://github.com/mulcahyio/libre-rws/actions/runs/52343858255) | engine tests, system checks, fault groups, 2026-12-28 17:07 to 18:18 UTC |
| [Run 52349724563](https://github.com/mulcahyio/libre-rws/actions/runs/52349724563) | v0.3 revocation faults with W4; search for F1 |
| [Run 52346429999](https://github.com/mulcahyio/libre-rws/actions/runs/52346429999) | search for F1 |
| Packages (SBOM) | as rc.2 |

The image was not published and is gone with the runner. An image built later
from the tag gets another ID.

## Results

| Check | Result | File |
|---|---|---|
| Engine tests | 247 distinct tests passed, 0 failed, 0 skipped | `01-engine-tests.log` |
| Requirements | 148 of 148 active. Control: one PASS line removed, 3 rows flagged | `02-…md`, `02a-…md` |
| Fault injection, all groups, nothing carried over | 517 of 517 caught | `mutation/` |
| Version and identity; works without a network | as required | `system/02-identity.log` |
| Comparison with 0.3.0 (rebuilt), six bundled plans | 12 plan runs, 0 differences; 0 leaks in 125 artefacts | `system/03-compare-0.3.0.log` |
| `tls_pq` against the wire | probes agree; controls caught; 0 leaks | `system/04-pq-wire.log` |
| `mwl`, wire check, RAD-5 profile | all as stated; controls caught | `system/05-…` to `07-…` |
| `mpps`, wire and stored files | all as stated; controls caught | `system/08-mpps.log` |
| Client certificates | 320 runs, C1 to C9 met | `system/09-client-certificates.log` |
| Post-quantum servers | 156 runs, D1 to D6 met | `system/10-pq-servers.log` |
| **New:** known risks in the image; warning in a real browser | document identical to the approved one; same answers as in its [evidence](../v0.4-known-risks/README.md) | `system/12-known-risks.log`, `12-popup.png` |
| **New:** server that rejects at once, processor overloaded | 180 of 180 shown as rejected. Control with the worker before the fix, in the development container: 6 of 180 wrong | `system/13-fast-refusal.log` |
| Trivy, the blocking rule of CI | 0 | `system/11-trivy-blocking.log` |
| Trivy, everything | 233 entries, the same CVEs as rc.2: 53 HIGH, none with a fix; accepted (decision-log entry 84) | `system/11-trivy-full.log` |

`govulncheck` and the CBOM check ran in CI on the same commit
([run 52343261127](https://github.com/mulcahyio/libre-rws/actions/runs/52343261127)).

### Fault injection

The 489 faults of rc.1, 22 of the known-risks code and 6 new ones of the fast
refusal (`scripts/mutation-fast-refusal.py`). The scripts are those of rc.1. As
there, 15 faults no longer match the code in their first script; each was caught
in the script that aims it again. M18 never applied. "Card 3" of the v0.2 group
stops at its old time limit; the run that counts is `mutation-v02-card3`.

## F1: the engine tests failed once (open)

Accepted as a documented open point for 0.4.0 by Patrick Mulcahy on 2026-12-28
(decision-log entry 89). The cause is still not known.

The job of the v0.3 revocation faults builds the test image, and this build runs
the engine tests. `go test` ended with an error there, after 13 minutes
(`03a-failed-build.log`). The build ran in quiet mode, so **the failing test is not
known**. That is a mistake in the validation workflow.

- **Search:** the same tests on the same code 67 more times, 27 of them with three
  extra processes loading the processor: no failure (`03-repeat.log`). With the other
  runs of this validation and CI: 1 failure in 76.
- **Possible cause, not proven:** some tests choose a free network port, release it and
  use it a moment later. Another test running at the same time can take it.
- **Not excluded:** a rare fault in LibreDVT.
- **For the next run:** `docker build -q` must not be used where tests run. If a test
  fails again, its log then names it.
