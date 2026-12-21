# LibreDVT 0.3.0 release candidate 1 (not tagged)

**Release candidate, approved for release on 2026-12-18** (decisions 46–48;
wet-signed 2026-12-19, REC-0005). Written by Hermes (Claude), 2026-12-18, for issue
#91 (Kanban `libre-pqc` card L4g). No tag and no images published yet. LibreDVT is a quality-system
tool (QMS-SOP-011, high risk), not a medical device. Verification record:
[`docs/dhf/libredvt/evidence/v0.3-rc/`](../dhf/libredvt/evidence/v0.3-rc/README.md).
Tool validation: [`docs/qms/tool-validation/README.md`](../qms/tool-validation/README.md)
(section *LibreDVT 0.3 release candidate*); residual risk:
[`risk-management.md`](../dhf/libredvt/risk-management.md) §6.

## What is new since LibreDVT 0.2

Scope decided by Patrick Mulcahy on 2026-12-11
([v0.3 plan](../dhf/libredvt/v0.3-plan.md), D1–D2): post-quantum readiness
is the headline; Storage Commitment, MPPS, MWL and emulators move to 0.4.

- **Worker on OpenSSL 3.5** (Debian trixie, base image pinned by digest;
  OpenSSL 3.5.10 in the release candidate). LibreDVT checks the version and
  records it; an older OpenSSL is an engine error (DVT-SRS-160). Its own TLS
  connections now offer X25519MLKEM768 first.
- **Post-quantum evidence in every TLS report:** the *Endpoint identity*
  shows the key-exchange group of a probe handshake with the default offer,
  and the key and signature algorithm of every certificate the target
  presents, with an authentication class (DVT-SRS-165…-170, -187, -188).
- **`tls_pq` step** with the levels of the LibreDCM TLS policy
  (`compatible`, `pq-preferred`, `pq-required`, `cnsa`): probe handshakes
  with fixed offers (`default`, `classical`, `pq`, `cnsa`, `tls12`), a
  finding when a target negotiates classical key exchange although a
  post-quantum hybrid was offered, and certificate expectations
  (`no-flagged`, `cnsa`). ML-DSA certificates are recognised (DVT-SRS-168,
  -186…-189).
- **Bundled plans *PQC readiness audit (DIMSE)* and *(DICOMweb)*,** read-only,
  with an anonymised sample report
  ([`libredvt-v0.3-pqc-sample-audit/`](libredvt-v0.3-pqc-sample-audit/README.md))
  (DVT-SRS-185).
- **Certificate revocation checking (CRL/OCSP):** per target, `revocation:
  check` by default; stapled OCSP and CRL files always, network lookups only
  when the target allows them (DVT-SRS-180…-182; decisions 30, 33–36).
- **Per-target TLS settings** for the former decisions 13–15:
  `legacy_ciphers`, `old_version_probes`, and failed handshakes listed by
  target and called AE title (DVT-SRS-175…-177).
- **P-384 test PKI** for LibreDVT's own tests (RSA-3072 option).
- Release builds identify on the DICOM network as `LIBREDVT_0_3`.

Reports state which algorithms were negotiated and presented. They never
say that a system is "quantum-safe" (DVT-SRS-169).

## Verification in short

- Requirements: the 19 v0.3 rows set `Active`; 18 have tagged tests, all
  passing in the real-engine run (178 distinct tests, 0 failed, 0
  skipped); DVT-SRS-161 is verified by the comparison run. Trace check: 112
  of 112 active requirements verified.
- Mutation checks of every v0.2 and v0.3 card re-run on the release
  candidate: 265 of 265 applicable mutants killed (6 of them re-aimed at
  lines that later cards had reworded).
- No change in 0.2 results: the released 0.2.0 and the release candidate
  gave the same verdicts, step results and 156 assertion outcomes in 9 plan
  runs against LibreDCM, Orthanc + DICOMweb and DCMTK.
- Independent cross-check on OpenSSL 3.5: the PQC readiness audit plans
  against DCMTK 3.6.9 (Debian trixie, OpenSSL 3.5.9), DCMTK 3.6.7
  (OpenSSL 3.0) and Orthanc 26.11.1 (OpenSSL 3.5.9). All 18 probes LibreDVT
  reported agree with packet captures decoded by Wireshark; a tampered
  report is caught. Results: DCMTK 3.6.9 fail (it selects secp256r1 and
  refuses post-quantum offers with its default TLS profile), DCMTK 3.6.7
  fail, Orthanc pass with warnings (X25519MLKEM768 by default, classical
  still accepted).
- No synthetic token, private-key line or private scalar in any artefact.

## Known limits

- A probe shows what the target negotiated with LibreDVT's offers in that
  run, not what it does with other clients or on its data connections.
- DICOM PS3.15 requires DICOM TLS servers to support TLS 1.2, which cannot
  carry ML-KEM, so a conformant server shows the TLS 1.2 finding in the
  PQC readiness audit.
- Revocation: an undetermined status is a warning under the default
  `check` (a failure under `require`); without a stapled response, CRL file
  or allowed lookup the report says "not checked: no revocation source".
- Not a vulnerability scanner or penetration test. Storage Commitment, MPPS,
  MWL and emulators are not in 0.3 (planned for 0.4).

## Watch items reviewed for this release (decision 44, 2026-12-18)

DICOM Supplement 254 (TLS updates) is still a draft; the pure ML-KEM TLS
draft (`draft-ietf-tls-mlkem`) is not yet an RFC; CISA has not published
minimum elements for a cryptographic bill of materials. No change needed;
reviewed again at the next release.

## Decisions recorded for this release

- The four proposed defaults of the v0.3 plan, confirmed on 2026-12-11, are
  decision-log entry 45.
- **Signed release:** 0.3.0 is the first signed LibreDVT release (proposed
  default 4; hybrid `ssh-mldsa44-ed25519` key plus RSA-3072). Only Patrick
  Mulcahy signs, on his workstation.
- **Approved by Patrick Mulcahy in chat on 2026-12-18** ("Approve 1,2,and
  3."; decision-log entries 46–48): the push and pull request, the tool
  validation (*LibreDVT 0.3 release candidate*) and the v0.3 residual-risk
  statement (§6), and the tag `libredvt-v0.3.0` after the merge. He signed
  approval record `DVT-REC-0.3.0-rc.1` by hand on 2026-12-19 (REC-0005).

## Pull requests

The v0.3 code is already on `master`, merged card by card: #50 (L4a design
inputs), #55 (L4b worker on trixie), #57 (L3 P-384 test PKI), #60 (L4c
post-quantum checks), #64 (reject-step fix), #66 (L4d per-target TLS
settings), #68 (L4e revocation), #74 (L4c-fix gap-analysis fixes), #76
(L4f PQC readiness audit plans), #78 (crash test without core dumps), #87
(Go 1.27). Merge order: the release-candidate pull request for issue #91
into `master`, then the tag from its merge commit with the image built with
`VERSION=0.3.0`. That pull request adds documents, evidence and user-guide
text only.

## Upgrade from LibreDVT 0.2

No action needed for plans and targets: they load and run as before, and
the 0.2 plans give the same verdicts. New target fields are optional. Two
things look different:

- Reports show new information (key-exchange group, certificate
  algorithms, revocation status). A revoked certificate now fails the step
  that used it, where 0.2 could not tell.
- The worker image is now based on Debian trixie. Re-run a saved plan with
  0.3 before relying on an old result for a new record.
