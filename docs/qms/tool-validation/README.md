# Tool validation notes

| | |
|---|---|
| Procedure | QMS-SOP-011 |
| Status | **Executed 2026-11-10 by Hermes/Claude on branch `qms/retro-dcm`; awaiting review and approval** |

One section per tool: intended use, risk (if it failed silently), version,
activities, results, conclusion, re-validation triggers. Results are real
command output from 2026-11-10 unless stated.

## Summary

| Tool | Version | Risk | Activities | Result |
|---|---|---|---|---|
| Go toolchain | 1.26.x (≥ 1.26.10; image `golang:1.26-bookworm`, release build pinned by digest) | Low | Vendor test suite; our full test suite on every run | Fit |
| Docker / Docker Compose | Engine 29.9.2 on the dev machine; Docker Desktop on Windows | Low | Release verification checks the built image (health, C-ECHO, version) | Fit |
| GitHub Actions (`qms.yml`) | `ubuntu-latest`, `actions/checkout@v4`, `actions/setup-go@v5` | Medium | Every step run locally in the same Go image with the same commands; results match | Fit; new steps not yet run on GitHub (branch not pushed) |
| gosec | v2.30.0 | Medium | Positive control | Fit |
| govulncheck | v1.9.0 | Medium | Positive control | Fit |
| Trivy | 0.76.2 (image pinned by digest) | Medium | Positive control (finds the known libssl3 CVE); ignore-file expiry check | Fit |
| cyclonedx-gomod | v1.12.0 | Medium | Completeness check against the compiled module list | Fit, with note |
| `scripts/qms/trace.py` | repo version | High | Scripted tests (`test_qms_tools.py`), mutation check | Fit |
| `scripts/qms/needs.py` | repo version | High | Scripted tests | Fit |
| `scripts/qms/mdlinks.py` | repo version | Medium | Scripted tests | Fit |
| `scripts/qms/soup.py` | repo version | Medium | Scripted tests (regeneration identical; new dependency flagged); one defect fixed | Fit |
| `scripts/qms/cbom.py` | repo version (issue #79) | High | Scripted tests (10 in `test_qms_tools.py`), mutation check (16/16), six positive controls on the real tree, CycloneDX 1.6 schema check of the output with `cyclonedx-cli` (independent) | Fit, pending review |
| `scripts/qms/part11_check.py` | repo version | Medium | Live run (10/10) and negative test | Fit |
| `scripts/qms/release-verify.sh` | repo version | High | Used for 0.2.0-beta.1; review of the script | Fit with findings |
| `scripts/qms/release-sign.sh`, `release-verify-signatures.sh` | repo version (issue #71) | High | Scripted positive and negative controls with throwaway keys (`test_release_signing.py`, 14 tests), mutation check (11/11), run in CI in a pinned OpenSSH 10.6 container; RSA-3072 fallback checked on Ubuntu 24.04 (OpenSSH 9.6) | Fit, pending review |
| OpenSSH (`ssh-keygen -Y`, `git` SSH signing) | 10.6p2 (workstation; CI: `deploy/docker/Dockerfile.sigtest`, Arch Linux Archive snapshot 2026-12-14) | High | Through the release-signing tests above: bad, foreign, expired, wrong-namespace and wrong-type signatures rejected | Fit |
| DCMTK | 3.6.7 (image `rws-e2e-dcmtk`) | Medium | Reference implementation; behaviour cross-checked by Go end-to-end tests | Fit |
| Orthanc + DICOMweb plugin | Orthanc 1.13.1, DICOMweb plugin 1.24 (`orthancteam/orthanc:26.11.1@sha256:25738bcd515926ac8d33cacf09729a410a32c0a65d6cb8e61bd86fce81a4cd30`) | Medium | Independent DICOMweb reference for the LibreDVT cross-check; stored files checked byte for byte through Orthanc's own REST API | Fit as a cross-check peer (test container only, not distributed) |
| dcm4che tools | 5.35.1 (`dcm4che/dcm4che-tools:5.35.1@sha256:b5a622b6e2050ca24c38788b5defa71347bfc9f76e3aa467266d4d8cc9bbd6ce`) | Medium | Behaviour compared with PS3.4 F.7.2 and J.3 in the LibreDVT 0.4 design spike; one fault found | Approved for the v0.4 cross-check, with limits (issue #102; decision 62), wet signature pending |
| LibreDVT | 0.1.0-dev (branch `feat/libredvt-v0.1`; engines pinned in `modules/dvt/worker/requirements.txt`) | High | Scripted positive controls with the real engines (CI job `libredvt`), failure injection, mutation check, end-to-end comparison with DCMTK | Fit for v0.1 use, pending review |
| LibreDVT 0.2 | 0.2.0-rc.1 (branch `feat/libredvt-0.2-rc`, image `libre/dvt:0.2.0-rc.1`; engines unchanged) | High | Positive and negative controls with the real engines, failure injection, mutation re-run of every v0.2 card on one commit, requirement-by-requirement test evidence, independent cross-checks against DCMTK 3.6.7, Orthanc + DICOMweb and LibreDCM | Fit for v0.2 use. **Approved by Patrick Mulcahy, 2026-12-01** (decision 24, [decision log](../../dhf/libredvt/decision-log.md)); re-validated 2026-12-01 after the base-image security fix (issue #42): unchanged; re-validated 2026-12-01 after the development-build name change (issue #44): release builds unchanged |
| LibreDVT 0.3 | 0.3.0-rc.1 (`master` `09dd808`, image `libre/dvt:0.3.0-rc.1`; worker on Debian trixie, OpenSSL 3.5.10) | High | Real-engine tests (178 passed), mutation re-run of every v0.2 and v0.3 card (265 of 265 applicable killed), wire cross-check with tshark against DCMTK 3.6.9 / OpenSSL 3.5, DCMTK 3.6.7 and Orthanc (18 of 18 probes agree), comparison with 0.2.0 (0 differences), secret check | Fit for v0.3 use. **Approved by Patrick Mulcahy, 2026-12-18 in chat, wet-signed 2026-12-19** (decision 47, REC-0005, issue #91) |
| LibreDVT 0.4 | 0.4.0 (tag `libredvt-v0.4.0`, `7a9e0be`; worker on Debian 13, OpenSSL 3.5.10). Validated as 0.4.0-rc.3 and again as the final build `746f7d8`; the program in the release image is byte-identical to the final build | High | Real-engine tests (247 passed), fault injection (517 of 517 caught), wire checks of `tls_pq`, `mwl` and `mpps`, 476 TLS runs against DCMTK, dcm4che, dcm4chee and Orthanc, comparison with 0.3.0 (0 differences), secret check; system checks repeated on the release image ([evidence](../../dhf/libredvt/evidence/v0.4-release/README.md)) | Fit for v0.4 use. **Approved by Patrick Mulcahy** 2026-12-28 (decision-log entry 90); test report wet-signed 2026-12-30 (REC-0007), release record 2026-12-31 (REC-0009). No independent review |
| DCMTK 3.6.9 (Debian trixie), tcpdump 4.99.6, Wireshark TShark 4.6.9 | as stated (`v0.3-rc/scripts/dcmtk-trixie.Dockerfile`; `nicolaka/netshoot` digest-pinned) | Medium | Independent references for the LibreDVT 0.3 cross-check: a TLS stack and a TLS decoder that share no code with LibreDVT's OpenSSL; tamper control caught | Fit for the cross-check |
| Chromium headless (PDF printing) | 155.0.8059.84 (Arch Linux package) | Low (documentation only) | PDF of the sample audit checked by eye against the HTML | Fit for printing reports |
| Libre WT system test (`scripts/e2e/wt-system-test.sh`, `.py`, `wt_make_data.py`, `wt_compare.py`) | repo version (card WT-0.2/9) | High | Positive control of the comparison, failure injection (no console; already-used console), tightened vacuous checks, independence from the product code, failures on real discrepancies during development | Fit for Libre WT 0.2 verification, pending review |
| `scripts/e2e/wt-screenshots.mjs` | repo version (card WT-0.2/9) | Low (documentation only) | Negative control of its page-width check | Fit |
| AI coding tools | Claude (Hermes, Claude Code) | Low | Output controlled by review, CI and tests (SOP-011 §3) | Fit |

## Go toolchain

- **Intended use:** compile LibreDCM; run tests (`go test`), static checks
  (`go vet`), fuzzing.
- **Risk: low.** A compiler defect would most likely show up as test
  failures; the Go project runs an extensive test suite and publishes
  security releases. Version pinned (Dockerfile digest; CI `1.26.x`,
  ≥ 1.26.10 required by GO-2026-6809).
- **Activities/results:** full suite green with `-race` (all packages,
  2026-11-10) and with `-tags official`.
- **Re-validate:** on a Go minor version change (1.27).

## Docker

- **Intended use:** build the product image; run test dependencies.
- **Risk: low.** A faulty build fails the release verification checks
  (container healthy, `/version` reports the version, real C-ECHO and DCMTK
  conformance against the built image), done for every release.
- **Re-validate:** not required beyond the per-release verification.

## GitHub Actions (`.github/workflows/qms.yml`)

- **Intended use:** run the quality gates on every PR and on `master`;
  produce CI logs as verification records; the `verify` check gates merges.
- **Risk: medium.** A misconfigured step could pass without checking.
  Mitigation: each step uses an exit-status-checked command (no
  `continue-on-error` since 2026-11-10); results are reproduced locally.
- **Activities/results (2026-11-10):** every step of `verify` was run locally
  in `golang:1.26-bookworm` with the same commands: vet ✓, race tests ✓,
  fork and client-copy tests ✓, gosec (blocking) rc 0 ✓, gosec third_party
  report-only rc 0 with reports written ✓, govulncheck ✓, SBOM ✓, trace check
  rc 0 ✓, `needs.py` rc 0 ✓, `mdlinks.py` rc 0 ✓, QMS script tests ✓. Earlier `verify`
  runs on GitHub: 12 of 12 successful on 2026-11-09 (PRs #3–#9 and the
  `master` pushes, e.g. run 42723579767).
- **Open:** confirm the first GitHub run of the new steps after the branch is
  pushed; record the run ID here.
- **Re-validate:** on any change to the workflow (the PR shows it).

## gosec v2.30.0

- **Intended use:** SAST in CI (blocking for Libre RWS code).
- **Risk: medium** (could miss a weakness; code review and fuzzing also apply).
- **Positive control:** a throwaway module containing
  `&tls.Config{InsecureSkipVerify: true}` → `G402 (CWE-295) ... Issues: 1` ✓.
  On the real code it found 15 issues incl. one real defect (ANOM-001).
- **Re-validate:** on a version change.

## govulncheck v1.9.0

- **Intended use:** SCA of reachable known vulnerabilities in CI and at release.
- **Risk: medium** (quarterly SBOM review is a second control).
- **Positive control:** a throwaway module requiring `golang.org/x/text v0.3.5`
  and calling `language.Parse` → `Vulnerability #1: GO-2021-0113 ... Your
  code is affected by 1 vulnerability from 1 module` ✓. On 2026-11-09 it
  found the reachable GO-2026-6809 in the Go standard library.
- **Re-validate:** on a version change.

## Trivy 0.76.2

- **Intended use:** scan OS packages of the LibreDCM image in CI (blocking)
  and record a full report.
- **Risk: medium** (could miss an OS vulnerability; the base image is
  minimal distroless and rebuilt deliberately).
- **Positive control (2026-11-10):** scanning the release image without an
  ignore file reported `CVE-2026-84782 libssl3 HIGH fixed` and exited 1 ✓;
  with an expired ignore entry it exited 1 again ✓; with the valid entry 0 ✓.
- **Re-validate:** on a version change.

## cyclonedx-gomod v1.12.0

- **Intended use:** generate the CycloneDX SBOM (§524B, release record).
- **Risk: medium.** A missing component would leave the SBOM incomplete.
- **Activity:** compared the modules actually compiled into LibreDCM and its
  tests (`go list -deps -test -f '{{.Module}}' ./...`, 47 modules) with
  the committed SBOM (49 components). **Result:** no compiled module is
  missing ✓. **Note:** the two locally replaced modules (gonetdicom fork,
  LibreKey client copy) carry the main repository's pseudo-version in the
  SBOM, not the upstream base version; readers must use `RWS_FORK.md` /
  `LIBREKEY_COPY.md` for their provenance. The committed SBOM must be
  regenerated whenever `go.mod` changes (CI regenerates it on every run).
- **Lesson recorded:** `go list -m all` must not be used for this check: it
  lists the whole module graph (minio-go declares golangci-lint as a tool
  dependency, 279 modules) and rewrites `go.sum`.
- **Re-validate:** on a version change.

## QMS scripts (`trace.py`, `needs.py`, `mdlinks.py`, `soup.py`)

- **Intended use:** produce the trace matrix and the SOUP list (records) and
  gate merges on traceability, user-need coverage and document links.
- **Risk: high** for `trace.py` and `needs.py` (a silent pass would hide
  unverified requirements); medium for the others.
- **Activities:** scripted tests `scripts/qms/test_qms_tools.py` (13 tests:
  untested active requirement fails; unknown and retired IDs fail; a tag not
  directly above a test is ignored; fuzz targets and manual evidence count;
  user-need shorthand, unserved and retired citations; missing files,
  missing anchors, code blocks ignored; SOUP regeneration identical and new
  dependencies flagged). Run in CI.
- **Results:** `Ran 13 tests ... OK`. Mutation check: making `trace.py` never
  exit 1 → 3 tests fail ✓.
- **Defect found and fixed:** `soup.py` wrote a stale runtime-image path
  (`deploy/Dockerfile`); now `deploy/docker/Dockerfile.dicom`. The LibreKey
  risk text in `soup.md` still said "C-STORE refused" (behaviour changed by
  issue #5); corrected.
- **Re-validate:** automatically on every change (tests in CI).

## `scripts/qms/cbom.py` (CBOM and flagged-algorithm check)

- **Intended use:** compare the code with
  [`docs/qms/cryptography-inventory.md`](../cryptography-inventory.md) and
  fail CI on a new crypto import, a new flagged-algorithm use (SDP §4.2
  rule 7) or a stale row; write one CycloneDX 1.6 CBOM per product (issue
  #79, PQC card L1).
- **Risk: high.** A silent pass would let a flagged algorithm into a
  product unnoticed.
- **Activities:** scripted tests in `scripts/qms/test_qms_tools.py`
  (`CbomTests`, 10 tests, run in CI); mutation check with 16 mutants; six
  realistic regressions on a snapshot of the real tree; independent schema
  check of all four CBOMs with the OWASP CycloneDX CLI, plus an invalid
  negative control.
- **Results:** [`cbom/evidence/`](../cbom/evidence/README.md). All tests
  pass, 16/16 mutants are killed, 6/6 regressions fail at the right file
  and line, 4/4 CBOMs are valid and the negative control is rejected.
  What the check cannot see (defaults chosen by libraries, names built at
  run time) is listed there as residual.
- **Re-validate:** automatically on every change (tests in CI); re-run the
  mutation check when `cbom.py` changes.

## `scripts/qms/part11_check.py`

- **Intended use:** re-check the GitHub settings that VAL-0001 relies on.
- **Results:** live run 10/10 PASS; against a branch without protection it
  reports FAIL and exits 1 ✓.

## Release signing scripts (`release-sign.sh`, `release-verify-signatures.sh`)

- **Intended use:** sign release tags and `SHA256SUMS` with the release
  keys (PQC plan LS-Q-06) and let anyone check them.
- **Risk: high**: a verifier that passes a forged or tampered release would
  defeat the control; a signer that used the wrong key would publish
  releases nobody can check.
- **Activities:** `scripts/qms/test_release_signing.py` (14 tests with
  throwaway keys: good signatures; tampered, missing, foreign, expired,
  wrong-namespace and wrong-key-type signatures; renamed, unsigned and
  foreign tags; old-OpenSSH fallback); mutation check (11 mutants, all
  killed); CI runs the tests in `deploy/docker/Dockerfile.sigtest` and
  fails on any skip; fallback run on Ubuntu 24.04.
- **Results and findings:** [`release-signing/evidence/`](../release-signing/evidence/README.md).
  Found while building: the first verifier accepted either key for either
  signature file (fixed); a test checked only the verdict (tightened).

## `scripts/qms/release-verify.sh`

- **Intended use:** verify the exact release build (vet, race, official
  tags, PostgreSQL, S3, govulncheck, SBOM, source and official images, DCMTK
  conformance, unlicensed official build); logs become release records.
- **Risk: high** (its logs are the release verification evidence).
- **Activities:** used for 0.2.0-beta.1 (logs in
  `docs/releases/v0.2.0-beta.1-verification/`); script reviewed 2026-11-10.
- **Findings:** test-helper images are not pinned (`chrislusf/seaweedfs:latest`,
  `curlimages/curl:latest`), so a later run may use a different version;
  the script records the Go version and built image IDs but not the helper
  image digests. **Action:** pin helper images by digest and log them
  (small change, next release).

## DCMTK 3.6.7

- **Intended use:** independent DICOM peer for system/conformance tests
  (store of compressed transfer syntaxes, C-FIND, C-MOVE, called-AE check).
- **Risk: medium.** It is the de-facto reference implementation; its results
  are cross-checked by our own Go end-to-end tests over real associations,
  and pixel data is compared byte for byte after retrieval.
- **Re-validate:** on a version change of the test image.

## Orthanc + DICOMweb plugin (test container)

(added 2026-11-22 by Hermes/Claude for card DVT-0.2/4, DRAFT for approval)

- **Intended use:** independent DICOMweb server (QIDO-RS, WADO-RS,
  STOW-RS over HTTPS, mutual TLS and loopback HTTP) for the LibreDVT v0.2
  cross-check. Not part of any product; never distributed. Orthanc is
  GPL-3.0 and the plugin AGPL-3.0; both run unmodified in their published
  image.
- **Configuration item:** `orthancteam/orthanc:26.11.1@sha256:25738bcd515926ac8d33cacf09729a410a32c0a65d6cb8e61bd86fce81a4cd30`,
  reporting Orthanc 1.13.1 and DICOMweb plugin 1.24 (recorded in
  `docs/dhf/libredvt/evidence/v0.2-dicomweb/03-cross-check.log`).
- **Risk: medium.** A defect in Orthanc could make a correct LibreDVT check
  look wrong (seen as an unexpected result and investigated) or hide a
  LibreDVT defect only if both share it. They share no code (Orthanc is C++
  built on DCMTK; LibreDVT's client is Python with its own multipart parser). The stored
  files are compared byte for byte with the fixtures through Orthanc's own
  REST API, outside DICOMweb, so the STOW result does not rest on LibreDVT
  alone.
- **Re-validate:** on a change of the image digest.

## dcm4che tools (test container)

(added 2026-12-23 by Hermes/Claude for issue #102, card W0, approved in chat on 2026-12-23, wet signature pending)

- **Intended use:** independent peers for LibreDVT: `mppsscp` (MPPS, 0.4) and, for 0.5,
  `dcmqrscp` (Storage Commitment, the only peer here that can report on the
  same association), and `mppsscu`, `modality` and `findscu` as clients of
  the emulator. Neither DCMTK nor Orthanc has an MPPS SCP. Not part of any
  product; never distributed.
- **Configuration item:** `dcm4che/dcm4che-tools:5.35.1@sha256:b5a622b6e2050ca24c38788b5defa71347bfc9f76e3aa467266d4d8cc9bbd6ce`.
  Release 5.35.2 has no image yet.
- **Risk: medium.** A fault in it could make a correct LibreDVT check look
  wrong, which is seen and investigated. It could hide a LibreDVT fault only
  if both share it; it is Java and shares no code with pynetdicom.
- **Checked:** `mppsscp` gives the status codes of PS3.4 F.7.2 for a valid
  create and set and for five wrong requests; `dcmqrscp` commits a stored
  instance and reports one it never got as failed (0x0112), on the same and
  on a new association (`docs/dhf/libredvt/evidence/v0.4-design/run.log`).
- **Known fault:** `stgcmtscu` and `modality --stgcmt` send presentation
  context ID 2, which PS3.8 does not allow. They are not used as commitment
  clients; Orthanc is. `stgcmtscu` stays as a positive control for
  DVT-SRS-262.
- **Re-validate:** on a change of the image digest.

## LibreDVT 0.1 (DICOM Validation & Test)

(added 2026-11-10 by Hermes/Claude; design file `docs/dhf/libredvt/`)

- **Intended use:** validate DICOM objects and test DICOM services of
  LibreDCM (later other archives); its plan runs are verification records
  (`docs/dhf/libredvt/intended-use.md`).
- **Risk: high.** A silent false pass could release a defective LibreDCM
  build (DVT-HAZ-001). Controls: DVT-SRS-007/-009/-042 (engine errors and
  steps not run always fail), DVT-SRS-080 (engines independent of LibreDCM's
  godicom/gonetdicom), strict plans (DVT-SRS-040).
- **Configuration:** dicom3tools 20260927 (1.00.snapshot.20260927113651),
  dicom-validator 0.9.0 with DICOM 2026d built in, pydicom 3.0.2,
  pynetdicom 3.0.4, lxml 6.1.3, pyparsing 3.3.3; base images by digest.
- **Activities and results (2026-11-10, real output):**
  1. *Object positive controls* (`internal/engine/integration_test.go`, real
     engines): missing Type 1 attribute, invalid enumerated value and an
     over-long LO value each fail with the expected dciodvfy and/or
     dicom-validator finding; conflicting Patient IDs across two files fail
     with a dcentvfy finding; a text file fails as "not a DICOM file" and is
     not passed to dciodvfy; the known-good CT file passes. All passed.
  2. *Failure injection* (`internal/engine/engine_test.go`, fake engines):
     missing binary, crash (SIGSEGV), hang past the timeout, garbage output,
     worker crash/garbage/hang, worker dropping results: every case gives an
     engine error and a failed verdict. All passed.
  3. *Service positive controls* (`internal/runner/integration_test.go`, real
     pynetdicom against `worker/testdata/fake_scp.py`): correct archive →
     every step passes; C-STORE refused (0xA700) → store fails; one instance
     per study withheld on C-MOVE → move fails ("4 expected instance(s) not
     received"); one pixel byte flipped → move fails ("pixel data differs",
     6 of 6); archive accepting any called AE → reject step fails; no
     listener → echo fails within the timeout; production-class target →
     store and move refused. All passed.
  4. *Mutation check* (code deliberately broken, tests re-run): ignoring
     engine errors in the verdict, removing the production guard, lenient
     YAML parsing, ignoring unknown dciodvfy output, disabling the login
     rate limit, ignoring missing C-MOVE instances: each made at least one
     test fail (6 of 6 mutants caught).
  5. *End-to-end:* the bundled LibreDCM plan passed against a LibreDCM
     container, and `scripts/conformance.sh` (DCMTK 3.6.7) passed on the same
     fixtures and LibreDCM; the image validated files with `--network none`.
- **Findings during validation:** the worker's pixel comparison crashed on
  its first real run (`'bytes' object has no attribute 'value'`); LibreDVT
  reported it as an engine error and failed the step, as designed, and the
  bug was fixed. An Explicit VR Little Endian instance came back as Implicit
  VR Little Endian: LibreDCM proposes [Explicit, Implicit] for native data
  and LibreDVT's pynetdicom Storage SCP, as acceptor, chose Implicit. DICOM
  leaves that choice to the acceptor and the pixel data was identical, so it
  is not a LibreDCM defect; LibreDVT now notes native re-encodings and fails
  only when compressed data is transcoded.
- **Conclusion:** fit for its intended use in v0.1, pending human review.
- **Re-validate:** any change under `modules/dvt/` or `Dockerfile.dvt`
  (CI job `libredvt` re-runs activities 1–3 automatically), any engine or
  base-image version change, or a new step type.
- **Change 2026-11-18 (issue #30, worker 0.1.1):** the worker now sends
  LibreDVT's own Implementation Class UID and Version Name
  (`1.3.6.1.4.1.67686.1.3.1.<major>.<minor>`, `LIBREDVT_<major>_<minor>`,
  passed from Go as `--impl-uid`/`--impl-version`) instead of pynetdicom's,
  and writes them in the File Meta of files its Storage SCP receives
  (DVT-SRS-082). Verdict logic, engines and versions are unchanged.
  Re-validation (real output, `docker build -f deploy/docker/Dockerfile.dvt
  --target test`): 57 tests passed, 0 failed, including activities 1–3
  unchanged and the new `TestWorkerSendsLibreDVTIdentification` (the
  A-ASSOCIATE-RQ read off the wire and a received file's (0002,0012)/(0002,0013)
  carry LibreDVT's values). Mutation check: see the PR. Fit for use, pending
  review.
- **Change 2026-11-19 (issue #34, card DVT-0.2/2, DRAFT for approval):**
  v0.2 foundation: `dimse`/`dicomweb` targets with TLS and secret file
  references, strict target and plan schema, production guard extended to
  `stow`/`qido`/`wado`, protocol-neutral evidence and verdict rule,
  redaction and the worker argv/environment guard. The new step types fail
  safe (nothing sent) until cards DVT-0.2/3 and /4 add their engines.
  Re-validation (real output, evidence in
  `docs/dhf/libredvt/evidence/v0.2-foundation/`): real-engine test stage
  exit 0 with the v0.1 positive controls unchanged; mutation check 33 of 33
  mutants killed; the bundled LibreDCM plan gives identical step results
  (5 of 5 passed, same messages) with the v0.1 image, this build with an
  ad-hoc target, and this build with a v0.2 target file. Fit for v0.1 use
  unchanged; the v0.2 functions are not yet released for use (validated
  in card DVT-0.2/6).
- **Change 2026-11-19 (issue #34, card DVT-0.2/3, DRAFT for approval):**
  association negotiation (`associate`) and TLS refusal (`tls_reject`)
  steps, DICOM TLS for every DIMSE step and for the Storage SCP during a
  move. Re-validation (real output, evidence in
  `docs/dhf/libredvt/evidence/v0.2-assoc-tls/`):
  - Positive controls with the real engines against a Go test peer and a
    synthetic PKI that share no code with the worker (real-engine test
    stage exit 0, 106 tests passed, 0 failed): wrong host, wrong
    `server_name`, CN-only names (IP and DNS), unknown CA, expired, not yet
    valid, incomplete chain, self-signed leaf, system trust store without
    the test CA, TLS 1.0- and 1.1-only servers, a TLS 1.2 server with a
    1.3 minimum, client certificate missing/unknown/mismatched; association
    reject, abort, close, garbage, silence, missing or extra context, other
    transfer syntax, roles, max PDU, Implementation Class UID and Version
    Name, release abort. Each fails the step, and after a failed handshake
    no A-ASSOCIATE-RQ reaches the peer. Correct TLS 1.2 and 1.3 peers pass.
  - Mutation check: 23 of 23 mutants killed (14 Go, 9 worker), including
    host-name check off, Common Name fallback, TLS 1.1 accepted (worker and
    Go verdict), rejected context ignored, expired certificate accepted and
    clear-text fallback for v0.1 steps. A first run found that the
    Common-Name control used an IP address, which OpenSSL never matches
    against the CN, so the CN-fallback mutant survived; a DNS-name CN
    control was added and kills it.
  - Independent cross-check: 13 of 13 LibreDVT runs as expected against
    DCMTK 3.6.7 `storescp` (plain, `--refuse`, `+tls`, `+tls -rc`, wrong
    host certificate, retired AES profile) and LibreDCM in TLS mode
    (association, echo, refusals, C-STORE and C-FIND over TLS), with
    DCMTK `echoscu` against the same servers and the DCMTK servers' own
    logs confirming each refusal (unsupported protocol, wrong version
    number, peer did not return a certificate, certificate verify failed).
    LibreDVT read DCMTK's Implementation Class UID/Version Name and max PDU
    as documented by DCMTK, and LibreDCM's as given by the UID registry.
    No private-key material in any of the 77 artefacts.
  - Deviation: the first cross-check expected LibreDVT's echo to the AES
    profile server to pass; it failed because that profile offers only
    AES128-SHA and LibreDVT's client offers forward-secret suites only.
    The DCMTK log shows "no shared cipher". The expectation was corrected;
    the behaviour is fail-closed and documented.
  - Not done here: DICOMweb (card DVT-0.2/4); C-MOVE over TLS against
    LibreDCM (its move destinations have no TLS; the Go peer covers it).
    Fit for v0.1 use
    unchanged; the v0.2 functions are not yet released for use (validated
    in card DVT-0.2/6).
- **Change 2026-11-22 (issue #34, card DVT-0.2/4, DRAFT for approval):**
  DICOMweb `qido`, `wado` and `stow` steps and `tls_reject` on DICOMweb
  targets. Client in the worker on Python's standard library; no new
  dependency. Re-validation (real output, evidence in
  `docs/dhf/libredvt/evidence/v0.2-dicomweb/`):
  - Positive controls with the real engines against a Go DICOMweb test
    server (`net/http`, `mime/multipart`; no shared code with the worker);
    real-engine test stage exit 0, 110 top-level tests passed, 0 failed.
    Controls: wrong boundary, truncated multipart, wrong content
    type, non-DICOM part, missing/extra/duplicate instances, wrong UIDs,
    wrong transfer syntax (body and part header), changed pixel data,
    failed STOW instances reported as success (200 with a Failed SOP
    Sequence), missing or extra references, wrong SOP Class, unusable
    STOW responses, 3xx redirects (never followed), oversized bodies,
    JSON documents, parts and part counts, endless paging, short bodies,
    and a token echoed into an error page. Each fails the step. Boundary
    text inside part data must not split a part (passes).
  - Mutation check: 41 of 41 mutants killed (31 Go, 10 worker),
    including failed STOW instances ignored, truncated multipart accepted,
    boundary taken from the body, boundary text inside data splitting a
    part, unredacted `Authorization` accepted, paging stopped after one
    page, changed STOW bytes and any HTTP reply counted as a refusal. The
    first run killed 39 of 41: the boundary-in-data control did not put
    real boundary text in the data, and one mutant was equivalent (the
    fixtures already end in 0x00). Both controls were corrected.
  - Deviation: the first real-engine run failed once because the test
    server counted a sequential client's connections as overlapping (a
    race between the client's reconnect and the server's close callback).
    The server now counts requests before any response byte is written;
    its own test shows sequential requests count as 1 and parallel ones as
    more. A false alarm in the test server, not a LibreDVT defect.
  - Independent cross-check against Orthanc 1.13.1 with the DICOMweb
    plugin 1.24 (`orthancteam/orthanc:26.11.1`, digest-pinned, test
    container only): 5 of 5 runs as expected (HTTPS audit with refusal
    probes, STOW of 6 files with retrieve check, QIDO at three levels with
    paging, WADO with pixel comparison, explicit syntax and metadata;
    mutual TLS; a token over loopback HTTP; negatives: no client
    authentication, wrong host name). Orthanc's REST API served each
    stored instance byte-identical to its fixture (6 of 6). No token or
    private-key line in any of the 30 artefacts.
  - Bearer-token redaction: the real worker against a server echoing the
    `Authorization` header into its error page: token caught, redacted,
    run failed; clean runs leave no token form (plain, base64,
    base64url) in the JSON, HTML or JUnit artefacts.
  - Fit for v0.1 use unchanged; the v0.2 functions are not yet released
    for use (validated in card DVT-0.2/6).
- **Change 2026-11-22 (issue #34, card DVT-0.2/5, DRAFT for approval):**
  web UI target forms for DIMSE-TLS and DICOMweb targets (secrets by file
  reference under `secrets_dir`), report sections for the v0.2 evidence
  (HTML, JUnit, JSON; endpoint identity with TLS version, certificate
  subject/issuer/validity/fingerprint and Implementation Class UID;
  per-instance results), CLI/web parity, three bundled example plans. No
  new dependency. Re-validation (real output, evidence in
  `docs/dhf/libredvt/evidence/v0.2-ui/`):
  - Report tests against two real stored runs (the LibreDCM TLS run of card
    DVT-0.2/3 and the Orthanc DICOMweb run of card DVT-0.2/4): every
    evidence field of every step is found in that step's section of the
    HTML report and as a JUnit property (more than 1000 HTML and 400 JUnit
    fields for the DICOMweb run). A run, HTML report and JUnit file written
    by the v0.1 code load and render unchanged.
  - CLI/web parity: the same plan and target through `libredvt run
    -targets` and through the web UI (target form, plan upload) give equal
    verdicts, assertions, problems, exchanges and instances: with the real
    worker against the Go DIMSE TLS peer (3 steps, 11 assertions) and the
    Go DICOMweb TLS server with a bearer token (4 steps, 14 assertions),
    and with fake engines; a deliberately different target is detected.
  - The three bundled plans run through the web UI against LibreDCM in TLS
    mode and Orthanc 1.13.1 + DICOMweb 1.24 over HTTPS: all pass; the
    synthetic token is in none of the downloaded artefacts and pages and in
    no file of the data directory.
  - Mutation check: 21 of 21 mutants killed (report, web/store, CLI/runner,
    bundled plans). The first run killed 19 of 21: one weak control (the
    Implementation Class UID check also matched the UID in an assertion
    row; the tests now check labelled fields) and one mutant that did not
    compile.
  - Real-engine test stage: exit 0, 121 top-level tests passed, 0 failed.
  - Screenshots of the new and changed pages in light and dark mode
    (`scripts/e2e/dvt-screenshots.mjs`), checked by eye; no page wider than
    1280 px.
  - Fit for v0.1 use unchanged; the v0.2 functions are not yet released
    for use (validated in card DVT-0.2/6).

## LibreDVT 0.2 release candidate (card DVT-0.2/6, 2026-11-23)

(added 2026-11-23 by Hermes/Claude for issue #34; evidence in
`docs/dhf/libredvt/evidence/v0.2-rc/`)

**Approval: Approved** by Patrick Mulcahy, owner / management
representative, on 2026-12-01 — this record and the residual-risk
statement (`docs/dhf/libredvt/risk-management.md` §5), decision 24 of
status report DVT-MSR-2026-11-adhoc-1026. Source: Google Doc
`105SeQ3hOAHBQeHPIZ_1NC2hrXDQPKRECYsxDBy0_gpo` (owner patrick@mulcahy.io,
last edited 2026-12-01 09:55 EST; copy in
`docs/dhf/libredvt/evidence/decisions-2026-12-01.txt`) and the hand-signed
report (records index REC-0002). Recorded in the
[decision log](../../dhf/libredvt/decision-log.md) (DHF-DVT-DECLOG). The
approval covers LibreDVT 0.2 with the defaults recorded there; items under
evaluation (13–17, 21–23) keep their current, safer defaults until decided.

- **Intended use (v0.2):** as for v0.1, plus association-negotiation and
  DICOM TLS tests and DICOMweb QIDO-RS, WADO-RS and STOW-RS tests of
  LibreDCM and of other vendors' lab systems, for verification records and
  Mulcahy.io client interoperability and TLS audits
  (`docs/dhf/libredvt/intended-use.md`, UN-07…UN-11).
- **Risk: high.** A silent false pass could release a defective LibreDCM
  build or tell a client that their traffic is protected when it is not
  (DVT-HAZ-001, -006, -009); a leaked secret or a store into a clinical
  archive would harm a client (DVT-HAZ-007, -008, -010). Controls and the
  residual-risk statement: `docs/dhf/libredvt/risk-management.md` §2.1, §5.
- **Configuration:** commit `015f3b3` on `feat/libredvt-0.2-rc` (module code
  of the release candidate; later commits in this card change documents
  and evidence only); image `libre/dvt:0.2.0-rc.1`
  (`sha256:46d4f9353274ec6bb9875c5674cbd1a5ee23d91ab1868ee0e75674cfb8694247`),
  test stage `libre/dvt-test:0.2-rc`. Engines and Python packages unchanged
  since v0.1 (`modules/dvt/worker/requirements.txt`; no `go.mod` change in
  the v0.2 stack). Peers: DCMTK 3.6.7 (`rws-e2e-dcmtk`), Orthanc 1.13.1 +
  DICOMweb 1.24 (digest-pinned), LibreDCM `libre/dcm:dvt-0.2-rc` built from
  the same commit.
- **Activities and results (real output):**
  1. *Requirement evidence.* All 58 v0.2 rows (DVT-SRS-090…157) are
     `Active`. `scripts/trace-evidence.py` reads the real-engine test log
     (`go test -v -tags engines ./modules/dvt/...` in the image's test
     stage, exit 0, 10 packages ok, 122 distinct tests passed, 0 failed)
     and finds, for every row, at least one tagged test and every tagged
     test passing: 58 of 58 (`04-trace-evidence.md`). Negative controls:
     one PASS line removed → that row flagged, exit 1; three tests marked
     FAIL → 9 rows flagged, exit 1 (`04a-…`). `trace.py --check`: 93 of 93
     active requirements verified; `needs.py`: every requirement traced to
     a user need.
  2. *Positive and negative controls, failure injection.* Re-run inside the
     same test run: the TLS controls (wrong host, CN-only, unknown CA,
     expired, not yet valid, incomplete chain, self-signed, TLS 1.0/1.1-only
     servers, client-certificate failures), the association controls
     (reject, abort, close, garbage, silence, wrong contexts, roles,
     implementation fields), the DICOMweb controls (wrong boundary,
     truncated multipart, wrong content types, missing/extra/duplicate
     instances, changed pixels, failed STOW instances behind HTTP 200,
     redirects, oversized bodies, endless paging, echoed token) and the
     failure injection for every new worker command (missing worker, crash,
     hang, garbage and schema-invalid output) all fail the step as
     designed; correct peers pass. The v0.1 controls pass unchanged.
  3. *Mutation check.* All v0.2 mutation checks re-run on the
     release-candidate commit in a git worktree (`mutation/`,
     `scripts/mutation-all.sh`): card 2 foundation 32 of 32 applicable
     mutants killed (M18 not applicable, see findings); card 3 association
     and TLS 23 of 23 (14 Go, 9 worker); card 4 DICOMweb 41 of 41 (31 Go,
     10 worker); card 5 UI, CLI, reports and bundled plans 21 of 21; card 6
     printable report 4 of 4. **121 of 121 applicable mutants killed**,
     none survived, none failed to compile; baselines passed first and the
     worktree was clean afterwards. The mutants include host-name check
     off, Common-Name fallback, TLS 1.1 accepted, clear-text fallback,
     rejected context ignored, failed STOW instances ignored, truncated
     multipart accepted, boundary taken from the body, unredacted
     `Authorization` accepted, zero-assertion step passed, verdict rules
     flipped, unknown plan fields accepted, production guard removed, and
     the report and parity controls.
  4. *Independent cross-checks* (`03-system-run.log`, 26 of 26 checks as
     expected; expectations written before the run in
     `scripts/summarize.py`):
     - the release-candidate image from the command line: *LibreDCM smoke*
       5/5 and *Generic DICOM TLS audit* 5/5 against LibreDCM in TLS mode;
       the v0.1 *LibreDCM conformance* plan 5/5 against LibreDCM plain (6
       of 6 stored, moved back with identical pixel data); *Generic
       DICOMweb audit* 8/8 against Orthanc + DICOMweb over HTTPS with a
       bearer token;
     - the *Generic DICOM TLS audit* against DCMTK `storescp`: pass with
       its default TLS profile; fail with the expected findings with no TLS
       (plaintext accepted), the retired AES profile (TLS 1.0 and 1.1
       accepted; LibreDVT's verified client fails closed, "no shared
       cipher") and a certificate for another host (LibreDVT refuses it;
       DCMTK's `echoscu`, which does not check host names, connects);
     - DCMTK `echoscu` and the DCMTK server logs state the same facts as
       the audit in 7 of 7 agreement checks (echo over TLS, plaintext
       accepted or refused), and the server logs record the protocol of
       each probe (TLS 1.3 accepted; "unsupported protocol" / "wrong
       version number" for the old-version and plaintext probes on a
       correct server; TLS 1.0 and 1.1 handshakes on the AES profile).
  5. *Secret check.* The synthetic token in three encodings and every
     private-key line of the synthetic PKI in none of the 56 artefacts.
  6. *Printable report (DVT-SRS-157, new in this card).* Report test plus
     PDF checked by eye (`docs/dhf/libredvt/manual-verification.md`).
- **Findings during validation:** the foundation mutant M18 (DIMSE TLS
  "fails safe, nothing sent") no longer applies: card DVT-0.2/3 replaced
  that placeholder with real TLS, and card 3's mutants (for example G8,
  clear-text fallback for v0.1 steps) cover the new code; recorded as not
  applicable, not as killed. The printed HTML report broke step names
  mid-word and clipped long values; fixed with print styles (DVT-SRS-157).
  The Orthanc statistics line in the system-run log failed because the
  Orthanc image has no `curl`; it is informational only (STOW, QIDO and
  WADO results come from LibreDVT's own read-back and pixel comparison,
  and card DVT-0.2/4 compared stored files byte for byte through Orthanc's
  REST API).
- **Conclusion:** LibreDVT 0.2.0-rc.1 is fit for its v0.2 intended use.
  Approved by Patrick Mulcahy on 2026-12-01 (see *Approval* above). Use for
  records or client work starts with the tagged release (`libredvt-v0.2.0`,
  tag name approved 2026-12-01, decision 25). Known limitation stated in
  every audit's scope: no certificate revocation check (CRL/OCSP; decision
  16, planned for the next version).
- **Re-validate:** any change under `modules/dvt/` or `Dockerfile.dvt` (CI
  job `libredvt` re-runs the real-engine tests), any engine, Python
  package or base-image change, a new step type or protocol, and a change
  of a peer image used in the cross-checks.

### Re-validation after the base-image security fix (issue #42, 2026-12-01)

(added 2026-12-01 by Hermes/Claude, DRAFT for approval; evidence in
`docs/dhf/libredvt/evidence/image-cves-2026-12/`)

- **Trigger:** base-image change. The `python:3.12-slim-bookworm` digest
  moved from `935c3c5b…` to `44cf1793…`, and six Debian packages are
  upgraded to exact fixed versions (PAM, libzstd1, zlib1g; CVE-2025-6020,
  CVE-2026-124851, CVE-2026-85091). Engines, Python packages, Go modules
  and the DICOM edition are unchanged.
- **Activities and results (real output):** real-engine tests on the new
  base, 10 packages ok, 122 tests passed, 0 failed (same counts as the
  release candidate); offline `validate` check passed; the release-candidate
  system run repeated unchanged, 26 of 26 checks as expected, 0 secret leaks
  in 56 artefacts; Trivy (CI settings) 0 findings, exit 0, after 6 findings,
  exit 1, before; the new apt-pinning check in the architecture test killed
  6 of 6 mutants.
- **Conclusion:** behaviour unchanged; still fit for the v0.2 intended use,
  pending review.

### Re-validation after the development-build name change (issue #44, 2026-12-01)

(added 2026-12-01 by Hermes/Claude; evidence in
`docs/dhf/libredvt/evidence/decisions-2026-12/`)

- **Trigger:** change under `modules/dvt/` (`internal/engine/identity.go`):
  following Patrick Mulcahy's decision 2 of 2026-12-01, a LibreDVT build
  without a release version now sends the Implementation Version Name
  `LIBREDVT_DEV` instead of `LIBREDVT_0_0` (DVT-SRS-158 replaces
  DVT-SRS-082). Release builds are unchanged (`0.2.0` → `LIBREDVT_0_2`).
  Engines, worker, Python packages, base image, Go modules and verdict
  logic are unchanged.
- **Activities and results (real output):** unit tests for released,
  development and out-of-range versions, including the worker argument
  vector for both; mutation check 10 of 10 mutants killed (4 in LibreDVT,
  6 in the shared/LibreDCM code; `01-mutation-check.log`); real-engine
  tests in the image's test stage: 10 packages ok, 122 distinct tests
  passed (195 PASS lines), 0 failed, 0 skipped, exit 0 — the same counts as
  the release candidate (`02-engine-tests.log`); image built with
  `VERSION=ci`, offline `validate` check exit 0 (`02b-image-offline.log`);
  wire check against DCMTK 3.6.7 `storescp`: the `VERSION=ci` image
  announced `1.3.6.1.4.1.67686.1.3.1.0.0` / `LIBREDVT_DEV`
  (`03-wire-check.log`, with a negative control).
- **Conclusion:** release-build behaviour, and so the approved validation
  of LibreDVT 0.2, is unchanged; development builds identify as intended.
  Fit for the v0.2 intended use.

## LibreDVT 0.3 release candidate (card L4g, 2026-12-18)

(added 2026-12-18 by Hermes/Claude for issue #91, Kanban `libre-pqc` card
L4g; evidence in `docs/dhf/libredvt/evidence/v0.3-rc/`)

**Approval: Approved in chat** by Patrick Mulcahy, owner / management
representative, on 2026-12-18 ("Approve 1,2,and 3.") — this record and the
v0.3 residual-risk statement (`docs/dhf/libredvt/risk-management.md` §6),
decision 47 of the [decision log](../../dhf/libredvt/decision-log.md). The
controlling record is his wet signature on approval record
`DVT-REC-0.3.0-rc.1`, **signed 2026-12-19 09:00 EST, outcome "Approved"**
(REC-0005 in the [records index](../records-index.md), scan SHA-256
`e9f0fa70…3de5bbc7`).

- **Intended use (v0.3):** as for v0.2, plus post-quantum readiness
  evidence: which key-exchange group a TLS target negotiates for given
  offers, which certificate and signature algorithms it presents, whether
  it still accepts classical-only key exchange, and certificate revocation
  status (CRL/OCSP); the *PQC readiness audit* plans for client audits and
  for LibreDCM's TLS policy levels (`docs/dhf/libredvt/intended-use.md`,
  `v0.3-plan.md`). No claim that a target is protected against quantum
  attacks: reports state what was negotiated and presented (DVT-SRS-169).
- **Risk: high.** As for v0.2, plus a false post-quantum claim
  (DVT-HAZ-011), a wrong revocation result (DVT-HAZ-012) and verdict drift
  from the move to OpenSSL 3.5 (DVT-HAZ-013).
- **Configuration:** module code of `master` `09dd808` (branch
  `feat/libredvt-0.3-rc` changes documents, evidence and the user guide
  `modules/dvt/README.md` only); image
  `libre/dvt:0.3.0-rc.1`
  (`sha256:42900ff9526652ed046ba16679b67a1a2546571842b115804708d098b1e26224`),
  test stage `libre/dvt-test:0.3-rc`. Worker base
  `python:3.12-slim-trixie` (digest-pinned) with OpenSSL 3.5.10; Go 1.27
  for the binary. Peers: LibreDCM `libre/dcm:dvt-0.3-rc` from the same
  snapshot; DCMTK 3.6.7 / OpenSSL 3.0.22 (`rws-e2e-dcmtk`); DCMTK 3.6.9 /
  OpenSSL 3.5.9 (Debian trixie, `evidence/v0.3-rc/scripts/dcmtk-trixie.Dockerfile`);
  Orthanc 26.11.1 (OpenSSL 3.5.9, digest-pinned). Wire decoding: tcpdump
  4.99.6 and Wireshark TShark 4.6.9 (`nicolaka/netshoot`, digest-pinned).
- **Activities and results (real output):**
  1. *Requirement evidence.* All 19 v0.3 rows set `Active`.
     `scripts/trace-evidence.py` on the real-engine test log (`go test -v
     -tags engines ./modules/dvt/...`, exit 0, 10 packages ok, 178 distinct
     tests passed, 0 failed, 0 skipped): 18 rows with every tagged test
     passing; DVT-SRS-161 by its manual record from the comparison run.
     Negative controls: one test's PASS lines removed → 3 rows flagged,
     exit 1; three tests marked FAIL → 7 rows flagged, exit 1.
     `trace.py --check`: 112 of 112 active requirements verified.
  2. *Positive and negative controls, failure injection.* Re-run in the same
     test run: the v0.1 and v0.2 controls unchanged, and the v0.3 ones —
     probe parser on recorded real `openssl` output (substring group
     names, contradicting lines, missing verification, truncated output and
     a probe that did not run are engine errors; a timeout or another alert
     is a problem, never a refusal); every `tls_pq` level against Go and
     OpenSSL peers configured classical-only, hybrid-only,
     SecP384r1MLKEM1024-only, ML-KEM-1024-only and refusing everything;
     refusals credited only after an accepted PQ probe; ML-DSA certificates
     recognised by exact OID; revocation (revoked leaf and intermediate,
     expired CRL and OCSP response, OCSP response for another certificate,
     responder without the OCSP-signing EKU, unreachable responder);
     per-target TLS settings; the PQC readiness audit plans against a
     classical-only and a hybrid target; worker output that does not match
     the request, holds session secrets or has unknown fields is refused
     (`TestPQProbeWorkerContract`).
  3. *Mutation check.* Every mutation script of v0.2 (cards 2–6) and v0.3
     (reject-step fix #61, L4c, L4c-fix, L4d, L4e, L4f; L4b's evidence is the
     v0.2 re-run) re-run unchanged on the release
     candidate: 259 killed; 6 mutants whose lines later cards had reworded
     re-aimed at the current code and killed (`mutation-retarget.py`).
     **265 of 265 applicable mutants killed**, none survived; M18 not
     applicable, as in 0.2. Not-applied mutants were counted from every log
     line, because two older wrappers report them without failing.
  4. *Independent cross-check on OpenSSL 3.5* (`03-crosscheck.log`,
     expectations E1–E5 written before the run): the bundled PQC readiness
     audit plans against DCMTK 3.6.9 on OpenSSL 3.5.9 (fail: the server
     picks secp256r1 and refuses PQ offers), DCMTK 3.6.7 on OpenSSL 3.0
     (fail) and Orthanc on OpenSSL 3.5.9 (pass with warnings: X25519MLKEM768
     by default, classical still accepted). Every probe LibreDVT reported,
     18 of 18, matches the packet capture decoded by tshark with LibreDVT's
     tables not used; a report with one group changed is caught. DCMTK's
     own `echoscu` on OpenSSL 3.5 connects to DCMTK 3.6.9 over TLS.
  5. *Comparison with 0.2.0* (`04-system-compare.log`): released 0.2.0 and
     the release candidate, same 9 plan runs, peers and PKI: 0 differences
     in verdicts, step status or 156 assertion outcomes (DVT-SRS-161,
     DVT-HAZ-013).
  6. *Secret check.* Synthetic token (three encodings), `PRIVATE KEY`, every
     private-bearing key line and each EC private scalar: 0 hits in 101 +
     24 artefacts; planted private material caught.
- **Findings during validation:** the secret check inherited from card L4f
  flagged key lines that hold only public-point bytes (false positive in
  reports that print certificates); the checker was corrected and given
  planted controls. Six mutants no longer applied as written and were
  re-aimed; two wrapper scripts report not-applied mutants without failing
  (a weakness of the old scripts, worked around by reading every log line).
  DCMTK 3.6.9 does not negotiate ML-KEM with its default `+tls` profile even
  on OpenSSL 3.5: a peer property, reported correctly. No defect in
  LibreDVT was found.
- **Conclusion:** LibreDVT 0.3.0-rc.1 is fit for its v0.3 intended use.
  Approved by Patrick Mulcahy in chat on 2026-12-18 (decision 47; wet-signed
  2026-12-19, REC-0005). Use for records or client work starts with the signed
  tag `libredvt-v0.3.0` (decision 48).
- **Re-validate:** as for 0.2, plus any OpenSSL version change in the worker
  image, a change of the probe offers or group table, and a change of a
  cross-check peer (DCMTK trixie, Orthanc, tshark).

## Chromium headless (PDF printing)

- **Intended use:** print LibreDVT's HTML reports to PDF for client
  deliverables (`--print-to-pdf --no-pdf-header-footer`). The HTML report
  stays the record; the PDF is a copy for reading.
- **Risk: low** (documentation only). A rendering fault would show as a
  visibly wrong page; the HTML is kept next to the PDF.
- **Activity (2026-11-23):** the sample audit printed by Chromium
  155.0.8059.84 compared by eye with the HTML (all five steps, the
  endpoint identity and every assertion present; no clipped text).
- **Re-validate:** not required beyond checking each deliverable by eye.

## Libre WT system test (card WT-0.2/9, 2026-11-17)

- **Intended use:** verify Libre WT end to end against real LibreDCM
  containers (source build and unlicensed official build) and DCMTK, through
  the web pages as Viewer, Operator and Admin; its log becomes a Libre WT
  release verification record. Files: `scripts/e2e/wt-system-test.sh`
  (runner), `wt-system-test.py` (checks), `wt_make_data.py` (synthetic
  data), `wt_compare.py` (sent against received), stack
  `deploy/compose/docker-compose.wt-system.yml`.
- **Risk: high** (SOP-011: a test tool whose output is a verification
  record). A check that passes wrongly would hide a defect in a risk
  control.
- **Independence:** written in Python (standard library on the host;
  pydicom and DCMTK in the `rws-e2e-dcmtk` image); it imports no Libre WT
  or LibreDCM code and checks DICOM effects with DCMTK, not with the
  product's libraries.
- **Activities and results (2026-11-17):**
  - Positive control of the comparison: `wt_compare.py --tamper` flips one
    pixel byte of one received file; it must report `DIFFERENT` and exit 1.
    Runs inside every system test as check CTL-1 (passed: 3 identical, 1
    different, exit 1).
  - Failure injection 1, no console: the test against an address where
    nothing listens fails ENV-1 and exits 1 after 90 s.
  - Failure injection 2, wrong state: the test against a console that was
    already set up (accounts exist, data changed) exits 1. The first try
    left 19 checks passing; each was reviewed. Negative checks that passed
    only because a session was missing were tightened to also require a
    logged-in page, the exact refusal code (403, 409) or the expected
    content; afterwards 13 passed, each for a real reason (the console was
    in fact set up, the stores and the logout worked).
  - Real discrepancies found during development made it fail as it
    should: a hand-made destinations request removed the existing entry
    (SYS-37 failed; the test now posts the form as the page builds it), and
    the received data sets differed because DCMTK drops Data Set Trailing
    Padding (SYS-60 failed; the generator now writes files without it).
  - The runner exits non-zero when any check fails, and scans every saved
    file for both admin tokens.
- **Limits:** one fixed scenario with synthetic data; HTTPS and the
  installer scripts are not covered; it runs locally, not in CI (D59).
- **Re-validate:** when the test changes, or when the pages it parses
  change their form field names.

## `scripts/e2e/dvt-screenshots.mjs`

- **Intended use:** screenshots of the LibreDVT pages added or changed in
  v0.2 (targets, test plans, run pages with TLS, association and DICOMweb
  evidence) in light and dark, and a check that no page is wider than its
  1280 px window. Documentation only; not a verification record.
- **Risk: low.** Same DevTools-protocol approach as
  `wt-screenshots.mjs`, no packages.
- **Use (2026-11-22, card DVT-0.2/5):** 22 screenshots, 0 failed, 0 wider
  than 1280 px; checked by eye (evidence `v0.2-ui/screenshots/`).

## `scripts/e2e/wt-screenshots.mjs`

- **Intended use:** screenshots of every Libre WT page in light and dark
  for the user guide, and a check that no page is wider than its 1280 px
  window. Documentation only; not a verification record.
- **Risk: low.**
- **Negative control (2026-11-17):** with the style sheet before the fix
  of card WT-0.2/9 it reported 6 pages wider than the window
  (configuration 1297 px, LibreDCM audit 1532 px, logs 4164 px, each in
  light and dark) and exited 1; with the fix, 0.

## AI coding tools

See QMS-SOP-011 §3: low risk as a QMS tool because all output is reviewed
and verified by the controls that apply to every change. In this session the
controls caught AI-introduced problems before commit (e.g. fuzz oracles that
were too strict, a too-broad first version of the Part 10 guard that would
have refused over-long UIDs from real modalities).

## LibreDVT 0.4 release candidate (2026-12-28)

**Approved 2026-12-28** (decision-log entry 90); test report signed 2026-12-30 (REC-0007). Written by Claude; evidence in
[`v0.4-rc3`](../../dhf/libredvt/evidence/v0.4-rc3/README.md),
[`v0.4-rc2`](../../dhf/libredvt/evidence/v0.4-rc2/README.md) and
[`v0.4-rc`](../../dhf/libredvt/evidence/v0.4-rc/README.md).

- **Intended use:** as for v0.3, plus Modality Worklist queries (`mwl`) and
  Modality Performed Procedure Step (`mpps`) against lab systems.
- **Risk: high.** As for v0.3, plus DVT-HAZ-015, -016, -017, -019 and -020.
- **Configuration:** `master` `79c4526`, image `libre/dvt:0.4.0-rc.3`, unmodified
  `Dockerfile.dvt`; packages as in 0.3.0, without `pip` and with a newer glibc.
- **Results:** 247 engine tests passed; 148 of 148 active requirements verified;
  517 of 517 injected faults caught; all system checks passed; no difference from 0.3.0 in 12 plan runs.
- **Known vulnerabilities of the base image:** accepted 2026-12-28 (decision-log
  entry 84).
- **Open:** the engine tests failed once in 76 runs, cause not known (rc.3
  evidence, F1); accepted as a documented open point (entry 89). Independent review.
- **Final build before the tag** (2026-12-30, `master` `746f7d8`, same program code as rc.3): the
  same results; F1 did not come back
  ([`v0.4-final`](../../dhf/libredvt/evidence/v0.4-final/README.md), entry 104).
- **Conclusion:** fit for v0.4 use.
