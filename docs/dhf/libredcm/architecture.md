# LibreDCM software architecture

| | |
|---|---|
| Document | DHF-DCM-ARCH |
| Status | **DRAFT for approval** (written 2026-11-10 by Hermes/Claude, retrospectively, from the code at branch `qms/retro-dcm` and `docs/DEVELOPMENT.md`; checked against the import graph, see §10) |
| Software item | LibreDCM (software system), safety class B with class-C depth for the units named in §3.2 |
| Standards | IEC 62304 §5.3 (architectural design), FDA *Content of Premarket Submissions for Device Software Functions* (architecture diagram), FDA cybersecurity guidance (architecture views, see `cybersecurity.md`) |
| Related | `SRS.md` (requirements), `intended-use.md`, `risk-management.md`, `soup.md`, `design/` (detailed design), `docs/DEVELOPMENT.md` (developer guide) |

## 1. Scope

This document describes the software architecture of LibreDCM 0.2.x: its
software items, their interfaces, the data flows between them and with
external systems, the SOUP it relies on, and the deployment topologies. It
identifies which items implement risk controls and how they are segregated
(IEC 62304 §5.3.5). Detailed design of the class-C-depth units is in
`design/`.

## 2. System context

```mermaid
flowchart LR
  MOD[Modalities<br/>Storage SCU] -- "DICOM C-ECHO/C-STORE<br/>TCP 11112, optional TLS" --> LB
  VIEW[Viewers / workstations<br/>Q/R SCU] -- "C-FIND / C-MOVE / C-GET" --> LB
  LB[TCP load balancer<br/>HAProxy, cluster only] --> DCM
  DCM[LibreDCM node 1..N]
  DCM -- "C-STORE sub-operations<br/>(C-MOVE)" --> DEST[C-MOVE destinations<br/>configured remote AEs]
  DCM -- "Part 10 files" --> ST[(Image storage<br/>filesystem or S3)]
  DCM -- "SQL" --> IDX[(Index<br/>SQLite or PostgreSQL)]
  DCM -- "libre.dcm.instance.stored" --> BUS[NATS JetStream]
  BUS --> MODS[Other Libre RWS modules<br/>routing, worklist, viewer]
  ADM[Administrator / Prometheus /<br/>orchestrator] -- "HTTP(S) :8081<br/>/healthz /readyz /metrics /version" --> DCM
  WT[Libre WT] -- "HTTP(S) :8081<br/>/control/v1 (token required)" --> DCM
  DCM -. "HTTPS activation (official builds,<br/>optional) or licence files" .-> LK[LibreKey server]
  DCM -- "JSON logs incl. audit records (stdout)" --> LOG[Log collector]
```

### 2.1 External interfaces

| ID | Interface | Peer | Protocol / format | Direction | Requirements |
|---|---|---|---|---|---|
| IF-01 | DICOM listener | Modalities, viewers, other PACS | DICOM UL/DIMSE (PS3.7, PS3.8), TCP, optional TLS ≥ 1.2 (PS3.15 B.1) | In | DCM-SRS-001…017, -043 |
| IF-02 | C-MOVE sender | Configured remote AEs | DICOM C-STORE SCU | Out | DCM-SRS-010, -011, -013 |
| IF-03 | Image storage | Filesystem path or S3 bucket | POSIX files (temp + fsync + rename) / S3 PUT with Content-MD5 | Out | DCM-SRS-005 |
| IF-04 | Index database | SQLite file or PostgreSQL server | SQL (`database/sql`) | Out | DCM-SRS-020, -021 |
| IF-05 | Event bus | NATS JetStream | JSON events, subjects `libre.dcm.>` (+ legacy `rws.dicom.>`) | Out | DCM-SRS-030, -031, -032 |
| IF-06 | Admin endpoint | Administrators, Prometheus, Docker/Kubernetes | HTTP or HTTPS, JSON and Prometheus text; bearer token | In | DCM-SRS-041, -042, -054, -057 |
| IF-07 | Logs and audit records | Log collector | Structured JSON (or text) on stdout; audit records carry `audit=true` and a PS3.15 A.5 event name | Out | DCM-SRS-040 |
| IF-08 | Configuration | Administrator | YAML file, environment variables, command-line flags, SIGHUP | In | DCM-SRS-016, -050, -051 |
| IF-09 | Licensing (official builds) | LibreKey server, licence files | HTTPS (online activation) or signed files (offline) | In/Out | DCM-SRS-058…061 |
| IF-10 | Workstation installer | Administrator | `LibreDCM.sh` / `LibreDCM.ps1`, `.env`, Docker Compose | In | DCM-SRS-056 |

## 3. Software items

### 3.1 Decomposition

