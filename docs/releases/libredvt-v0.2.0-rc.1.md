# LibreDVT 0.2.0 release candidate 1 (not tagged)

**DRAFT for approval.** Written by Hermes (Claude), 2026-11-23. This is a
release candidate for review, not a release: no tag, no images published.
Updated 2026-12-01 with Patrick Mulcahy's decisions (section *Decisions
after the release candidate*): tool validation approved, tag name
`libredvt-v0.2.0` approved.
LibreDVT is a quality-system tool (QMS-SOP-011, high risk), not a medical
device. Verification record:
[`docs/dhf/libredvt/evidence/v0.2-rc/`](../dhf/libredvt/evidence/v0.2-rc/README.md).
Merge order of the pull requests: [`libredvt-v0.2.0-pr-stack.md`](libredvt-v0.2.0-pr-stack.md).
Sample audit report: [`libredvt-v0.2.0-rc.1-sample-audit/`](libredvt-v0.2.0-rc.1-sample-audit/README.md).

## What is new since LibreDVT 0.1

Scope approved by Patrick Mulcahy on 2026-11-19 (issue #34, decisions
D1–D5):

- **Association negotiation tests** (`associate`): which presentation
  contexts and transfer syntaxes a system accepts or rejects, rejection
  reasons, roles, maximum PDU, Implementation Class UID and Version Name,
  release and abort behaviour.
- **DICOM TLS**: every DIMSE step and the built-in Storage SCP can use TLS
  1.2 or later with certificate-chain and host-name checks, an own CA file
  and optional client certificates. There is no switch to turn
  verification off. **Refusal checks** (`tls_reject`): plaintext, TLS 1.0,
  TLS 1.1 and missing client certificates must be refused.
- **DICOMweb**: QIDO-RS search (`qido`), WADO-RS retrieve with strict
  multipart parsing and byte-for-byte pixel comparison (`wado`), STOW-RS
  store with per-instance accounting (`stow`, lab targets only), bearer
  tokens from files, never in a report.
- **Targets** for DIMSE and DICOMweb in the web UI and in target files
  (`libredvt run -targets FILE`), one schema, secrets as file references.
- **Reports** (HTML, JUnit, JSON) with the endpoint identity (TLS,
  certificate, implementation) and every exchange and assertion. The HTML
  report prints cleanly to PDF.
- **Bundled plans**: *LibreDCM smoke (DIMSE + TLS)*, *Generic DICOM TLS
  audit*, *Generic DICOMweb audit*.
- **User guide** for client audits: lab targets only, written consent,
  what a report proves and does not prove (`modules/dvt/README.md`).

v0.1 behaviour and plans are unchanged.

## Verification in short

- Requirements: 58 v0.2 rows (DVT-SRS-090…157) set `Active`; every one has
  tagged tests and every tagged test passed in the real-engine test run
  (122 distinct tests, 0 failed). Trace check: 93 of 93 active
  requirements verified.
- Mutation checks of all v0.2 cards re-run on the release-candidate
  commit: 121 of 121 applicable mutants killed.
- Release-candidate image against real systems: LibreDCM in TLS mode (smoke
  5/5, DICOM TLS audit 5/5), LibreDCM plain with the v0.1 plan (5/5),
  Orthanc 1.13.1 + DICOMweb 1.24 over HTTPS with a bearer token (8/8).
- Independent cross-check of the DICOM TLS audit against DCMTK 3.6.7: 26 of
  26 checks as expected, including three set-ups where the audit must find
  problems (no TLS, old TLS versions accepted, certificate for another host).
- No synthetic token or private-key line in any of the 56 artefacts.
- Full local gate and CI: see the pull request and
  `evidence/v0.2-rc/05-local-gate.log`.

## Known limits

- **No certificate revocation check (CRL/OCSP).** A revoked certificate
  that is otherwise valid passes. Known limitation of v0.2, confirmed by
  Patrick Mulcahy on 2026-12-01 (decision 16); revocation checking is
  planned for the next version (Kanban cards `t_05481380`, `t_14d8327d`).
  State it in every audit's scope.
- Not a vulnerability scanner or penetration test; cipher-suite lists
  beyond what LibreDVT's own client offers are not tested.
- DICOMweb: the resources, media types and transfer syntaxes listed in the
  README only; no OAuth or basic auth (D2).
- No Storage Commitment, MPPS, MWL or emulators (D1, D5).
- `echo`, `associate`, `tls_reject` and C-FIND run against production-class
  targets (v0.1 behaviour; C-FIND to production approved 2026-12-01,
  decision 6).

## Decisions after the release candidate (2026-12-01)

Patrick Mulcahy answered the 27 open decisions of status report
DVT-MSR-2026-11-adhoc-1026 on 2026-12-01 (Google Doc
`105SeQ3hOAHBQeHPIZ_1NC2hrXDQPKRECYsxDBy0_gpo`, last edited 09:55 EST). All
are recorded in the [decision log](../dhf/libredvt/decision-log.md)
(DHF-DVT-DECLOG). For this release:

- **Tool validation and residual-risk statement: approved** by Patrick
  Mulcahy, 2026-12-01 (decision 24).
- **Tag name: `libredvt-v0.2.0`** (decision 25). The tag is made only after
  the merge, from the merge commit on `master`, with the image built with
  `VERSION=0.2.0`. It has not been created yet.
- **Development builds** now identify as `LIBREDVT_DEV` (and LibreDCM as
  `LIBREDCM_DEV`) instead of `…_0_0` (decision 2, issue #44). The released
  0.2.0 build sends `1.3.6.1.4.1.67686.1.3.1.0.2` / `LIBREDVT_0_2`, as the
  release candidate did.
- **Kept on the current, safer default while Patrick evaluates them**
  (decisions 13–15, 17, 21–23): legacy-only cipher servers fail; the Storage
  SCP requires the target's client certificate on TLS moves unless the
  target sets `move_client_cert: optional`; refusal probes at OpenSSL
  security level 0 without credentials; HTTP 400 counts as a DICOMweb
  plaintext refusal; HTML body excerpts 64 KiB for user plans (0 in the
  bundled DICOMweb audit); referenced files outside `secrets_dir` refused
  when a target is saved; any TLS field turns TLS on. Each has a Kanban
  evaluation card listed in the decision log.
- All other defaults taken during the build are approved (decisions 1, 3,
  5–12, 18–20, 26). There is no blanket approval: each was decided on its
  own (decision 27).

## Upgrade from LibreDVT 0.1

No action needed. Existing plans, targets, runs and reports load and run as
before. New target fields (`protocol`, `tls`, `base_url`, `auth`) are
optional for DIMSE targets; a target without `protocol` is DIMSE.
