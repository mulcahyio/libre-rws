# Work instruction: How Libre RWS software is developed

| | |
|---|---|
| Document | QMS-WI-001 |
| Status | **DRAFT for approval** (written 2026-12-18 by Hermes/Claude from draft LS-DEV-GUIDE-001 v0.1; issue #92). Becomes effective with the QMS baseline (SOP-DEV-QMS-0001 §5.3) |
| Level | 3 (work instruction, quality manual §7). It explains how the level-2 documents are carried out; it adds no new requirements |
| Implements | [QMS-SDP-001](SDP.md), [SOP-DEV-QMS-0001](sop-dev-qms-0001-document-record-control.md), [SOP-DEV-QMS-0002](sop-dev-qms-0002-design-control.md), [SOP-DEV-QMS-0003](sop-dev-qms-0003-risk-management.md), [SOP-DEV-QMS-0010](sop-dev-qms-0010-vulnerability-management.md), [SOP-DEV-QMS-0011](sop-dev-qms-0011-tool-validation.md), [release checklist](release-checklist.md) |
| Precedence | Where this instruction and the SDP or an SOP disagree, the SDP or SOP wins; the disagreement is a defect in this instruction (open an issue) |
| Used for | Training (SOP-DEV-QMS-0007 §3: required for developers, the QA approver and the management representative) of anyone who develops, reviews, releases or signs Libre RWS records; AI tools get its rules through SDP §4.1 |

## 1. What this work instruction is for

This work instruction explains, step by step, how Libre RWS software is built today, so that someone else could set up and run the same process for a different product. It is written as teaching material: each part says what to do, why it is done, what it produces and where that output goes.

Libre RWS is a set of radiology software modules (Libre DCM, Libre WT, Libre DVT, LibreKey client copy, and future modules) that is being built so the whole system can later go through an FDA 510(k) as a PACS (21 CFR 892.2050, product code LLZ, Class II). The process is designed so that nothing has to be documented retrospectively when that submission happens: every change is recorded as a design change at the time it is made.

The process has one unusual feature you need to understand before anything else: **most of the code and documents are drafted by an AI coding tool** (Claude, run through Hermes or Claude Code), and **one person** (Patrick Mulcahy) makes every decision, gives every approval and signs every record. The process is built so that this is safe: the AI's output is treated as tool output, machines check it, and nothing becomes a record or leaves the workstation without the human's explicit OK.

## 2. The idea in seven rules

If you remember nothing else, remember these. Everything later in this instruction is a way of carrying them out.

1. **Every change is a design change.** A feature, a fix, a document edit and a dependency update all follow the same path: issue, branch, pull request, automated checks, human approval (ISO 13485 §7.3.9, IEC 62304 §6, §8).
2. **Documents live next to the code.** Requirements, risk files, architecture and procedures are Markdown files in the same Git repository as the code. Git history is the version history. A document is approved when its pull request is merged.
3. **The AI drafts, the human decides.** The AI may write code, tests, documents and record drafts. It may never push, merge, tag, approve or sign. The pull request names the AI tool that wrote the change.
4. **Machines check what machines can check.** Every requirement must trace to a test and a user need, every dependency must be listed, every cryptographic algorithm must be inventoried, and every pull request must pass the same CI job before it can merge. The checking tools are themselves validated.
5. **Paper for the signatures that matter.** Plans, decision packs, design reviews, release records and monthly status reports are printed, initialled and dated on every page, signed by hand, scanned and filed. This covers the gap until electronic signatures are validated under 21 CFR Part 11.
6. **Two record systems, one index.** Design records live in the public GitHub repository. Signed, non-code and sensitive records live in Google Drive (folder `LibreRWS/QMS`), listed in `docs/qms/records-index.md`. Chat and notes are inputs, not records: a decision counts only once it is written into the repository or Drive.
7. **When in doubt, take the safest default and say so.** If a design question hasn't been answered, the safest option is built, written into the requirements as "open for confirmation", and listed for the human to decide.
8. **Protocol behavior is specification-driven and source-informed.** Define behavior from the applicable DICOM standard first; use relevant open-source implementations such as DCMTK to expose practical edge cases; use wire observations to resolve remaining ambiguity; then implement Libre RWS behavior independently in idiomatic Go.

## 3. Roles

The organisation is one person plus AI tools, so roles are defined now and filled later. This lets the records show independence once more people join.

| Role | What the role does | Who holds it today |
|---|---|---|
| Top management | Scope, intended use, resources, regulatory decisions | Patrick Mulcahy |
| QA approver | Approves documents (by merging), release records, CAPA closure | Patrick Mulcahy (interim) |
| Module lead | Plans the work, owns the module's design history file | Patrick Mulcahy (interim) |
| Developer | Writes code, tests and documents under the SDP | Patrick Mulcahy, and AI tools as tools under review |
| Key holder | Signs release tags and checksum files with the release keys | Patrick Mulcahy only |
| Security officer | Vulnerability intake, triage, disclosure | Patrick Mulcahy (interim) |
| Independent reviewer | Human from outside Libre Systems who carries out the External Design Review, without responsibility for the work | Vacant (decision D5: no budget yet; records are kept review-ready and the review is done before the QMS baseline and any submission) |

**Rule:** an AI tool can never hold an approving role, and a second account controlled by the same person must not approve anything, because that would look like independent review.

## 4. What you need before you start

| Item | Used for | Libre RWS choice |
|---|---|---|
| A Git host with pull requests, branch protection and CI | Code, design records, change records, automated gates | GitHub (public repository `mulcahyio/libre-rws`) with GitHub Actions |
| A document store with version history and restricted folders | Signed PDFs, training, suppliers, complaints, security reports | Google Drive folder `LibreRWS/QMS`, subfolders 01–10 |
| A notes system | Decisions in progress, daily log, handoffs between tools | Obsidian vault (Second Brain), `Projects/Libre RWS/` |
| A task board | Breaking work into cards with dependencies | Hermes Kanban (boards such as `libre-qms`, `libredvt`, `libre-pqc`, `librekey`) |
| An AI coding tool under rules | Drafting code, tests and documents | Claude via Hermes / Claude Code, bound by SDP §4.1 |
| A pinned build environment | Reproducible builds | Go in Docker (`rws-go` wrapper; no host Go), base images pinned by digest |
| Scanners and checkers | Automated gates | gosec, govulncheck, Trivy, cyclonedx-gomod, gitleaks, DCMTK, and the project's own `scripts/qms/*.py` |
| Signing keys | Release signatures | Hybrid ML-DSA-44+Ed25519 key and an RSA-3072 key, held only by the key holder |
| Printer, scanner, ring binder | Wet signatures | Printed records, scans saved as `-WetSigned.pdf`, originals kept in the Development Log Book binder |

Budget principle: use free tools that meet the requirement; buy commercial software (an eQMS, an independent reviewer) only when a requirement can't be met otherwise.

## 5. Set up the foundation once

Do these steps once, before the first regulated change. On Libre RWS they were done between 2026-11-09 and 2026-11-10.

1. **Decide the regulatory position.** Work out which parts of the product are devices and at what class. For Libre RWS: an archive/router alone is a non-device (FD&C 520(o)(1)(D)); the 510(k) target is the whole PACS once a diagnostic viewer exists. Record the decision in a plan note.
2. **Choose the software safety class.** IEC 62304 class B for Libre RWS, with class-C depth (detailed design and extra unit tests) for the units that carry the main risk controls: the store path, the index/patient association and pixel-data integrity. Write the rationale into the SDP and each module's risk file.
3. **Write the quality system.** A quality manual (QMS-QM-001), the Software Development Plan (QMS-SDP-001) and procedures SOP-DEV-QMS-0001 to -011: documents and records, design control, risk, CAPA, complaints and MDR, suppliers, training, audit and management review, labeling/UDI, vulnerability management, tool validation. Put them in `docs/qms/` with a header table (Document ID, Status, standards implemented).
4. **Lay out the repository.** `docs/qms/` for the quality system, `docs/dhf/<module>/` for each module's design history file, `docs/releases/` for release records and verification logs, `.github/` for issue and pull-request templates and CI, `scripts/qms/` for the checking tools.
5. **Write the templates.** Issue templates (requirement, change request, anomaly), a pull-request template with sections for design control, risk impact, security impact, SOUP, verification, regulatory and authorship, and record templates (CAPA form, training record, management review minutes, e-signature acknowledgement).
6. **Build the CI gate.** One required job (`verify`) that every pull request must pass: vet, race-detector tests, gosec, govulncheck, SBOM, CBOM check, trace check, user-need check, link check, DICOM Conformance Statement check and the QMS scripts' own tests. Add image scanning (Trivy) and module-specific jobs.
7. **Lock the repository.** Protect `master`: pull request required (admins included), no force pushes or deletions, conversations resolved, `verify` required. Add a ruleset that stops release tags from being moved or deleted. Require 2FA. Required approvals stay at 0 while there is one developer, because GitHub forbids approving your own pull request; the merge itself is the approval.
8. **Create the Drive record folders** and the records index: 01 Training, 02 Suppliers, 03 Design Reviews (signed), 04 Release Records (signed), 05 Management Review, 06 Internal Audits, 07 CAPA, 08 Complaints (restricted), 09 Regulatory Correspondence, 10 Security Test Reports (restricted).
9. **Validate the record system for Part 11.** Test that the configuration does what the SOP claims (branch protection, tag protection, access, audit trail, export) and keep the result as a validation record (VAL-0001).
10. **Validate the tools.** Every tool whose output becomes a record gets a validation note (SOP-DEV-QMS-0011), with effort scaled to risk (Section 11.3).
11. **Create the release keys** and write down their custody (who holds them, how they're backed up, what happens if one is lost). Passphrases never go into a chat, a script argument or CI.
12. **Prepare the binder.** A Development Log Book with a cover sheet, to hold the printed, signed originals in order.

## 6. The change loop (steps 01–07)

```mermaid
flowchart TD
  classDef wet fill:#0F1B24,color:#fff,stroke:#0F1B24,stroke-width:2px
  classDef human fill:#fff,stroke:#0F1B24,stroke-width:2px
  classDef gate fill:#F4F7F7,stroke:#7D8E96,stroke-dasharray:5 4
  classDef rec fill:#E7EDEE,stroke:#C9D3D6
  S01["01 Research report and options (AI)"] --> P01["01 Patrick decides and signs the plan<br/>WET SIGNATURE"]:::wet
  P01 -.-> R01[("Approved plan + signed scan<br/>vault, Log Book binder")]:::rec
  P01 --> S02["02 Design inputs (AI)<br/>intended use, SRS, risk, architecture,<br/>cybersecurity, manual verification"]
  S02 --> G02{{"trace.py + needs.py"}}:::gate
  G02 -.-> R02[("docs/dhf/MODULE/")]:::rec
  S02 --> S03["03 GitHub issue + Kanban card (AI)"]
  H03["03 Patrick approves the change"]:::human --> S03
  S03 -.-> R03[("Issue, card")]:::rec
  S03 --> S04["04 Branch + build (AI)<br/>SRS row, code, tests tagged Verifies,<br/>CHANGELOG, cybersecurity file"]
  S04 --> G04{{"Evidence: mutation, fuzz,<br/>SBOM/SOUP, CBOM"}}:::gate
  G04 -.-> R04[("evidence/, soup.md,<br/>cryptography inventory")]:::rec
  G04 --> G05{{"05 Pre-push gate: fmt, vet, race tests,<br/>gosec, govulncheck, gitleaks"}}:::gate
  G05 --> H05["05 Patrick: OK to push<br/>names each branch"]:::human
  H05 --> S06["06 Push + pull request (AI)<br/>template filled, AI tool named"]
  S06 --> G06{{"06 CI: verify, image-scan, libredvt"}}:::gate
  G06 -.-> R06[("PR record + CI logs")]:::rec
  G06 --> H07["07 Patrick reviews + merges<br/>merge = document approval"]:::human
  H07 -. changes requested .-> S06
  H07 -.-> R07[("master: protected, history immutable")]:::rec
```

Legend: dark box = wet signature; heavy outline = human decision or electronic approval; plain box = drafted by the AI tool; dashed grey = automated gate; cylinder = where the record is stored; dotted arrow = filed as a record.

Steps 03 to 07 run for every change. Steps 01 and 02 run when a new module, a new version or a significant decision starts.

### Step 01: Decide and plan

**What happens.** Before building anything new, the AI writes a research report: what tools already exist, their licences, what can be learned from them, the options and one recommendation. The human decides the name, packaging, repository location, licence and scope. For a whole version or a cross-cutting decision, the decisions go into a plan document with a decisions table, scope, non-goals, proposed defaults and a work breakdown into cards.

**What it produces.** A research note in the vault; an approved plan (for example `LS-PQC-PLAN-001`) rendered to PDF; in the repository, a version plan `docs/dhf/<module>/v<X.Y>-plan.md` and numbered entries in the module's decision log, each quoting the decision verbatim.

**Signature.** Approved plans and decision packs get a **wet signature** (Section 9). If a later rule conflicts with an approved plan, the plan is amended with a separate amendment record (`PLAN-ID-AMD-NN`) that shows old and new text side by side; only the amendment is signed, not the whole plan again.

**Why.** ISO 13485 §7.3.2 requires planning, and FDA expects to see that decisions were made before the work, by someone with authority.

### Step 02: Design inputs

**What happens.** Before code, the AI writes the module's design inputs under `docs/dhf/<module>/`:

- `intended-use.md`: who uses it, for what, where, and a table of user needs (`UN-01`, …) each pointing at the requirements that serve it.
- `SRS.md`: requirements with permanent IDs (`DCM-SRS-012`, `DVT-SRS-…`, `WT-SRS-…`). IDs are never renumbered or reused. When behaviour changes fundamentally, the old row is marked `Retired` with a pointer and a new ID is added.
- `risk-management.md`: hazards (`HAZ-###`), severity and probability, risk controls and how each control is verified (ISO 14971).
- `architecture.md`: structure, interfaces, segregation and every third-party component (SOUP).
- `cybersecurity.md`: threat model and security controls.
- `manual-verification.md`: requirements that can only be checked by hand, with the method.

**Automated check.** `trace.py` checks that every requirement is verified by at least one test (or a documented manual test). `needs.py` checks that every requirement serves a user need. Both run in CI and fail the build if anything is missing.

### Protocol features: specification-driven, source-informed workflow

For a new or materially changed DICOM protocol feature, including MWL, MPPS, Storage Commitment and future DIMSE services, use this sequence before implementation:

1. **Specify first.** Read the applicable DICOM Parts and record the intended behavior, inputs, outputs, state transitions, status codes, matching rules and error behavior as permanent SRS requirements. Cite the standard section in the design note or SRS row.
2. **Study a reference implementation.** Read the relevant DCMTK source and documentation for practical edge cases, interoperability conventions and failure paths. Treat DCMTK as an implementation reference, not as a line-by-line port target. Record source observations separately from normative requirements.
3. **Observe the wire where needed.** Run focused scenarios against an independent reference peer, such as DCMTK, and capture the association, DIMSE messages, status values and relevant timing or refusal behavior. Use packet inspection for questions the specification and source do not settle. Label runtime observations and unknowns; do not infer behavior from a single successful trace.
4. **Build the validator first.** Add the corresponding LibreDVT probe, emulator or positive/negative control before adding the LibreDCM behavior. The test engine must not share the system-under-test's DICOM library. Store scripts, fixtures, captures, run logs and limitations under the module DHF evidence directory.
5. **Implement independently.** Design the LibreDCM Go interfaces and state machines from the approved requirements and observations. Use idiomatic Go (`context.Context`, explicit errors, bounded parsing and streaming) rather than translating DCMTK's C++ class hierarchy or memory-management patterns.
6. **Cross-validate and trace.** Run the same scenarios against DCMTK and LibreDCM through LibreDVT, compare wire behavior and application results, document intentional differences, and link each result to SRS, user need, hazard and verification evidence.

The records must distinguish four kinds of statements: **normative requirement** (DICOM standard), **source observation** (DCMTK or another implementation), **runtime observation** (captured behavior), and **Libre design decision** (the behavior chosen for Libre RWS). A disagreement goes into the requirements/design decision log; it is not silently resolved by copying the reference implementation.

**Why.** This preserves independent implementation and validation, prevents common-mode defects, and makes the rationale for MWL/MPPS behavior reviewable without treating DCMTK as the product specification.

### Step 03: Open an issue

**What happens.** Every change starts from a GitHub issue using the right template (requirement, change request or anomaly), with a first note on risk and security impact. If the human approved the change in chat, the AI files the issue and quotes the decision in it; otherwise the AI drafts it and asks. A Kanban card tracks the work and its dependencies.

**Rule.** Before starting a card, check that its parent cards are done and that it doesn't need a decision the human hasn't made. Check that no other session is already working in the same checkout.

**Private material.** The repository is public. Anything private (LibreKey licence design, unpublished vulnerabilities, patient data) never goes into an issue: the issue is a short pointer, and the detail goes to a private repository or Drive. Issue edit history stays public, so get this right before creating the issue.

### Step 04: Branch and build

**What happens.** The AI creates a branch named `type/short-name` from the branch it depends on (never from or to `master` directly) and makes the change:

1. Adds or updates the SRS row for new behaviour.
2. Writes the code.
3. Writes tests and tags each verifying test directly above the function with `// Verifies: DCM-SRS-012, DCM-SRS-013`. That tag is how `trace.py` builds the trace matrix.
4. For anything that must stay structurally impossible (for example, licensing code reaching the DICOM gateway), adds an architecture test that parses imports.
5. Runs a **mutation check** on every risk-control test: deliberately break the control and confirm a test fails. A test that still passes when the control is removed is not a test of that control.
6. For dependency changes, regenerates the SBOM, runs `soup.py`, fills the four evaluation columns and checks licence compatibility with Apache-2.0.
7. For any cryptography change, updates `cryptography-inventory.md` so `cbom.py --check` passes.
8. For network, authentication, cryptography, storage, patient data, logging, licensing or update changes, updates `cybersecurity.md`.
9. Updates the CHANGELOG (Unreleased section) and user documentation.

**Evidence.** Interop runs, mutation results, fuzz results and screenshots are saved under `docs/dhf/<module>/evidence/`.

**Never.** Weaken a risk control (integrity checks, allow-lists, TLS, audit log, outbox, backup consistency) without a written risk assessment in the pull request. Use real patient data anywhere.

### Step 05: Pre-push gate and the human's OK

**What happens.** Before asking to push, the AI runs the same checks CI will run, and reports their real output: formatting, `go vet` (both build tag sets), tests with the race detector, `trace.py --write --check`, `needs.py`, govulncheck, gosec, and a gitleaks scan of the staged changes that must print "no leaks found".

Then the AI **asks the human for permission to push**. The OK covers exactly the branches the human names. "OK to merge A" does not cover pushing branch B.

**Why.** The human's OK is the control that stops AI output reaching the shared record without a person looking at it (SDP §4.1 rule 1).

### Step 06: Pull request and CI

**What happens.** After the OK, the AI pushes and opens a pull request against the parent branch, filling every section of the template:

- linked issue; plain-language summary;
- requirements added, changed or retired; documents updated;
- risk impact (hazard IDs and assessment, or why there is none);
- security impact; SOUP changes;
- tests added and the **real** commands and results;
- regulatory section (after clearance: "is a new 510(k) needed?");
- authorship: which AI tool and model wrote it, and who the human reviewer is.

The PR body is written fresh from the logs, not from an older draft, and every claim in it is checked against the logs. Anything the human did outside the AI's view (for example backing up a key) is recorded as "reported by him", not as a verified fact.

CI then runs `verify`, `image-scan` and module jobs. `verify` must pass before merge.

### Step 07: Review and merge

**What happens.** The human reviews the pull request and merges it. Under SOP-DEV-QMS-0001 §5.3, **the merge is the approval** of every document in it: the merge record shows who approved, when (UTC) and exactly what (commit SHA). A document becomes Effective when its Status line is changed in the approving pull request (until the QMS baseline, all documents stay DRAFT and are approved together in one baseline pull request plus a signed record).

Stacked pull requests (a chain of branches each built on the previous one) are merged from the top down, so that every change reaches `master`. Issues closed by a child pull request in a stack must be closed by hand, because GitHub only auto-closes when merging into the default branch.

## 7. Release (steps 08–12)

```mermaid
flowchart TD
  classDef wet fill:#0F1B24,color:#fff,stroke:#0F1B24,stroke-width:2px
  classDef human fill:#fff,stroke:#0F1B24,stroke-width:2px
  classDef gate fill:#F4F7F7,stroke:#7D8E96,stroke-dasharray:5 4
  classDef rec fill:#E7EDEE,stroke:#C9D3D6
  A08["08 Release branch release/vX.Y.Z (AI)"] --> G08{{"release-verify.sh on the exact build<br/>tests, PostgreSQL, S3, SBOM, images,<br/>DCMTK + LibreDVT conformance"}}:::gate
  G08 -.-> R08[("docs/releases/V-verification/")]:::rec
  G08 --> A09["09 Release record + notes (AI)<br/>honest ticks, deviations, open anomalies"]
  A09 --> G09{{"Record PR: CI verify, merged after OK"}}:::gate
  G09 --> P10["10 External Design Review DR-3 + release record<br/>WET SIGNATURE"]:::wet
  P10 -.-> R10[("Signed scan: Drive QMS/04,<br/>vault, Log Book; SHA-256 recorded")]:::rec
  P10 --> H11["11 Patrick signs tag + SHA256SUMS<br/>hybrid ML-DSA-44+Ed25519 and RSA-3072"]:::human
  H11 --> G11{{"release-verify-signatures.sh"}}:::gate
  G11 --> A12["12 Publish GitHub pre-release (AI)"]
  A12 --> G12{{"Download + re-verify:<br/>sha256sum -c, signatures"}}:::gate
  G12 -.-> R12[("GitHub release = device master record")]:::rec
  A13["13 Monthly status report (cron, facts only)"] --> P13["Patrick answers decisions<br/>WET SIGNATURE"]:::wet
  P13 -.-> R13[("Status reports, REC index")]:::rec
  M["Monitoring: govulncheck, Trivy, advisories,<br/>SECURITY.md reports, complaints"]:::gate --> I["Intake: VULN (SOP-010), anomaly (SDP 9),<br/>complaint (SOP-005), CAPA (SOP-004)"]
  I --> BACK["New issue: back to step 03"]
```

A release is where design review, system testing and design transfer happen (SOP-DEV-QMS-0002 §6, §9). Follow `docs/qms/release-checklist.md`; copy it into the release record and tick each item honestly. A release without a complete record is not a release.

### Step 08: Release branch and verification of the exact build

Create `release/vX.Y.Z`. Run `scripts/qms/release-verify.sh VERSION OUTDIR`, which runs vet, race tests, the official build tags, the PostgreSQL and S3 suites, govulncheck, the SBOM, the source and official container images, the Libre DVT engine positive controls and the DICOM conformance runs (DCMTK and the Libre DVT plan, against both source and official containers). Copy the logs to `docs/releases/v<V>-verification/`.

### Step 09: Release record

Write the release notes and `docs/releases/<v>-record.md`. Check every claim against the source before writing it. A claim that turns out false becomes a listed **deviation** plus an issue; it is never silently corrected. Open anomalies are listed with their safety impact; none may be unacceptable under SOP-DEV-QMS-0003. After merge, confirm that the code under test did not change between the verified commit and the merge commit.

### Step 10: External Design Review and signature

The release review (DR-3, which may be combined with DR-1 requirements review and DR-2 design review for a small release) looks at the system test results, trace matrix, SBOM, vulnerability assessment, anomaly list and risk management report. The release record PDF is **wet-signed** by the human. This is the External Design Review, with a human reviewer from outside Libre Systems. If none is available, an interim review is held and the record says so (SOP-DEV-QMS-0002 §6). An Internal Design Review, made by a panel of AI models, can be run before it to find problems early. It is advice, stays out of the public repository and never replaces this step.

### Step 11: Sign the tag and checksums

Only the key holder, on his own workstation: `release-sign.sh tag` signs the annotated tag with the hybrid ML-DSA-44+Ed25519 key, and `release-sign.sh sums` signs `SHA256SUMS` with both the hybrid and the RSA-3072 key. `SHA256SUMS` lists the `git archive` source tarball, so the RSA signature covers the release content for verifiers whose tools don't support the hybrid key. Both are checked with `release-verify-signatures.sh` and the output goes into the release record.

### Step 12: Publish and re-verify

Create the GitHub pre-release with the SBOM, CBOM, source tarball, release record, `SHA256SUMS` and both `.sig` files. Download the assets back and run `sha256sum -c` and the signature check again. The GitHub release, tag and image digest together form the device master record. When the wet-signed scan of the release record arrives, attach it to the release, regenerate `SHA256SUMS`, re-upload and re-verify.

## 8. Oversight and post-market input (step 13)

**Monthly status report.** On the 2nd of each month, a scheduled script builds a status report per module for the previous month from facts only (GitHub, git, CHANGELOG, Kanban), so a rerun for the same period gives the same lists. It shows version numbers, merges and pending merges, rollbacks (or "none" with what was checked), completed and pending cards, open decisions (each with the default taken and an approve/change box), next steps and a sign-off block. The human answers the open decisions and **wet-signs** it. His answers are carried into the controlled documents through a normal pull request: a decision log entry per item, and a `[Decision]` card for anything that needs more work.

**Post-market input.** govulncheck runs in every CI build; Trivy scans the images; public security advisories, `SECURITY.md` reports, complaints and test findings are all inputs. Each one becomes:

- a vulnerability intake `docs/qms/security/VULN-YYYY-NNN-<slug>.md` (SOP-DEV-QMS-0010) with what was announced, a real code inventory, a runtime check of the released image, an assessment and a response table pointing at cards; unpublished detail goes to a private GitHub advisory and Drive folder 10;
- or an anomaly (SDP §9) with cause, affected versions and safety impact;
- or a complaint (SOP-DEV-QMS-0005), with MDR and correction/removal decisions;
- and, for a systemic cause, a CAPA (SOP-DEV-QMS-0004).

All of them re-enter the loop at **step 03** as a new issue.

## 9. Documentation: what is produced and what is signed

### 9.1 Three kinds of approval

| Kind | How it is given | Used for |
|---|---|---|
| Electronic approval | The human merges the pull request (bound to the commit SHA and UTC time) | Every document in the repository: SOPs, design history file, evidence, version plans, decision logs, intakes |
| Cryptographic signature | The key holder signs with the release keys | Release tags and `SHA256SUMS` |
| Wet signature | Printed, initialled and dated on every page, signed by hand, scanned | Approved plans and amendments, decision packs and gap analyses, design review records, release records, monthly status reports, the QMS baseline approval, and Drive records (training, CAPA, management review) |

Every document type with its producer, review, signature and storage place is listed in Section 10 and in the records index.

### 9.2 Which documents get a wet signature, and why

Part 11 allows electronic signatures, but only once the system is validated and the company has sent FDA its certification letter. Until then, records that need a clear signature (anything approving a release, a design, a plan or a decision) are also signed on paper. The rule today is: **the wet signature is the record for every review or approval record.**

### 9.3 How to wet-sign a record (procedure)

1. **Render.** Write the record in Markdown with a sign-off table whose header is `| Field | Entry |`. Render it to DOCX and PDF with the record-rendering script (see Section 15: it is not yet a validated, controlled tool). Every page must show "Page X of Y" and an "Initials / Date" box in the footer, and the sign-off rows must be tall enough to sign. Any text filled in by the AI sits in a different row from the handwritten signature.
2. **Check before sending.** Confirm "Page X of Y" appears on every page (`pdftotext X.pdf - | grep -oE 'Page [0-9]+ of [0-9]+'`) and look at the rendered pages.
3. **Sign.** The human prints the PDF, initials and dates every page, marks each decision box (approve or change), and signs the sign-off.
4. **Scan.** He scans it and saves it next to the original as `<name>-WetSigned.pdf` (status reports: `<doc_id>-v<version>-WetSigned.pdf`). The paper original goes into the Log Book binder.
5. **Check the scan.** The AI checks the page count matches, looks at every page (scans often arrive rotated) for initials, date and signature, and reports anything missing rather than fixing it. The handwritten date is trusted over the scanner's file time.
6. **Record it.** In the Markdown: `status: wet-signed`, the scan's SHA-256, a version-history row, a "Record copy" section; in `records-index.md`: a `REC-####` row with the Drive link and SHA-256; a line in the Daily note. For a release record, the scan is also attached to the GitHub release.
7. **Never regenerate a signed record.** A correction is a new version with its own signature.

### 9.4 Identifiers

| Kind | Pattern | Example |
|---|---|---|
| QMS documents | `QMS-QM-###`, `SOP-DEV-QMS-####` (formerly `QMS-SOP-###`), `QMS-SDP-###`, `QMS-REG-###` | SOP-DEV-QMS-0001 |
| Design file documents | `DHF-<MOD>-<TYPE>` | DHF-DVT-DECLOG |
| Requirements | `<PREFIX>-SRS-###` | DCM-SRS-058 |
| User needs, hazards | `UN-##`, `HAZ-###` | HAZ-010 |
| Anomalies, vulnerabilities | `ANOM-###`, `VULN-YYYY-NNN` | VULN-2026-001 |
| Drive records | `REC-####` | REC-0001 |
| Company plans and records | `LS-<AREA>-<TYPE>-###`, amendments `-AMD-NN` | LS-PQC-PLAN-001-AMD-01 |
| Status reports | `<MOD>-MSR-<period>` | DVT-MSR-2026-11 |

## 10. Where documentation is stored

| Location | What goes there | Who can see it |
|---|---|---|
| GitHub `mulcahyio/libre-rws`, `master` | Quality manual, SOPs, SDP, templates, design history files, evidence, release records, verification logs, generated trace/SBOM/CBOM | Public |
| GitHub issues, pull requests, Actions | Change records, reviews, approvals (merges), CI logs and artifacts | Public |
| GitHub releases | Signed tags, SBOM, CBOM, source tarball, `SHA256SUMS`, signatures, release record and its wet-signed scan | Public |
| Private repository `librekey` | LibreKey design records (licence formats, signing-key custody) | Private |
| Private GitHub security advisory | Unpublished vulnerability detail | Private |
| Google Drive `LibreRWS/QMS` (owner patrick@mulcahy.io until Libre Systems has its own Workspace) | Signed PDFs (03 design reviews, 04 release records), training, suppliers, management review, audits, CAPA; restricted 08 complaints and 10 security test reports | Named people only |
| `docs/qms/records-index.md` | The index of everything in Drive, with SHA-256 of signed PDFs | Public (no sensitive content) |
| Obsidian vault `Projects/Libre RWS/` | Plans and decisions in progress, approved plans and their signed scans, release record copies, status reports, Daily log, handoffs | Private; inputs, plus the scans until they are copied to Drive |
| Development Log Book binder | Paper originals of wet-signed records | Physical |

**Retention.** At least the expected life of the device version and never less than 2 years from commercial release (proposed: 5 years after the last release of a major version). An offline mirror of the repository (with issues and pull requests exported) and of the Drive folder is made at every release and at least quarterly.

**Corrections.** A completed record is never edited in place. A correction is a new commit or a new version with a note saying what changed, why, who and when.

## 11. Standards, and how each one is followed

### 11.1 The standards map

| Standard | What it asks for | How it is followed here |
|---|---|---|
| 21 CFR 820 (QMSR), which incorporates ISO 13485:2016 | A quality system with design controls and controlled records | Quality manual, eleven SOPs and the SDP; design control per SOP-DEV-QMS-0002 (planning, inputs, outputs, reviews, verification, validation, transfer, changes, design history file) |
| 21 CFR Part 11 | Trustworthy electronic records and signatures | GitHub + Drive validated (VAL-0001): protected `master`, immutable tags, 2FA, audit trail, export; wet signatures until electronic signatures are validated |
| IEC 62304 Ed 1.1 | Software life cycle scaled to safety class | Class B with class-C depth for risk-control units; SDP §3 maps each clause (§5.1–§9) to an activity and a record |
| ISO 14971:2019 and AAMI SW96 | Safety and security risk management | Risk file per module; controls verified by tests that create the hazardous situation (failure injection, outages, invalid input) plus mutation checks; risk report at each release |
| IEC 81001-5-1, FD&C §524B, FDA cybersecurity guidance | Secure development, SBOM, vulnerability management | Threat model per module; gosec (blocking), govulncheck, Trivy, fuzzing; SBOM per release; SOP-DEV-QMS-0010 intake and coordinated disclosure; penetration test before submission |
| AAMI TIR45 | Agile development in a regulated setting | Short iterations; IEC 62304 activities done continuously and closed out at each release |
| FDA Off-The-Shelf software guidance | Control of third-party components | `soup.md` generated by `soup.py`, four evaluation columns filled by hand, licence check, forks treated as own code |
| ISO 13485 §4.1.6, FDA Computer Software Assurance | Validate software used in the QMS | SOP-DEV-QMS-0011, risk-based; validation notes in `docs/qms/tool-validation/` |
| DICOM PS3, IHE | Interoperability | DICOM Conformance Statement generated from the code and checked independently by `dcs.py`; DCMTK and Libre DVT runs against real containers |
| FIPS 203/204 and the NSA advisory of 2026-12-02 | Post-quantum cryptography | SDP §4.2: no new P-256, X25519-only or Ed25519 where both ends are ours; hybrids first; CBOM check fails on flagged algorithms; hybrid release signing |
| IEC 62366-1 | Usability engineering | Planned: use specification and usability validation at system level (viewer, installer, Libre WT) |
| 21 CFR 892.2050 (LLZ, Class II) | Regulatory target | 510(k) for the whole Libre RWS PACS once a viewer exists; components are built under the QMS now |

### 11.2 How the trace chain works

User need (`UN-03` in `intended-use.md`) → requirement (`DCM-SRS-012` in `SRS.md`) → test (`// Verifies: DCM-SRS-012`) → trace matrix (generated by `trace.py`) → CI fails if any link is missing. Risk controls add one more link: hazard (`HAZ-010`) → risk-control requirement → test that creates the hazardous situation → mutation check that proves the test fails when the control is removed.

### 11.3 How tools are validated

Each tool that produces or checks a record has a note in `docs/qms/tool-validation/` with intended use, risk, version, activities, real results, conclusion and re-validation triggers.

| Risk | Meaning | Assurance |
|---|---|---|
| Low | Failures are obvious or caught by other controls | Record tool, version and supplier |
| Medium | A silent failure could hide a problem another control would likely catch | Plus a positive control: give it something it must detect |
| High | A silent failure could release a defective product or a false record | Plus scripted tests under version control, re-run on every change; for test tools also failure injection (a missing, crashing or hanging engine must fail, never pass), a mutation check and a cross-check against an independent reference |

The AI coding tool is **low risk as a QMS tool**, because everything it produces goes through the same review, CI and tests as any other change.

## 12. Rules for the AI coding tool

These are SDP §4.1 plus the working rules that grew out of experience. Give them to any AI tool you use.

1. Work from an issue, on a branch. Never push, merge or tag without the human's explicit OK, and an OK covers only what it names.
2. New behaviour needs a requirement ID. Never renumber or reuse IDs.
3. Tag every verifying test with `// Verifies: <IDs>`.
4. A dependency change is a SOUP change: run `soup.py`, complete the evaluation, check the licence.
5. Security-relevant changes update `cybersecurity.md`; cryptography changes update the cryptography inventory.
6. Never weaken a risk control without a written risk assessment in the PR.
7. No real patient data in tests, fixtures, logs or commits; no secrets anywhere.
8. Fill the whole PR template, name the tool, report real results only. Never write a result you didn't get.
9. Date every record from the host clock (`date`), not from the chat's start date.
10. A test that must fail before a fix is shown to fail: revert only the code, run the test, restore.
11. When evidence disproves the premise the human approved, stop and ask again.
12. Leave a handoff in the vault project note and a line in the Daily note after meaningful work, so the next tool or person can pick up.

## 13. Mistakes this process is built to catch

| Mistake | What catches it |
|---|---|
| A requirement with no test | `trace.py --check` fails CI |
| A requirement no user asked for | `needs.py` fails CI |
| A test that passes whether or not the control works | Mutation check on every risk-control test |
| A new dependency nobody evaluated | `soup.py`, SBOM diff, PR template SOUP section |
| A flagged cryptographic algorithm slipping in | `cbom.py --check` fails CI |
| A secret committed | gitleaks before every push; GitHub secret scanning and push protection |
| A known vulnerability in a dependency or image | govulncheck every build; Trivy gate on images |
| AI output reaching `master` unseen | Branch protection + human OK before push + human merge |
| A release record that overstates what was tested | Claims checked against logs; false claims become deviations |
| A protocol implementation copied from a reference without independent rationale | Specification-driven, source-informed workflow separates normative requirements, source observations, runtime observations and Libre design decisions |
| A protocol tester and system under test share a DICOM library | Architecture rule plus LibreDVT cross-check against an independent reference such as DCMTK |
| A record changed after signing | SHA-256 recorded; signed records never regenerated; Git history immutable |
| Work lost between tools or sessions | Vault handoffs, Daily log, Kanban cards |

## 14. Checklist to replicate the process

1. Decide the regulatory position and the software safety class; write them down.
2. Write the quality manual, SDP and SOPs (start from the ones in this folder; they are public).
3. Create the repository layout, issue and PR templates, and record templates.
4. Build the CI `verify` job with trace, user-need, SOUP/SBOM, CBOM, link and security checks; make it required.
5. Protect the main branch and release tags; require 2FA.
6. Create the Drive record folders and the records index; validate the setup for Part 11.
7. Validate each tool that produces or checks records.
8. Create release keys and write down their custody.
9. Set up the notes vault, Daily log, handoff format and task boards.
10. Give the AI tool the rules in Section 12.
11. For each module: research → decision → signed plan → design inputs → issues → the change loop.
12. For each new or materially changed DICOM protocol feature: specification → reference-source study → focused wire observation → LibreDVT validator → independent LibreDCM implementation → cross-validation and DHF trace.
13. For each release: release checklist → verification of the exact build → record → review and wet signature → signed tag → publish → re-verify → archive.
14. Each month: status report → wet signature → decisions into the decision log.
15. Feed every anomaly, vulnerability and complaint back in as a new issue.

## 15. Known gaps (status 2026-12-18)

The process is running, but the quality system is not yet formally in force. A reader replicating it should know what is still open:

- All QMS documents are still **DRAFT**. They become Effective at the declared QMS baseline (proposed `v0.3.0`) through one approving pull request plus a signed baseline record.
- QMS roles are not yet formally named; Patrick Mulcahy holds all of them on an interim basis.
- There is **no independent reviewer** yet (decision D5). Interim reviews are held and recorded, the absence is stated, and the External Design Review is planned before the baseline and before any submission.
- Electronic signatures are not yet validated (VAL-0001 findings F1, F2, F4, F6) and the FDA Part 11 certification letter has not been sent; wet signatures cover this.
- Author commits are not signed (release tags are).
- A second account under the same person (`StoreHouseAdmin`) still has write access; removing it is proposed.
- The external-documents list (`docs/qms/external-documents.md`) is to be created at the first management review.
- Usability engineering (IEC 62366-1) and clinical validation are planned for the system level, when the viewer exists.
- Some signed records are still in the vault or another Drive account and need copying into `LibreRWS/QMS` (for example REC-0002).
- The scripts that render records for wet signature and build the monthly status reports run on the developer workstation, outside this repository, and have no validation note under SOP-DEV-QMS-0011 yet. Their output is checked by eye before signing (page count, "Page X of Y", sign-off rows), which is the interim control.

## 16. References

- [SDP.md](SDP.md), [quality-manual.md](quality-manual.md), [sop-dev-qms-0001-document-record-control.md](sop-dev-qms-0001-document-record-control.md), [sop-dev-qms-0002-design-control.md](sop-dev-qms-0002-design-control.md), [sop-dev-qms-0003-risk-management.md](sop-dev-qms-0003-risk-management.md), [sop-dev-qms-0010-vulnerability-management.md](sop-dev-qms-0010-vulnerability-management.md), [sop-dev-qms-0011-tool-validation.md](sop-dev-qms-0011-tool-validation.md), [records-index.md](records-index.md), [release-checklist.md](release-checklist.md), [release-signing/README.md](release-signing/README.md), [tool-validation/README.md](tool-validation/README.md), [validation/part11-github-drive.md](validation/part11-github-drive.md)
- [Pull request template](../../.github/pull_request_template.md), [CI workflow](../../.github/workflows/qms.yml)
- Regulatory background: vault notes *FDA 510(k) Requirements for PACS* and *Libre RWS FDA Compliance Plan* (inputs, not records)

## 17. Approval and change history

Approved per SOP-DEV-QMS-0001 §5.3: the merge of the pull request that sets the Status line to `Effective` is the approval; until the QMS baseline it stays DRAFT. The revision history is `git log -- docs/qms/wi-001-development-process.md`.