LibreDCM is one Go binary (`LibreDCM`) built from the packages below. A
software item here is a Go package (or a forked module); software units are
the functions and types documented in `design/` for the class-C-depth items.

| ID | Item (package) | Responsibility | Own / SOUP | Main SOUP used |
|---|---|---|---|---|
| SI-01 | `modules/dicom/cmd/libredcm` | Entry point: flags, configuration loading, wiring of all items, administrative commands (`-echo`, `-gen-cert`, `-backup`, `-license-*`), SIGHUP reloader | Own | — |
| SI-02 | `modules/dicom/internal/gateway` | DIMSE services: association acceptance (called-AE check, calling-AE allow-list), transfer-syntax selection, C-STORE, C-FIND, C-MOVE, C-GET handlers, audit records, DIMSE metrics | Own | godicom |
| SI-03 | `modules/dicom/internal/dcm` | Part 10 wrapping without re-encoding, reading the dataset back, attribute extraction, transfer-syntax policy, LibreDCM's Implementation Class UID and Version Name (DCM-SRS-102; taken from `buildinfo`) | Own | godicom |
| SI-04 | `modules/dicom/internal/blob` | Image storage contract (`blob.Store`) with filesystem and S3 implementations | Own | minio-go |
| SI-05 | `modules/dicom/internal/index` | Index contract (`index.Index`): schema and migrations, transactional upsert of patient/study/series/instance rows with the outbox event, queries, outbox claim/ack, SQLite backup | Own | modernc sqlite, pgx |
| SI-06 | `modules/dicom/internal/events` | Event publishers (none, log, NATS JetStream) and the outbox relay | Own | nats.go |
| SI-07 | `modules/dicom/internal/licensing` | Licence state, reminders, acknowledgement, licence metrics (official builds only; nil in source builds) | Own | LibreKey client (SI-11) |
| SI-08 | `platform/config` | YAML + environment-variable configuration loader with legacy names | Own | go.yaml.in/yaml/v3 |
| SI-09 | `platform/runtime` | Shared chassis: logging, admin endpoints, control-API registration (token required), readiness checks, component lifecycle and shutdown | Own | prometheus client, x/sync |
| SI-12 | `modules/dicom/internal/control` | REST control API for Libre WT: list, detail, plan and resolve patient-association conflicts (DCM-SRS-077) | Own | — |
| SI-10 | `third_party/gonetdicom` | DICOM upper layer, PDU and DIMSE codec, association state machine, SCP/SCU | **Own (fork of gonetdicom v0.17.0, MIT)**; verified as LibreDCM code, changes listed in `RWS_FORK.md` | godicom |
| SI-11 | `third_party/librekey` | LibreKey licence client (verification of signed licences, machine fingerprint, activation) | **Own (copy of the Libre Systems client, Apache-2.0)** | standard library |
| SI-12 | `deploy/` | Container image (`Dockerfile.dicom`), Compose files, HAProxy config, workstation installer scripts | Own | Docker, distroless base image, HAProxy, NATS, PostgreSQL images (SOUP at system level) |
| SI-13 | `platform/dicomuid` | Libre Systems UID root and layout (`docs/qms/uid-registry.md`), Implementation Class UID and Version Name per product and version, UID validity check, UID generator (DCM-SRS-099, -102). Added 2026-11-18, issue #30 | Own | standard library |
| SI-14 | `modules/dicom/internal/buildinfo` | Build version and date, set with `-ldflags -X`: the one source for `-version`, `/version`, licensing, the control API and the Implementation Class UID (DCM-SRS-057, -098). Added 2026-11-18, issue #30 | Own | — |

### 3.2 Safety classification of items

The system is class B (`docs/qms/SDP.md` §2). The items that carry the main
risk controls get class-C depth of detailed design and unit verification
(decision D6, 2026-11-09):

| Risk-control area | Hazards | Items / units | Detailed design |
|---|---|---|---|
| Store path: no success status before the instance is durable and indexed | HAZ-001 | SI-02 `onCStore`, SI-03 `Part10`, SI-04 `FS.Put` / `S3.Put`, SI-05 `UpsertWithEvent`, SI-09 shutdown | `design/store-path.md` |
| Index and patient association | HAZ-002, HAZ-011 | SI-05 schema, upsert, `Find`; SI-02 `parseIdentifier`, `buildFilter`, `buildResponse` | `design/index-patient-association.md` |
| Pixel-data integrity | HAZ-003 | SI-03 `Part10`, `DatasetOffset`, `SelectStorageSyntax`; SI-02 `storeOne`, `selectSyntax`; SI-04 integrity checks | `design/pixel-data-integrity.md` |

All other items are class B: architecture, interfaces and verification at
item level.

## 4. Internal interfaces

