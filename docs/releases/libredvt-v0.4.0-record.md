# LibreDVT 0.4.0 release record

**Released.** The signed release record is DVT-REC-0.4.0-RELEASE v1.0 (REC-0009 in the
[records index](../qms/records-index.md)); this file is its checklist. Prepared 2026-12-27 by Claude from the
[release checklist](../qms/release-checklist.md) for the scope of decision-log
entry 79. Updated 2026-12-30 with the final build before the tag (`master` `746f7d8`,
[evidence](../dhf/libredvt/evidence/v0.4-final/README.md)). Tagged on 2026-12-31;
the release image is built from the tag ([evidence](../dhf/libredvt/evidence/v0.4-release/README.md)). Published on GitHub
on 2026-12-31.
rc.1 to rc.3 and the final build were made for validation only. A tick means done and checked;
"final build" means checked on `746f7d8`. If the tag is on a later commit, that
commit may add documents only, or the checks are repeated. **P** marks what only Patrick Mulcahy can do.

**Scope:** the `mwl` and `mpps` steps, test IDs, the corrected post-quantum and
client-certificate checks, the conformance statement. Storage Commitment, the
modality and PACS/RIS emulators and certificate management: 0.5.

## Decide first

- [x] **P** The remaining false pass of `tls_pq` is fixed before the release
  candidate (Patrick Mulcahy, 2026-12-27). Built
  ([evidence](../dhf/libredvt/evidence/v0.4-pq-classical-groups/README.md));
  its wording and merge approved 2026-12-28 (decision log, entry 81).

## Before tagging

