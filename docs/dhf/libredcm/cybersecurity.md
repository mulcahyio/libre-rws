# LibreDCM cybersecurity file

| | |
|---|---|
| Document | DHF-DCM-SEC |
| Status | **DRAFT for approval** (threat model and architecture views completed 2026-11-10 by Hermes/Claude; seed of 2026-11-09 in Git history) |
| Basis | FD&C Act §524B (cyber device); FDA *Cybersecurity in Medical Devices: QMS Considerations and Content of Premarket Submissions* (Feb 2026); IEC 81001-5-1 (13-122); ANSI/AAMI SW96 (13-131); IHE ITI ATNA |
| Related | `architecture.md`, `risk-management.md` (security risks transferred as HAZ-007, -009, -012), SOP-DEV-QMS-0003 §6.3 (exploitability scale), SOP-DEV-QMS-0010 (vulnerability management, when approved) |

## 1. Why this applies

As part of the Libre RWS PACS, LibreDCM is software that connects to
networks, can reach the internet (S3, LibreKey activation, remote peers) and
could be vulnerable, so it meets the §524B "cyber device" definition. A 510(k)
must include a postmarket vulnerability plan with coordinated disclosure
(`SECURITY.md`), secure development and patching processes (`docs/qms/SDP.md`)
and an SBOM (`generated/sbom.cdx.json`).

## 2. Security architecture views

### 2.1 Global system view and trust boundaries

```mermaid
flowchart LR
  subgraph HN[Hospital network - trust boundary TB1]
    MOD[Modalities] -- "DICOM :11112<br/>TLS optional" --> DCM
    VIEW[Viewers] -- "DICOM Q/R" --> DCM
    DCM -- "C-STORE (C-MOVE)" --> DEST[Remote AEs]
    ADM[Admin / Prometheus] -- "HTTP(S) :8081<br/>bearer token" --> DCM
    WT[Libre WT] -- "control API /control/v1<br/>HTTP(S) :8081, token required" --> DCM
    subgraph HOST[Host / container - TB2]
      DCM[LibreDCM]
      VOL[(Data volume:<br/>index.db, blobs,<br/>licence, ack, TLS key)]
      DCM --- VOL
    end
    DCM -- "SQL" --> PG[(PostgreSQL)]
    DCM -- "NATS" --> BUS[NATS JetStream]
  end
  DCM -- "HTTPS - TB3" --> S3[(S3 / cloud storage)]
  DCM -. "HTTPS activation - TB3<br/>(official builds, optional)" .-> LK[LibreKey server]
  REG[Container registry / GitHub releases - TB4] -- "image, installer" --> HOST
```

| Boundary | What crosses it | Main threats |
|---|---|---|
| TB1 hospital network ↔ LibreDCM | DICOM associations, admin HTTP | Spoofing peers, eavesdropping, malformed input, DoS |
| TB2 host ↔ container/data volume | Files: index, images, licence, acknowledgement, TLS key, admin token | Local tampering, theft of data at rest, ransomware |
| TB3 LibreDCM ↔ internet services | S3 objects, licence activation | Credential theft, MITM, provider outage |
| TB4 supply chain ↔ host | Container images, installer scripts, updates | Tampered images or scripts |

### 2.2 Multi-patient harm view

LibreDCM holds the images of **all** patients of a site, so a single
compromise can affect many patients at once:

| Path to multi-patient harm | Effect | Controls | Gaps |
|---|---|---|---|
| Archive unavailable (ransomware on the host, DoS, storage loss) | Delayed care for every patient whose priors or new studies are needed | Backup command, cluster topology, association limits/timeouts, fuzz-hardened parsers, modalities keep queues | No documented restore test; no immutable/offline backup guidance; no rate limiting |
| Bulk exfiltration of studies (spoofed viewer AE, open admin endpoint, stolen data volume) | Privacy harm to many patients | Allow-list (AE@IP/CIDR), TLS, admin token, audit records of every export | No mutual TLS; AE@IP spoofable on a flat network; no encryption at rest in LibreDCM itself (relies on the storage/OS) |
| Bulk integrity attack (injected or altered images, index tampering) | Wrong-patient or altered images for many patients | Allow-list, audit; compressed data byte-identical; S3 Content-MD5 on upload | No per-object checksum verified on retrieve; index not integrity-protected; ANOM-002 (silent reassignment) |
| Misconfiguration pushed to all nodes (cluster) | Wrong destinations, open access | Reload validation, fail-closed allow-list, empty-env rule | No signed/validated configuration distribution |

### 2.3 Updatability / patchability view

| Item | How it is updated | Who | Time to patch target |
|---|---|---|---|
| LibreDCM binary/image (incl. Go runtime and Go SOUP) | New release image; workstation `LibreDCM.sh/.ps1 upgrade` (backs up the index first, keeps data); cluster rolling restart | Customer admin, from Libre Systems release | Critical/high: 30 days (SECURITY.md draft) |
| Base image OS packages (distroless) | New release with updated pinned digest | Libre Systems | Same |
| Customer-run infrastructure (PostgreSQL, NATS, HAProxy, Docker, host OS) | Customer's own patching | Customer | Customer policy; documented in security notes |
| Configuration | YAML/env + SIGHUP or restart | Customer admin | — |

Releases are announced in GitHub releases with security notes; there is no
automatic update channel (by design: hospitals control change). Release
tags and `SHA256SUMS` are signed with two keys, a hybrid ML-DSA-44 +
Ed25519 key and an RSA-3072 key (issue #71, PQC card L7b,
`docs/qms/release-signing/README.md`); container images are not signed
yet (TM-10).

### 2.4 Security use-case views

| Use case | Actors | Security-relevant flow |
|---|---|---|
| SUC-1 Modality stores a study | Modality, LibreDCM | (TLS handshake) → called-AE check → calling-AE allow-list → C-STORE → durable write → audit `DICOMInstancesTransferred.received` |
| SUC-2 Viewer queries and retrieves | Viewer, LibreDCM, destination | Allow-list → C-FIND (bound SQL parameters) → audit `Query` → C-MOVE only to a configured destination → audit `DICOMInstancesTransferred.exported` with destination and patient IDs |
| SUC-3 Administrator monitors and reloads | Admin | HTTPS + bearer token for `/metrics`, `/version`; SIGHUP reload with validation; licence acknowledgement audited |
| SUC-4 Install / upgrade | Admin, registry | Installer asks TLS and patient-ID options, generates the admin token, verifies health, admin port bound to 127.0.0.1; upgrade backs up the index |
| SUC-5 Licence activation (official builds) | Admin, LibreKey | Licence verified offline: v2 hybrid ML-DSA + ECDSA P-384 signature, both halves checked (DCM-SRS-109); v1 Ed25519 only while a build embeds a v1 key (DCM-SRS-110); Libre Systems signs licence files offline, so online activation may answer "waiting for signature" (DCM-SRS-111); online activation over HTTPS; licence state never affects DICOM |