Items talk through small Go interfaces, so storage, index and bus can be
swapped and tested with fakes.

| Interface | Defined in | Implemented by | Used by | Contract |
|---|---|---|---|---|
| `blob.Store` | SI-04 | `FS`, `S3` | SI-02, SI-01 (readiness) | `Put` is atomic (readers never see a partial object); `Get` returns `ErrNotFound` for missing keys; `Check` for readiness. Verified by a shared contract test on both backends (DCM-SRS-005) |
| `index.Index` | SI-05 | `SQL` (SQLite, PostgreSQL) | SI-02, SI-06, SI-01 | `UpsertWithEvent` stores instance rows and the outbox event atomically; `Find` returns identical results on both engines (shared conformance suite, DCM-SRS-020) |
| `events.Publisher` | SI-06 | none, log, NATS | SI-02 (direct mode), SI-06 relay | `Publish(subject, msgID, payload)`; message ID used for de-duplication |
| `events.Outbox` | SI-06 | `index.SQL` | SI-06 relay | claim with lease, ack, nack with retry time, pending count |
| `runtime.Component` | SI-09 | gateway, reloader, outbox relay, licensing | SI-09 | `Run(ctx)` blocks until `ctx` is cancelled |
| `ae.ServerConfig` callbacks | SI-10 | SI-02 | SI-10 | `AcceptCallingAE`, `SelectTransferSyntax`, `OnCStore`, `OnCFind`, `OnCMove`, `OnCGet` |
| `reloadTarget` | SI-01 | SI-02 | SI-01 reloader | `SetRemoteAEs`, `SetAllowedAEs` (live settings) |

### 4.1 Dependency rules (enforced or checked)

```mermaid
flowchart TD
  CMD[SI-01 cmd/libredcm] --> GW[SI-02 gateway]
  CMD --> LIC[SI-07 licensing]
  CMD --> RT[SI-09 runtime]
  CMD --> CFG[SI-08 config]
  CMD --> EV
  CMD --> IDX
  CMD --> BLOB
  CMD --> DCM
  CMD --> NET
  GW --> DCM[SI-03 dcm]
  GW --> BLOB[SI-04 blob]
  GW --> IDX[SI-05 index]
  GW --> EV[SI-06 events]
  GW --> NET[SI-10 gonetdicom]
  EV --> IDX
  LIC --> LK[SI-11 librekey client]
  GW -. "forbidden import (HAZ-010)" .-> LIC
  DCM --> UID[SI-13 dicomuid]
  DCM --> BI[SI-14 buildinfo]
  CMD --> BI
  linkStyle 16 stroke:#c00,stroke-dasharray:4
```

| Rule | Why | How it is enforced |
|---|---|---|
| Every association LibreDCM accepts or requests (gonetdicom `ae.Config` / `ae.ServerConfig`) sets the Implementation Class UID and Version Name from SI-03 | gonetdicom fills in its own values for an empty field (ANOM-007, DCM-SRS-102) | Architecture test `TestEveryAssociationConfigSetsImplementation` parses every such literal in shipped code |
| Shipped code never contains the test-data UID arc or gonetdicom's root | Test UIDs must never reach real data (DCM-SRS-100) | Architecture test `TestTestDataArcOnlyInTests` |
| The gateway (SI-02) must not import licensing (SI-07) or the LibreKey client (SI-11) | No licence state may refuse, delay or interrupt DICOM services (HAZ-010, DCM-SRS-058) | Architecture test `TestGatewayHasNoLicenseDependency` parses the gateway's imports in CI |
| `internal/` packages are private to the module | Keeps the module boundary stable for other Libre RWS modules | Go `internal` visibility rule (compiler) |
| Modules exchange data only through the event bus and DICOM, not through each other's code | Modularity (DEVELOPMENT.md §1) | Package layout; no cross-module imports exist (checked §10) |

## 5. Data flows

### 5.1 C-STORE (store path, HAZ-001/HAZ-003)

```mermaid
sequenceDiagram
  participant M as Modality
  participant N as SI-10 gonetdicom
  participant G as SI-02 gateway.onCStore
  participant D as SI-03 dcm
  participant B as SI-04 blob.Store
  participant I as SI-05 index
  participant R as SI-06 outbox relay
  M->>N: A-ASSOCIATE-RQ (called/calling AE, contexts)
  N->>G: AcceptCallingAE? (allow-list), SelectTransferSyntax (sender's choice kept)
  N-->>M: A-ASSOCIATE-AC / RJ
  M->>N: C-STORE-RQ + dataset bytes
  N->>G: StoreRequest (raw bytes + decoded dataset)
  G->>G: check identifiers (SOP UID matches, study/series present)
  G->>D: Part10(raw bytes, no re-encoding)
  G->>B: Put (atomic: temp, fsync, rename / S3 PUT + MD5)
  G->>I: UpsertWithEvent (study, series, instance, outbox event in one transaction)
  G->>R: Nudge
  G-->>N: status 0000 (only after Put and commit succeeded)
  N-->>M: C-STORE-RSP
  R->>R: claim → publish → ack (retry with back-off on failure)
```

