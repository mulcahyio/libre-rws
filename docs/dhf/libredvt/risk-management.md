# LibreDVT risk analysis (tool risk)

| | |
|---|---|
| Document | DHF-DVT-RISK |
| Status | **Built and verified for 0.4.0.** Approved for 0.4.0 by the merge of the pull request that changed this line (SOP-DEV-QMS-0001 §5.3; decision-log entry 106). "DRAFT" in the sections below is the state when each was written; parts for 0.5 stay drafts (written 2026-11-10 by Hermes/Claude). The v0.2 residual-risk statement (§5) was **approved by Patrick Mulcahy on 2026-12-01** (decision 24, [decision log](decision-log.md)). The v0.3 residual-risk statement (§6) was **approved by him in chat on 2026-12-18** (decision 47; wet-signed 2026-12-19, REC-0005) |
| Procedure | SOP-DEV-QMS-0011 (risk-based tool validation); SOP-DEV-QMS-0003 used for the structure only |
| Related | `SRS.md`, `architecture.md`, `docs/qms/tool-validation/README.md` (LibreDVT section), [`decision-log.md`](decision-log.md) (DHF-DVT-DECLOG, Patrick Mulcahy's decisions of 2026-12-01; source Google Doc `105SeQ3hOAHBQeHPIZ_1NC2hrXDQPKRECYsxDBy0_gpo`, last edited 2026-12-01 09:55 EST) |

## 1. Scope and classification

LibreDVT is a test tool, not a medical device: it never handles images for
diagnosis and is not shipped to hospitals as part of the LibreRWS PACS. Its
risk is the risk to the **quality system**: LibreDVT results will be used as
verification records for LibreDCM releases and requirements.

**Tool risk: High** (SOP-DEV-QMS-0011 §2). A silent false pass could release a
defective LibreDCM build with no other control catching it, because the
release verification relies on these results. Consequence: scripted tests
with positive controls, kept under version control and re-run on every
change of LibreDVT or its engines (§4).

## 2. Tool hazards

| ID | Hazard | Cause | Consequence | Controls (requirements) |
|---|---|---|---|---|
| DVT-HAZ-001 | **False pass**: LibreDVT reports pass for a defective object or service | Engine not run, crashed or timed out and the result was read as "no findings"; parser misses a finding; network step reads a failure status as success; step skipped; tester shares a bug with LibreDCM (same library) | A defective LibreDCM build or non-conformant object is accepted as verified | DVT-SRS-002/003/004, -006, -007, -009, -021…-025, -027, -029, -030, -041, -042, -080; positive controls in the tool validation (§4) |
| DVT-HAZ-002 | **Destructive test against a production system**: test data stored into, or moves triggered on, a clinical PACS | Wrong target selected; target registered without a class | Test images mixed with patient studies in a clinical archive; load on a clinical system | DVT-SRS-020 (missing class = production), DVT-SRS-028 (store/move only against `lab`) |
| DVT-HAZ-003 | **Exposure of patient data** | Real images uploaded despite the policy; web UI reachable from the network without login; reports with PHI shared | Privacy breach | DVT-SRS-061, -062, -063 (localhost by default), -045 (delete), -066 (warning); policy: synthetic data only (SDP §4.1 rule 7) |
| DVT-HAZ-004 | **Wrong result attribution**: a finding attached to the wrong file or step, or a plan run differently from what was written | Output parsing errors; lenient plan parsing ignores a typo (e.g. `verfies:`) | A record says a requirement was verified when it was not | DVT-SRS-005 (raw output kept), DVT-SRS-040 (strict plan parsing), DVT-SRS-207 (the report names the RAD-5 revision), parser unit tests |
| DVT-HAZ-005 | **Unreproducible or stale result**: the record does not say which tool versions and standard edition produced it, or the standard changes between runs | Floating versions; runtime download of the standard | A record cannot be reproduced or audited | DVT-SRS-008, -044, -064, -065 |

### 2.1 v0.2 hazards (DRAFT for approval)

Added 2026-11-19 by Hermes/Claude for v0.2 (issue #34): association and TLS
tests, DICOMweb, and use for client audits of other vendors' systems
(intended use §1, user T4). The v0.2 requirements became `Active` in card
DVT-0.2/6 (2026-11-23), after each had passing verifying tests and the tool
validation was recorded; the controls below count from then on.

| ID | Hazard | Cause | Consequence | Controls (requirements) |
|---|---|---|---|---|
| DVT-HAZ-006 | **False pass on TLS or host name**: LibreDVT reports a TLS connection as secure, or a refusal check as passed, when it is not | Certificate or host-name check switched off or never applied (e.g. `CERT_NONE`, Common-Name matching); silent fallback to plaintext or an older TLS version; a handshake error read as "refused"; a refusal probe that could not offer the old version counted as a pass; a test CA trusted by default; a TLS 1.3 handshake read as "the server accepted our client certificate", although the server checks it only afterwards (issue #104) | A client is told their DICOM traffic is protected when it is not; a LibreDCM TLS defect is released | DVT-SRS-100…-108 (TLS 1.2+, chain and SAN verification, no bypass anywhere, engine error when an old version cannot be offered), -144, -150, -171 (a rejected client certificate fails `tls_pq`; no answer is never shown as accepted), -172; positive controls with wrong-host, unknown-CA, expired and TLS 1.1 servers; mutation that disables host-name checking must be caught |
| DVT-HAZ-007 | **Secret leakage into reports or logs**: a bearer token, private key or password ends up in an HTML/JUnit/JSON report, the results store, a log, a worker command line, or is sent to the wrong server | Authorization header recorded verbatim; secret in an error message echoed by the target; secret passed in `argv` (visible in `/proc`); redirect followed with the token; token sent over plain HTTP; inline secret in a target or plan file that is later shared | A client's credentials are disclosed in an audit report or to a third party; loss of trust; possible access to clinical systems | DVT-SRS-104, -106, -107, -111, -112, -118, -132, -141, -151, -152 (redaction plus scan-before-write, failing the run), -153; artefact grep for configured synthetic secrets in the tool validation |
| DVT-HAZ-008 | **Store to a production system through the new paths**: STOW-RS (or a store re-sent through a redirect) reaches a clinical archive | DICOMweb target registered without a class; v0.1 guard only checks DIMSE step types; a 307/308 redirect sends the body to another server; a STOW Retrieve URL followed to another origin | Test images in a client's clinical archive | DVT-SRS-020 (missing class = production), -110 (class kept on every protocol), -134 (data steps only against `lab`), -151 (no redirects), -132 |
| DVT-HAZ-009 | **Misparsed multipart or STOW response giving a false pass** | Boundary taken from the body instead of the header; truncated body without closing delimiter accepted; parts counted instead of SOP Instance UIDs compared; a part that is not DICOM skipped; STOW Failed SOP Sequence or Warning Reason ignored; HTTP 200 trusted over the body; 202/206 treated as success; a size limit cutting the read short and the partial result checked | A DICOMweb server that loses, duplicates or corrupts instances, or refuses stores, is reported as conformant | DVT-SRS-120, -121, -122, -125, -129, -130, -150, -154; malformed-response positive controls (truncated, wrong boundary, wrong part type, failed and warning instances); mutation that ignores failed STOW instances must be caught |
| DVT-HAZ-010 | **Unintended load on, or data pulled from, a third-party system** during an audit | Parallel requests; runaway QIDO paging; huge WADO responses; WADO or QIDO run against a production system and pulling patient data into the results store | Disruption of a client's system; patient data in LibreDVT's data directory (also DVT-HAZ-003) | DVT-SRS-117 (page maximum), -134 (data steps only against `lab`), -154 (size limits), -155 (one request at a time); policy: audits run against lab/test systems with the client's written authorisation (user documentation) |

### 2.2 v0.3 hazards (DRAFT)

Added 2026-12-11 by Hermes/Claude for LibreDVT 0.3 (post-quantum readiness,
`v0.3-plan.md`, issue #48, card L4a). The v0.3 requirements are `Draft`;
these controls count once they are `Active` (card L4g). **They became
`Active` on 2026-12-18** (card L4g, issue #91), after the release-candidate
verification (`evidence/v0.3-rc/`); residual risk in §6.

| ID | Hazard | Cause | Consequence | Controls (requirements) |
|---|---|---|---|---|
| DVT-HAZ-011 | **False post-quantum claim**: a report shows, or suggests, that a target negotiates post-quantum key exchange, refuses classical-only connections, or presents no flagged certificate algorithm, when it does not | `openssl` output in a new format misread; substring matching of group names (`X25519` read as `X25519MLKEM768`); the default offer changing with an OpenSSL update; a probe refused for another reason (client certificate, SNI, timeout, a server that refuses everything) counted as "classical refused"; probe results presented as properties of the data connections; marketing words ("quantum-safe") in a report | A client or Libre Systems believes PHI in transit is protected against harvest-now-decrypt-later when it is not; a LibreDCM TLS-policy defect is released | DVT-SRS-160 (OpenSSL ≥ 3.5, versions recorded, engine error otherwise), -165 (probe groups cross-checked against the test peer's own log), -166 (exact formats and exact group table; anything else is an engine error), -167, -168 (refusal credited only after an accepted PQ probe in the same step), -173 (which alerts are a refusal), -174 (a classical refusal confirmed with key shares before it counts), -169 (wording), -170 (information only), -171 (client-certificate rejection asserted separately, never credited as a refusal), -185, -186 (`cnsa` needs AES-256 and a CNSA 2.0 group, each asserted), -187 (ML-DSA recognised by exact OID only), -188 (authentication class, information only); -189 (`tls12` probe: TLS 1.2 refused at `pq-required`/`cnsa`, classical acceptance named); mutation checks of the parser and the refusal rule |
| DVT-HAZ-012 | **Wrong revocation result**: a revoked certificate reported as valid, or an unknown status reported as good | Soft-fail when a responder is unreachable; an expired CRL or an OCSP response for another certificate accepted; revocation silently skipped for intermediates; lookups sent to third parties with credentials | A client is told a compromised certificate is trusted; credential leakage to a CA's responder | DVT-SRS-180 (revoked = fail; unknown = fail under `require`, warning under `check`; status, source and validity recorded), -181 (one lookup at a time, recorded URLs, no credentials, size limits); implemented in card L4e (issue #67): verified sources only, revocation wins, `no_source` recorded, -182 (exact decoding of the probe's handshake messages; result applied only to steps with the same leaf); verification: `revocation_test.go`, `revocation_engines_test.go`, mutation evidence `v0.3-revocation/` |
| DVT-HAZ-013 | **Verdict drift from the platform change**: moving the worker from OpenSSL 3.0 / bookworm to OpenSSL 3.5 / trixie silently changes the result of a v0.1 or v0.2 check | Different OpenSSL defaults (security level, cipher suites, groups, certificate checks), a different Python `ssl` behaviour, engine packages (dicom3tools, DCMTK, pydicom) rebuilt against new libraries | Old and new reports disagree without explanation; a defect found by 0.2 is no longer found | DVT-SRS-160, -161 (identical verdicts on every bundled plan and positive control, 0.2.0 image vs 0.3 image; every difference fixed or approved), -170 (new evidence never changes a verdict); DCMTK and Orthanc cross-checks repeated on OpenSSL 3.5 |

v0.3 assurance activities (added to §4 when the cards are built): parser
tests on recorded real `openssl` output; probe cross-check against the test
peers' own logs; positive controls for every `tls_pq` level and certificate
expectation; revocation positive controls (revoked, expired CRL, wrong OCSP
response, unreachable responder); a 0.2.0-vs-0.3 comparison run of every
bundled plan and positive control; mutation checks on the parser, the
refusal rule and the revocation rule.

### 2.3 v0.4 hazards: workflow services and use of the tool (DRAFT)

Added 2026-12-23 by Hermes/Claude (issue #102, card W0) from decision log
entry 57 and the design spike `evidence/v0.4-design/`. The requirements are
`Draft`; these controls count once they are `Active`. DVT-HAZ-019 was not on
the list of entry 57: it follows from allowing worklist queries on
production systems (entry 50). The hazard of private-key import comes with
the certificate-management design inputs (issue #69).

| ID | Hazard | Cause | Consequence | Controls (requirements) |
|---|---|---|---|---|
| DVT-HAZ-014 | **False storage commitment**: LibreDVT reports that a target commits to instances when it does not | The accepted N-ACTION read as the commitment; a missing or late report read as success; the Failed SOP Sequence or the Event Type ID ignored; a report for another transaction counted; an SCP that commits everything it is asked for | A site trusts the archive and deletes the images on the modality; images are lost. A LibreDCM commitment defect is released | DVT-SRS-240, -241 (N-ACTION alone never passes), -242 (every report path accepted, only from the target), -243 (no report = fail), -244 (exact sets, transaction, event type), -245 (an instance never sent must be reported as failed), -246, -247, -266; one positive control and one mutant per rule |
| DVT-HAZ-015 | **Wrong worklist result**: an item for another patient, station or day is taken as a match, or an incomplete worklist passes | Returned items not checked against the keys; an SCP that ignores a key; an empty result read as success; wrong character set; attributes of the wrong item carried into images and MPPS | A modality shows the wrong patient or misses one, and the audit says it works; test images filed under the wrong order | DVT-SRS-194, -200…-204, -206, -263, -268; optional keys are never used for matching, because an SCP may ignore them |
| DVT-HAZ-016 | **False pass on MPPS**: an SCP that loses or overwrites procedure steps is reported as correct | Only the good case tested; a server that refuses everything credited with correct refusals; warnings dropped; an answer of Success taken as proof that the data was kept | Procedure status and dose or billing data wrong at a client; a LibreDCM MPPS defect is released | DVT-SRS-198 (the report says what was not checked), -220…-224, -264, -268 |
| DVT-HAZ-017 | **Test workflow data in a clinical RIS or PACS** (extends DVT-HAZ-002, -008) | Target class wrong or missing; synthetic images filed under a real patient's order; an MPPS instance left IN PROGRESS | A real order shown as started or completed; test images in a patient's study | DVT-SRS-020, -190 (lab only), -193 (test marker, own UID arc), -199 (both, for the 0.5 steps), -226 to -228 (test IDs with letters, never reused; arc checked), -194 (only marked worklist items), -225 (clean-up), -263, -269 |
| DVT-HAZ-018 | **Open listener**: the emulator or the commitment listener accepts data from an unknown system, stays open outside a run, or hangs | Any AE title accepted; no limits; listener left behind after a crash; a malformed request stops the listener thread without an error (seen in the spike with pynetdicom 3.0.4) | Unwanted data stored, disk filled, a run that waits without end or passes although the listener was dead | DVT-SRS-199, -242, -260, -261, -262, -265, -266 (reports only to the target's host); port published on 127.0.0.1 by default (DVT-SRS-063) |
| DVT-HAZ-019 | **Real patient data in LibreDVT's records** (extends DVT-HAZ-003, -010) | A production worklist returns names, birth dates and orders; a device under test sends a real study to the emulator | Patient data in reports, the results store or a client's audit file; privacy breach | DVT-SRS-191 (narrow query, no patient keys), -192 (values dropped in the worker, checked in Go), -265 (unmarked objects refused and not written) |
| DVT-HAZ-020 | **Known limit not known to the user**: a user relies on a result, or opens LibreDVT to a network, without knowing a risk that is documented elsewhere | Risks spread over several files that are not in the image; the list of another version shipped | A wrong decision from a correct-looking result; exposed data | DVT-SRS-280 to -283. What remains: a user can press *Accept* or *Close* without reading, and the command line shows no warning |
| DVT-HAZ-021 (added and approved by Patrick Mulcahy 2026-12-28, decision-log entry 99) | **Action that cannot be traced to a person** (known risk KR-11) | Everyone logs in with the same admin password. Runs and reports name no person. The log has the IP address of a login, but not of a run or a deletion; the deletion of a target is not logged | A failed result is deleted and only the passing repeat is filed; a wrong target class (DVT-HAZ-002) or an accepted warning cannot be followed up; the password stays known to someone who has left | DVT-SRS-061 to -063 (login, rate limit, 127.0.0.1 by default); DVT-SRS-044 (report with time, plan checksum and versions). No requirement gives traceability to a person. Operating rule: §7 |

v0.4 assurance activities (added to §4 when the cards are built):

- positive controls from scripted Go peers for every rule above;
- cross-check with peers that do not share the worker's DICOM library:
  DCMTK 3.6.9 `wlmscpfs` and `findscu`, Orthanc 1.13.1 (worklist,
  commitment as SCP and SCU), dcm4che 5.35.1 (`mppsscp`, `mppsscu`,
  `modality`, `dcmqrscp`, `findscu`);
- one packet capture per service, decoded with tshark and compared with the
  report;
- a search of every artefact for the values a peer served as production
  worklist, with a planted value as negative control;
- mutation checks on masking, matching, refusal credit, the commitment sets
  and the lab guard;
- a comparison run of every bundled plan against 0.3.0 with 0 differences.

Status 2026-12-24 (card W1, DRAFT for approval): all of these are done for the
`mwl` step, results in `evidence/v0.4-mwl/`; they are repeated for each later
card and on the release candidate. Of the controls above, DVT-SRS-191, -192
and -200…206 are `Active`, and DVT-SRS-207 since
`evidence/v0.4-mwl-rad5/`.

Status 2026-12-25 (card W2, DRAFT for approval): done for the `mpps` step as
well, results in `evidence/v0.4-mpps/`, except the artefact search for
production values, which does not apply because the step never runs outside
the lab class. DVT-SRS-220…225 are `Active`. DVT-SRS-190, -193 and -194 are
verified for `mpps` and stay `Draft` until the later steps they cover exist
(changed on 2026-12-27, see below).

Status 2026-12-27 (decision-log entry 79): 0.4.0 has
`mwl` and `mpps` only. DVT-SRS-190 and -193 to -198 now cover these two and are
`Active`. DVT-HAZ-014 and -018 come with Storage Commitment and the emulators,
so they do not arise in 0.4.0; their controls stay `Draft` for 0.5, with
DVT-SRS-199.

## 3. Residual risk

With the controls verified, residual risk is acceptable for a test tool:
DVT-HAZ-001 is further reduced because LibreDCM's own Go end-to-end tests and
the DCMTK conformance script remain as independent checks during v0.1, and
DVT-HAZ-002/003 depend partly on user discipline (target classification,
synthetic data), which is stated in the user documentation.

## 4. Assurance activities (tool validation, high risk)

Scripted, version-controlled, re-run on every change of `modules/dvt/` or the
LibreDVT image:

1. **Positive controls for validation:** a set of deliberately broken
   fixture files (missing Type 1 attribute, bad enumerated value, wrong VR
   length, two files with conflicting Patient IDs for one study, a non-DICOM
   file) must each produce a fail with the expected finding; a known-good
   file must not produce an error.
2. **Engine failure injection:** a missing engine binary, an engine that
   exits abnormally, an engine that hangs past the timeout and unparseable
   output must each give "engine error" and a failed verdict.
3. **Positive controls for services:** a target that is down, a target
   that rejects the association, a C-STORE refused by the SCP, a C-MOVE that
   returns fewer instances than expected, and a retrieved instance with
   altered pixel data must each fail the step.
4. **Production guard:** store and move steps against a `production` or
   unclassified target must be refused.
5. **End-to-end:** the LibreDCM plan passes against a running LibreDCM, and
   its results agree with `scripts/conformance.sh` (DCMTK) on the same data.

Results go in the LibreDVT section of `docs/qms/tool-validation/README.md`.

v0.2 adds (DRAFT for approval; done in the v0.2 cards, recorded in the same
tool-validation section):

6. **TLS positive controls:** test servers with a wrong-host certificate, a
   Common-Name-only certificate, an unknown CA, an expired certificate, an
   incomplete chain, TLS 1.1 only, and a server that accepts plaintext or
   TLS 1.1 (for `tls_reject`) must each fail the step. A correct TLS 1.2 and
   TLS 1.3 server must pass.
7. **Association positive controls:** a peer that rejects an expected
   context, accepts an expected-rejected one, picks another transfer syntax,
   rejects with other reason values, aborts, closes, sends garbage or stays
   silent must each fail.
8. **DICOMweb positive controls:** a deterministic test server returning a
   missing or extra UID, wrong Content-Type, malformed JSON, a truncated or
   mis-bounded multipart body, a non-DICOM part, an altered pixel, a 202/206,
   a redirect, a STOW failure or warning, and an oversized body must each
   fail the step. The test server is written for the tests and does not share
   code with LibreDVT's DICOMweb client.
9. **Secret leakage check:** a full run with configured synthetic secrets,
   then a grep of every artefact (data directory, HTML, JUnit, JSON, logs,
   captured worker `argv` and environment) for each secret: zero hits. A
   secret injected into an error message must fail the run.
10. **Production guard:** `qido`, `wado` and `stow` against `production` and
    unclassified targets must be refused with no request reaching the server.
11. **Mutation check:** host-name check off, unknown plan fields accepted,
    failed STOW instances ignored, zero-assertion step passed, verdict
    flipped: each mutant must make a test fail.
12. **Independent cross-check:** the example DICOMweb plan against Orthanc
    with its DICOMweb plugin (digest-pinned, test container only), and the
    LibreDCM TLS smoke plan compared with DCMTK `echoscu`/`storescu` with
    `+tls` on the same LibreDCM.

Status 2026-11-19 (card DVT-0.2/3, DRAFT for approval): activities 6 and 7,
the association/TLS part of 11 and the DCMTK/LibreDCM part of 12 are done;
results in `docs/qms/tool-validation/README.md` and
`docs/dhf/libredvt/evidence/v0.2-assoc-tls/`. One case is proven in a
different form than listed: the Common-Name case uses a certificate whose
only name is a DNS name in the CN, because OpenSSL never matches an IP
address against the CN (an IP-only CN certificate could not catch a CN
fallback; the mutation check showed it).

Status 2026-11-19 (card DVT-0.2/4, DRAFT for approval): activities 8, 9 and
10, the DICOMweb part of 11 and the Orthanc part of 12 are done; results in
`docs/qms/tool-validation/README.md` and
`docs/dhf/libredvt/evidence/v0.2-dicomweb/`. The DICOMweb test server is Go
(`internal/fakepeer/web.go`: `net/http`, `mime/multipart`); LibreDVT's
client is Python (`http.client` and its own multipart parser). Two controls
are proven in a slightly different form than listed: the "202" control is
a 202 with a failed instance (a 202 whose problems are all warnings passes
with warnings only under `allow_warnings`, DVT-SRS-130), and the oversized
body is shown for the response, the DICOM JSON document and the part size
and count limits separately.

Status 2026-11-22 (card DVT-0.2/5, DRAFT for approval): reports show the
new evidence (DVT-SRS-145, mitigation of DVT-HAZ-004 and -005: a reader sees
what was checked, against which endpoint, with which certificate), the web
UI and the command line run plans through the same runner (DVT-SRS-146,
shown by parity tests with the real worker), and web target forms keep
secrets as file references under `secrets_dir` (DVT-HAZ-007). The three
bundled example plans (DVT-SRS-156) passed through the web UI against
LibreDCM in TLS mode and against Orthanc with its DICOMweb plugin; the
formal cross-check with DCMTK is part of card DVT-0.2/6. New residual point
(DVT-HAZ-003, -010): HTML reports now show response-body excerpts, which can
hold data returned by a client's system; the generic DICOMweb audit keeps
none, and the README says how to switch them off (decision 21 of
2026-12-01: interim default pending evaluation card `t_f2b91699`,
`decision-log.md`).

Status 2026-11-23 (card DVT-0.2/6, DRAFT for approval): all twelve
activities are done for the release candidate 0.2.0-rc.1, re-run on one
commit; results in `docs/qms/tool-validation/README.md` (section *LibreDVT
0.2 release candidate*) and `docs/dhf/libredvt/evidence/v0.2-rc/`:

- every v0.2 requirement (58 rows, DVT-SRS-090…157) has tagged tests and
  every one of those tests passed in the real-engine test run
  (`04-trace-evidence.md`);
- all v0.2 mutation checks re-run on that commit (activity 11);
- the release-candidate image ran the bundled plans against LibreDCM in TLS
  mode, LibreDCM in plain mode (the v0.1 plan, unchanged) and Orthanc +
  DICOMweb over HTTPS: all as expected;
- activity 12 is complete: the Generic DICOM TLS audit ran against DCMTK
  `storescp` in four set-ups (correct TLS, no TLS, a retired profile that
  accepts TLS 1.0/1.1, a certificate for another host) and DCMTK's own
  `echoscu` and server logs state the same facts (26 of 26 checks as
  expected);
- no token or private-key line in any of the 56 artefacts of that run.

## 5. v0.2 residual risk (approved 2026-12-01)

Statement for LibreDVT 0.2.0-rc.1, written 2026-11-23 by Hermes/Claude after
card DVT-0.2/6. **Approved by Patrick Mulcahy on 2026-12-01** (decision 24
of status report DVT-MSR-2026-11-adhoc-1026; source and record in
[`decision-log.md`](decision-log.md)). When the approval was recorded
(issue #44), references to the 2026-12-01 decisions were added to the
DVT-HAZ-006 and -010 rows and to the last paragraph; the assessment itself
is unchanged.

| Hazard | Controls verified | What remains | Residual risk |
|---|---|---|---|
| DVT-HAZ-006 false pass on TLS or host name | TLS 1.2+, chain and SAN checks, no bypass (architecture test), refusal probes fail closed, engine error when an old version cannot be offered; positive controls (wrong host, CN-only, unknown CA, expired, incomplete chain, old-version servers); mutants that switch host-name checking off or accept TLS 1.1 are caught; DCMTK cross-check agrees | No CRL or OCSP check (a revoked but unexpired certificate passes); LibreDVT tests what the target offers to LibreDVT's client, not every client the target might accept | Acceptable. Revocation is stated as a known limitation in the README, the release notes, the cybersecurity notes and every audit's scope (decision 16 of 2026-12-01; revocation checking is planned for the next version, cards `t_05481380` and `t_14d8327d`). Legacy-only cipher servers fail closed (decision 13, interim pending card `t_3cb6c112`) |
| DVT-HAZ-007 secret leakage | Secrets only as file references; `Authorization` always `[REDACTED]`; scan-before-write fails the run on any configured secret; no secrets on the worker command line or environment; no redirects; bearer over `http://` only to loopback; artefact greps in every card (0 hits) | An operator who pastes a secret into a free-text field is caught by the scan (it searches values, not field names), but the secret is still in their own plan file | Acceptable |
| DVT-HAZ-008 store to production | `stow`, `qido`, `wado` (and v0.1 `store`, `move`) only against `lab` targets; missing class means production; no redirects; Retrieve URLs on another origin never requested | Depends on the operator classifying the client's system correctly | Acceptable with the operating rules in the README (lab targets only, written consent naming the systems) |
| DVT-HAZ-009 misparsed multipart or STOW | Boundary from the header only, closing delimiter required, UID sets compared, failed and warning instances counted, size limits fail; malformed-response controls and mutants caught; Orthanc cross-check | Only the media types and transfer syntaxes listed in the README are claimed | Acceptable |
| DVT-HAZ-010 load on or data from a third-party system | One request at a time (measured), page maximum, size limits, data steps only against `lab`, the DICOMweb audit keeps no body excerpts | HTML reports of user plans may hold response-body excerpts (default 64 KiB; decision 21, interim default pending evaluation card `t_f2b91699`); `echo`, `associate`, `tls_reject` and C-FIND still run against `production` targets (v0.1 behaviour; C-FIND to production approved 2026-12-01, decision 6) | Acceptable with the operating rules in the README |
| DVT-HAZ-001…005 (v0.1) | Unchanged; the v0.1 positive controls and the LibreDCM plan pass unchanged on the release candidate | As in §3 | Acceptable |

**Overall:** with the controls verified as recorded, the residual risk of
using LibreDVT 0.2 for its intended use (verification records for LibreDCM
and client interoperability and TLS audits of lab systems) is acceptable.
The benefit is reproducible, independently cross-checked evidence; the
remaining risks depend on documented operator rules (lab targets only,
written client consent, synthetic data, delete stored test studies when the
client asks) and on two limits stated in every report's scope (no
revocation checking; a report shows what the target did in that run, not
that it is secure or conformant in general). LibreDCM's own tests and the
DCMTK conformance script stay in release verification as independent
checks. Patrick Mulcahy's decisions of 2026-12-01 ([`decision-log.md`](decision-log.md))
approved C-FIND to production (6) and kept the other earlier defaults only
item by item (27): body excerpts (21), files outside `secrets_dir` refused on
save (22) and the TLS form behaviour (23), as well as the TLS items 13–15
and 17, stay on their current, safer defaults until each evaluation card is
decided. None of them changes this conclusion.

## 6. v0.3 residual risk (approved; wet-signed 2026-12-19)

Statement for LibreDVT 0.3.0-rc.1, written 2026-12-18 by Hermes/Claude
after card L4g (issue #91). Evidence: `evidence/v0.3-rc/README.md`; tool
validation: `docs/qms/tool-validation/README.md` (section *LibreDVT 0.3
release candidate*). **Approved by Patrick Mulcahy in chat on 2026-12-18**
(decision 47, [`decision-log.md`](decision-log.md)); the controlling record
is his wet signature on `DVT-REC-0.3.0-rc.1`, signed 2026-12-19 09:00 EST
(REC-0005, [records index](../../qms/records-index.md)).

| Hazard | Controls verified | What remains | Residual risk |
|---|---|---|---|
| DVT-HAZ-011 false post-quantum claim | Exact-format probe parser on recorded real `openssl` output, exact group table (substring names, contradicting or unknown lines are engine errors); OpenSSL ≥ 3.5 checked at start; refusals credited only after an accepted PQ probe to the same target; `cnsa` needs a CNSA 2.0 group and AES-256, each asserted; ML-DSA by exact OID; reports say results come from probe handshakes and never use "quantum-safe" wording; mutants of the parser, refusal rule, `cnsa` rule and wording caught; every probe reported against DCMTK 3.6.9 / OpenSSL 3.5, DCMTK 3.6.7 and Orthanc agrees with a packet capture decoded by tshark (18 of 18), a tampered report is caught | A probe shows what the target negotiates with LibreDVT's fixed offers in that run, not what it does with other clients or its own data connections (stated in every report, DVT-SRS-169/170). A new OpenSSL may print new formats: LibreDVT fails closed (engine error), and an OpenSSL change is a re-validation trigger. No third-party product used in the cross-check negotiates SecP384r1MLKEM1024 or presents an ML-DSA certificate; those paths are verified against Go and OpenSSL test peers only. Authentication class is information only (DVT-SRS-188) | Acceptable |
| DVT-HAZ-012 wrong revocation result | Verified sources only; revoked leaf or intermediate fails the step; expired CRL or OCSP response, a response for another certificate and a responder without the OCSP-signing EKU are never "good"; unreachable source is "undetermined" (warning under `check`, failure under `require`); lookups one at a time, only to named URLs, no credentials, no redirects, listed in the report; result applied only to steps that saw the same leaf; 43 of 43 revocation mutants caught | Default `check` turns an undetermined status into a warning, not a failure (decision 30). Network lookups happen only when a target allows them, so without a stapled response or CRL file the report says "not checked: no revocation source". Verified against synthetic CAs, CRLs and OCSP responders only, not a public CA's live responder | Acceptable; the operator chooses `require` where a client's policy demands it, as the README says |
| DVT-HAZ-013 verdict drift from OpenSSL 3.5 / trixie | Released 0.2.0 and 0.3.0-rc.1 ran the same 9 plan runs against the same peers: 0 differences (156 assertions); every v0.1/v0.2 test and positive control passes in the release candidate's real-engine run; all 121 applicable v0.2 mutants still caught; TLS 1.0/1.1 refusal probes still make real handshakes on OpenSSL 3.5 | The comparison covers the bundled plans and the cross-check set-ups, not every user plan; a user plan that relied on a TLS behaviour OpenSSL 3.5 changed could still differ | Acceptable; the release notes tell users to re-run a saved plan before relying on an old result |
| DVT-HAZ-006 false pass on TLS or host name | As in §5, plus revocation checking (DVT-HAZ-012) and per-target TLS settings (`legacy_ciphers`, `old_version_probes`, `move_client_cert`) with safe defaults, each step that used a legacy suite at best a warning | The §5 limit "no CRL or OCSP check" no longer applies, subject to the sources limit above. LibreDVT tests what the target offers to LibreDVT's client and probes, not every client | Acceptable |
| DVT-HAZ-007 secret leakage | As in §5; probe output with session secrets refused (`TestPQProbeWorkerContract`); secret check of the release-candidate artefacts with token forms, private-bearing key lines and EC scalars: 0 hits, planted private material caught | As in §5. The secret check inherited from card L4f gave false positives on public-key-only lines; corrected in the RC copy | Acceptable |
| DVT-HAZ-001…005, -008…-010 | Unchanged controls; their tests and mutants pass on the release candidate | As in §3 and §5 | Acceptable |

**Overall:** with the controls verified as recorded, the residual
risk of using LibreDVT 0.3 for its intended use (verification records for
LibreDCM, including its TLS policy levels, and client interoperability, TLS
and post-quantum readiness audits of lab systems) is acceptable. The
benefit is reproducible evidence of which key exchange and certificate
algorithms a system actually uses, cross-checked against an independent TLS
decoder. The remaining risks depend on the documented scope of every report
(what the target did with LibreDVT's offers in that run, nothing more; no
"quantum-safe" claim), on the operator's revocation setting and sources,
and on the operator rules of §5.

## 7. v0.4 residual risk (approved 2026-12-28)

**Approved by Patrick Mulcahy on 2026-12-28**, the known vulnerabilities included
(decision-log entry 84). Statement for LibreDVT 0.4.0, written 2026-12-28 by Claude
for rc.2. The rows for DVT-HAZ-020 and -021 were added and approved afterwards. Since
rc.2 the program changed in two ways: the known-risks document with its warning, and
the fix for fast rejections. rc.3 and the final build tested both. Evidence:
`evidence/v0.4-final/`, `evidence/v0.4-rc3/`, `evidence/v0.4-rc2/README.md` and
`evidence/v0.4-rc/README.md`. Scope: decision-log entry 79; DVT-HAZ-014 and -018
do not arise in 0.4.0.

| Hazard | Controls verified | What remains | Residual risk |
|---|---|---|---|
| DVT-HAZ-011 false post-quantum claim | As in §6. A refused classical offer counts only when four more offers, with a key share for every classical TLS 1.3 group OpenSSL 3.5 knows, are refused too and a post-quantum probe succeeds afterwards; a rejected client certificate fails the step. 156 runs against Java, DCMTK and faulty test servers and 320 with client certificates: all criteria met; 18 of 18 probes agree with the wire | A server that accepts only a group OpenSSL 3.5 cannot offer is not found. Wrong failures remain: a server that accepts only SecP384r1MLKEM1024, and LibreDCM at `tls_policy: cnsa` (issue #120) | Acceptable; the limits are in the user manual and the conformance statement |
| DVT-HAZ-015 wrong worklist result | Every returned item checked against the keys; DCMTK and Orthanc, wire check with 0 differences; every worklist fault caught | Only the required matching keys are used; a result shows the items the target returned in that run. RAD-5 is the only IHE profile checked | Acceptable |
| DVT-HAZ-016 false pass on MPPS | Refusals, duplicates and changes after the final state tested; servers that accept everything fail; wire and stored files agree | The stored content is not read back, so a server that answers Success and loses the data is not found; the report says so | Acceptable |
| DVT-HAZ-017 test data in a clinical system | `mpps` only against `lab` targets; test IDs always hold a letter; UIDs under a test arc | Depends on the operator classifying the target correctly | Acceptable with the operating rules of §5 |
| DVT-HAZ-019 patient data in the records | Values of a production worklist are dropped in the worker; found in 0 files, control in the lab class found | Attribute names and counts are kept. Dropping the values does not protect the network: without TLS the query carries patient data in the clear (KR-15; added and approved 2026-12-30, decision-log entry 101) | Acceptable |
| DVT-HAZ-013 changed verdicts | 12 plan runs against 0.3.0 rebuilt from its tag: 0 differences. The changes made on purpose are listed in the evidence | The comparison covers the bundled plans, not every user plan | Acceptable; the release notes list the changes |
| DVT-HAZ-006, -007 | As in §6; 0 leaks, planted keys caught | As in §6 | Acceptable |
| DVT-HAZ-001…005, -008…-010, -012 | Unchanged controls; tests pass, all their faults caught | As in §3, §5 and §6 | Acceptable |
| DVT-HAZ-020 known limits not noticed (row added for rc.3, approved 2026-12-28, decision-log entry 90) | Document in the image identical to the approved one; warning after login tested in a real browser on rc.3; the image build stops when the document names another version (`evidence/v0.4-rc3/`) | A user can accept the warning without reading; users of the command line see no warning | Acceptable |
| DVT-HAZ-021 actions not traceable to a person (row added and approved 2026-12-28, decision-log entry 99) | None tested; the gap was confirmed in the code of rc.3 | Within a group that shares the password, nobody can prove who ran, deleted or accepted something | Acceptable for 0.4.0 with this operating rule: one person is responsible for each installation; whoever files a report as a record names the tester, and also files failed runs of the same test; the password is changed when someone leaves. User accounts and an audit trail are the lasting solution |

**Unexplained test failure** (added and approved 2026-12-30, decision-log entry 101): the
engine tests failed once in 76 runs of rc.3. The failing test and the cause are not
known, and a rare fault in LibreDVT is not excluded (`evidence/v0.4-rc3/`, F1).
Accepted as an open point in decision-log entry 89; now also told to users (KR-14).

**Known risks KR-10 and KR-12:** both belong to DVT-HAZ-003. KR-10 is that uploaded files are
stored unencrypted, KR-12 that the web interface uses HTTP without a certificate. Controls:
DVT-SRS-045 (delete), -061 to -063 (login, 127.0.0.1 by default), -066 (warning) and synthetic
data only. The assessment does not change.

**Decisions still open:** entries 17, 21, 22 and 23 of the decision log are interim defaults since
2026-12-01. They apply in 0.4.0 unchanged. Two can affect a result or data: a plain HTTP server that
answers 400 counts as refusing clear text (17), and HTML reports of a user's own plans can hold
up to 64 KiB of a response (21).

**Known vulnerabilities of the base image:** 16 rated HIGH, none with a fix in
Debian 13. Assessed in `cybersecurity.md` (intake of 2026-12-28): the glibc flaw
cannot be reached in the image as shipped, and LibreDVT does not run the other
packages. Accepted, with a new check at each release.
The 180 entries not rated HIGH were not part of this acceptance. They were
assessed and accepted afterwards (decision-log entry 98): `evidence/v0.4-rc3-scan-assessment/`.
The 12 vulnerabilities that are new in the scan of the final build were accepted on
2026-12-30 (entry 103): `evidence/v0.4-final/`.

**Overall:** acceptable for the intended use.
