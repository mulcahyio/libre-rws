# Evidence: LibreDVT 0.4.0 release candidate 1

**Merged 2026-12-28 (PR #128, decision-log entry 82).** Written 2026-12-28 by Claude. Nothing is tagged
or released, and no product code was changed. Build and validation were
requested by Patrick Mulcahy on 2026-12-28 ("Build and test rc.1").

**Result:** every engine test and system check passed. Fault injection caught 487
of 489 faults; the 2 others are a gap in the tests, not a wrong result of
LibreDVT (*Findings*, F1).

## What was tested

Code: `master` `aafd738` (merge of PR #127). `system/00-same-code.log`: no
difference in `modules`, `deploy`, `platform`, `third_party`, `go.mod`, `go.sum`.
Built from the unmodified `deploy/docker/Dockerfile.dvt` on GitHub's Ubuntu
runners, because the development container cannot reach the Debian mirror and
dicom.nema.org. The images were not published and are gone with the runners. An
image built later from the tag gets another ID; the binary and worker hashes
are in `system/02-identity.log`.

| Image | ID |
|---|---|
| `libre/dvt:0.4.0-rc.1`, used by every system check | `sha256:615c5dfbd052e767a83f3cbdc69d9968bb9556b5d273d7428d7679b86b135270` |
| `libre/dvt:0.3.0`, **rebuilt** from tag `libredvt-v0.3.0` (the released image was not kept) | `sha256:8b5ec6e7505abae72f80a5a926c4d26ab455ef8fd928408a5df85a89716d1fae` |
| `libre/dcm:dvt-0.4-rc`, LibreDCM of the same commit | `sha256:ba6b2f767d4705a87b20c3d27b081ed5148e3cbac3b2974de9d218c4b6ffdbfd` |
| DCMTK 3.6.7 (`scripts/dcmtk367.Dockerfile`, **rebuilt**), 3.6.9, 3.7.0; dcm4che and dcm4chee on Java 21, 25, 27, 28; Orthanc 26.11.1 | in the logs |

| Run | What |
|---|---|
| [52227971011](https://github.com/mulcahyio/libre-rws/actions/runs/52227971011) | engine tests, all system checks, mutation groups |
| [52232765203](https://github.com/mulcahyio/libre-rws/actions/runs/52232765203) | v0.2 mutation group again |
| [52237837339](https://github.com/mulcahyio/libre-rws/actions/runs/52237837339) | card 3 of that group again |
| [52240935487](https://github.com/mulcahyio/libre-rws/actions/runs/52240935487) | mutant W4 |

## Results

| Check | Result | File |
|---|---|---|
| Engine tests (`go test -tags engines`, image test stage) | 240 distinct tests passed, 0 failed, 0 skipped | `01-engine-tests.log` |
| Requirements | 144 of 144 active: every tagged test passed, or a manual record where a row has no test. Control: one test's PASS line removed, 3 rows flagged | `02-…md`, `02a-…md` |
| Version and identity | `LibreDVT 0.4.0-rc.1`; `LIBREDVT_0_4` in DCMTK's log; validates a file without a network | `system/02-identity.log` |
| Comparison with 0.3.0, all six bundled plans | 12 plan runs, 0 differences in verdicts, step status or assertion outcomes; 0 leaks in 125 artefacts | `system/03-compare-0.3.0.log` |
| `tls_pq` against the wire (tshark): DCMTK on OpenSSL 3.5 and 3.0, Orthanc | 18 of 18 probes agree; tampered report caught; 0 leaks in 24 artefacts; planted keys caught | `system/04-pq-wire.log` |
| `mwl`: DCMTK `wlmscpfs`, Orthanc; wire check | all outcomes as stated; 0 differences; 4 controls caught | `system/05-…`, `06-…` |
| `mwl` RAD-5 profile | all outcomes as stated | `system/07-mwl-rad5.log` |
| `mpps`: dcm4che `mppsscp`; wire and stored files | all outcomes as stated; 0 differences; 4 controls caught | `system/08-mpps.log` |
| Client certificates: dcm4che, DCMTK, Orthanc | 320 runs, all criteria met | `system/09-client-certificates.log` |
| Post-quantum servers: faulty test servers, dcm4che and dcm4chee on Java 21 to 28 | 156 runs, D1 to D6 met | `system/10-pq-servers.log` |
| Trivy, the blocking rule of CI (HIGH and CRITICAL with a fix) | 0 | `system/11-trivy-blocking.log` |
| Trivy, everything | 253 entries, see F2 | `system/11-trivy-full.log` |

The raw run files are in `system/run-files.tar.xz` (synthetic data and test
certificates only; searched for private keys: none).

LibreDVT's conformance plan against LibreDCM is part of the comparison run: pass.
`govulncheck` and the CBOM check ran in CI on the same commit
([run 52199523727](https://github.com/mulcahyio/libre-rws/actions/runs/52199523727)):
no vulnerabilities, 0 problems.

### Results that differ from 0.3.0 on purpose

None shows in the comparison run, whose servers do not trigger them. Each was
shown with its own change; here the new behaviour was confirmed on the image,
but 0.3.0 was not run against these servers again.

| 0.3.0 | 0.4.0 | Requirement |
|---|---|---|
| `tls_pq` can pass although the server rejects LibreDVT's client certificate | fails, with the server's answer | DVT-SRS-171, -172 |
| A Java server that accepts only post-quantum connections fails at `pq-required` and `cnsa` | passes when the refusal is confirmed | DVT-SRS-173, -174 |
| `tls_pq` can pass although the server accepts a classical group that needs a key share, brainpool, or a rarer TLS 1.2 curve | fails and names the group | DVT-SRS-174, -189 |
| No certificate details from a Java 27 server | read, and checked for revocation | evidence of the change |
| The built-in Storage SCP accepts any Called AE Title | only its own | evidence `v0.4-scp-aet-dev-identity` |

### Fault injection

Each script puts one fault into the code; a test must then fail. Counted from
every log line, not from the summaries.

| Group | First run | Aimed again | Caught |
|---|---|---|---|
| v0.2 foundation | 31 | M15 | 32 of 32 (M18 never applied, as in 0.2 and 0.3) |
| v0.2 association and TLS | 22 | G14 | 23 of 23 |
| v0.2 DICOMweb | 41 | | 41 of 41 |
| v0.2 user interface | 19 | U9, W2 | 21 of 21 |
| v0.2 printed report | 4 | | 4 of 4 |
| v0.3 reject step | 9 | | 9 of 9 |
| v0.3 post-quantum checks | 22 | M08, M12, M17, M20, M22, M25 | 28 of 28 |
| v0.3 gap fixes | 21 | C06 | 22 of 22 |
| v0.3 TLS settings | 19 | M06 | 20 of 20 |
| v0.3 revocation | 42 | W4 | 43 of 43 |
| v0.3 readiness audit | 21 | R02 | 22 of 22 |
| v0.4 worklist and MPPS | 150 | M30 | 151 of 151 |
| v0.4 client certificates | 24 | | 24 of 24 |
| v0.4 refusal confirmation | 22 | | **22 of 24** (F1) |
| v0.4 classical groups | 25 | | 25 of 25 |
| **Total** | **472** | **15** | **487 of 489** |

"Aimed again": a later change reworded the line; the same fault was put into the
line as it reads now (`scripts/mutation-retarget.py`, `mutation-reaim.py`,
`mutation.sh`, `../v0.3-rc/scripts/mutation-retarget.py`). Three more scripts
needed such an edit before their first run; their faults are counted under
"First run". Not run: `mutation-java-refusal.py`, whose conditions moved into
"refusal confirmation", and the six faults put in by hand for
`v0.4-scp-aet-dev-identity`.

## Findings

**F1. Gap in the tests.** No test fails when X448 or ffdhe8192 is taken out of
the first `classical-keys` offer. It came with PR #127. A wrong pass is not
expected from it: later offers still send a key share for both groups. Proposal: a
small test, no product change.

**F2. Known vulnerabilities in the image.** Nothing serious has a fix, so CI
passes. The full list has 247 entries for Debian packages (53 HIGH: 16
different CVEs, none with a fix in Debian 13) and 6 for `pip` 25.0.1 (5 MEDIUM,
1 LOW, all fixed in newer versions). The 98 packages and versions are the same as
in the released 0.3.0, so 0.3.0 has them too. What the code shows:

| Packages | HIGH CVEs | Used by LibreDVT? |
|---|---|---|
| glibc | CVE-2026-146838 | **Yes**, every program uses it. Whether the faulty function can be reached is not assessed |
| sqlite | CVE-2026-119373, -119374, -119379, -119586, -154739, -154740 | The worker does not import it |
| util-linux, ncurses, dpkg, perl, acl, systemd | CVE-2026-76642, -78408, -78409, -78410, CVE-2025-69720, CVE-2026-91094, -9538, -54369, -16742 | LibreDVT starts only its worker, the DICOM validators and `openssl` |

`pip` is not used at run time; it could be removed from the image, which
would need the image checks again.

## Deviations

- The first run of the v0.2 group stopped in cards 3 and 4: the cache folder was
  not writable. Card 3 then hit its script's 300 s limit, which the engine tests
  now exceed; the limit is 1200 s in the run that counts. W4 first lacked an
  argument. All were faults of the test set-up.
- A local run of `mutation-retarget.py` was stopped by a time limit and left its last
  fault in the working copy. The file was restored, the code compared with
  `aafd738` (identical) and the run repeated in a separate copy. Nothing of it was
  committed.
- The refusal, client-certificate (Go part), classical-group and
  `mutation-retarget.py` faults ran in the development container, the rest on
  GitHub.
- The first run could not save its results: GitHub refuses a branch with a
  workflow file from that token. They were saved from the run's artifacts.

## Follow-up of the findings (2026-12-28)

Changes after rc.1; the results above are those of rc.1 and stay as they are.

- **F1:** `TestParseSClientClassicalRefusal` now compares the whole group list of the
  first `classical-keys` offer. It fails when X448 or ffdhe8192 is taken out.
- **F2:** the glibc flaw CVE-2026-146838 cannot be reached in the image as shipped
  (`findings/`, `../../cybersecurity.md`). `pip` is removed. Correction: F2 did not
  say that seven MEDIUM and LOW glibc flaws already have a fix in Debian; it is now
  installed.
- The image differs from rc.1, so a release needs an rc.2 with the image checks
  repeated.

## Correction (2026-12-28)

Written by Claude at Patrick Mulcahy's request, after an internal check of the
evidence. The text above is unchanged.

"The released image was not kept" (*What was tested*) is wrong. The released
`libre/dvt:0.3.0` was still on the build computer. Its image ID,
`sha256:11a7e808aa2f92c4a1530a9cb60c8a074a1bf66b2f1c73c7ff27af9f0ed17e59`, is
the one in the signed 0.3.0 release record. It is now saved outside Docker (see the
[records index](../../../../qms/records-index.md)). The GitHub runners had no access to
it, so the comparisons of rc.1 to rc.3 used the rebuilt image. The comparisons in
`v0.4-mwl`, `v0.4-mwl-rad5` and `v0.4-mpps` used the released one.