A failure at any step returns a failure status (A700 out of resources,
A900 or C000 for invalid data) and the modality keeps its copy. Re-sent
instances overwrite the same storage key and index row (idempotent; see
ANOM-002 for demographic conflicts).

### 5.2 C-FIND

Identifier → `parseIdentifier` (level and information model check, supported
keys only, universal matching skipped) → filters with bound parameters →
`index.Find` (row cap `find_limit`) → `buildResponse` (exactly the requested
keys; ISO_IR 192 when non-ASCII text is returned) → Pending responses, then
Success. Column names come only from a fixed table; values are always bound
SQL parameters (no SQL built from peer input).

### 5.3 C-MOVE and C-GET

C-MOVE: destination looked up in the configured table (unknown → A801,
nothing sent) → identifier resolved to instances (a unique key is required;
"retrieve everything" is refused) → instances grouped by stored transfer
syntax → one association per group proposing exactly the stored syntax →
each instance read from storage and sent byte for byte (native data
re-encoded only between Explicit and Implicit VR LE) → one final response
with completed/failed/warning counts and the failed UID list; audit record.

C-GET: same resolution; only natively encoded instances, buffered up to
`get_max_bytes`, are sent on the requestor's association (gonetdicom v0.17
limitation, DEVELOPMENT.md §7).

### 5.4 Events (outbox)

With an events driver configured, the event row is committed with the
instance (§5.1). The relay publishes due events in batches, deletes each one
after the bus acknowledges it, and on failure reschedules it with back-off
(1 s doubling to 5 min). Claims are leased for 30 s so several nodes can
drain one PostgreSQL outbox. Delivery is at least once; JetStream
de-duplicates on the message ID within 10 minutes.

### 5.5 Administration

- **Startup:** load configuration → open storage, index (migrations under a
  PostgreSQL advisory lock), publisher → register readiness checks → start
  components (gateway, reloader, relay, licensing) and the admin server.
- **SIGHUP:** reload remote AEs and allow-list; a load error keeps the running
  settings; reload is refused while an unlicensed node is unacknowledged
  (official builds).
- **SIGTERM/SIGINT:** the listener and open associations close; components
  stop; the admin server shuts down within `shutdown_timeout`. In-flight
  stores are aborted without a success status (ANOM-005).
- **Backup:** `-backup PATH` snapshots the SQLite index with `VACUUM INTO`
  while the node runs.

### 5.6 Control API v1 extension (planned, Draft, issue #20)

**DRAFT for approval (2026-11-14).** Not implemented yet. Contract:
`control-api-v1.md`. Requirements: DCM-SRS-080…097 (Draft). It extends
interface IF-06 (admin endpoint) with more `/control/v1` endpoints for
Libre WT; the admin token is always required there.

Planned changes to the software items:

| Item | Change |
|---|---|
| `internal/control` | New handlers for status, configuration view, remote AEs, allow-list, audit and log buffers, C-ECHO test, reload, licence, backup, study query, send, configuration edit and rollback. Shared helpers: action envelope (operator, reason, request ID), plan digest, identity check, redaction |
| `platform/runtime` | Fixed-size buffers fed by the logger (one for audit records, one for other lines); readiness results and metric values offered to `internal/control` |
| `cmd/libredcm` | Overlay file in the loading order (defaults, file, overlay, environment); the reloader gains "plan" (difference without applying) and is called by both SIGHUP and the API; backup directory setting |
| `internal/gateway` | One query function shared by C-FIND and the study endpoint; the C-MOVE send path offered as a function to the send endpoint. No licensing dependency is added (DCM-SRS-058) |
| `internal/licensing` | No behaviour change. Its existing functions are called by the control handlers, never by the gateway |

Dependency rules that stay enforced: the gateway does not import licensing
(`TestGatewayHasNoLicenseDependency`); the control package reaches the
gateway only through small interfaces (as `Resolver` today), so the DIMSE
services do not depend on the control package.

