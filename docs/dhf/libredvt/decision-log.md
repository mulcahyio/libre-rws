# LibreDVT decision log

| | |
|---|---|
| Document | DHF-DVT-DECLOG |
| Status | **Controlled record.** It records Patrick Mulcahy's decisions; it is not a draft for approval. Each entry is final as written; an item marked *interim default pending evaluation* stays on its current default until its evaluation card is decided and a new entry is added here |
| Owner | Patrick Mulcahy (decides); Hermes (Claude) records |
| Procedure | QMS-SOP-001 (document and record control), QMS-SOP-002 (design control), QMS-SOP-011 (tool validation) |
| Related | [SRS](SRS.md), [tool risk analysis](risk-management.md), [cybersecurity notes](cybersecurity.md), [tool validation](../../qms/tool-validation/README.md), [UID registry](../../qms/uid-registry.md) (QMS-REG-001), [LibreDVT 0.2.0-rc.1 release notes](../../releases/libredvt-v0.2.0-rc.1.md), issues [#34](https://github.com/mulcahyio/libre-rws/issues/34) and [#44](https://github.com/mulcahyio/libre-rws/issues/44) |

## Version history

| Version | Date | Change | By |
|---|---|---|---|
| 1.0 | 2026-12-01 | Created. Records Patrick Mulcahy's answers of 2026-12-01 to the 27 open decisions of status report DVT-MSR-2026-11-adhoc-1026 §8 (issue #44) | Hermes (Claude), on Patrick Mulcahy's instruction "Merge my answers into the official documentation" |
| 1.1 | 2026-12-11 | Entries 28–29 added: LibreDVT 0.3 scope (PQC readiness) and 0.4 deferrals; evaluation cards 13–16 re-homed into the 0.3 work (issue #48) | Hermes (Claude), on Patrick Mulcahy's decision of 2026-12-11 |
| 1.2 | 2026-12-11 | Entry 30 added: revocation default `check` (decides evaluation card `t_05481380`, item 16) | Hermes (Claude), on Patrick Mulcahy's decision of 2026-12-11 |
| 1.3 | 2026-12-11 | Dates corrected: versions 1.1–1.2 and entries 28–30 had been written as 2026-12-07; the decisions were made and recorded on 2026-12-11 (commit and issue timestamps). No decision changed | Hermes (Claude) |
| 1.4 | 2026-12-14 | Catch-up row: entries 31 (issue #59 reject engine, PR #64), 32 (L4d per-target TLS settings, PR #66) and 33–38 (L4e revocation, PR #68) were added in those PRs without a version row | Hermes (Claude) |
| 1.5 | 2026-12-14 | Entries 39–41 added: release-signing keys stay outside LibreDVT; certificate management and a lab-only test-PKI generator in 0.4 (issue #69) | Hermes (Claude), on Patrick Mulcahy's decision of 2026-12-14 |
| 1.6 | 2026-12-14 | Entries 42–44 added: post-quantum gap analysis LS-DVT-PQC-GAP-001 decisions LS-DVT-Q-01…03 (issue #73) | Hermes (Claude), on Patrick Mulcahy's wet-signed approval of 2026-12-14 |
| 1.7 | 2026-12-18 | Entry 45 added: the four proposed defaults of the v0.3 plan, confirmed on 2026-12-11 and to be recorded "when the 0.3 release is prepared" (`v0.3-plan.md`); recorded with the 0.3.0-rc.1 tool validation (issue #91) | Hermes (Claude) |
| 1.8 | 2026-12-18 | Entries 46–48 added: Patrick Mulcahy's approval in chat of the 0.3.0-rc.1 push and pull request, the v0.3 tool validation and residual-risk statement, and the tag `libredvt-v0.3.0` (issue #91); wet-signed record `DVT-REC-0.3.0-rc.1` pending | Hermes (Claude) |
| 1.9 | 2026-12-21 | Wet-signed approval record `DVT-REC-0.3.0-rc.1` recorded (REC-0005): entries 45–48 confirmed | Hermes (Claude) |
| 1.10 | 2026-12-22 | Entries 49–57 added: the nine proposed defaults of the LibreDVT 0.4 plan (`v0.4-plan.md`, issue #100) | Hermes (Claude), on Patrick Mulcahy's approval of 2026-12-22 |
| 1.11 | 2026-12-23 | Entries 58–62 record Patrick Mulcahy's approval of the v0.4 workflow design inputs and resolve the five open W0 defaults (issue #102, PR #106) | Hermes (Claude), on Patrick Mulcahy's instruction quoted above |
| 1.12 | 2026-12-24 | Entries 63–65 added: the return keys of the IHE RAD-5 profile (DVT-SRS-207, issue #107) | Hermes (Claude), on Patrick Mulcahy's decision of 2026-12-24 |
| 1.13 | 2026-12-25 | Entry 66 added: release of the fix for the undetected client-certificate rejection (issue #104) | Hermes (Claude), on Patrick Mulcahy's decision of 2026-12-25 |
| 1.14 | 2026-12-26 | Entries 67–70 added: wording for the run-time arc approved; settings for the test-ID range and letters in test IDs; wording for a user-set arc approved | Claude, on Patrick Mulcahy's decisions of 2026-12-26 |
| 1.15 | 2026-12-26 | Entry 71 added: a client certificate the server rejects fails the `tls_pq` step (issue #104) | Claude, on Patrick Mulcahy's decision of 2026-12-26 |
| 1.16 | 2026-12-27 | Entry 72 added: DVT-SRS-173 approved | Claude, on Patrick Mulcahy's approval of 2026-12-27 |
| 1.17 | 2026-12-27 | Entry 73 added: DVT-SRS-174 (new), -173 and -168 (changed) approved | Claude, on Patrick Mulcahy's approval of 2026-12-27 |
| 1.18 | 2026-12-27 | Entries 74 to 76 added: DVT-SRS-030 and -158, the check of the conformance statement (DVT-SRS-159), and the same fix in LibreDCM | Claude, on Patrick Mulcahy's approval of 2026-12-27 |
| 1.19 | 2026-12-27 | Entry 77 added: DCM-SRS-102 (changed) approved | Claude, on Patrick Mulcahy's approval of 2026-12-27 |
| 1.20 | 2026-12-27 | Entry 78 added: conformance statement 0.1 to 0.3 approved | Claude, on Patrick Mulcahy's approval of 2026-12-27 |
| 1.21 | 2026-12-27 | Entry 79 added: 0.4 is split; Storage Commitment, the emulators and certificate management move to 0.5. Entries 29, 40, 41 and 49 marked where it changes them | Claude, on Patrick Mulcahy's decision of 2026-12-27 |
| 1.22 | 2026-12-27 | Entry 80 added: wording of the split approved | Claude, on Patrick Mulcahy's approval of 2026-12-27 |
| 1.23 | 2026-12-28 | Entry 81 added: wording of the wider classical offers approved | Claude, on Patrick Mulcahy's approval of 2026-12-28 |
| 1.24 | 2026-12-28 | Catch-up row: entries 82 to 90 (validation of rc.1 to rc.3, risk acceptance, known-risks document, fast-refusal fix, F1) were added in PRs #129 to #133 without a version row | Claude |
| 1.25 | 2026-12-28 | Entry 91 added: design reviews done with AI are internal checks. Entries 92 and 93 added afterwards for two earlier decisions that had no entry | Claude, on Patrick Mulcahy's request of 2026-12-28 |
| 1.26 | 2026-12-28 | Entries 94 to 97 added afterwards for four decisions of 2026-12-27 that had no entry | Claude, on Patrick Mulcahy's request of 2026-12-28 |
| 1.27 | 2026-12-28 | Entries 98 to 100 added: remaining scan entries and shared admin password assessed and accepted | Claude, on Patrick Mulcahy's approval of 2026-12-28 |
| 1.28 | 2026-12-30 | Entry 101 added: user documents for 0.4 and known risks KR-14 and KR-15 approved | Claude, on Patrick Mulcahy's approval of 2026-12-30 |
| 1.29 | 2026-12-30 | Entries 102 to 104 added: issue #99 and 12 new vulnerabilities accepted for 0.4.0; evidence of the final build approved | Claude, on Patrick Mulcahy's approval of 2026-12-30 |
| 1.30 | 2026-12-30 | Entries 105 and 106 added: independent review deferred, status lines corrected | Claude, on Patrick Mulcahy's decisions of 2026-12-30 |
| 1.31 | 2026-12-30 | Entry 107 added: small corrections in the 0.4 documents. Entry 72 marked as superseded in part by entry 73 | Claude, on Patrick Mulcahy's request of 2026-12-30 |
| 1.32 | 2026-12-30 | Entry 108 added: three known problems accepted for 0.4.0 | Claude, on Patrick Mulcahy's decision of 2026-12-30 |
| 1.33 | 2026-12-30 | Entry 109 added: names of the two kinds of design review | Hermes (Claude), on Patrick Mulcahy's decision of 2026-12-30 |
| 1.34 | 2026-12-31 | Entries 110 and 111 added from the signed design review of 0.4.0 (REC-0008) | Hermes (Claude) |
| 1.35 | 2026-12-31 | Entries 112 to 114 added: tag, three SQLite vulnerabilities, due date for entries 17, 21, 22 and 23 | Hermes (Claude), on Patrick Mulcahy's decisions of 2026-12-31 |
| 1.36 | 2026-12-31 | Entry 115 added: External Design Review no longer due before the QMS baseline | Hermes (Claude), on Patrick Mulcahy's decision of 2026-12-31 |
| 1.37 | 2026-12-31 | Entry 116 added: release notes, wording of entry 115 and publication of 0.4.0 | Hermes (Claude), on Patrick Mulcahy's decisions of 2026-12-31 |

## Rules

1. Entries are permanent. A later decision on the same subject adds a new
   entry that names the one it replaces; the old entry is never edited
   except to add "superseded by …".
2. Each entry names its source. The decision text is copied from the
   source in substance; Patrick's own notes are quoted verbatim.
3. Status is **Final** (the decision applies) or **Interim default pending
   evaluation card `<id>`** (Patrick asked for a further evaluation; the
   default named in the entry stays in force until that card is decided).
4. There is no blanket approval: each subject is decided by its own entry
   (decision 27 below).

## Source of the 2026-12-01 decisions

- **Answers:** Google Doc "LibreDVT Monthly Status Report — 2026-10-26 to
  2026-11-25: Approvals", owner patrick@mulcahy.io, Doc ID
  `105SeQ3hOAHBQeHPIZ_1NC2hrXDQPKRECYsxDBy0_gpo`, last edited 2026-12-01
  09:55 EST. Plain-text copy (line endings normalised to LF, otherwise
  unchanged): [`evidence/decisions-2026-12-01.txt`](evidence/decisions-2026-12-01.txt).
- **Signed report:** DVT-MSR-2026-11-adhoc-1026 v1.1, §8 (each decision with
  its answer) and §10 (reviewer sign-off: Patrick Mulcahy, 2026-12-01,
  "Accepted with comments: 16 approved, 1 alternative approved, 10 marked
  CHANGE"). The controlling record is the scanned, hand-signed copy
  `DVT-MSR-2026-11-adhoc-1026-v1.1-WetSigned.pdf` (5 pages, initialled and
  dated 12/1/26; SHA-256
  `b4de2504e836ade1ba52fa8c039ad077fcd3e8e9506f642834ac2a163f86f58c`),
  stored in Google Drive (file ID `1BbfrwN92qA30kPOhTWiQKWUzXaT8mF1m`) and
  listed in [`records-index.md`](../../qms/records-index.md) as REC-0002. Working copy in
  the vault: `Projects/Libre RWS/LibreDVT Status Reports/DVT-MSR-2026-11-adhoc-1026.md`.
- **Instruction:** "Merge my answers into the official documentation."
  (Patrick Mulcahy, Telegram, 2026-12-01 10:00 EST.)

All entries below: date **2026-12-01**, decided by **Patrick Mulcahy**,
source as above. "PR" is the pull request in which the default was taken.

## Decisions of 2026-12-01 (DVT-MSR-2026-11-adhoc-1026 §8)

| # | PR | Decision (default taken by the build) | Answer | Status | Where applied |
|---|---|---|---|---|---|
| 1 | #31 | LibreDVT arc `1.3.6.1.4.1.67686.1.3.1.<major>.<minor>` / `LIBREDVT_<major>_<minor>` follows the LibreDCM pattern. Default: keep | APPROVE | Final. Allocation marked Active, approved | QMS-REG-001 §4, §8 |
| 2 | #31 | Development builds (`dev`, `ci`, local) identify as version 0.0 (`…1.1.1.0.0`, `LIBREDCM_0_0`). Alternative: a distinct name such as `LIBREDCM_DEV`. Default: 0.0 | APPROVE ALTERNATIVE | Final. Development builds send Implementation Version Name `LIBREDCM_DEV`; the Implementation Class UID stays `…1.1.1.0.0`. LibreDVT follows the same rule (`LIBREDVT_DEV`, `…1.3.1.0.0`) for consistency. Released builds still send `<NAME>_<major>_<minor>`. Implemented in issue #44 | DCM-SRS-102 (replaces DCM-SRS-098), DVT-SRS-158 (replaces DVT-SRS-082), QMS-REG-001 §4 rule 3, Conformance Statement §7.1 |
| 3 | #31 | Test-data sub-arcs `.9.1` LibreDCM, `.9.2` Libre WT, `.9.3` LibreDVT, `.9.4` LibreKey (inside the approved `.9` arc). Default: keep | APPROVE | Final. Allocations marked Active / Reserved, approved | QMS-REG-001 §6, §8 |
| 4 | #31 | Generator `<site>`: configured sites 1–999999 from the allocation log; otherwise a random 1000000…2^40−1 kept in the state file (disjoint ranges). The configuration key is defined when a product first uses the generator. Default: keep | CHANGE. "Need to further evaluate implications of this decision and alternatives." | **Interim default pending evaluation card `t_df8e830c`** (board `libre-qms`). No product uses the generator yet | QMS-REG-001 §5, DCM-SRS-099 |
| 5 | #31 | Released 0.2.0-beta.1 still carries the old UID; the fix ships with the next release. #29's branch needs the test-fixture fix from #31 for its CI to pass after 2026-11-17 | APPROVE | Final | CHANGELOG, LibreDCM release notes |
| 6 | #35 | C-FIND against `production` targets stays allowed as in v0.1; the new DICOMweb data steps run only against `lab`. Default: yes | APPROVE | Final | DVT-SRS-028, -134; plan schema; user guide |
| 7 | #35 | Bearer tokens over plain `http://` only to loopback hosts. Default: yes | APPROVE | Final | DVT-SRS-112 |
| 8 | #35 | A TLS-version refusal check the image cannot perform is an engine error (fail), never a pass or skip. Default: yes | APPROVE | Final | DVT-SRS-105 |
| 9 | #36 | Bearer tokens must be ≥ 16 characters of the RFC 6750 token set, one line (reliable redaction; no header injection). Default: yes | APPROVE | Final | plan schema (target rules), DVT-SRS-111 |
| 10 | #36 | QIDO keyword existence is checked by the worker (Go has no DICOM dictionary); Go checks syntax only. Default: yes | APPROVE | Final | plan schema (rule 4), architecture §7 |
| 11 | #36 | With `expect.association: rejected`, contexts carry no `expect`. Default: yes | APPROVE | Final | plan schema |
| 12 | #36 | Until the engines exist, a DIMSE target with a `tls` block fails every step (no clear-text fallback). Default: yes | APPROVE | Final (the engines now exist; the rule "never clear text when TLS is configured" stays) | DVT-SRS-100…102 |
| 13 | #37 | Servers offering only legacy (non-forward-secret) cipher suites fail the TLS handshake; no option to allow them. Default: keep it so | CHANGE. "Need to further evaluate implications of this decision and alternatives. Initial thoughts are to have the Default: Not Allow, but there needs to be a way to easily and quickly identify the TLS handshake failure by AE title, then allow this to be administratively changed per AE Title. Meaning that this should not be a global setting and should be applied per allowed connection." | **Interim default pending evaluation card `t_3cb6c112`**: legacy-only servers fail; no option | cybersecurity notes, user guide |
| 14 | #37 | Storage SCP requires the target's client certificate during a TLS move unless the target sets `move_client_cert: optional`. Default: required | CHANGE. "Need to further evaluate implications of this decision and alternatives. Initial thoughts are to have the Default: Required, but this probably should not be a global setting and should be applied per allowed connection based on AE Title." | **Interim default pending evaluation card `t_f4a11c8c`**: required, per-target `optional` | DVT-SRS-108, user guide |
| 15 | #37 | Refusal probes offer TLS 1.0/1.1 at OpenSSL security level 0 (needed to see old-version acceptance; they carry no credentials). Default: yes | CHANGE. "Need to further evaluate implications of this decision and alternatives. Initial thoughts are to have the Default: Yes, but this probably should not be a global setting and should be applied per allowed connection based on AE Title." | **Interim default pending evaluation card `t_b31c3bb8`**: probes as described | DVT-SRS-105, cybersecurity notes |
| 16 | #37 | Certificate revocation (CRL/OCSP) is not checked in v0.2. Default: document as a limitation | CHANGE. "Default: document as a limitation. Put in cards for adding this in next version. Need to further evaluate implications of this decision and alternatives. Initial thoughts are to have the Default: Required, but this probably should not be a global setting and should be applied per allowed connection based on AE Title." | **Final for v0.2**: no revocation check, documented as a known limitation. **Interim default pending evaluation card `t_05481380`** for the policy of the next version; implementation card `t_14d8327d` ("CRL/OCSP revocation checking (next version)") | user guide, release notes, cybersecurity notes, risk analysis §5 |
| 17 | #38 | `tls_reject` on DICOMweb counts an HTTP 400 answer as a refusal (TLS servers answer clear text on their port with 400). Default: keep; any other status fails | CHANGE. "Need to further evaluate implications of this decision and alternatives." | **Interim default pending evaluation card `t_bb9a41fb`**: 400 = refused | user guide, plan schema |
| 18 | #38 | STOW instance warnings fail the step unless the plan sets `allow_warnings: true`. Default: keep (fail-safe) | APPROVE | Final | DVT-SRS-130 |
| 19 | #38 | A STOW Retrieve URL on another origin is a warning (never requested), not a failure. Default: keep | APPROVE | Final | DVT-SRS-132 |
| 20 | #38 | A STOW 202 whose problems are all warnings passes with warnings only under `allow_warnings` (a recorded deviation from the plan's "202" control wording). Default: keep | APPROVE | Final | DVT-SRS-130, risk analysis §4 |
| 21 | #39 | HTML reports show response-body excerpts (bounded by `max_body_excerpt_bytes`). Default 64 KiB for user plans; the bundled Generic DICOMweb audit sets 0. Alternative: 0 everywhere | CHANGE. "Need to further evaluate implications of this decision and alternatives." | **Interim default pending evaluation card `t_f2b91699`**: 64 KiB for user plans, 0 in the bundled audit | plan schema, risk analysis §5, user guide |
| 22 | #39 | Referenced files outside `secrets_dir` are refused when a target is saved in the web UI (not only at run time). Alternative: allow saving and fail only at run time | CHANGE. "Need to further evaluate implications of this decision and alternatives." | **Interim default pending evaluation card `t_4e4f195b`**: refused on save and at run time | cybersecurity notes, user guide |
| 23 | #39 | Any TLS field in the DIMSE form turns TLS on even without the check box (never clear text by mistake) | CHANGE. "Need to further evaluate implications of this decision and alternatives." | **Interim default pending evaluation card `t_1f5efeae`**: any TLS field turns TLS on | user guide |
| 24 | #40 | Approve the tool validation and the residual-risk statement (needed before v0.2 is used for records or client work) | APPROVE | Final. Tool-validation record *LibreDVT 0.2 release candidate* and the residual-risk statement (risk analysis §5) **Approved by Patrick Mulcahy, 2026-12-01** | tool validation, risk analysis §5 |
| 25 | #40 | Tag name for the release after merging: proposed `libredvt-v0.2.0` | APPROVE | Final. Tag name `libredvt-v0.2.0` (the tag is made only at release, from the merge commit on `master`) | release notes, PR-stack note |
| 26 | #40 | The sample audit shows LibreDCM's Implementation Version Name (`LIBREDCM_0_0`); kept as is, because the report is not edited after LibreDVT writes it | APPROVE | Final. The sample audit stays unedited; it was recorded before decision 2, so it shows the old development name | sample-audit README |
| 27 | #40 | Earlier open decisions of cards 1–5 stay on their defaults (C-FIND to production allowed, body excerpts 64 KiB for user plans, files outside `secrets_dir` refused on save, any TLS field turns TLS on, etc.) | CHANGE. "These should be based on the individual open question pertaining to item." | Final: **no blanket approval**. Each earlier default is decided by its own entry above (6 approved; 21, 22, 23 interim pending their cards) | this log |

## Scope note for items 13–16

Patrick's notes on 13–16 ask for settings "per allowed connection based on
AE Title", not global, and for TLS handshake failures to be easy to
identify by AE title. In LibreDVT the equivalent of an allowed connection is
a **target**. Each evaluation card states that it must first be confirmed
whether Patrick means LibreDVT per-target settings, LibreDCM per-calling-AE
(allow-list) settings, or both. For LibreDCM, the TLS handshake takes place
before the A-ASSOCIATE-RQ, so a failed handshake can only be tied to an
allow-list entry through the peer's address or client certificate.

## Evaluation cards (all unassigned by intent; Patrick decides who evaluates)

| Item | Card | Board |
|---|---|---|
| 4 | `t_df8e830c` | `libre-qms` |
| 13 | `t_3cb6c112` | `libredvt-v02` |
| 14 | `t_f4a11c8c` | `libredvt-v02` |
| 15 | `t_b31c3bb8` | `libredvt-v02` |
| 16 | `t_05481380` (decision), `t_14d8327d` (`[Hermes-code]` CRL/OCSP for the next version, waits for `t_05481380`) | `libredvt-v02` |
| 17 | `t_bb9a41fb` | `libredvt-v02` |
| 21 | `t_f2b91699` | `libredvt-v02` |
| 22 | `t_4e4f195b` | `libredvt-v02` |
| 23 | `t_1f5efeae` | `libredvt-v02` |

## Decisions of 2026-12-11 (LibreDVT 0.3 scope)

Source: Patrick Mulcahy in the Hermes desktop chat, 2026-12-11. Proposal
put to him: "make PQC readiness and CRL/OCSP the headline of LibreDVT 0.3
and move the workflow items to 0.4?" His answer, verbatim: "Yes PQC should
be the headline and we push everything else to 0.4". Context: LS-PQC-PLAN-001
v1.0 (approved by wet signature 2026-12-05, decisions LS-Q-01…06) and
vulnerability intake VULN-2026-001. Plan: [`v0.3-plan.md`](v0.3-plan.md);
issue [#48](https://github.com/mulcahyio/libre-rws/issues/48).

| # | Decision | Status | Where applied |
|---|---|---|---|
| 28 | LibreDVT 0.3 headline is post-quantum readiness: worker on OpenSSL 3.5+, negotiated-group and certificate-algorithm evidence, classical-fallback finding, bundled PQC readiness audit plan, P-384 test PKI, decisions 13–16 as per-connection settings, CRL/OCSP revocation checking | Final | `v0.3-plan.md` D1 |
| 29 | Storage Commitment, MPPS, MWL and emulators move from 0.3 to 0.4 (Kanban board `libredvt-v04`) | Final; superseded in part by entry 79 (Storage Commitment and emulators: 0.5) | `v0.3-plan.md` D2 |

Effect on the evaluation cards above: items 13–16 and the CRL/OCSP card are
now evaluated and built inside the 0.3 work (board `libre-pqc`, card L4d
`t_2c2a21da` for 13–16 and L4e `t_5818aea1` for revocation). Their interim
defaults stay in force until a new entry records the outcome. Items 4, 17
and 21–23 are unchanged.

## Decision of 2026-12-11 (revocation default)

Source: Patrick Mulcahy in the Hermes desktop chat, 2026-12-11, answering
the proposal "by default a revoked certificate fails, but an unknown
status only warns (`check`); `require` would fail most lab setups that have
no revocation lists". His answer, verbatim: "I accept your "Revocation
default" recomendations."

| # | Decision | Status | Where applied |
|---|---|---|---|
| 30 | Default of a target's `tls.revocation` is `check`: a revoked leaf or intermediate certificate fails the step; a status that cannot be determined adds a warning finding. `require` (unknown status fails) and `off` are set per target. Decides evaluation card `t_05481380` (item 16); replaces the interim default "no revocation check" of item 16 from LibreDVT 0.3 on. Implementation: card L4e (`t_5818aea1`, board `libre-pqc`) | Final | DVT-SRS-180; architecture §8.4; cybersecurity notes (v0.3) |

## Decision of 2026-12-13 (issue #59: reject step engine)

Source: Patrick Mulcahy in the Hermes desktop chat, 2026-12-13, answering
the proposal to fix #59 on both sides (LibreDCM closes cleanly after the
rejection; LibreDVT's reject check moves onto the new engine). His answer,
verbatim: "Yes, proceed with the L4c push and the proposed fixes for issue
#59". The investigation then showed the cause is in pynetdicom, not
LibreDCM (issue #59 comments, `docs/dhf/libredcm/evidence/dcm-reject-artim/`).

| # | Decision | Status | Where applied |
|---|---|---|---|
| 31 | The v0.1 `reject` step (DVT-SRS-027) reads the target's answer PDU in the worker's own upper-layer code instead of through pynetdicom, which intermittently reported a received A-ASSOCIATE-RJ as an abort (#59). Verdict rule unchanged: pass only on an A-ASSOCIATE-RJ; accepted, abort, close, malformed answer or no answer fail, now with the reason, and a pass names the RJ's result, source and reason. The A-ASSOCIATE-RQ proposes the same Verification contexts as before | Final | issue #61; `libredvt_worker.py` `cmd_reject`; `runner.go`; evidence `v0.3-reject/` |

## Implementation of 2026-12-14 (decisions 13–15 per target)

Source: Patrick Mulcahy's notes on decisions 13–15 (2026-12-01: "Default:
Not Allow … administratively changed per AE Title" (13), "Default:
Required … per allowed connection based on AE Title" (14), "Default: Yes
… per allowed connection based on AE Title" (15)) and the 0.3 scope he
accepted on 2026-12-11 (`v0.3-plan.md` default 1: in LibreDVT an allowed
connection is a target). Instruction to start the card, 2026-12-14: "Merge
#64 and start on next card".

| # | Decision | Status | Where applied |
|---|---|---|---|
| 32 | Decisions 13–15 become per-target settings with Patrick's stated defaults: `tls.legacy_ciphers: refuse` (13; `allow` per target, warned on every step that used a legacy suite), `tls.move_client_cert: required` (14; already per target since v0.2, now shown in every report), `tls.old_version_probes: allowed` (15; `refused` per target makes old-version `tls_reject` steps fail as not tested). Failed TLS handshakes are listed by target and called AE title (13: "easily and quickly identify the TLS handshake failure by AE title"). Replaces the interim defaults of items 13–15 from LibreDVT 0.3 on; the `refuse` offer is the v0.2 offer, unchanged | Final | DVT-SRS-175, -176, -177; issue #65; `plan-schema.md` §2.4; evidence `v0.3-tls-settings/` |

## Decision of 2026-12-14 (revocation method, card L4e)

Source: Patrick Mulcahy in the Hermes desktop chat, 2026-12-14, answering
four questions (sent to his Twring chat after the in-app question timed
out) about how decision 30 works in practice. Decision 30 (`check` warns on
an unknown status) and plan default 2 (0.2 plans keep their verdicts)
conflicted for targets without any revocation source. His answer, verbatim:
"defaults OK".

| # | Decision | Status | Where applied |
|---|---|---|---|
| 33 | A target with no revocation source (no CRL file, network lookups off, no OCSP response stapled to the handshake) is recorded as "not checked: no revocation source", as information in every report; under `check` a warning is added only when a source exists but the status still cannot be determined; `require` fails in both cases. 0.2 plans keep their verdicts | Final | DVT-SRS-180, -182 |
| 34 | Network lookups (CRL distribution points, OCSP responder named in the certificate) are off by default; a target turns them on with `tls.revocation_lookups: allowed` | Final | DVT-SRS-180, -181 |
| 35 | The certificates checked come from one extra handshake at the end of each run (`openssl s_client`, no data sent, like the Endpoint identity probe); Go decides; the result applies to every step whose connection presented the same leaf certificate (SHA-256) | Final | DVT-SRS-182; architecture §8.4 |
| 36 | An OCSP response the server staples to its handshake counts as a revocation source by default (it adds no traffic) | Final | DVT-SRS-180 |

## Implementation of 2026-12-14 (revocation, card L4e)

Source: decisions 30 and 33–36 above; choices made while building card L4e
(issue #67) that follow from them or from DVT-SRS-180…-182, recorded so a
reviewer can check them. Entry 38 was confirmed by Patrick on 2026-12-14
in the Hermes desktop chat, verbatim: "Decision 38, yes make the default =
yes."

| # | Decision | Status | Where applied |
|---|---|---|---|
| 37 | How sources combine: a CRL or OCSP response counts only when signed by the certificate's issuer (OCSP: or by an issuer-signed responder with the OCSP-signing EKU; `x/crypto/ocsp` does not check the EKU, LibreDVT does), for that serial, and current (`thisUpdate` at most 5 minutes ahead, `nextUpdate` present and not passed). A revocation listed in any valid source wins, even in an expired CRL (a revocation is permanent). Otherwise a certificate is good if any source says so validly. Self-signed certificates the server sends along are not checked. The issuer of an intermediate is looked up in the target's CA file or the image trust store. Lookups use the plan's `limits.max_response_bytes` (DVT-SRS-154). A CRL file that cannot be read counts as a source that could not tell, never as absent. When the leaf was checked but an intermediate had no source, reports say "partly checked" | Final | DVT-SRS-180, -181, -182; `engine/revocation.go`, `runner/revocation.go` |
| 38 | Under `require`, every checked certificate needs a source: an intermediate with no CRL file covering it and no lookups fails the run's steps, even when the leaf was checked. This follows DVT-SRS-180 ("leaf and intermediate certificates") literally. Confirmed by Patrick 2026-12-14 | Final | DVT-SRS-180; `TestRealRevocation` case "good, lookups" |

## Decision of 2026-12-14 (keys and certificate management)

Source: Patrick Mulcahy in the Hermes desktop chat, 2026-12-14, answering
three questions Hermes put after he asked whether LibreDVT should create
self-signed keys and import keys. His answer, verbatim: "Decisions 1.
release-signing keys stay outside LibreDVT 2. Add "Certificate Management"
to the 0.4 plan 3. Lab-only test-PKI generator to be included in 0.4".

| # | Decision | Status | Where applied |
|---|---|---|---|
| 39 | Release-signing keys (hybrid `ssh-mldsa44-ed25519` and RSA-3072, PQC plan LS-Q-06) stay outside LibreDVT: made and held by Patrick (card L7a), never generated, stored or used by LibreDVT, so the tool never vouches for its own releases | Final | PQC cards L7a/L7b; issue #69 (out of scope) |
| 40 | LibreDVT 0.4 adds certificate management for its own TLS identities and trust material: key pair + CSR generation (key never leaves LibreDVT; P-384 default, RSA-3072 for older devices), import of CA certificates, CRLs and signed certificates, and guarded private-key import (HTTPS or loopback only, stored owner-only, never shown again, logged; file references stay). Private-key import changes DVT-SRS-141 and needs a written risk assessment | Final (scope); design in 0.4; release superseded by entry 79 (0.5) | issue #69; future `v0.4-plan.md` |
| 41 | LibreDVT 0.4 includes a lab-only test-PKI generator (test CA and leaf certificates), clearly marked TEST, low priority | Final (scope); release superseded by entry 79 (0.5) | issue #69 |

## Decisions of 2026-12-14 (post-quantum gap analysis)

Source: *Libre DVT: post-quantum DICOM gap analysis and plan of action*,
LS-DVT-PQC-GAP-001 v1.0 (Libre Systems), §8, wet-signed by Patrick Mulcahy
on 2026-12-14 (each decision ticked "Approve", none changed). Controlling
copy: vault `Projects/Libre RWS/LS-DVT-PQC-GAP-001-v1.0-WetSigned.pdf`,
SHA-256 `0ba3073ea0aa60c8150c06c6c625330fed47d9d7e670294ec10a1765d5540ce8`.
His handwritten comment, verbatim: "Will monitor publications for new
developments". The analysis compares NIST IR 8547 (final), the NSA CNSA 2.0
FAQ v2.2, DICOM PS3.15 B.12/B.13, Supplement 254 (draft), RFC 10024,
RFC 9881 and 2026 healthcare PQC publications with LibreDVT on `master`
5545383.

| # | Decision | Status | Where applied |
|---|---|---|---|
| 42 | LS-DVT-Q-01: fixes A1–A3 are one card ("L4c-fix", Kanban `libre-pqc` `t_ecaeac23`) before L4f: the `cnsa` offer and level require AES-256 and accept ML-KEM-1024 alone (gaps G1, G7); ML-DSA certificates are recognised by OID (G3); RSA and elliptic-curve algorithms carry an information-only "quantum-vulnerable" note and every probe an authentication class (G4) | Final | DVT-SRS-168, -186, -187, -188; issue #73 |
| 43 | LS-DVT-Q-02: the PQC readiness audit plan's pass/fail core is `tls_pq` at `pq-preferred` with `certificates: no-flagged`. Acceptance of a classical handshake is a named finding that says whether it came through TLS 1.2 (which DICOM PS3.15 B.12/B.13 servers must support) or a classical TLS 1.3 group; `pq-required` stays available for links where both ends are controlled. The report adds TLS 1.3 support, groups per offer, authentication class and a gateway two-target example | Final | DVT-SRS-185 (re-worded in card L4f, `t_14251275`) |
| 44 | LS-DVT-Q-03: DICOM Supplement 254, the pure ML-KEM TLS RFC (draft-ietf-tls-mlkem) and CISA's CBOM minimum elements are watch items, reviewed at each LibreDVT release; no cards now | Final | release checklist review |

## LibreDVT 0.3 proposed defaults (recorded 2026-12-18, issue #91)

Source: Patrick Mulcahy in the Hermes desktop chat, 2026-12-11. After the
four "proposed defaults for Patrick to confirm" of
[`v0.3-plan.md`](v0.3-plan.md) were put to him, he answered, verbatim:
"yes start those next". The plan records that answer as acceptance and says
the defaults are entered here when the 0.3 release is prepared; they are
entered now, with the release-candidate validation (card L4g). How each was
applied is in the last column.

| # | Decision | Status | Where applied |
|---|---|---|---|
| 45 | The v0.3 plan's proposed defaults 1–4: (1) "per allowed connection" in LibreDVT means per target; (2) the 0.2 plans keep their verdicts, and only the PQC readiness audit plans (and user plans that ask for it) turn a classical fallback into a failure; (3) if OpenSSL 3.5 could not offer TLS 1.0/1.1 even at security level 0, the probe would be an engine error (decision 8 stays); (4) LibreDVT 0.3.0 is the first signed release (hybrid `ssh-mldsa44-ed25519` key plus RSA-3072, LS-Q-06), and the tag waits for the keys | Final | (1) entry 32, SRS §15; (2) DVT-SRS-161, -170, comparison runs of every v0.3 card and of 0.3.0-rc.1 (0 differences); (3) not triggered: TLS 1.0/1.1 probes still work on OpenSSL 3.5 (design spike, `evidence/v0.3-design/`); (4) release-signing keys made 2026-12-14 (entry 39, `docs/qms/release-signing/`); tag `libredvt-v0.3.0` not made yet |

## LibreDVT 0.3.0-rc.1 approvals (2026-12-18, issue #91)

Source: Patrick Mulcahy in the Hermes desktop chat, 2026-12-18 about 18:10
EST, verbatim: "Approve 1,2,and 3." It answered three items Hermes listed
after committing the release-candidate documents (`e595bdf`): (1) push
`feat/libredvt-0.3-rc` and open the pull request, (2) approval of the tool
validation and the residual-risk statement, (3) the tag `libredvt-v0.3.0`
after the merge. As for 0.2 (entry 24), the controlling record is his wet
signature on the approval record `DVT-REC-0.3.0-rc.1` (vault
`Projects/Libre RWS/Release Records/`), which he asked to receive for
signature; signed 2026-12-19 09:00 EST, outcome "Approved", no comments, every page
initialled (REC-0005, scan SHA-256 `e9f0fa70915a9987e63944855d5c68c5389ec60df9bfb54730695c7c3de5bbc7`;
recorded 2026-12-21). The four per-item Approve/Change fields in its §1
(entries 45–48) were left unmarked; the overall outcome "Approved" with no
changes covers all four. A first scan of 2026-12-21 with the outcome blank
is kept in the vault as `…-first-scan-incomplete.pdf` and is not the record.

| # | Decision | Status | Where applied |
|---|---|---|---|
| 46 | Push `feat/libredvt-0.3-rc` and open the pull request for issue #91 | Final | pull request for #91 |
| 47 | Approve the tool-validation record *LibreDVT 0.3 release candidate* and the v0.3 residual-risk statement (risk analysis §6) | Final (wet-signed 2026-12-19, REC-0005) | `docs/qms/tool-validation/README.md`, `risk-management.md` §6, release notes |
| 48 | Tag name `libredvt-v0.3.0`, made after the merge from the merge commit on `master`, signed by Patrick Mulcahy with the release-signing keys (proposed default 4, entry 45); image built from the tag with `VERSION=0.3.0` | Final (wet-signed 2026-12-19, REC-0005) | release notes; tag not made yet |




## LibreDVT 0.4 proposed defaults (2026-12-22, issue #100)

Source: Patrick Mulcahy in the Hermes desktop chat, 2026-12-22 about 17:55
EST, verbatim: "I approve the proposed 9 defaults". It answered the nine
"proposed defaults for Patrick to confirm" of [`v0.4-plan.md`](v0.4-plan.md)
(written 2026-12-21, commit `9a9a209`), which build on entries 29, 40 and 41.
The scope itself was not changed.

| # | Decision | Status | Where applied |
|---|---|---|---|
| 49 | Order: Modality Worklist, MPPS, Storage Commitment, emulators, then certificate management, the test-PKI generator last; one 0.4.0 release. If certificate management would delay the release by more than about two weeks after the workflow cards are done, it moves to 0.5 with a new entry | Final; superseded in part by entry 79 (no single 0.4.0 release; the order of the rest stays) | `v0.4-plan.md` work breakdown |
| 50 | Write guard: `mpps`, `commit` and every emulator plan that stores run only against `lab` targets (as DVT-SRS-028, -134); `mwl` is read only and may run against `production` targets, one query at a time with a result-count limit (as DVT-SRS-154, -155) | Final | design inputs (card W0) |
| 51 | Synthetic data only: everything LibreDVT creates or serves (MPPS instances, emulator images, worklist items) uses test patient values and UIDs under the LibreDVT test arc `1.3.6.1.4.1.67686.9.3` (QMS-REG-001); the PACS/RIS emulator refuses a worklist file without the test marker | Final | design inputs (card W0) |
| 52 | Storage Commitment: report on the same association and on a new association are both supported; default wait 60 s, settable per step up to 30 min; no report within the wait fails the step. The new-association mode reuses the Storage SCP listener and its TLS rules (DVT-SRS-108) | Final | design inputs (card W0) |
| 53 | The emulator listener starts only while a plan runs, binds the port the plan names, accepts only the calling AE titles the plan lists, uses TLS when the plan's target does, and stops at the end of the run; it never listens while LibreDVT is idle | Final | design inputs (card W0), `cybersecurity.md` |
| 54 | All new DIMSE work runs in the Python worker on pynetdicom/pydicom (existing tool configuration items); no new worker library; the Go side orchestrates and asserts | Final | design inputs (card W0), `architecture.md` |
| 55 | Cross-check peers, test only and never in the image: DCMTK `wlmscpfs` and the Orthanc worklist plugin (MWL), Orthanc's Storage Commitment SCP, dcm4che `mppsscp` (MPPS; new test configuration item evaluated under SOP-DEV-QMS-0006, fallback dcm4chee-arc-light). A pynetdicom peer alone is not a cross-check | Final | design inputs (card W0), tool validation |
| 56 | New permanent ID ranges: DVT-SRS-190…199 shared workflow rules, -200…219 MWL, -220…239 MPPS, -240…259 Storage Commitment, -260…279 emulators, -280…299 certificate management and test PKI; hazards from DVT-HAZ-014; user needs from UN-13 | Final | SRS, risk analysis, intended use |
| 57 | Hazards to analyse in the design inputs: false pass on Storage Commitment; MPPS or emulator data written to a production RIS/PACS; emulator listener reachable by unknown peers or outside a run; mis-attributed worklist match; private-key exposure through the import path | Final | `risk-management.md` (cards W0, C0) |

## LibreDVT 0.4 workflow design inputs approved (2026-12-23, issue #102)

Source: Patrick Mulcahy in the Hermes desktop chat on 2026-12-23 17:22 EST, verbatim: "I approve: Merge PR #101.\nApprove the design inputs, with any changes.\nPush them and open their PR." This approves the W0 design inputs on the stacked branch, not the implementation code.

| # | Decision | Status | Where applied |
|---|---|---|---|
| 58 | LibreDVT run-time synthetic UIDs use `1.3.6.1.4.1.67686.9.3.1000`, a dedicated sub-arc under the LibreDVT test arc; only LibreDVT test data may use it | Final | `docs/qms/uid-registry.md`, DVT-SRS-193, evidence fixtures |
| 59 | Production MWL checks use no patient keys and retain no returned patient values; reports retain only presence, emptiness and match results | Final | DVT-SRS-191, -192, cybersecurity and evidence model |
| 60 | A missing requested Type 2 MWL return key fails the step | Final | DVT-SRS-202 and MWL acceptance criteria |
| 61 | One target per plan remains the v0.4 rule; a modality-emulation target provides the required services at one address and AE title | Final | DVT-SRS-195 and plan schema §6 |
| 62 | dcm4che tools are approved as a test-only cross-check item, subject to SOP-DEV-QMS-0006 evaluation; they are never shipped in LibreDVT | Final | supplier control, tool validation, architecture §9.3 |

## IHE RAD-5 profile of the `mwl` step (2026-12-24, issue #107)

Source: Patrick Mulcahy in the Hermes desktop chat on 2026-12-24, verbatim: "Yes to the three recomendations". The recommendations are the three proposed answers in `evidence/v0.4-mwl/rad-5-return-keys.md`.

| # | Decision | Status | Where applied |
|---|---|---|---|
| 63 | `profile: ihe-rad-5` adds to every `mwl` step: Accession Number has a value; Code Meaning is present (it may be empty) in every returned item of the Requested Procedure Code, Scheduled Protocol Code and Reason for Requested Procedure Code Sequences; the Referenced Study Sequence holds one reference, to the Study Instance UID. Source: IHE RAD TF-2 Rev. 23.0, Table 4.5-3. The REM-NM and Enterprise Identity Option keys are not included | Final | DVT-SRS-207, `evidence/v0.4-mwl-rad5/rad-5-return-keys.md` |
| 64 | A description or a code sequence is enough, as in DVT-SRS-202; the profile does not demand both | Final | DVT-SRS-202, -207 |
| 65 | An empty Referenced Study Sequence is allowed; the reference rule applies only when it has an item | Final | DVT-SRS-207 |

## Release of the `tls_pq` client-certificate fix (2026-12-25, issue #104)

Source: Patrick Mulcahy in the Hermes desktop chat on 2026-12-25 at about 09:23 EST, verbatim: "#104 should go in 0.4".

| # | Decision | Status | Where applied |
|---|---|---|---|
| 66 | The fix for issue #104 (`tls_pq` can pass although the server rejects the client certificate, with changing verdicts) is released with 0.4.0; there is no 0.3.1 for it. How the rejection is judged (failure or warning) is still to be decided | Final | issue #104, 0.4.0 |

## Test IDs (2026-12-26, issue #112)

Source: Patrick Mulcahy in a voice call on 2026-12-26 at about 09:47 EST, verbatim: "I do approve the test ID change, but make sure that there's a configuration that allows the user to set the pool range. Also allow the inclusion of alphanumeric values so that it's easy to differentiate from their production numbers." Then: "That'll work. Implement that, please."

| # | Decision | Status | Where applied |
|---|---|---|---|
| 67 | LibreDVT's run-time UID arc (entry 58) is the one exception to the rule that shipped code holds no test-data UID. He heard a summary of the wording, not the exact text | Final | DCM-SRS-100, QMS-REG-001 §6 |
| 68 | The user of an installation can set the range that LibreDVT's test IDs come from. Read as: a first and last number for test IDs, and an arc for UIDs. The wider wording that the arc needs is entry 70 | Final | DVT-SRS-226 to -228, `plan-schema.md` §7 |
| 69 | Test IDs may hold letters, so that they are easy to tell from production numbers. DICOM allows no letters in a UID, so this applies to Patient ID, Accession Number and Study ID. LibreDVT requires at least one letter | Final | DVT-SRS-226 |
| 70 | The wording that lets the user of an installation set another UID arc for synthetic data is approved as written: DCM-SRS-100 and QMS-REG-001 §1 and §6. Source: Patrick Mulcahy, 2026-12-26 16:16 EST, verbatim: "I approve the wording", after the exact text was shown to him | Final | DCM-SRS-100, QMS-REG-001 §1, §6 |

## A rejected client certificate fails `tls_pq` (2026-12-26, issue #104)

Source: Patrick Mulcahy on 2026-12-26 (passed on at 22:03 UTC), answering "Should a rejected client certificate fail the test, or only give a warning?", verbatim: "Make it fail".

| # | Decision | Status | Where applied |
|---|---|---|---|
| 71 | A `tls_pq` step fails when the target rejects the client certificate; this settles the open point of entry 66. Applied in the same way when the target requires a certificate and none is configured, and when it closes the connection without a TLS alert before any sign of acceptance | Final | DVT-SRS-171 |

## Java servers refuse post-quantum offers with alert 10 (2026-12-27, PR #117)

Source: Patrick Mulcahy on 2026-12-27 (passed on at 01:20 UTC), answering "Do you approve DVT-SRS-173 and merging #117?", verbatim: "Yes, I approve".

| # | Decision | Status | Where applied |
|---|---|---|---|
| 72 | DVT-SRS-173 is approved: TLS alert 10 counts as a refusal of the `pq` and `cnsa` offers only. A Java server that accepts only post-quantum groups may therefore fail `pq-required` and `cnsa` wrongly; this limit was stated with the question | Final; superseded in part by entry 73 (alerts 10 and 71; the limit for Java servers) | DVT-SRS-173, `evidence/v0.4-tls-client-auth-thirdparty/` |

## A refused classical offer is confirmed before it counts (2026-12-27, PR #119)

Source: Patrick Mulcahy on 2026-12-27 (passed on at 15:42 UTC), answering "Do you approve the changes to DVT-SRS-168, 173 and 174, and merging #119?", verbatim: "I approve the 0.4 fixes. Ensure that the DICOM conformance statement and the user manual is updated accordingly. Ensure a card is created for what’s left so we can address in a future round."

| # | Decision | Status | Where applied |
|---|---|---|---|
| 73 | DVT-SRS-174 is approved, with the changes to DVT-SRS-173 and -168: a refused `classical` offer counts at `pq-required` and `cnsa` only when a second, broader offer is refused too and a post-quantum probe completes after it; TLS alerts 10 and 71 count as refusals. The limits in `evidence/v0.4-pq-refusal-confirm/README.md` were stated with the question and are left to a later round | Final | DVT-SRS-168, -173, -174, `evidence/v0.4-pq-refusal-confirm/` |

## Called AE title, development builds, check of the conformance statement (2026-12-27, PR #123)

Source: Patrick Mulcahy on 2026-12-27 (17:43 UTC), verbatim: "Items 1 to 3 = Approve", in another Claude chat that listed these three items. He then released a written version of the approval to this session (17:44 UTC, worded by Claude, sent with his confirmation). It names each requirement and the exact text of DVT-SRS-158.

| # | Decision | Status | Where applied |
|---|---|---|---|
| 74 | DVT-SRS-030 (new) and the changed DVT-SRS-158 are approved as written: the Storage SCP rejects a wrong Called AE Title and the step fails when the target used it; only the version of a release tag, tagged pre-releases included, counts as a release build | Final | DVT-SRS-030, DVT-SRS-158, `evidence/v0.4-scp-aet-dev-identity/` |
| 75 | The wording of DVT-SRS-159 is approved: LibreDVT's DICOM Conformance Statement is checked against the code on every change. Built in a PR of its own; its merge is a separate decision | Final | DVT-SRS-159 |
| 76 | LibreDCM gets the same definition of a release build, in a PR of its own; its merge is a separate decision | Final | LibreDCM, `platform/dicomuid` |

## Development builds of LibreDCM (2026-12-27, PR #124)

Source: Patrick Mulcahy on 2026-12-27 (18:06 UTC), verbatim: "Approve and merge #124", in another Claude chat, copied to this session by the server.

| # | Decision | Status | Where applied |
|---|---|---|---|
| 77 | The wording of PR #124 is approved: the changed DCM-SRS-102 (only the version of a release tag, tagged pre-releases included, counts as a release build), the examples in QMS-REG-001 §4 rule 3, and `0.4.0-dev` in LibreDCM's conformance statement | Final | DCM-SRS-102, `docs/qms/uid-registry.md`, `platform/dicomuid` |

## LibreDVT's DICOM Conformance Statement (2026-12-27, PRs #122, #123 and #125)

Source: Patrick Mulcahy on 2026-12-27, in another Claude chat. Version 0.1: a written approval of the wording and of merging #122 (17:31 UTC, worded by Claude, sent with his confirmation). Versions 0.2 and 0.3: verbatim "Approve and merge #125" (18:07 UTC), copied to this session by the server; that session reports that it had asked him about both versions and the merge.

| # | Decision | Status | Where applied |
|---|---|---|---|
| 78 | The wording of versions 0.1, 0.2 and 0.3 of LibreDVT's DICOM Conformance Statement (DHF-DVT-DCS) is approved. Preferring uncompressed transfer syntaxes stays a documented limitation | Final | `dicom-conformance-statement.md` |

## LibreDVT 0.4 is split (2026-12-27)

Source: Patrick Mulcahy on 2026-12-27 (23:25 UTC), verbatim: "In order to mitigate the possible inaccurate pass on post-quantum and client certificate checks lets split it and push storage commitment, modality and PACS/RIS emulators, and certificate management to 0.5. Ensure that the 0.4 conformance statement is up to date.", in another Claude chat, copied to this session by the server. It answered a proposal to release what is merged as 0.4.0, because LibreDVT 0.3.0 can wrongly pass a server on these two checks.

| # | Decision | Status | Where applied |
|---|---|---|---|
| 79 | LibreDVT 0.4.0 is what is on `master`: the `mwl` and `mpps` steps, the test IDs, the corrected post-quantum and client-certificate checks, and the conformance statement. Storage Commitment, the modality and PACS/RIS emulators, and certificate management (entries 40 and 41, the test-PKI generator included) move to 0.5, in the order of entry 49. Replaces "one 0.4.0 release" in entry 49. It approves no wording, tag or release | Final | `v0.4-plan.md`, SRS §18–§22, `dicom-conformance-statement.md` |

Source of entry 80: Patrick Mulcahy on 2026-12-27 (23:32 UTC), in the Claude session that wrote PR #126, verbatim: "Yes, I approve the wording and the merge".

| # | Decision | Status | Where applied |
|---|---|---|---|
| 80 | The wording of PR #126 is approved: DVT-SRS-190 and -193 to -198 (now for `mwl` and `mpps`, `Active`), DVT-SRS-199 (new, Draft, for 0.5) and version 0.4 of the conformance statement | Final | SRS §18, `dicom-conformance-statement.md` |

## Wider classical offers of `tls_pq` (2026-12-28)

Source: Patrick Mulcahy on 2026-12-28, in the Claude session that wrote PR #127, verbatim: "I approve". It answered: "Do you approve this wording, including the conformance statement and crypto inventory entries, and merging PR #127 into `master` once its checks pass?"

| # | Decision | Status | Where applied |
|---|---|---|---|
| 81 | The wording of PR #127 is approved: DVT-SRS-174 and -189 with their offer definitions, version 0.5 of the conformance statement, and asset A24 with the flagged use of secp256k1 in the cryptography inventory (probe offers only). It approves no tag or release | Final | SRS §14, `dicom-conformance-statement.md`, `cybersecurity.md`, `docs/qms/cryptography-inventory.md` |

## Validation of LibreDVT 0.4.0-rc.1 (2026-12-28)

Source: Patrick Mulcahy on 2026-12-28 (13:56 UTC), verbatim: "Merge #128 and do fixes", in another Claude chat, copied to this session by the server. That session reports that its question was whether he approves and merges PR #128, and that it said the merge approves the wording of the residual-risk statement.

| # | Decision | Status | Where applied |
|---|---|---|---|
| 82 | PR #128 (validation evidence of 0.4.0-rc.1, tool-validation entry, residual-risk statement, release notes) is merged, and the findings F1 and F2 are to be fixed in a separate pull request. It accepts no remaining risk of the known vulnerabilities and approves no tag or release; the signatures are outstanding | Final | `evidence/v0.4-rc/`, `risk-management.md` §7 |

## Fixes after LibreDVT 0.4.0-rc.1 (2026-12-28)

Source: Patrick Mulcahy on 2026-12-28 (14:17 UTC), verbatim: "Merge #129, build rc.2", in another Claude chat, copied to this session by the server.

| # | Decision | Status | Where applied |
|---|---|---|---|
| 83 | PR #129 is merged: the test for F1, `pip` removed from the image, glibc updated, and the wording of the vulnerability assessment. rc.2 is built from `master` and validated. It accepts no remaining risk of the known vulnerabilities and approves no tag, release or signature | Final | `cybersecurity.md`, `Dockerfile.dvt`, `evidence/v0.4-rc2/` |

## Risk acceptance and known-risks document (2026-12-28)

Source: Patrick Mulcahy on 2026-12-28 (15:50 UTC), verbatim, in another Claude chat, copied to this session by the server: "Merge #130 and accept the risk. Prior to release, I want to create a document that discloses the known risks with an , risk level, brief description and potential future mitigation action. I want this included in the repo’s readme folder. I want this file to be included in the container image and when a user logs into the LibreDVT interface I want a popup warning “Know Risks” with a link to open the file. The user has the option to “Accept” , “Read Risk Document”, or “Close” I want this to be part of every release moving forward."

| # | Decision | Status | Where applied |
|---|---|---|---|
| 84 | PR #130 is merged and the remaining risk of 0.4 is accepted, the 16 known vulnerabilities rated HIGH included. No tag, release or signature | Final | `risk-management.md` §7, `evidence/v0.4-rc2/` |
| 85 | Every release has a known-risks document, in the repository and in the image, and a warning after login with Accept, Read Risk Document and Close | Final | DVT-SRS-280 to -283, `modules/dvt/KNOWN-RISKS.md`, release checklist |

Confirmed by Patrick Mulcahy on 2026-12-28 (15:52 UTC, same chat, "Yes, all three"): Accept is remembered until the next LibreDVT version, Close hides the warning until the next login, Read Risk Document opens the file and keeps the warning open; the title is "Known Risks"; each risk gets an ID.

Approved with entry 86: the file lies next to LibreDVT's `README.md`; Accept counts for one browser, for at most one year, and also ends when the document changes; the risk levels and texts in the document.

## Known-risks document approved; fast refusals (2026-12-28)

Source: Patrick Mulcahy on 2026-12-28 in this session, verbatim: "Decisions: 1. I approve PR #131 and merging it into master. 2. I approve the "association aborted" fault fix."

| # | Decision | Status | Where applied |
|---|---|---|---|
| 86 | PR #131 is approved and merged, with the wording of DVT-SRS-280 to -283, the document and its risk levels | Final | `SRS.md` §23, `modules/dvt/KNOWN-RISKS.md` |
| 87 | The fault that shows a server's fast rejection as "association aborted" is fixed before rc.3 (merge: entry 88) | Final | `evidence/v0.4-fast-refusal/` |

## Fast-refusal fix merged, rc.3 (2026-12-28)

Source: Patrick Mulcahy on 2026-12-28 in this session, verbatim: "I approve merging PR #132 into master. Upon completion, build and test LibreDVT 0.4.0 rc.3".

| # | Decision | Status | Where applied |
|---|---|---|---|
| 88 | PR #132 is merged, and rc.3 is built from `master` and validated. No tag, release or signature | Final | `evidence/v0.4-fast-refusal/`, `evidence/v0.4-rc3/` |

## rc.3 evidence approved, F1 accepted (2026-12-28)

Source: Patrick Mulcahy on 2026-12-28 in this session, verbatim: "I accept the unexplained engine-test failure as a documented open point for 0.4.0. I also approve PR #133 and merging it into master".

| # | Decision | Status | Where applied |
|---|---|---|---|
| 89 | Finding F1 of rc.3 (the engine tests failed once in 76 runs, cause not known) is accepted as a documented open point for 0.4.0. Validation runs keep the full test log from now on | Final | `evidence/v0.4-rc3/`, release record |
| 90 | PR #133 is approved and merged: the rc.3 evidence, the tool-validation entry and the row for DVT-HAZ-020 in the residual-risk statement. No tag, release or signature | Final | `risk-management.md` §7, `docs/qms/tool-validation/README.md` |

## Design reviews done with AI (2026-12-28)

Source: Patrick Mulcahy on 2026-12-28, in another Claude session. That session recorded the decision at 23:40 UTC in the project notes, and in the design-review skill (draft PR #137). His original words were not available here, so the entry gives the content and is not a quotation. He then asked for this entry (23:47 UTC, worded by Claude, sent with his confirmation).

| # | Decision | Status | Where applied |
|---|---|---|---|
| 91 | Design reviews done with AI are internal checks and stay out of the public repository. The human review under the QMS goes into the repository when it takes place | Final | design-review skill (draft PR #137) |

## Two earlier decisions, recorded afterwards (2026-12-28)

These decisions had no entry of their own. They were carried out at the time.

Source of entry 92: Patrick Mulcahy on 2026-12-27 (23:33 UTC), in the Claude session that wrote PR #127, verbatim: "yes". It answered: "Should I prepare that fix for the remaining post-quantum wrong pass as a draft PR, so it can go into LibreDVT 0.4.0?"

Source of entry 93: Patrick Mulcahy on 2026-12-28 (04:51 UTC), verbatim: "Build and test rc.1", in another Claude chat, copied to this session by the server together with the question: "Should it build 0.4.0-rc.1 and run the full validation, without tagging or releasing anything?"

| # | Decision | Status | Where applied |
|---|---|---|---|
| 92 | The fix for the remaining `tls_pq` false pass is prepared for 0.4.0. Its wording and merge: entry 81 | Final | PR #127 |
| 93 | rc.1 is built and validated. No tag or release | Final | `evidence/v0.4-rc/` |

## Four decisions of 2026-12-27, recorded afterwards (2026-12-28)

These decisions had no entry of their own. They were carried out at the time. Approvals that only merge a pull request are not repeated here: the pull request, which names his approval, and its merge are the record (SOP-DEV-QMS-0001 §5.3).

Source of entry 94: Patrick Mulcahy on 2026-12-27 (00:10 UTC), in another Claude chat, copied to this session by the server, verbatim: "Develop a test plan for the identified gap that remains: tls_pq hasn't been tested against a third-party DICOM server that requires client certificates. One the test plan is complete, run the test accordingly and notify me when complete. If the test fails, document and implement the fix accordingly. Do not stop until Everything runs without issues, errors, or failures with a max cycle of 10 attempts to prevent a failure loop."

Source of entry 95: Patrick Mulcahy on 2026-12-27 (04:30 UTC), in another Claude chat, copied to this session by the server together with the question, verbatim: "Yes, start 1 to 3." The rest of his message is about a computer for the tests. The question was: "Should I have steps 1 to 3 started, with the same limit of 10 attempts?"

Source of entries 96 and 97: Patrick Mulcahy on 2026-12-27 (17:08 UTC), in another Claude chat, copied to this session by the server, verbatim: "Yes to all three". The three questions were not copied with it. He then released a written version to this session (17:10 UTC, worded by Claude, sent with his confirmation), which these two entries follow. The third question was about a task card and needs no entry.

| # | Decision | Status | Where applied |
|---|---|---|---|
| 94 | `tls_pq` is tested against third-party DICOM servers that require a client certificate: first a test plan, then the test; faults are documented and fixed; at most 10 attempts. Approval of the resulting requirement: entry 72 | Final | `evidence/v0.4-tls-client-auth-thirdparty/`, PR #117 |
| 95 | The wrong failure of Java servers that accept only post-quantum connections is handled in three steps: reproduce it on real DICOM servers, build a second check of a refused offer as a draft, and repeat all tests; at most 10 attempts. Approval of the result: entry 73 | Final | `evidence/v0.4-pq-refusal-confirm/`, PR #119 |
| 96 | The wording of PR #121 is approved: the `tls_pq` section and the known 0.3.0 defects in the LibreDVT manual, and the corrected `cnsa` entry in LibreDCM's conformance statement (§11.2.5) | Final | `modules/dvt/README.md`, LibreDCM's `dicom-conformance-statement.md` |
| 97 | LibreDVT gets its own DICOM Conformance Statement, in a pull request of its own. This approved no wording; for that see entry 78 | Final | `dicom-conformance-statement.md`, PR #122 |

## Remaining scan entries and shared password (2026-12-28)

Source: Patrick Mulcahy on 2026-12-28 in this session, verbatim: "I approve both assessments and I approve the PR #139 merge into master once its checks pass". It answered: "Do you approve both assessments, including the password operating rule, and should I merge PR #139 into `master` once its checks pass?"

| # | Decision | Status | Where applied |
|---|---|---|---|
| 98 | The 180 scan entries of rc.3 not rated HIGH are accepted for 0.4.0, four C++ flaws that are not ruled out for the DICOM validators included. New scan and assessment at each release | Final | `evidence/v0.4-rc3-scan-assessment/`, `cybersecurity.md` |
| 99 | DVT-HAZ-021 (shared admin password) is acceptable for 0.4.0 with the operating rule: one responsible person per installation; reports filed as records name the tester; failed runs are filed too; the password is changed when someone leaves | Final | `risk-management.md` §2.3 and §7 |
| 100 | PR #139 is merged once its checks pass. No tag, release or signature | Final | PR #139 |

## User documents for 0.4 and two more known risks (2026-12-30)

Source: Patrick Mulcahy on 2026-12-30 (10:37 EST), in a voice call with Claude, verbatim: "I approve." It answered: "Do you approve the wording and the two Medium ratings, and should this go up as a draft pull request?" In the call he heard a summary of the changes; the full text was in the chat as a patch file. Merging was not part of the question.

| # | Decision | Status | Where applied |
|---|---|---|---|
| 101 | The wording of the 0.4 user documents is approved: the manual (`mwl`, `mpps`, limits on production systems, what a passed `move` shows), and the known risks KR-14 (unexplained test failure during validation) and KR-15 (worklist query to a clinical system without TLS), both Medium. It approves no merge, tag, release or signature | Final | `modules/dvt/README.md`, `modules/dvt/KNOWN-RISKS.md`, `risk-management.md` §7, rc.3 release notes |

## Final build of 0.4.0 before the tag (2026-12-30)

Source: Patrick Mulcahy on 2026-12-30 (18:16 UTC), in a text written by Claude in another chat, shown to Patrick Mulcahy and sent with their approval, verbatim: "Approve and merge #142. I accept issue #99 (the LibreDCM test that reads its counter too early) as an open anomaly for LibreDVT 0.4.0, and I accept the 12 newly listed vulnerabilities in the image's Debian packages for 0.4.0. Please record both decisions in PR #142 and merge it into master once its checks pass on that version. If a check fails, don't merge, and say what failed. This covers no tag, signature or release."

| # | Decision | Status | Where applied |
|---|---|---|---|
| 102 | Issue #99 (the LibreDCM test `TestDICOMTLSPolicyLevels` reads its counter too early) is accepted as an open anomaly for LibreDVT 0.4.0 | Final | 0.4.0 release record, `evidence/v0.4-final/` |
| 103 | The 12 vulnerabilities in the Debian packages of the image that are new since the rc.3 scan are accepted for 0.4.0. New scan and assessment at each release, as in entries 84 and 98 | Final | `cybersecurity.md`, `evidence/v0.4-final/` |
| 104 | PR #142 (evidence of the final build, test report, release record) is approved and merged once its checks pass. No tag, signature or release | Final | PR #142 |

## Independent review and status lines of 0.4.0 (2026-12-30)

Source of entry 106: Patrick Mulcahy on 2026-12-30 (13:08 EST), in a voice call with Claude, verbatim: "Yes to all three." In the call the question was: "accept the Libre DCM timing test failure as a known issue, accept the 12 container vulnerabilities, and fix those outdated lines in a draft pull request before tagging?" A longer version was in the chat. The first two answers are the decisions already recorded as entries 102 and 103.

Source of entry 105: Patrick Mulcahy on 2026-12-30 (10:32 EST), in the same call, verbatim: "Actually, I'm going to push independent review. The idea is just to get this software out into the wild. See if we can get some people using it. Prior to the independent review." When the review is due comes from SOP-DEV-QMS-0002 §6, not from his words.

| # | Decision | Status | Where applied |
|---|---|---|---|
| 105 | LibreDVT 0.4.0 is released before an independent design review. The record of the design review states that no independent reviewer took part. The independent review is still due before the QMS baseline is declared and before any submission | Final | release record, design review record |
| 106 | The outdated status lines and the parts table of the design documents are corrected before the tag. The merge of that pull request approves the documents for 0.4.0. No tag, release or signature | Final | the seven design documents of LibreDVT |

## Small corrections in the 0.4 documents (2026-12-30)

Source: Patrick Mulcahy in the Claude chat on 2026-12-30, verbatim: "Yes fix the gaps". The question was whether to correct small gaps in the documents in a draft pull request for review, before the tag.

| # | Decision | Status | Where applied |
|---|---|---|---|
| 107 | Small gaps in the 0.4 documents are corrected before the tag. The merge of that pull request approves the wording. The interim defaults of entries 17, 21, 22 and 23 stay open. No program change, tag, release or signature | Final | architecture, SRS, intended use, risk file, cybersecurity file, manual, release notes, release record |

## Known problems accepted for 0.4.0 (2026-12-30)

Source: Patrick Mulcahy in the Claude chat on 2026-12-30, verbatim: "I accept the three known problems for 0.4.0". The question named the three problems below and that none of them can produce a false pass.

| # | Decision | Status | Where applied |
|---|---|---|---|
| 108 | LibreDVT 0.4.0 is released with three known problems: it cannot connect to a target that accepts only SecP384r1MLKEM1024 (#120); `cnsa` fails wrongly against LibreDCM at `tls_policy: cnsa` (#120); a client key in OpenSSL's default ML-DSA format is refused with a misleading message (#103). Each ends in a failure, never in a false pass. Both issues stay open. No tag, release or signature | Final | release record, release notes |

## Names of the two kinds of design review (2026-12-30)

Source: Patrick Mulcahy in the Hermes chat on 2026-12-30, verbatim: "The design review was not a human design review as required by our QMS process. It was a design review by an AI commity thus it is an internal facing document vs an external document. The AI design reviews need to be differentiated accordingly. So lets rename this and other AI design reviews \"Internal Design Review\" and the QMS review by a third party human shall be named \"Exteranl Design Review\"". Spelling as written.

Earlier entries keep their wording. In entry 91, "design reviews done with AI" are Internal Design Reviews and "the human review under the QMS" is the External Design Review. In entry 105, "independent design review" is the External Design Review.

| # | Decision | Status | Where applied |
|---|---|---|---|
| 109 | A design review by AI models is called **Internal Design Review**: an internal document, advice only. The design review of the QMS by a human third party is called **External Design Review**. The review of LibreDVT 0.4.0 of 2026-12-28 is an Internal Design Review | Final | SOP-DEV-QMS-0002 §6.1, SDP, quality manual, QMS-WI-001, release checklist, internal-design-review skill, 0.4.0 release record |

## Interim design review of 0.4.0 (2026-12-30)

Source: Patrick Mulcahy, by hand in the signed minutes DVT-REC-0.4.0-REVIEW v1.0 (REC-0008, [copy](reviews/DR-2026-12-30.md)). On action 8, "Find a third-party reviewer and hold the External Design Review", he marked "Change" and wrote "Action #8 External Design Review not required at this stage" and "Action #8 External Design Review will be pushed until FDA clearance is started. TBD".

| # | Decision | Status | Where applied |
|---|---|---|---|
| 110 | The External Design Review is not required at this stage and is postponed until FDA clearance is started; date to be determined. SOP-DEV-QMS-0002 §6 also requires it before the QMS baseline is declared; that stays in force until the SOP is changed | Final for the release of 0.4.0; timing against the SOP open | 0.4.0 release record, `reviews/DR-2026-12-30.md` |
| 111 | The design review of LibreDVT 0.4.0 has the outcome "Approved": 0.4.0 can go on to the signed tag. The open points are accepted, and the interim defaults of entries 17, 21, 22 and 23 are kept for 0.4.0. No tag or release | Final | 0.4.0 release record |

## Tag of 0.4.0 and open items (2026-12-31)

Source: Patrick Mulcahy in the Hermes chat on 2026-12-31, verbatim: "yes to all". It answered five questions, among them: push the tag after the merge of PR #148; accept the three vulnerabilities below for 0.4.0; and "is 'before the 0.5 design inputs are approved' OK as the due date for the four interim settings?" He had signed the tag himself before.

| # | Decision | Status | Where applied |
|---|---|---|---|
| 112 | CVE-2026-162442 and CVE-2026-162672 (new) and CVE-2026-159452 (now rated HIGH), all in the SQLite package of the image, are accepted for 0.4.0. New scan and assessment at each release | Final | `evidence/v0.4-release/` |
| 113 | The signed tag `libredvt-v0.4.0` on `7a9e0be` is pushed. No GitHub release yet | Final | 0.4.0 release record |
| 114 | Entries 17, 21, 22 and 23 are decided before the 0.5 design inputs are approved (action 7 of the design review, REC-0008) | Final; the four entries stay interim until then | 0.4.0 release record |

## When the External Design Review is due (2026-12-31)

Source: Patrick Mulcahy in the Hermes chat on 2026-12-31, verbatim: "yes to all". One of the five questions was: "should I draft the change so the External Design Review is due before any FDA submission, but no longer before the QMS baseline?" It follows his handwritten change in REC-0008 (entry 110). The merge of the pull request approves the wording.

| # | Decision | Status | Where applied |
|---|---|---|---|
| 115 | The External Design Review is due before any regulatory submission, no longer before the QMS baseline is declared. It replaces that part of entries 105 and 110. The review of the risk file and the first independent audit are not changed: SOP-DEV-QMS-0003 §9 and SOP-DEV-QMS-0008 still ask for them at or before the baseline | Final | SOP-DEV-QMS-0002 §6.2, QMS-WI-001, internal-design-review skill, 0.4.0 release record |

## Release notes and publication of 0.4.0 (2026-12-31)

Source: Patrick Mulcahy in the Hermes chat on 2026-12-31, verbatim: "my decisions: yes to all four". The four questions were: approve the release notes; approve the SOP wording of entry 115; push and merge both sets of changes once their checks pass; and after that publish the GitHub release with the signed checksums.

| # | Decision | Status | Where applied |
|---|---|---|---|
| 116 | The release notes of 0.4.0 and the wording of SOP-DEV-QMS-0002 §6.2 are approved. The GitHub release of 0.4.0 is published once `SHA256SUMS` is signed by Patrick Mulcahy and both signatures are checked | Final | `docs/releases/libredvt-v0.4.0.md`, SOP-DEV-QMS-0002 §6.2 |