- [x] **P** Wording of the scope split and its merge approved (2026-12-27,
  decision-log entry 80, PR #126)
- [x] SRS, architecture, risk file, cybersecurity file and SOUP list current
  (decision-log entries 106 and 107).
  The v0.4 residual-risk statement (`risk-management.md` §7) is approved
  (2026-12-28, decision-log entry 84)
- [x] `trace.py`, `needs.py`: final build: 148 of 148 active LibreDVT
  requirements verified, every requirement traced to a user need
- [x] `govulncheck ./...`: final build: no vulnerabilities found
- [x] SBOM of the release build, made from the image of the tag: 99 components, equal to the final build
  ([evidence](../dhf/libredvt/evidence/v0.4-release/README.md))
- [x] rc.2 built and its image checks repeated, 2026-12-28: all passed
  ([evidence](../dhf/libredvt/evidence/v0.4-rc2/README.md))
- [x] rc.3 built and tested, 2026-12-28: all checks passed
  ([evidence](../dhf/libredvt/evidence/v0.4-rc3/README.md)). Open: F1, one engine-test
  failure in 76 runs with an unknown cause, accepted 2026-12-28 (entry 89)
- [x] **P** Known-risks document for 0.4.0, its text and levels approved
  2026-12-28 (decision-log entry 86); KR-14 and KR-15 added and approved
  2026-12-30 (entry 101)
- [x] **P** Known vulnerabilities of the image accepted 2026-12-28 (decision-log
  entry 84); assessment in `cybersecurity.md`
  ([evidence](../dhf/libredvt/evidence/v0.4-rc/README.md), F2)
- [x] **P** The 12 vulnerabilities that are new since the rc.3 scan accepted 2026-12-30
  (decision-log entry 103). None has a fix; assessment in the [evidence](../dhf/libredvt/evidence/v0.4-final/README.md)
- [x] CBOM, made again at the tag: 0 problems, identical to the final build. Attached to the release
- [x] Open anomalies reviewed, each with a safety assessment (table below). **P** accepted
  those that are not fixed (2026-12-28 and 2026-12-30, decision-log entries 89, 102 and 108)
- [x] Base images pinned by digest: yes for `Dockerfile.dvt`. Go version of the final
  build: 1.27.5
- [x] Watch items (entry 44) re-checked 2026-12-31, the day of the tag. Nothing final is published;
  none changes 0.4.0. Sources in the [evidence](../dhf/libredvt/evidence/v0.4-release/README.md):
  `draft-ietf-tls-mlkem` waits at the RFC Editor (the hold was lifted), Supplement 254 is a draft for public
  comment and is not about TLS, CISA's CBOM elements are not published. Check again if the release is on a
  later day

## Verification of the exact build

- [x] Tool validation (SOP-DEV-QMS-0011, high risk) of image `0.4.0-rc.3`: run
  2026-12-28, all checks passed, 517 of 517 injected faults caught, F1 open
  ([evidence](../dhf/libredvt/evidence/v0.4-rc3/README.md)). **P** approved it 2026-12-28 (entry 90)
- [x] Comparison with 0.3.0: 0 differences in 12 plan runs; verdicts that differ on
  purpose are listed in the evidence
- [x] LibreDVT conformance plan against LibreDCM, and LibreDVT's engine
  positive controls: pass (rc.3)
- [x] Final build before the tag, 2026-12-30: all LibreDVT checks passed, 517 of 517 injected
  faults caught ([evidence](../dhf/libredvt/evidence/v0.4-final/README.md)). `go test -race`
  failed on one LibreDCM test (#99, table below); `vet` and the normal test run passed.
  Full logs kept; image saved, SHA-256 in the evidence
- [x] Image built from the tag, 2026-12-31: `sha256:49687f9d3ddf4ee13efd43df18066a4052e51e7bb9c33ae1599770520d261a91`. Its program is byte-identical to the final build, and all
  system checks passed ([evidence](../dhf/libredvt/evidence/v0.4-release/README.md)). `vet` passed on the tag; `test`
  passed in CI and in one of two local runs. The other failed on the LibreDCM test of #99 (entry 102)
- [x] Image of the release saved with its SHA-256 (evidence, `image.sha256`)
- [ ] Not applicable, LibreDCM only: PostgreSQL and S3 suites, cluster
  failover, NATS outage, installer upgrade
- [x] **P** [Test report](libredvt-v0.4.0-test-report.md) signed 2026-12-30, outcome "Approved"
  (DVT-REC-0.4.0-TEST v1.2, REC-0007 in the [records index](../qms/records-index.md)). The report
  file keeps its "DRAFT" line, because the signed record cites its SHA-256

## Review and release

- [x] **P** Interim design review held by Patrick Mulcahy 2026-12-30, outcome "Approved";
  [minutes](../dhf/libredvt/reviews/DR-2026-12-30.md) (REC-0008). No independent reviewer took
  part: he releases 0.4.0 before the External Design Review (2026-12-30, decision-log entry 105),
  which is still due before any regulatory submission (SOP-DEV-QMS-0002 §6, entries 110 and 115). The Internal Design
  Review of 2026-12-28 (AI panel) is advice and doesn't tick this item (entry 109)
- [x] Release notes, CHANGELOG section 0.4.0, security notes: approved 2026-12-31,
  [`libredvt-v0.4.0.md`](libredvt-v0.4.0.md). The conformance statement is
  version 0.5 (approved, entry 81)
- [x] `libredvt version` shows 0.4.0; associations show `LIBREDVT_0_4` (image from the tag)
- [x] `SHA256SUMS` over every asset, source archive included. This record is signed later and is indexed with
  its own SHA-256, as for 0.3.0
- [x] **P** Tag `libredvt-v0.4.0` signed 2026-12-31 (tag object `05605c2`)
- [x] **P** `SHA256SUMS` signed 2026-12-31 with the hybrid and the RSA-3072 key (`release-sign.sh sums`)
- [x] Signatures checked. `SHA256SUMS`: `GOOD RSA-3072 signature`, key
  `SHA256:3WES4pGhYZdIp/jn/LwXaoH1JQKRs3bN4qjeViUnZic`, and `GOOD ML-DSA-44+Ed25519 signature`, same key as the tag. Tag: `GOOD tag libredvt-v0.4.0`, key
  `SHA256:ppVmX+7TkhzJSYGrykdXMa5nRHiRrI9nXrP+qEGibhE`, checked locally and in a fresh clone
- [x] **P** Signed tag pushed 2026-12-31 (decision-log entry 113)
- [x] **P** [GitHub release](https://github.com/mulcahyio/libre-rws/releases/tag/libredvt-v0.4.0) published
  2026-12-31 06:28 UTC with source archive, SBOM, CBOM, scan report, `SHA256SUMS` and both signatures.
  The signed record (REC-0009) is attached as a separate file
- [x] Downloaded assets checked again 2026-12-31: signatures good, all SHA-256 match, source archive equal
  to the tag
- [x] **P** Release record signed 2026-12-31, outcome "Approved" (REC-0009)

## After release

- [ ] Artifacts archived
- [ ] Offline mirror made and logged in the records index
- [x] Vault note updated

## Open anomalies

LibreDVT is not a medical device; "effect" is
the effect on a test result.

| Issue | What | In 0.3.0 | Effect | Decision |
|---|---|---|---|---|
| [#120](https://github.com/mulcahyio/libre-rws/issues/120) | `tls_pq` can pass at `pq-required` and `cnsa` although the server accepts classical key exchange: brainpool groups, a server that needs a key share for X448 or a finite-field group, or a group on TLS 1.2 only that LibreDVT does not offer | yes, and more cases | **False pass** (DVT-HAZ-011) | Fixed, see *Decide first*. What OpenSSL 3.5 cannot offer stays a stated limit |
| #120 | LibreDVT cannot connect to a target that accepts only SecP384r1MLKEM1024 | yes | Fails, never passes | Accepted 2026-12-30, entry 108; documented |
| #120 | `cnsa` fails wrongly against LibreDCM at `tls_policy: cnsa` | yes | Wrong failure | Accepted 2026-12-30, entry 108; documented |
| rc.1, F1 | No test notices when X448 or ffdhe8192 is missing from the first `classical-keys` offer | no | None expected; later offers cover both groups | Fixed: the test compares the whole list |
| PR #131, CI | A server that rejects or aborts an association at once can be shown as "association aborted" or "no response" (race in pynetdicom 3.0.4) | very likely, same library version | Wrong reason; the step fails either way | Fixed ([evidence](../dhf/libredvt/evidence/v0.4-fast-refusal/README.md)) |
| rc.3, F1 | The engine tests failed once in 76 runs; the log does not name the test | not known | Not known; 67 repeats found nothing | Accepted as a documented open point, entry 89 ([evidence](../dhf/libredvt/evidence/v0.4-rc3/README.md)) |
| [#99](https://github.com/mulcahyio/libre-rws/issues/99) | LibreDCM test `TestDICOMTLSPolicyLevels` fails now and then: it reads the counter of refused connections too early. Failed once in the final build | not checked | None on LibreDVT; the code is LibreDCM's, and every connection was refused as required | Accepted 2026-12-30, entry 102; correct the test afterwards ([evidence](../dhf/libredvt/evidence/v0.4-final/README.md)) |
| [#103](https://github.com/mulcahyio/libre-rws/issues/103) | A client key in OpenSSL's default ML-DSA format is refused with a misleading message | yes | Fails before connecting | Accepted 2026-12-30, entry 108; named in the release notes |

**Decisions still open** (decision log, interim defaults since 2026-12-01, unchanged in 0.4.0; **P** decides
before the 0.5 design inputs are approved, entry 114):
17 (HTTP 400 on DICOMweb counts as a refusal), 21 (up to 64 KiB of a response in HTML reports of
user plans), 22 (files outside `secrets_dir` refused when a target is saved), 23 (any TLS field turns
TLS on). Entry 4 is not used by LibreDVT.