```mermaid
sequenceDiagram
  participant WT as Libre WT
  participant C as internal/control
  participant R as reloader (cmd/libredcm)
  participant G as gateway
  WT->>C: POST /control/v1/config/plan (new allow-list)
  C->>R: validate with the normal loader
  R-->>C: difference, warnings
  C-->>WT: plan, plan_digest, instance identity
  Note over WT: administrator reads the plan and approves
  WT->>C: POST /control/v1/config (plan_digest, confirm, operator, reason, request_id)
  C->>C: identity check, rebuild plan, compare digest
  C->>C: write audit record (before acting)
  C->>R: keep previous overlay, write new overlay (atomic), reload
  R->>G: SetAllowedAEs / SetRemoteAEs
  alt reload fails
    R-->>C: error
    C->>R: put previous overlay back
    C-->>WT: 422, running settings unchanged
  else reload works
    C-->>WT: 200, new config_digest
  end
```

#### 5.6.1 Read-only endpoints (implemented, card WT-0.2/2)

**DRAFT for approval (2026-11-14).** DCM-SRS-080…085 are `Active`. What
the code does now:

| Item | Change made |
|---|---|
| `internal/control/readonly.go` | `GET /control/v1`, `/status`, `/config`, `/remote-aes`, `/allow-list`, `/audit`, `/logs`. Every response holds the `instance` block (node ID, AE title, version, SHA-256 over the live settings in force). None of them changes state or writes a log line |
| `internal/control/redact.go` | Two independent secret controls. (1) Settings are shown from an allow-list of safe keys; any other key is returned as `redacted` with only `set: true/false`; URL and DSN settings are reduced to scheme, host and path. (2) Every response body (also errors and the conflict endpoints) passes a filter that replaces known secret values, URL user info and `password=`/`token=`-style pairs before it is written. If the filter cannot read the body, a plain `500` is sent instead (fail closed) |
| `internal/control/control.go` | One `writeJSON` for every endpoint, so no response can skip the filter |
| `platform/runtime/logring.go` | `LogBuffer`: fixed-size rings (2000 log lines, 1000 audit records, 8 KiB per line). The ring handler writes the real log first and keeps a copy; the ring can never stop or change a log line. Records with `audit=true` go to the audit ring only |
| `platform/runtime/runtime.go` | Exposes `Logs`, `Audit`, `Readiness`, `Started`, `AdminTLS`, `AdminSecrets` (token values, so the filter can remove them) and `AdminHandler` (for tests) |
| `platform/config/describe.go` | `Describe` lists every setting with its value and source (default, file, environment); `FileKeys` reads which keys the file sets. Values include secrets; only `internal/control` decides what is shown |
| `internal/gateway` | `RemoteAEs()` and `AllowedAEs()` return copies of the settings in force (read lock). No licensing dependency |
| `internal/licensing` | `Summary()`: licence state without any key |
| `cmd/libredcm` | `run` split into `build` (wiring, no listener) and `Run`, so a test exercises the real wiring |

The audit ring holds the records the gateway writes, so it honours
`audit_omit_patient_id` (DCM-SRS-032) by construction. With
`audit_log_off` the gateway writes none and the response says so.

Counters are read from the node's Prometheus registry at request time;
`conflicts_open` is counted in the index. If a value cannot be read, it is
left out and `counters_incomplete: true` is set.

#### 5.6.2 Action endpoints (implemented, card WT-0.2/3)

**DRAFT for approval (2026-11-14).** DCM-SRS-086…090 and -097 are `Active`.
What the code does now:

| Item | Change made |
|---|---|
| `internal/control/actions.go` | One runner for every action: strict JSON body, envelope check (operator, reason, request ID), expected node check, request-ID table (10 minutes, at most 1000 IDs), limit of actions running at once, audit record before the action (no record, no action), timeout, audit record with the outcome. The action runs detached from the client's connection, so its result is kept for a repeat. Plan endpoints use a smaller helper that changes nothing |
| `internal/control/echo.go` | `POST /control/v1/echo`. `DICOMEcho` opens an association for Verification only (gonetdicom `ae.Dial`) as the node's AE title. Target validation and the fixed error texts are here |
| `internal/control/reload.go` | `POST /control/v1/reload/plan` and `/reload`. The package does not load or apply configuration: it calls the `Reloader` interface. It builds the difference, the warnings and the plan digest, and passes a check function into `Reloader.Apply`, so digest check and apply are one step |
| `cmd/libredcm/reload.go` | The one reloader. `load` (licence gate, configuration loader, allow-list validation), `Preview`, `Apply(check)`; SIGHUP calls `Apply(nil)`. A mutex lets one reload run at a time |
| `internal/gateway/allow.go` | `NormalizeAllowedAEs`: the allow-list parser without applying. `SetAllowedAEs` uses the same parser, so a previewed list is an accepted list |
| `internal/control/license.go` | `GET /control/v1/license` and the four licence actions. They call the `Licence` interface (implemented by `*licensing.Licensing`). Request keys are removed from responses and audit records |
| `internal/licensing/control.go` | `Detail` (status with the key as last four characters), `AcknowledgeBy`, `RequestText`, `InstallText`, `ActivateOnline`: thin wrappers around the existing LibreKey client calls, with a mutex around install and activation. `NewWithKeys` lets tests run the real code with a test key pair |
| `internal/control/backup.go` | `POST /control/v1/backup` and `GET /control/v1/backups`. Uses the existing `index.Backup` (SQLite `VACUUM INTO`, DCM-SRS-022). Reserves the file name with `O_EXCL`, checks free space (`freespace_unix.go`; other platforms refuse), sets mode 0600, computes the SHA-256 from the finished file |
| `cmd/libredcm/main.go` | New setting `control.backup_dir` (`LIBRE_DCM_CONTROL_BACKUP_DIR`, default empty: off). Wires the logger, `DICOMEcho`, the reloader, the licensing and the backup into `control.API` |