## 3. Threat model (STRIDE) with risk and traceability

Exploitability (E): H high, M medium, L low, VL very low (SOP-DEV-QMS-0003 §6.3;
mapped to P4/P3/P2/P1). Severity per SOP-DEV-QMS-0003 §6.1. Status: **C**
controlled, **P** partly controlled, **O** open.

| ID | STRIDE | Threat | Asset | E | S | Controls in place (requirement / mechanism) | Verification | Status | Planned / gap | Risk file |
|---|---|---|---|---|---|---|---|---|---|---|
| TM-01 | S | Spoofed modality AE injects wrong-patient images | Integrity of the archive | M | S4 | Called-AE check (DCM-SRS-014); allow-list AE@IP/CIDR, fails closed (-015); audit (-040) | `TestWrongCalledAERejected`, `TestAllowListEndToEnd`, `TestAuditRecords` | P | Mutual TLS (DCM-SRS-044); per-peer permissions | HAZ-007 |
| TM-02 | S/I | Spoofed viewer AE pulls studies | PHI | M | S4 | Allow-list; C-MOVE only to configured destinations (-011, -013); export audit | `TestEndToEnd` (A801), `TestParseRemoteAEs`, `TestAuditRecords` | P | Mutual TLS; per-peer retrieve permission | HAZ-007, HAZ-009 |
| TM-03 | I | Eavesdropping on DICOM traffic | PHI | M | S4 | DICOM TLS ≥ 1.2 when configured (-043); installer offers self-signed or own certificate | `TestDICOMListenerTLSOnly` | P | TLS on by default; TLS on C-MOVE outbound associations (not supported today) | HAZ-009 |
| TM-04 | T | Tampering with stored objects or the index on the data volume | Image integrity | L | S4 | Host/volume access control (customer); S3 Content-MD5 on upload (-005) | `TestStoreContract` | P | Store a checksum per object and verify on retrieve; immutable storage option | HAZ-003 |
| TM-05 | R | Accesses not traceable / audit records altered | Accountability | M | S2 | Structured audit records for store, query, export, rejection, licence acknowledgement (-040, -061) | `TestAuditRecords`, licensing tests | P | ATNA syslog over TLS (-045), NTP guidance, forwarding to a protected collector | HAZ-008 |
| TM-06 | I | Disclosure via admin API, readiness details or logs | PHI, configuration | M | S3 | Bearer token for `/metrics`, `/version`; `/readyz` hides details; token file fails closed (-041); HTTPS (-042); patient-ID omission (-032); admin bound to 127.0.0.1 by the workstation installer | `TestAdminToken*`, `TestOmitPatientID`, `TestGenCert` | P | User accounts/RBAC (Libre WT); log redaction review | HAZ-009 |
| TM-07 | D | Association floods, slow peers, huge objects | Availability | H | S3 | `max_associations`, handshake and idle timeouts, PDU limit, streaming C-MOVE, `get_max_bytes`; after a rejection LibreDCM waits for the peer's close at most 10 s (ARTIM, issue #62), below the 30 s handshake timeout, so a rejected peer holds a connection no longer than a silent one can; late data capped at 64 KiB; shutdown does not wait | gonetdicom limit tests; `ae/artim_test.go`; `TestGracefulShutdown` | P | Per-peer rate limits; object size limit; free-disk alerting | HAZ-004 |
| TM-08 | D/T | Malformed DICOM or identifiers crash the parser, exhaust memory or corrupt output | Availability, integrity | H | S3 | Bounds-checked decoders (uint64 length checks); Part 10 guard (-018); fuzzing in CI (seed corpora) and before release | Fuzz targets (§7), `TestPart10RefusesUnencodableMeta` | C | Keep fuzzing; add more targets as code grows | HAZ-004, HAZ-003 |
| TM-09 | E/T | Known vulnerability in a dependency or the Go runtime exploited | All | M | S4 | govulncheck in CI; Trivy image scan of OS packages (blocking, justified exceptions expire); SBOM; pinned versions; gosec (blocking); quarterly review | CI `verify` and `image-scan` jobs; tool validation (positive controls) | C | Weekly scheduled scans | HAZ-012 |
| TM-10 | T | Tampered image, installer or release (supply chain) | All | L | S4 | Base images pinned by digest; release checksums (SHA256SUMS) on GitHub releases; protected tags; signed tags and SHA256SUMS (hybrid ML-DSA-44 + Ed25519 and RSA-3072, issue #71) | Release record; `scripts/qms/release-verify-signatures.sh` | P | Signed container images, provenance | HAZ-012 |
| TM-11 | D | Ransomware encrypts the host and archive | Availability | M | S3 | `-backup` (index snapshot while running); S3 option with versioning | `TestBackupWhileWriting` | P | Documented, tested restore; immutable/offline backup guidance | HAZ-001, HAZ-004 |
| TM-12 | E | Injection through query keys (SQL) | Index integrity, PHI | L | S4 | Column names from a fixed table; values always bound parameters | `TestConformance`, C-FIND fuzzers (no query error for any parsed identifier) | C | — | HAZ-002 |
| TM-13 | T | Path traversal through storage keys | Host files | L | S3 | Keys built from UIDs; `FS.path` rejects `..` and anchors under the root; S3 key check | `TestStoreContract` | C | — | HAZ-003 |
| TM-14 | S/T | Stolen or guessed admin token | Configuration, metrics | M | S2 | Token generated by the installer; constant-time compare; token file option | `TestAdminToken*` | P | Rotation guidance; per-user auth (Libre WT) | HAZ-009 |
| TM-15 | T | Forged licence acknowledgement or licence file | Licence enforcement only | M | S1 | Signed licences: v2 hybrid ML-DSA + ECDSA P-384, both halves must verify (DCM-SRS-109); v1 Ed25519 files only while a build embeds a v1 key, with an admin notice (DCM-SRS-110); signing keys held offline by Libre Systems; acknowledgement audited; licensing cannot affect DICOM (-058) | Licensing tests, `TestGatewayHasNoLicenseDependency` | C | — (commercial, not safety) | HAZ-010 |
| TM-16 | I/T | Credentials for S3, PostgreSQL or NATS exposed in config or environment | Data at rest/in transit | M | S4 | Env/file configuration; admin token file option | — | O | Secrets-file support for all credentials; TLS guidance for PostgreSQL/NATS | HAZ-009 |
| TM-17 | T | Peer sends instances whose Patient ID conflicts with an existing study (deliberate or accidental) | Patient association | M | S4 | Conflict detection in the index transaction; existing associations never change; held under own key, hidden by default; audit + metrics (DCM-SRS-070–076) | `TestUpsertNeverReassignsStudy`, `TestConcurrentFirstRegistration`, `TestConflict*` | C | IHE PIR to reconcile from ADT | HAZ-013 |
| TM-18 | T/E | Misuse of the control API to rewrite patient identity on stored images (stolen admin token, CSRF through Libre WT, compromised Libre WT) | Patient association, image integrity | M | S4 | Control endpoints refused unless an admin token is configured and presented (stricter than `/metrics`); JSON bodies only, unknown fields refused, 64 KiB limit; resolve needs action + operator + reason + `confirm`; audit with operator; previous values kept in each object (DCM-SRS-077–079); Libre WT: per-user accounts, roles, CSRF tokens (WT-SRS) | `TestControlRequiresToken`, `TestControlAPI`, `TestResolveValidation` | P | Operator identity is asserted by Libre WT (shared token, no per-user auth on LibreDCM); mutual TLS between Libre WT and LibreDCM; token rotation | HAZ-014, HAZ-009 |
| TM-36 | I | *Harvest now, decrypt later:* TLS traffic carrying patient data is recorded today and decrypted once a quantum computer can break its classical key exchange (intake VULN-2026-001; added 2026-12-18, issue #89) | PHI, which an archive keeps for years | L | S4 | DICOM listener and control API: TLS policy levels offer hybrid ML-KEM groups first; the default `pq-preferred` accepts P-384 as its only classical group; per-calling-AE levels; a bad setting stops start-up; every connection's group logged, audited and counted (DCM-SRS-104–108; §5d) | `TestDICOMTLSPolicyLevels`, `TestDICOMTLSPolicyPerAE`, `TestDICOMTLSPolicyLooserAE`, `TestAdminTLSPolicyDefault`; mutation check and DCMTK/OpenSSL interop (`evidence/pqc-l2-tls-policy/`) | P | Classical connections (P-384, and x25519/P-256 at `compatible`) stay recordable; TLS itself is optional (TM-03); outgoing C-MOVE has no TLS; LibreDCM's own clients use Go's default list (card L2b); Libre WT ↔ LibreDCM (card L5, TM-30); encryption at rest is left to the platform | HAZ-009 |
| TM-37 | S/T/I | A classical weakness in 256-bit elliptic curves (NSA advisory, intake VULN-2026-001): key exchange on x25519 or P-256 broken, or P-256/Ed25519 signatures forged (certificates, licence files, releases) (added 2026-12-18, issue #89) | PHI; licence enforcement; release integrity | L | S4 | No new P-256, X25519-only or Ed25519 design (SDP §4.2 rule 1), checked in CI by `cbom.py --check` against the cryptography inventory; x25519/P-256 groups accepted only at `compatible` (DCM-SRS-104, -105); `-gen-cert` makes P-384 or RSA-3072 keys only (DCM-SRS-103); licence v2 composite ML-DSA + ECDSA P-384, both halves must verify (DCM-SRS-109); releases signed with a hybrid ML-DSA-44 + Ed25519 key and RSA-3072 (TM-10) | CI `cbom.py --check`; `TestDICOMTLSPolicyLevels`; `TestGenCertKeyTypes`, `TestGenCertRefusesOtherKeyTypes`; LibreKey `TestVerifyRejectsV2`, `TestCompositeKAT` (mutation check 31/31, private LibreKey repository); `release-verify-signatures.sh` | P | Go's default groups in LibreDCM's clients and Libre WT (flagged-accepted assets A06/A07; cards L2b, L5); certificates made before issue #56 stay P-256 until replaced; v1 Ed25519 licence files verify until the v1 cut-off (DCM-SRS-110); official builds embed the v2 licence keys only after the key ceremony | HAZ-009, HAZ-012, HAZ-010 |

All threats with possible patient harm are carried into `risk-management.md`
(HAZ-003, -004, -007, -008, -009, -012, -013, -014); the security risk is evaluated
there with the common matrix.

## 3a. Planned control API v1 extension: threats (Draft, issue #20, 2026-11-14)

**DRAFT for approval.** Contract: `control-api-v1.md`. A row stays **O**
(open) until the implementing pull request adds the verification. TM-19 and
TM-20 are verified by the read-only endpoints (card WT-0.2/2, 2026-11-14).
TM-23, TM-25, TM-26, TM-28 and TM-29 are verified by the action endpoints
(card WT-0.2/3, 2026-11-14). TM-21, TM-22, TM-24 and TM-27 are verified by
the study query, the send and the configuration edit (card WT-0.2/4,
2026-11-16). TM-30 is open (its second control is in Libre WT). TM-31 and
TM-32 were found while building the actions, TM-33 to TM-35 while building
card WT-0.2/4. Same scales as §3.

| ID | STRIDE | Threat | Asset | E | S | Planned controls (Draft requirement / mechanism) | Planned verification | Status | Gap that stays | Risk file |
|---|---|---|---|---|---|---|---|---|---|---|
| TM-19 | I | Configuration endpoint returns secrets (S3 keys, database password, admin token, TLS key, licence key) | Credentials, then all data | M | S4 | Redaction from a list of safe settings, unknown settings hidden; DSN and URL reduced to host; error texts without secrets (DCM-SRS-082, -080) | `TestNoSecretInAnyResponse` (every endpoint × every secret, also secrets planted in log lines, audit records, readiness errors and query values), `TestConfigRedaction`, `TestViewSettingRules` (unlisted setting redacted), `TestScrub`, `TestControlReadOnlyWiring` (real wiring, secrets from file and environment); mutation-checked (card WT-0.2/2) | C | A secret shorter than 4 characters is not replaced by value (allow-list and URL rules still apply) | HAZ-009 |
| TM-20 | I | Audit and log endpoints widen access to patient data | PHI | M | S3 | Same records as the log, no added fields; patient-ID omission honoured; fixed-size buffers; token required (DCM-SRS-084, -085) | `TestAuditRingHonoursPatientIDOmission` (real gateway, omission on and off), `TestLogBufferIsBounded`, `TestAuditFiltersAndBounds`, `TestLogFiltersAndBounds`, `TestRingRoutingAndContent`, `TestReadOnlyEndpointsRequireToken`; mutation-checked (card WT-0.2/2) | C | Log lines hold what LibreDCM logs today (a conflict warning may name a Patient ID) | HAZ-009 |
| TM-21 | T/E | Stolen admin token used to open the allow-list or redirect C-MOVE destinations | Archive integrity, PHI | M | S4 | Token required; only two settings editable; weakening changes need an acknowledged warning; audit record `SecurityAlert.configuration-changed`; previous version kept (DCM-SRS-093…095, -086) | Reload part (card WT-0.2/3): `TestReloadWarningsMustBeAcknowledged`, `TestReloadRefusesAStalePlan`, `TestReloadPlanAndApply` (confirmation, digest, audit record), `TestControlActionsWiring`; mutation-checked. Configuration edit (card WT-0.2/4): `TestConfigEditRefusesEverythingElse` (no other setting can be changed: TLS, audit log and conflict policy stay out of reach), `TestConfigEditWarnings`, `TestConfigEditPlanAndApply` (audit record with operator, difference and digests), `TestConfigRollback`, `TestOverlayFileHoldsOnlyLiveSettings`, `TestControlDataAndConfigWiring`; mutation-checked | C | The token is one shared secret; no per-user authentication on LibreDCM; rotation guidance | HAZ-015, HAZ-007 |
| TM-22 | I/E | Stolen admin token used to send studies out | PHI | M | S4 | Send only to configured destinations (no free address), so data can leave only towards systems the site configured; plan, confirm, audit (DCM-SRS-092) | `TestSendPlanAndSend` and `TestSendRefusals` (unknown destination refused; no address field), `TestSendPlanThenApply` (audit record with operator, destination name and address, study, patient), `TestSendOneAtATime` and the 5000-instance limit (rate of leaving data is bounded), `TestControlDataAndConfigWiring`; mutation-checked (card WT-0.2/4) | C | An attacker who can also edit destinations (TM-21) can combine both; both steps are audited | HAZ-016 |
| TM-23 | T | Path traversal or overwrite through the backup endpoint | Host files, index | L | S3 | No path in the request; directory from the node's configuration; name made by LibreDCM from a sanitised node ID; exclusive create (`O_EXCL`), which also refuses a symbolic link; second check that the file is inside the directory; mode 0600 (DCM-SRS-090) | `TestBackupAcceptsNoPathFromTheClient` (11 field names × 6 path values refused as unknown; query string and header ignored; 9 hostile node IDs stay inside the directory), `TestBackupRefusals` (existing file and symbolic links not written), `TestBackupListAndNoDownloadOrDelete`, `TestControlActionsWiring`; mutation-checked (card WT-0.2/3) | C | — | HAZ-001 |
| TM-24 | D | Disk filled with backups; node loaded with queries, sends or log reads | Availability | M | S3 | Free-space check; one backup and one send at a time; bounded and paged results; timeouts (DCM-SRS-090, -096) | Backup part (card WT-0.2/3): `TestBackupRefusals` (free space too low or unreadable, second backup refused), `TestBackupTimeout`, `TestActionInProgressAndBoundedMemory` (at most 1000 remembered request IDs), `TestEchoConcurrencyLimit`; mutation-checked. Query and send bounds (card WT-0.2/4): `TestStudiesPagingAndBounds` (200 rows per page, 10 000 rows deep, 20 keys, 256 bytes per value), `TestStudiesConcurrencyLimit` (four at once), `TestSendOneAtATime`, `TestSendPlanAndSend` (instance limit), `TestQueryIndexMatchesCFind` (no listing without a key); mutation-checked | C | No automatic removal of old backups (deliberate). A token holder can fill the request-ID table (1000 actions in 10 minutes) and so block further actions for up to 10 minutes; DICOM services are not affected | HAZ-004 |
| TM-25 | E | C-ECHO test used to scan the hospital network from the LibreDCM host (server-side request forgery) | Other hosts | M | S2 | Token required; DICOM association for Verification only; answer reduced to success or a failed stage with a fixed text; host, port and AE title validated; 15 s timeout; at most two tests at once; audited with target (DCM-SRS-087). Libre WT lets only Admin enter a free address | `TestEchoAction` (no peer or system text in the response or the audit record), `TestEchoRefusesUnknownAndMalformedTargets`, `TestEchoConcurrencyLimit`, `TestDICOMEchoProposesVerificationOnlyAndNamesTheStage` (bytes on the wire: one presentation context, Verification), `TestControlActionsWiring` (real listener); mutation-checked (card WT-0.2/3) | C | A token holder can learn whether a port answers at an address (stage and timing). With `tls: true` the peer certificate is not checked (a reachability test; the response says so) | HAZ-012 |
| TM-26 | S/R | Operator name in an action is false | Accountability | M | S2 | Operator and reason required; request ID; audit on both sides (DCM-SRS-086); Libre WT sends the logged-in user | `TestActionsRequireTokenOperatorReasonAndRequestID`, `TestActionAuditRecords` (two records with operator, reason, request ID; control characters removed; written at every log level), `TestActionNotDoneWhenAuditCannotBeWritten`; mutation-checked (card WT-0.2/3) | C | LibreDCM cannot verify the name (shared token) | HAZ-008 |
| TM-27 | T | Replay or double submit of an action (send twice, apply an old plan) | Data flow, configuration | M | S3 | Request ID remembered for 10 minutes; plan digest must match the present state (DCM-SRS-086, -092, -093) | Request ID and reload plan (card WT-0.2/3): `TestActionRequestIDIsRememberedForTenMinutes`, `TestActionInProgressAndBoundedMemory`, `TestReloadRefusesAStalePlan`; mutation-checked. Send and configuration edit (card WT-0.2/4): `TestSendPlanThenApply` (a repeated request sends once; a stale or foreign digest sends nothing), `TestConfigEditPlanAndApply` (a repeated request writes once; the digest of a reload plan or of another edit is refused); mutation-checked | C | The table of request IDs is in memory: a repeat after a restart of the node acts again | HAZ-015, HAZ-016 |
| TM-28 | T | Forged or wrong licence installed through the API; licence key captured | Licence enforcement only | M | S1 | Signed licences (v2 hybrid ML-DSA + ECDSA P-384, DCM-SRS-109; v1 Ed25519 until the v1 cut-off) checked by the existing code; invalid licence refused and the old one kept; key never logged or returned in full; licensing cannot affect DICOM (DCM-SRS-089, -058) | `TestLicenceEndpointsWithRealLicensing` (7 invalid licences refused through the real licensing code, licence file on disk unchanged; failed activation changes nothing), `TestLicenceActionsAndKeySecrecy` (responses, audit records and log lines searched for the key), `TestDetailForControlAPI`, `TestGatewayHasNoLicenseDependency` (now also refuses the control package), `TestControlActionsWiring` (C-ECHO to the node works during and after failed licence actions; source and official builds); mutation-checked (card WT-0.2/3) | C | The activation request text holds the key by design (it is what the portal needs); it is returned once and not kept | HAZ-010 |
| TM-29 | T | Action reaches another node than the administrator meant (load balancer in front of the admin port, changed DNS, reused address) | Configuration of the wrong node | M | S3 | Node ID and AE title in every response; expected identity checked on every state change (DCM-SRS-097); guidance: connect Libre WT to each node's admin port directly, not through a load balancer | `TestActionsRefuseWrongInstance` (7 action endpoints and the reload plan × 4 wrong identities: 409, nothing done, audited), `TestConflictEndpointsRefuseWrongInstance` (conflict plan and resolve), `TestControlActionsWiring`; mutation-checked (card WT-0.2/3) | C | — | HAZ-015 |
| TM-30 | I | Token and data in clear text between Libre WT and LibreDCM | Admin token, PHI | M | S4 | Admin HTTPS when a certificate is configured (DCM-SRS-042); Libre WT warns on plain HTTP to a non-loopback address (WT-SRS-036) | Existing `TestGenCert`; Libre WT test | O | HTTPS is optional; mutual TLS not available | HAZ-009 |
| TM-31 | I | The error text of a refused reload quotes the configuration (file path, line, the offending value) and so shows a secret that was just typed into a broken file | Credentials | L | S4 | The response and the audit record pass the secret filter: values the node runs with, URL user info and `password=`/`token=` pairs are removed (DCM-SRS-082); token required | `TestActionResponsesNeverLeakSecrets` (secrets planted in a reload error, a C-ECHO error and a licence error; responses and audit records searched); mutation-checked (card WT-0.2/3) | P | A secret that is new in the broken file, is not in a URL and is not written as `key=value` is not known to the filter. The YAML loader reports line numbers, not values, for syntax errors | HAZ-009 |
| TM-32 | R | An action is done but its outcome is not in the audit trail (the log sink fails between the two records) | Accountability | L | S2 | Two records per action; the first is written before the action and refuses the action when it fails; the response says when the second could not be written (DCM-SRS-086) | `TestActionNotDoneWhenAuditCannotBeWritten`, `TestActionAuditRecords`; mutation-checked (card WT-0.2/3) | C | The start record exists; the outcome is then only in the response | HAZ-008 |
| TM-33 | T/E | The overlay file is changed on the host, or a stolen token leaves a change in it that survives restarts and edits of `config.yaml` | Allow-list, destinations | L | S4 | The overlay can hold the two live settings only: any other key refuses the file as a whole, so it cannot turn off TLS, the audit log or the conflict policy or change the token (DCM-SRS-093); mode 0600 in the node's data folder; every change through the API is audited with the difference; the views name `overlay` as the source of a setting; `config/history` shows who wrote the current version | `TestOverlayFileHoldsOnlyLiveSettings`, `TestOverlayEditReloadRestartAndRollback` (mode, history), `TestConfigEditPlanAndApply` (sources); mutation-checked (card WT-0.2/4) | C | Someone with write access to the data folder can change the two settings without an audit record, as they can change `config.yaml`; the next reload or restart applies it. Host access is outside LibreDCM's control | HAZ-015, HAZ-007 |
| TM-34 | I | A stolen admin token is used to search for patients, or query values (patient names) end up in logs | PHI | M | S3 | Token required; no listing without a matching key; 200 rows per page; every query audited with the operator name it sent, the keys and the number of rows; LibreDCM writes the values to that record only and has no access log (DCM-SRS-091) | `TestStudiesAuditAndLogSecrecy`, `TestStudiesNeedTokenAndOperator`, `TestStudiesPagingAndBounds`, `TestStudiesHideHeldConflictInstances`; mutation-checked (card WT-0.2/4) | C | The search widens what the token can read: before, patient data needed a DICOM association from an allowed AE. The values travel in the URL: a reverse proxy in front of the admin port would log them (guidance: connect Libre WT to the admin port directly, with HTTPS). The operator name is asserted (TM-26) | HAZ-009 |
| TM-35 | T | Crafted values in a configuration edit (AE titles or host names with line breaks, YAML syntax, path elements) corrupt the overlay file or inject settings | Configuration | L | S3 | Values are validated before anything is written (AE title: 1 to 16 printable characters; host: letters, digits, `.`, `-`, `_`, or an IP address; port 1 to 65535); the file is written by a YAML encoder, parsed again strictly before it replaces the old one, and what the loader read back is compared with what was validated (DCM-SRS-093) | `TestValidateRemoteAE`, `TestConfigEditRefusesEverythingElse` (19 invalid values), `TestOverlayFileHoldsOnlyLiveSettings` (an operator name with quotes, a line break and `#` reads back unchanged), `TestOverlayFailedChangeLeavesEverythingAsItWas` (other content written: refused and put back); mutation-checked (card WT-0.2/4) | C | — | HAZ-015 |

## 3b. DICOM identification and UID root (issue #30, 2026-11-18)

| Topic | Assessment |
|---|---|
| What changed | LibreDCM sends its own Implementation Class UID and Version Name (`1.3.6.1.4.1.67686.1.1.1.<major>.<minor>`, `LIBREDCM_<major>_<minor>`) instead of gonetdicom's, in associations and Part 10 File Meta (DCM-SRS-098). A UID generator package exists but no product uses it yet (DCM-SRS-099) |
| Information disclosure | The values name the product and its minor version. They appear only in an A-ASSOCIATE-AC (a peer the allow-list rejected gets an A-ASSOCIATE-RJ, which carries no user information) and in stored files. Before, the library and a fixed version were disclosed in the same places. No new exposure of patient data or secrets. Accepted: DICOM requires the values (PS3.7 D.3.3.2) and the conformance statement will publish them |
| Spoofing | Any DICOM peer can claim any Implementation Class UID; LibreDCM makes no decision on a peer's values. Unchanged |
| Generator state file | Holds only a random site number and a time mark; written atomically with mode 0600. A damaged file stops the generator rather than risk repeated UIDs. Not used by any product yet |
| New attack surface | None: no new port, endpoint, setting, credential or dependency |
| Change 2026-12-01 (issue #44) | Development builds (no release version) now send `LIBREDCM_DEV` instead of `LIBREDCM_0_0`; the Class UID stays `…1.1.1.0.0` (DCM-SRS-102 replaces DCM-SRS-098; Patrick Mulcahy's decision 2, `docs/dhf/libredvt/decision-log.md`). It reveals only that a peer talks to a development build, which `…0.0` already showed. No new attack surface. The generator `<site>` rule is under evaluation (decision 4); no product uses the generator yet |

## 4. FDA security control categories (Appendix 1 of the 2026 guidance)

| Category | LibreDCM today | Gap |
|---|---|---|
| Authentication | Peer: called/calling AE titles and IP/CIDR; admin: bearer token | No cryptographic peer authentication (mTLS); no individual admin accounts |
| Authorization | Destination table for C-MOVE; allow-list | No per-peer permissions (store vs. query vs. retrieve) |
| Cryptography | TLS ≥ 1.2 for DICOM and admin (Go crypto/tls) with policy levels, hybrid ML-KEM groups first (§5d); licences signed with composite ML-DSA + ECDSA P-384 (v1 Ed25519 until the cut-off); S3 over HTTPS; cryptography inventory and CBOM checked in CI (§5c); how algorithms are changed: §5e | TLS optional; outbound C-MOVE without TLS; LibreDCM's clients on Go's default groups (card L2b); no encryption at rest in LibreDCM |
| Code, data and execution integrity | Memory-safe language; pinned digests; protected and signed tags; byte-identical storage; Part 10 guard | Unsigned container images; no per-object checksum on retrieve |
| Confidentiality | TLS; patient-ID omission in events/audit; admin token; no PHI in the repository | Encryption at rest is delegated to the platform (must be documented for customers) |
| Event detection and logging | Structured audit records (PS3.15 A.5 names); metrics; rejected associations counted | No ATNA syslog/TLS; no alert rules shipped |
| Resiliency and recovery | Cluster topology; outbox; graceful shutdown never acknowledges unstored data; backup command | No tested restore procedure; durability gaps ANOM-003/004 |
| Firmware/software updates | Versioned releases with SBOM, CBOM and checksums; signed tags and `SHA256SUMS` (hybrid ML-DSA-44 + Ed25519 and RSA-3072); upgrade command with index backup | Container images not signed; no update notification channel beyond GitHub releases |

## 5. Baseline scan results (2026-11-09, branch `qms/foundation`)

`govulncheck` v1.9.0 against `./...` with Go 1.26.9:

| Finding | Component | Reachable from LibreDCM code? | Fix |
|---|---|---|---|
| GO-2026-6809 (crypto/x509: distrust compromised intermediate certificates) | Go standard library 1.26.9 | **Yes** (trace via blob storage I/O) | Build with Go **1.26.10** or later (done in 0.2.0-beta.1) |
| GO-2026-6866, GO-2026-6860 | golang.org/x/net v0.60.0 | No (module required, vulnerable code not called) | Upgrade to v0.62.0 |
| GO-2026-6865 | github.com/klauspost/compress v1.20.0 | No | Upgrade to v1.20.2 |
| GO-2026-5932 | golang.org/x/crypto v0.57.0 | No | Upgrade when a tagged release containing the fix exists |

SBOM: CycloneDX 1.x, 49 components, `generated/sbom.cdx.json` (cyclonedx-gomod v1.12.0). One component without a detected licence: `github.com/tinylib/msgp` v1.6.4 (check by hand).

## 5a. Container image scan (Trivy 0.76.2, added 2026-11-10)

CI job `image-scan` builds the release image and scans it. OS packages with a
fixed HIGH/CRITICAL vulnerability **block** the build unless justified in
`.trivyignore.yaml`, where every entry has a reason and an expiry date. Go
libraries in the binary are reported only: govulncheck (with reachability)
is the gate for them.

First scan, 2026-11-10 (`gcr.io/distroless/base-debian12:nonroot` digest
`7f0c72cd…`, also the newest published build that day):

| Finding | Verdict |
|---|---|
| CVE-2026-84782, libssl3 3.0.20 (HIGH, fixed in 3.0.22) | Not reachable: the binary does not load libssl (checked: it references only libc, libdl, libm, libpthread, libgcc_s, libstdc++ and the codec libraries), and the flaw is in DTLS. Accepted until 2026-12-15 or the next base-image update |
| 40 OS findings below HIGH | Report only (CI artifact) |
| Go binary: GO-2026-5932 (x/crypto openpgp), CVE-2026-78661 / -97045 (x/net/html) | Same as govulncheck §5: modules required but vulnerable code not called; upgrades planned |

Checks: without the ignore entry, and with an expired entry, the blocking
step fails (rc 1); with it, rc 0.

Scan of 2026-12-11 (issue #51; same base digest `7f0c72cd…`, still the newest
published build that day):

| Finding | Verdict |
|---|---|
| CVE-2026-136270, libc6 2.36-9+deb12u14 (HIGH, fixed in deb12u15): privilege escalation in AT_SECURE programs through `OUTPUT_CHARSET` | Not reachable: AT_SECURE applies only when a setuid, setgid or file-capability program is executed; the image contains no setuid or setgid file (`docker export … \| tar -tv`: 0) and runs only the `libredcm` binary as the nonroot user. Time-limited exception in `.trivyignore.yaml`, expires 2027-01-11, **approved by Patrick Mulcahy 2026-12-12** |
| Go standard library GO-2026-7037, -7039, -7049, -7051, -7052 | Fixed: build stage on go1.26.12, `golang.org/x/net` v0.64.0 (govulncheck §5 gate) |
| Go binary: CVE-2026-116591, `github.com/klauspost/compress` v1.20.0 (zstd DoS, HIGH; report-only scan) | Not called (govulncheck); upgraded to v1.20.2 anyway. After the change govulncheck reports "No vulnerabilities found" |
| Negative control | With only the libssl3 entry in the ignore file the blocking step fails on CVE-2026-136270 (rc 1); with the new entry rc 0 |
| CVE-2026-84782 (libssl3) entry | Re-assessed 2026-12-12: no fixed distroless digest (newest still `7f0c72cd…`); `/LibreDCM` needs only `libdl.so.2`, `libpthread.so.0`, `libc.so.6` (`readelf -d`) and has no libssl/libcrypto reference. Expiry extended from 2026-12-15 to 2027-01-11, **approved by Patrick Mulcahy 2026-12-12** |

## 5b. Self-signed certificate key type (issue #56, 2026-12-12, PQC plan item L3)

After the NSA advisory of 2026-12-02 (intake VULN-2026-001) and the SDP §4.2
cryptography rule, `-gen-cert` no longer creates ECDSA P-256 keys:

| | Before | Now (DCM-SRS-103) |
|---|---|---|
| Default | ECDSA P-256, ECDSA-SHA256 | ECDSA **P-384**, ECDSA-SHA384 |
| Option | none | `-gen-cert-key rsa3072`: RSA-3072, SHA384-RSA |
| Other values | n/a | refused before anything is written (also with an existing certificate and `-gen-cert-force`) |

Existing installations keep their certificate (re-running the installer
never replaces it, DCM-SRS-042), so peers that pinned it keep working. To
move an existing install to P-384, run `libredcm -gen-cert DIR
-gen-cert-force` and give peers the new certificate. Verified by
`TestGenCertKeyTypes` (key, curve or size, signature algorithm,
self-signature, a TLS 1.3 handshake with the certificate as the only root)
and `TestGenCertRefusesOtherKeyTypes`; mutation check 6 of 6 killed
(`evidence/pqc-l3/mutation.log`); DICOM TLS interoperability with DCMTK for
both key types in `evidence/pqc-l3/`. The negotiated key-exchange group is
unchanged by this card (TLS policy levels come with item L2).

## 5c. Cryptographic bill of materials (issue #79, 2026-12-15, PQC plan item L1, DRAFT for approval)

LibreDCM's cryptographic assets, and where the code uses them, are listed
in [`docs/qms/cryptography-inventory.md`](../../qms/cryptography-inventory.md).
CI checks that list against the code (`scripts/qms/cbom.py --check`) and
publishes `cbom-libredcm.cdx.json` (CycloneDX 1.6) with the SBOM. LibreDCM's
flagged uses are:

- the classical TLS groups X25519 and P-256. The DICOM listener and the
  control API accept them only at the TLS policy level `compatible` (section
  5d). LibreDCM's clients (NATS, PostgreSQL, S3, the C-ECHO test) keep Go's
  default list until card L2b (assets A06/A07);
- the LibreKey licence client's Ed25519 verification of v1 licence files
  (A11), kept only while a build embeds a v1 key. New licence files are v2,
  signed with composite ML-DSA + ECDSA P-384 (A21, A22; issue #84, cards
  L6a/L6b, DCM-SRS-109, -110). Licensing never affects DICOM services
  (HAZ-010).

No new flagged use can be merged without a Flagged-uses row and a risk
assessment in the PR (SDP §4.2 rule 7).

## 5d. TLS policy levels (issue #81, 2026-12-15, PQC plan item L2, DRAFT for approval)

**Threat.** Two threats drive the levels:

- *Harvest now, decrypt later:* an attacker records DICOM traffic today
  and decrypts it once a quantum computer can break the classical key
  exchange.
- A classical weakness in 256-bit elliptic curves (NSA advisory, intake
  VULN-2026-001).

**Control.** The DICOM listener and the control API apply a TLS policy
level (DCM-SRS-104, -105):

- Hybrid ML-KEM groups are offered first at every level.
- The default `pq-preferred` accepts classical P-384 only, as a logged
  fallback. That keeps TLS 1.2 for DICOM PS3.15 B.12/B.13 requestors.
- `compatible` also accepts x25519 and P-256 for old modalities (SDP §4.2
  rule 1).
- `pq-required` and `cnsa` refuse every classical group and TLS 1.2.
- A calling AE can get its own level at association time, stricter or
  looser (DCM-SRS-106). A looser level lets one old modality use x25519 or
  P-256 without lowering the whole node.
- A bad setting stops LibreDCM from starting (DCM-SRS-107).
- Every connection's group is logged, audited and counted, so a classical
  fallback is visible (DCM-SRS-108).

**Residual risk.**

- With a looser per-AE level, a requestor that can meet only that level
  completes the handshake (requestors that can meet `tls_policy` still get
  it). Without the exception it is rejected at association time, after sending only its A-ASSOCIATE-RQ (AE titles, no patient data)
  over the weaker connection. Calling AE titles are not authenticated
  (client certificates, DCM-SRS-044, are Draft), so a device that claims an
  excepted AE title gets that AE's level; the allow-list by address
  (`allowed_aes` with an address part) narrows this.
- Classical connections (P-384, and x25519/P-256 at `compatible`) can still
  be recorded today and decrypted later. They are visible in the logs and
  in `libre_tls_connections_total{class="classical"}`, so a site can find
  which modalities need upgrading.
- Not covered yet:
  - outgoing C-MOVE associations (no TLS);
  - LibreDCM's clients (card L2b);
  - Libre WT (card L5);
  - client certificates (DCM-SRS-044).
- Go's TLS 1.3 client cannot restrict its cipher suites, so a Go client
  (Libre WT) cannot meet `cnsa`. Keep `admin.tls_policy` at `pq-required`
  on a `cnsa` site.

## 5e. Cryptographic agility (premarket narrative; issue #89, PQC plan item L8, DRAFT for approval)

**Why.** The quantum threat (TM-36) and the advisory on 256-bit curves
(TM-37) mean LibreDCM must be able to change its algorithms during its
life without a redesign. The FDA's 2026 premarket cybersecurity guidance
asks for cryptography controls, updateability, third-party component
management and an SBOM; it sets no post-quantum deadline and does not
require a cryptographic bill of materials (research note of 2026-12-03,
LS-PQC-PLAN-001). This section describes how LibreDCM changes its
cryptography and what limits that has.

| Step | How LibreDCM does it | Where |
|---|---|---|
| Know what is used | Every cryptographic asset and every use of a flagged algorithm is listed; CI fails when the code and the list disagree; one CycloneDX 1.6 CBOM per product is published with the SBOM; the OpenSSL in each image is recorded | `docs/qms/cryptography-inventory.md`, `scripts/qms/cbom.py` (§5c) |
| Decide in one place | Rules for new designs: hybrid post-quantum first, then P-384 or RSA-3072; no new P-256, X25519-only or Ed25519 | SDP §4.2 |
| Change TLS without a rebuild | Key-exchange groups and TLS versions come from named policy levels in one package; a site moves a node, or a single calling AE, to another level in its configuration; a bad setting stops start-up | `platform/tlspolicy`, DCM-SRS-104–107 (§5d) |
| See what is negotiated | The group, version and cipher of every TLS connection are logged, audited and counted, so a site can tell when it is safe to move to a stricter level | DCM-SRS-108; `libre_tls_connections_total` |
| Add or remove an algorithm | A code change in the policy package or licence verifier, with SRS rows, tests, a mutation check, interoperability evidence and an update of the Conformance Statement (§11.2.5) and the inventory | SDP §4.1–4.2 |
| Get new algorithms | All of LibreDCM's cryptography comes from the Go standard library (no third-party crypto library is called); a Go upgrade is its own change with re-verification (for example Go 1.27 for ML-DSA, issue #86) | `soup.md`; inventory "Cryptographic libraries in the images" |
| Licence keys and formats | The licence file names its algorithm; each build accepts a fixed list of algorithms and can embed several public keys (a current and a next one); an old format is retired by builds that stop embedding its key, never by a date in the file | DCM-SRS-109, -110; LibreKey design (private repository) |
| Release signatures | Two signatures per release (hybrid ML-DSA-44 + Ed25519, and RSA-3072); each key has validity dates in `allowed_signers` (two years), and a lost or retired key is ended by its `valid-before` date | `docs/qms/release-signing/README.md` |
| Check from outside | LibreDVT (a validated QMS tool, separate code) audits what a node offers and negotiates | LibreDVT plans `pqc-readiness-audit-dimse`, `pqc-readiness-audit-dicomweb` |

**Limits.**

- Algorithms are not plug-ins chosen at run time. A new algorithm needs a
  new release; this is deliberate, so every algorithm a site can select
  has been tested.
- A Go release can change TLS behaviour. Each Go upgrade is checked against
  the TLS evidence (Go 1.27 kept 1.26's group choice and default order).
- Post-quantum TLS certificates (ML-DSA) are not used yet: certificates are
  P-384 or RSA-3072 (DCM-SRS-103); a private post-quantum CA is Phase 2
  (card L9).
- The links listed under TM-36 and TM-37 still use Go's default groups
  until cards L2b and L5.

## 6. Static analysis (SAST), gosec v2.30.0 (added 2026-11-10)

CI runs gosec on every pull request. Libre RWS code (`modules/`, `platform/`)
is **blocking**: the build fails on any finding that is neither fixed nor
annotated `#nosec <rule> -- <reason>`. `third_party/` is scanned
report-only and the report is kept as a CI artifact.

Baseline run on branch `qms/retro-dcm` (2026-11-10), Libre RWS code, 24
files: 15 findings, all triaged below; result after triage 0 open, 13
annotated.

| Rule | Where | Verdict | Action |
|---|---|---|---|
| G115 int→uint16/uint32 | `dcm.Part10` / `writeMeta` | **Real defect (latent).** A File Meta value over 65,535 bytes would wrap the 16-bit length and produce an unreadable file. Not reachable through the filesystem store today (the file name would exceed the OS limit first, so the store fails), but reachable in principle with S3 keys or future callers | Fixed: Part10 refuses values that cannot be encoded (DCM-SRS-018, ANOM-001); remaining conversions annotated as bounded |
| G115 int→uint16 | `retrieve.go` `clamp16` | False positive: value clamped to 65,535 the line before | Annotated |
| G402 InsecureSkipVerify | `-echo` (TLS) and `-healthcheck` | Accepted: reachability check of an often self-signed install, and the container probe of its own loopback port. Neither carries data or makes a trust decision | Annotated |
| G304 file path from variable | config loader, licence ack, licence install, `blob.FS.Get` | Accepted: paths come from the administrator (flags, configuration). Blob keys pass `FS.path`, which rejects `..` and anchors under the root | Annotated |
| G301/G306 0755/0644 | licence acknowledgement file, `-gen-cert` certificate | Accepted: the acknowledgement holds a name, time and state; the certificate is public (its key is written 0600) | Annotated |
| G104 unhandled error | `index.backfillFold` `rows.Close()` | Cosmetic | Fixed (`_ =`) |

`third_party/gonetdicom` (fork, a LibreDCM software item) 22 findings:

| Rule | Count | Verdict |
|---|---|---|
| G115 decode side (`pdu/pdata.go`, `dimse/command.go`, uint64→int) | 4 | False positive: lengths are compared in uint64 against the buffer length before conversion (comments in the code explain why); fuzz targets cover these paths (§7) |
| G115 encode side (PDU/command/associate lengths, int→uint16/uint32) | 14 | Bounded: values are built locally and limited by the negotiated PDU size or by configuration (UIDs, AE titles, user identity). Track: add explicit length checks when the fork is next changed |
| G115 message ID (`ae/assoc.go`, uint32→uint16) | 1 | Intended wrap-around of the DIMSE message ID counter (zero skipped) |
| G118 goroutine with context.Background | 1 | N-EVENT-REPORT on a new association (`scp.go`); not used by LibreDCM |
| G705 XSS taint (`dicomweb/server.go`) | 3 | Not compiled into LibreDCM (the DICOMweb package is not imported) |

`third_party/librekey` (client copy) 7 findings: G204 subprocess with
variable arguments in `fingerprint` (fixed command names, arguments are not
user input), G304/G301/G306 for the licence and activation files (paths
from configuration; licence files are signed and not secret). Accepted; to
be annotated in the LibreKey repository and re-synced.

## 7. Fuzzing (Go native fuzzing, added 2026-11-10)

**Targets** (each is also a normal test: `go test` replays its seed corpus
and every saved failing input on every CI run):

| Target | Package | Untrusted input | Oracle (what must always hold) |
|---|---|---|---|
| `FuzzPart10RoundTrip` | `dcm` | Identifiers and dataset bytes from a C-STORE | `Part10` refuses or writes a file whose dataset bytes read back unchanged, whose File Meta parses, and which carries the identifier as given |
| `FuzzDatasetOffset` | `dcm` | Stored object bytes (C-MOVE/C-GET read path) | No panic; any returned offset lies inside the file |
| `FuzzDecodeAndExtract` | `dcm` | Dataset bytes in either native transfer syntax | Decoding (godicom, SOUP) and identifier extraction never panic or hang |
| `FuzzCFindKeys` | `gateway` | Structured C-FIND key values | Final status Success; no SQL failure; every response encodable |
| `FuzzCFindIdentifierBytes` | `gateway` | Raw C-FIND identifier bytes (Implicit VR LE) | As above, in the request's transfer syntax |
| `FuzzRead`, `FuzzDecodePDataTF` | gonetdicom `pdu` | Raw PDUs and P-DATA-TF items from the network | No panic or hang; no decoded PDU whose fields contradict its bytes |
| `FuzzDecodeElements`, `FuzzCommandDecoders` | gonetdicom `dimse` | DIMSE command sets (any Command Field with any body) | No panic; every decoder reachable by a peer handles any input |

**How it runs:** `scripts/qms/fuzz.sh <time>` runs every target;
`.github/workflows/fuzz.yml` runs it weekly (5 min per target), on demand and
before a release, and keeps the log and any failing inputs as artifacts.

**Record run, 2026-11-10** (`golang:1.26-bookworm`, go1.26.10, 24 workers, 2 min
per target, branch `qms/retro-dcm`):

| Target | Executions | Result |
|---|---|---|
| FuzzPart10RoundTrip | 82,542,217 | Pass (after oracle fix, see below) |
| FuzzDatasetOffset | 126,516,998 | Pass |
| FuzzDecodeAndExtract | 91,528,098 | Pass |
| FuzzCFindKeys | 2,603,160 | Pass |
| FuzzCFindIdentifierBytes | 14,258,510 | Pass |
| FuzzRead | 177,399,885 | Pass |
| FuzzDecodePDataTF | 208,226,686 | Pass |
| FuzzDecodeElements | 180,127,761 | Pass |
| FuzzCommandDecoders | 101,604,475 | Pass |

Earlier runs the same day (3 min and 2 min per target) found:

| Finding | Kind | Resolution |
|---|---|---|
| A C-FIND identifier with a group 0000/0002 element made the response unencodable and dropped the association | **Product defect** (ANOM-008) | Fixed in `gateway/query.go`; crasher kept as a regression seed; removing the fix makes it fail again |
| A C-FIND identifier with a retired (7F30,0010) "OB or OW" element failed to encode in Explicit VR | Test-harness error: the harness encoded the response in Explicit VR although the request arrived in Implicit VR; LibreDCM answers in the request's presentation context (`gonetdicom/ae/find.go`) | Harness fixed to use the request's syntax; input kept as a seed |
| Identifiers with leading spaces, NUL or CR compared unequal after read-back | Test-oracle error: the parser trims padding and whitespace when it returns strings | Oracle now compares raw bytes; mutation check: writing a changed identifier makes the target fail |

`FuzzPart10RoundTrip` and the two C-FIND targets are tagged `Verifies:
DCM-SRS-004, -006, -018` in the trace matrix. They support the risk controls for HAZ-003 and HAZ-004 (TM-08).

## 8. Still required before a 510(k)

Independent penetration test; mutual TLS and per-peer permissions; ATNA
audit transport; signed container images; customer security documentation and MDS2 form; documented restore
and immutable-backup guidance; secrets handling for S3/PostgreSQL/NATS
credentials; patch and end-of-support policy; postmarket metrics (time to
patch).