Dependency rules, checked by `TestGatewayHasNoLicenseDependency`: the
gateway imports neither `internal/licensing`, LibreKey nor
`internal/control`. The control package imports the gateway (types and
`NormalizeAllowedAEs`) and the licensing package (types); the licensing
package imports neither. So a licence action has no code path into a DICOM
service.

```mermaid
sequenceDiagram
  participant WT as Libre WT
  participant C as internal/control (action runner)
  participant L as logger (audit)
  participant X as echo / reloader / licensing / index
  WT->>C: POST action (operator, reason, request_id, expect_node_id)
  C->>C: strict decode, envelope, expected node
  alt refused
    C->>L: SecurityAlert.control-refused
    C-->>WT: 4xx, nothing done
  else request_id seen before
    C-->>WT: first result, header Idempotent-Replay
  else new request
    C->>L: audit record, phase start
    alt record not written
      C-->>WT: 500 audit_unavailable, nothing done
    else written
      C->>X: run under a timeout
      X-->>C: result
      C->>L: audit record, phase result
      C-->>WT: result, kept 10 minutes for a repeat
    end
  end
```

#### 5.6.3 Data and configuration endpoints (implemented, card WT-0.2/4)

**DRAFT for approval (2026-11-16).** DCM-SRS-091…096 are `Active`. What
the code does now:

| Item | Change made |
|---|---|
| `internal/gateway/query.go` | `keyFilter`: the one place that turns a matching key into an index filter. `parseIdentifier` (C-FIND, C-MOVE, C-GET) and the study query both call it |
| `internal/gateway/admin.go` | `QueryIndex` (study query: same filters and the same `findOptions` as C-FIND; refuses a query nothing restricts, an unknown key and a key of a lower level; limit and offset), `PlanSend` and `Send` (validate destination, Patient ID, study, series and instances; read indexed instances only; hand the rebuilt plan to a check function and send exactly its rows through `sendInstances`, the C-MOVE send path), `ValidateRemoteAE`. The gateway still imports neither licensing nor the control package |
| `internal/gateway/allow.go` | `AllowListPermits`: the association-time decision, offered for a list in configuration form, so a plan can tell which active peers a new list would refuse |
| `internal/index` | `FindOptions.Offset` (SQL `OFFSET`, used only with a limit). No schema change |
| `internal/control/studies.go` | `GET /control/v1/studies`: operator header, query parsing and bounds, cursor (offset bound to the query by a hash), four slots, 30 s timeout, audit record before the rows are returned. `Data` is the small interface the gateway implements |
| `internal/control/send.go` | `POST /control/v1/send/plan` and `/send`: form checks, plan digest (SHA-256 over the plan), the check function passed into `Send`, outcome mapping, audit fields. Runs in the action runner (envelope, request ID, one slot, 30 min timeout) |
| `internal/control/configedit.go` | `POST /control/v1/config/plan`, `/config`, `/config/rollback/plan`, `/config/rollback`, `GET /control/v1/config/history`. `parseEdit` accepts the two settings and refuses every other key. The package writes no file: it calls the `ConfigEditor` interface and passes a check function, so plan check and write are one step |
| `internal/control/reload.go` | `diffPlan` (shared by reload, edit and rollback; the plan kind is part of the digest), `planGuard` (digest and acknowledged warnings), the active-peer warning from the audit ring |
| `cmd/libredcm/overlay.go` | The overlay file: strict reader (known keys only, version, validation, 1 MiB), `loadConfigOverlay` (defaults, `config.yaml`, overlay, environment), atomic writer, and the reloader's `ConfigEditor` methods. `commit` validates the candidate with the loader, runs the check, keeps the previous version, writes, reloads from the files, compares, and restores both files on any failure |
| `cmd/libredcm/reload.go` | `load(candidate)` reads through `loadConfigOverlay`; `put` applies and remembers which settings the overlay supplied |
| `cmd/libredcm/main.go` | New setting `control.overlay_file` (`LIBRE_DCM_CONTROL_OVERLAY_FILE`, default `./data/config-overlay.yaml`; empty: off). Start-up loads through the same function, so a restart gives the settings a reload gives. Wires the gateway as `Data` and the reloader as `Editor` |
| `platform/config` | `SourceOverlay`: a fourth source name for the configuration view |
| `deploy/docker/Dockerfile.dicom` | Sets the overlay path into the data volume (`/var/lib/libredcm/config-overlay.yaml`) |

```mermaid
sequenceDiagram
  participant WT as Libre WT
  participant C as internal/control
  participant G as gateway
  participant D as destination (configured remote AE)
  WT->>C: POST /control/v1/send/plan (destination, patient_id, study)
  C->>G: PlanSend
  G-->>C: plan (address, patient, study, instances, instances_digest)
  C-->>WT: plan, plan_digest
  Note over WT: the person reads the plan and approves
  WT->>C: POST /control/v1/send (plan_digest, confirm, operator, reason, request_id)
  C->>C: envelope, expected node, request ID, one send at a time
  C->>C: audit record (phase start)
  C->>G: Send(request, check)
  G->>G: build the plan again
  G->>C: check(plan)
  alt digest differs
    C-->>WT: 409 plan_changed, nothing sent
  else same plan
    G->>D: C-STORE each instance of the plan
    D-->>G: status per instance
    G-->>C: completed, failed, warning, UIDs
    C->>C: audit record (phase result)
    C-->>WT: outcome per sub-operation
  end
```

The configuration edit follows the diagram of §5.6 above, with one
difference from that plan: the reloader, not the control package, puts the
previous overlay back when a step fails, because it holds the lock.

## 6. SOUP items

The full list with evaluation is `soup.md` (generated from `go.mod` and the
SBOM). Architecture-relevant SOUP and what LibreDCM requires of it
(IEC 62304 §5.3.3, §5.3.4):

| SOUP | Used by | Functional / performance requirements LibreDCM relies on | System hardware/software needed |
|---|---|---|---|
| Go runtime and standard library 1.26.x (≥ 1.26.10) | all | Correct TCP/TLS (crypto/tls, TLS ≥ 1.2), file I/O incl. `fsync`, `database/sql`, `net/http`, concurrency | Linux, Windows or macOS; amd64/arm64 |
| godicom v0.30.0 | SI-02, SI-03, SI-10 | Decodes and encodes datasets in Implicit/Explicit VR LE without losing attributes; reads Part 10 files; does not alter pixel data it does not decode | — |
| modernc.org/sqlite v1.60.1 | SI-05 | Transactions are atomic; WAL mode; `VACUUM INTO` for backup; one writer | Local disk |
| pgx v5.11.0 | SI-05 | Transactions, advisory locks, connection pooling | PostgreSQL 16 (tested) |
| minio-go v7.4.1 | SI-04 | S3 PUT with Content-MD5, GET, DELETE, bucket check | S3-compatible store |
| nats.go v1.54.0 | SI-06 | JetStream publish with message-ID de-duplication, stream creation | NATS 2.11 with JetStream |
| prometheus client_golang v1.24.1 | SI-02, SI-06, SI-07, SI-09 | Counters, gauges, histograms, text exposition | — |
| golang.org/x/sync v0.23.0 | SI-09 | errgroup | — |
| go.yaml.in/yaml/v3 v3.0.5 | SI-08 | YAML decoding into structs | — (replaced the archived gopkg.in/yaml.v3 on 2026-11-10) |
| distroless base image (Debian 12, pinned by digest) | SI-12 | glibc loader for the dynamically linked binary (purego codecs), non-root user, CA certificates | Docker or OCI runtime |

## 7. Deployment topologies

| Topology | Index | Storage | Bus | Nodes | Notes |
|---|---|---|---|---|---|
| Workstation (`deploy/workstation`) | SQLite in a Docker volume | Docker volume, host folder or S3 | none (log) | 1 | Installer asks AE title, storage, TLS, patient-ID options; admin port bound to 127.0.0.1 |
| Single container (`deploy/compose/docker-compose.yml`) | SQLite | local volume | NATS | 1 | |
| HA cluster (`deploy/compose/docker-compose.cluster.yml`) | PostgreSQL | shared volume or S3 | NATS JetStream | N behind HAProxy (`leastconn`, health = `/readyz`) | Any node serves any instance (DCM-SRS-055) |
| Bare metal / VM | SQLite or PostgreSQL | filesystem or S3 | optional | 1..N | `bin/LibreDCM -config …` |

Upgrades are rolling in a cluster (stop one node, replace, repeat); the
workstation installer backs up the index before upgrading.

## 8. Segregation and risk controls in the architecture (IEC 62304 §5.3.5)

| Risk control | Architectural measure |
|---|---|
| Licensing can never affect DICOM (HAZ-010) | SI-07 is wired only to the reloader and `/version`; SI-02 has no import path to it (architecture test). In source builds SI-07 is nil |
| Durable before acknowledged (HAZ-001) | Ordering inside one handler: storage write → index commit → success status. No asynchronous acknowledgement path exists |
| Event loss (HAZ-006) | Outbox row in the same transaction as the instance; the relay is a separate component that can fail without affecting stores |
| Wrong destination (HAZ-005) | Destinations only from the configured table, held behind a mutex and replaced atomically on reload |
| Unauthorised peers (HAZ-007) | Calling-AE check happens in the association acceptor (SI-10 callback) before any DIMSE handler runs; fails closed on an invalid list |
| SQL injection via query keys | Column names from a fixed table in SI-02; values always bound parameters in SI-05 |

Segregation is logical (packages, interfaces, compile-time import rules)
inside one process. There is no process-level segregation; a crash of the
process stops all items, which the cluster topology and modality-side
retention cover (HAZ-004).

## 9. Concurrency and resources

- One goroutine per association; `max_associations` (default 64) limits
  concurrency; extra associations are rejected by the acceptor.
- PDU size `max_pdu_length` (default 128 KiB); handshake and idle timeouts.
- SQLite: one connection (single writer); PostgreSQL: pool of 20.
- C-MOVE streams one instance at a time; C-GET buffers up to
  `get_max_bytes` (default 1 GiB).
- Configuration that can change at run time (remote AEs, allow-list) is
  guarded by a read/write mutex.
- Control API rings (DCM-SRS-084, -085, -096): fixed sizes (2000 log lines,
  1000 audit records, 8 KiB per stored line); a request returns at most 1000
  lines or 500 records. A select holds the ring lock while it scans at most
  2000 records in memory (no I/O under the lock), so a log write waits at
  most that long; the real log is written before the ring is touched.
  Readiness checks in `GET /control/v1/status` run with a 3 s timeout.
- Control API actions (DCM-SRS-086, -096): at most two C-ECHO tests, one
  backup and one online activation at a time per node; a further one is
  refused (`429`), it does not wait. Timeouts: C-ECHO 15 s, online
  activation 30 s, backup 10 min. Reload, licence acknowledgement, licence
  install and activation request do local work only (file read or write);
  one reload runs at a time (mutex shared with SIGHUP). The request-ID
  table holds at most 1000 entries, each a response of a few hundred bytes
  for 10 minutes. Request bodies are limited to 64 KiB (licence install:
  256 KiB). None of this shares a lock with the DIMSE services except the
  read/write mutex of the live settings, taken for a map copy.
- The backup reads the SQLite index in one read transaction (`VACUUM
  INTO`): writers are not blocked (verified by `TestBackupWhileWriting`).

## 10. Verification of this architecture (IEC 62304 §5.3.6)

Done 2026-11-10 on `qms/retro-dcm`:

1. **Import graph matches §3/§4.1.** `go list -f '{{.ImportPath}}: {{.Imports}}' ./...`
   was run and compared with the dependency diagram: every edge in the
   diagram exists, and the only edges not drawn are to the standard library
   and SOUP listed in §6. The gateway has no edge to licensing or LibreKey
   (also enforced by `TestGatewayHasNoLicenseDependency`).
2. **Interfaces exist as described.** `blob.Store`, `index.Index`,
   `events.Publisher`, `events.Outbox`, `runtime.Component` and the
   `ae.ServerConfig` callbacks were checked in the source.
3. **Requirements are allocated.** Every external interface in §2.1 names
   the SRS requirements it realises; risk-control requirements map to the
   items in §3.2 and §8.
4. **Supports the requirements.** The store ordering (§5.1) and the
   shutdown behaviour were exercised by `TestEndToEnd` and
   `TestGracefulShutdown`; the outbox by `TestRelaySurvivesBusOutage`.

Findings while writing: `soup.md` still describes the LibreKey client risk
as "C-STORE refused" (changed by issue #5) and points to `deploy/Dockerfile`
(now `deploy/docker/Dockerfile.dicom`); README says S3 is "planned" and
names `LIBRE_DCM_FORK.md` (the file is `RWS_FORK.md`). Recorded for the SRS
and documentation review.

Re-checked 2026-11-18 (issue #30): `go list` shows the new edges drawn in
§4.1 and no others: `dcm` imports `buildinfo` and `platform/dicomuid`;
`cmd/libredcm` imports `buildinfo`; `buildinfo` imports nothing;
`platform/dicomuid` imports only the standard library. The gateway still has
no edge to licensing.
