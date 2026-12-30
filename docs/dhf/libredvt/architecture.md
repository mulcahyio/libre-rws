# LibreDVT architecture

| | |
|---|---|
| Document | DHF-DVT-ARCH |
| Status | **Built and verified for 0.4.0.** Approved for 0.4.0 by the merge of the pull request that changed this line (SOP-DEV-QMS-0001 §5.3; decision-log entry 106). "DRAFT" in the sections below is the state when each was written; parts for 0.5 stay drafts (written 2026-11-10 by Hermes/Claude) |
| Related | `SRS.md`, `risk-management.md`, `cybersecurity.md`, `plan-schema.md`, `evidence-model.md`; research: vault note *LibreDCMTK Research* |

## 1. Purpose

LibreDVT (DICOM Validation & Test) validates DICOM objects and tests DICOM
services through a web interface and a command line. It learns from DVTk
(emulators, message-level checks, scripted tests, results manager), dicom3tools
(IOD and cross-object validation) and Gazelle EVS (several engines behind one
web upload). It runs as its own container, separate from LibreDCM and Libre WT
(Patrick Mulcahy, 2026-11-10), and treats the system under test as a black box
reached only over DICOM.

## 2. Independence from the system under test

LibreDCM uses godicom and a fork of gonetdicom. LibreDVT must not (DVT-SRS-080):
a bug in a shared library could hide in both the product and its test. All
DICOM parsing and networking in LibreDVT is done by other implementations:

| Job | Engine | Language | Licence |
|---|---|---|---|
| IOD, encoding, VR/VM validation | dicom3tools `dciodvfy` | C++ | BSD (wheel: Apache-2.0 packaging) |
| Cross-file consistency | dicom3tools `dcentvfy` | C++ | BSD |
| IOD validation from the standard's DocBook source | pydicom `dicom-validator` | Python | MIT |
| File reading, pixel comparison | pydicom | Python | MIT |
| DIMSE (SCU and built-in Storage SCP) | pynetdicom | Python | MIT |
| DIMSE upper layer for `associate`, `tls-probe` and, since 0.3, `reject` (decision 31) | LibreDVT's own code in the worker | Python | — |

The Go code never decodes DICOM; it orchestrates, stores results and serves
the UI. An architecture test enforces that no `modules/dvt` package imports
godicom or gonetdicom.

## 3. Components

```
 browser ──HTTPS/HTTP──► libredvt serve (Go)  ◄── libredvt run plan.yaml (Go CLI, CI)
                            │  web UI, auth, targets, plans, runs, reports
                            │  internal/engine ── exec ──► dciodvfy, dcentvfy
                            │                  └─ exec ──► libredvt_worker.py (Python, JSON on stdout)
                            ▼                                  ├─ dicom-validator
                     /var/lib/libredvt                         ├─ pydicom (probe, compare)
                     (targets, uploads, results)               └─ pynetdicom (echo/store/find/move, Storage SCP)
                                                                        │ DICOM
                                                                        ▼
                                                               system under test (e.g. LibreDCM)
```

Go packages under `modules/dvt/`:

| Package | Responsibility |
|---|---|
| `modules/dvt` | The known-risks document, compiled in, and its strict reader (DVT-SRS-280, -283) |
| `cmd/libredvt` | `serve`, `run`, `validate`, `risks`, `version` subcommands |
| `internal/result` | Result model (findings, step and run verdicts, versions); verdict rules (DVT-SRS-009, -042) |
| `internal/engine` | Runs external engines with timeouts; parsers for `dciodvfy`/`dcentvfy` output; client for the Python worker; "engine error" on any failure (DVT-SRS-007) |
| `internal/plan` | Strict YAML test-plan parsing (DVT-SRS-040) |
| `internal/runner` | Executes plans and validations; production guard (DVT-SRS-028) |
| `internal/report` | JUnit XML and self-contained HTML (DVT-SRS-043, -044) |
| `internal/store` | Targets, uploads and results in the data directory (DVT-SRS-020, -045) |
| `internal/web` | HTTP handlers, sessions, CSRF, login rate limit, embedded templates and CSS (DVT-SRS-060…-062, -066); known-risks page and warning (DVT-SRS-281, -282) |
| `internal/redact` | Secret scan and redaction of artefacts before writing (v0.2, DVT-SRS-152) |
| `internal/fakepeer` | Test only: synthetic PKI and scripted DICOM upper-layer/TLS peer for the association and TLS controls (v0.2) |

Python worker `modules/dvt/worker/libredvt_worker.py`: one process per
request, arguments on the command line, one JSON document on stdout, non-zero
exit only for worker failures (a failed DICOM check is a normal JSON result).
Commands: `versions`, `probe`, `iod`, `echo`, `store`, `find`, `move`,
`reject`, `compare`; since v0.2 `associate`, `tls-probe`, `fetch`, `qido`, `wado`,
`stow`; since v0.3 `pq-probe`, `revocation-probe`; since v0.4 `mwl`, `mpps`. The worker never decides a verdict; Go applies the rules, so the
pass/fail logic lives in one tested place. Network commands also get
`--impl-uid`/`--impl-version`: LibreDVT's own Implementation Class UID and
Version Name, computed in Go from the build version (`engine.Implementation`,
DVT-SRS-158, `docs/qms/uid-registry.md`; `LIBREDVT_DEV` for a development
build since issue #44); the worker sends them instead of
pynetdicom's and writes them in received files.

## 4. Test plans

```yaml
name: LibreDCM conformance
target: libredcm-lab          # name in the target registry
steps:
  - id: echo
    type: echo
    verifies: [DCM-SRS-001]
  - id: store
    type: store
    files: [fixtures/*.dcm]
    verifies: [DCM-SRS-002, DCM-SRS-003]
  - id: move
    type: move
    studies: from-store       # the studies sent by earlier store steps
    compare_pixels: true
    verifies: [DCM-SRS-010]
```

Unknown keys are errors (YAML decoder with known-fields checking). The plan's
SHA-256 goes into every report.

## 5. Deployment

- Image `libre/dvt`, built by `deploy/docker/Dockerfile.dvt`: Go build stage
  (pinned `golang` image), runtime on a pinned `python:3.12-slim-trixie`
  with every Python package pinned, indirect ones included, installed with
  `pip install --no-deps` and checked with `pip check`
  (`modules/dvt/worker/requirements.txt`); `pip` itself is then removed. The
  DICOM standard edition for `dicom-validator` is downloaded at build time
  and stored in the image (DVT-SRS-064). Runs as uid 10001 (DVT-SRS-065).
- A `test` build target runs the engine integration tests
  (`go test -tags engines ./modules/dvt/...`) inside an image with the real
  engines, so CI exercises the actual binaries.
- Compose file `deploy/compose/docker-compose.dvt.yml`: web port 8095 and
  Storage SCP port 11115 published on 127.0.0.1 (DVT-SRS-063), data volume
  `libredvt-data`, admin password from a Docker secret or env.

## 6. SOUP (tool configuration items)

LibreDVT is a QMS tool, so these are recorded as tool configuration items
(SOP-DEV-QMS-0011, IEC 62304 §8.1.2), not as product SOUP.

| Item | Version | Purpose | Licence |
|---|---|---|---|
| python:3.12-slim-trixie (LibreDVT 0.3 on, issue #54) | pinned by digest in `Dockerfile.dvt` (`sha256:5b5fe805…`, Debian 13.8, Python 3.12.16); `openssl`, `libssl3t64` and `openssl-provider-legacy` pinned together to Debian `3.5.10-1~deb13u1` (library and command-line tool always the same version, DVT-SRS-160); `libzstd1` pinned to its security fix `1.5.7+dfsg-1+deb13u1` until a base digest ships it; since 0.4 `libc6` and `libc-bin` pinned to `2.41-12+deb13u6` (DSA-6693-1), `login.defs` and `passwd` to `1:4.17.5-0+deb13u1`, and `pip` removed | runtime base; OpenSSL 3.5 brings the ML-KEM hybrid TLS groups and the `openssl` probe engine (DVT-SRS-165) | PSF / Debian; OpenSSL Apache-2.0 |
| python:3.12-slim-bookworm (LibreDVT 0.1–0.2; replaced in 0.3) | pinned by digest in `Dockerfile.dvt` (since 2026-12-01 `sha256:44cf1793…`, Python 3.12.16), plus six Debian security updates pinned to exact versions until a base digest ships them (issue #42) | runtime base | PSF / Debian |
| golang | as LibreDCM; 1.27.5 for 0.4.0 | build | BSD-3 |
| dicom3tools (PyPI wheel) | 20260927 (dicom3tools 1.00.snapshot.20260927113651) | `dciodvfy`, `dcentvfy` | BSD-style; wheel Apache-2.0 |
| dicom-validator | 0.9.0 | IOD validation | MIT |
| DICOM standard (DocBook, parts 3, 4, 6) | 2026d | rule source for dicom-validator | NEMA, free use |
| pydicom | 3.0.2 | read/compare DICOM | MIT |
| pynetdicom | 3.0.4 | DIMSE SCU/SCP | MIT |
| lxml | 6.1.3 | indirect, dicom-validator (DocBook parsing at build time) | BSD-3 |
| pyparsing | 3.3.3 | indirect, dicom-validator | MIT |
| go.yaml.in/yaml/v3 | already a libre-rws dependency | plan parsing | MIT/Apache-2.0 |
| golang.org/x/crypto (package `ocsp` only) | v0.60.0, already a libre-rws dependency (LibreWT); no change to `go.mod`/`go.sum` | parse and verify OCSP responses for revocation (LibreDVT 0.3, issue #67, DVT-SRS-180); its missing responder-EKU check is done by LibreDVT itself (decision log entry 37) | BSD-3 |

`golang.org/x/net` (v0.64.0) is in `go.mod` for other parts of the repository. It is not
compiled into LibreDVT (`go version -m`, 2026-12-30), so it is not in the table.

All are compatible with LibreDVT's Apache-2.0 licence. DVTk (LGPL) and
Wireshark (GPL) are not used in v0.1.

## 7. v0.2 design (DRAFT for approval)

Written 2026-11-19 by Hermes/Claude for issue #34 (decisions D1–D5 in
`v0.2-plan.md`). Details: `plan-schema.md` (targets, plans, settings) and
`evidence-model.md` (results). Requirements: `SRS.md` §6–§12.

```mermaid
flowchart TB
  subgraph Go["Go (modules/dvt), never decodes DICOM"]
    CLI["cmd/libredvt: run -targets FILE"]
    WEB["internal/web: targets with protocol, TLS and secret refs"]
    PLAN["internal/plan: strict schema, step type vs protocol"]
    TGT["internal/store: targets (dimse, dicomweb), strict JSON"]
    RUN["internal/runner: guards (lab only), one request at a time"]
    ENG["internal/engine: worker client, output schema check"]
    RES["internal/result: Evidence, assertions, DecideStep"]
    RED["internal/redact, result.Redact, report.Render: secret scan before write"]
    REP["internal/report: HTML, JUnit, JSON"]
  end
  subgraph Py["Python worker (libredvt_worker.py)"]
    ASSOC["associate, tls_reject"]
    DIMSE["echo, store, find, move, reject (TLS optional)"]
    WEBC["qido, wado, stow: http.client + ssl, strict multipart parser"]
  end
  CLI --> PLAN
  WEB --> TGT
  WEB --> PLAN
  PLAN --> RUN
  TGT --> RUN
  RUN --> ENG
  ENG --> ASSOC
  ENG --> DIMSE
  ENG --> WEBC
  ENG --> RES
  RUN --> RES
  RES --> RED
  RED --> REP
```

Design decisions (settled here so later cards do not decide them again):

1. **The worker does all network I/O, Go decides.** New worker commands:
   `associate`, `tls-probe`, `qido`, `wado`, `stow`. Each prints facts as
   JSON (`evidence-model.md` §3); Go checks the output's shape, builds the
   assertions and decides (DVT-SRS-143, -144). This keeps the v0.1 split and
   keeps DICOM decoding out of Go.
2. **DICOMweb client from the Python standard library.** `http.client` and
   `ssl`, with LibreDVT's own strict multipart parser (DVT-SRS-120). No new
   Python package is planned; DICOM JSON is read with pydicom (already
   pinned). If a card needs a new package, that is a SOUP change with its
   own evaluation.
3. **TLS from Python `ssl`.** One context factory used by every command:
   `minimum_version` TLS 1.2 (or 1.3), `check_hostname = True`,
   `verify_mode = CERT_REQUIRED`, CA file or system store. pynetdicom gets
   that context for DIMSE TLS. Refusal probes build their own narrow context
   and never carry credentials (DVT-SRS-105, -106).
4. **Secrets.** Go passes file paths only; the worker reads the files
   (DVT-SRS-153). Go also reads the configured secrets, only to scan
   artefacts before writing them (DVT-SRS-152).
5. **Independent test peers.** A tester must not share the libraries of
   what it tests, so LibreDVT's own controls avoid the worker's libraries
   (pynetdicom, Python `ssl`/OpenSSL, `http.client`) on the peer side:
   DICOMweb and TLS positive controls use test servers written in Go
   (`net/http`, `crypto/tls`) for the tests only; association controls use
   DCMTK peers (`storescp` with association profiles, `+tls`) and a Go
   raw-socket peer that sends scripted PDUs for abort, close, garbage and
   silence. Cross-check: Orthanc with its DICOMweb plugin, digest-pinned,
   test container only, never shipped. LibreDCM's libraries stay excluded
   (DVT-SRS-080, architecture test).
6. **Compatibility.** Target records without `protocol` are DIMSE; v0.1
   plans, results and reports are unchanged (DVT-SRS-110, -142, -145).

Implementation notes, card DVT-0.2/3 (2026-11-19, Hermes/Claude, DRAFT for
approval). They settle details the decisions above left open:

1. **`associate` uses a raw PS3.8 client in the worker, not pynetdicom.**
   pynetdicom hides what the target answered (for example a context missing
   from the A-ASSOCIATE-AC, an unparseable PDU, or role and asynchronous
   operations replies). The worker writes and reads the association PDUs
   itself with the standard library and reports every field; Go checks the
   shape (`engine.checkAssociate`) and decides (`runner/assoc.go`). v0.1
   steps keep pynetdicom.
2. **One TLS client context factory** (`tls_client_context` in the worker) for
   `associate`, the v0.1 DIMSE steps and later DICOMweb: TLS 1.2 or the
   target's 1.3 minimum, `CERT_REQUIRED`, `check_hostname`,
   `hostname_checks_common_name = False`, CA file or the image's trust
   store, optional client certificate. A policy check refuses any context
   that does not hold these values, so a code change that weakens one fails
   the step as an engine error before any connection. The cipher list is
   OpenSSL's default for the pinned image; a server that offers only legacy
   suites (for example RSA key exchange with CBC) fails the handshake. That
   is a fail-closed outcome, recorded in the evidence.
3. **Refusal probes** (`tls-probe`) build their own narrow context: no
   client certificate, no token, the old version offered at OpenSSL security
   level 0 so the image can really offer TLS 1.0 and 1.1. They report an
   observation (`handshake_completed`, `handshake_alert`, `dicom_reply`, …);
   `runner.probeVerdict` maps it, and only a clear refusal passes.
4. **Built-in Storage SCP with TLS** during a `move` to a TLS target uses
   `scp_tls_cert`/`scp_tls_key`, verifies the target's client certificate
   against the target's CA and requires it unless the target sets
   `move_client_cert: optional`. Without the SCP certificate the step fails;
   there is no clear-text fallback.
5. **Go test peer `internal/fakepeer`** (test only; an architecture test
   allows only `_test.go` files to import it): a synthetic PKI built with
   `crypto/x509` (root, intermediate, unrelated CA; good, wrong-host,
   CN-only, expired, not-yet-valid, self-signed and client leaves) and a
   scripted upper-layer peer on `crypto/tls`/`net` that can accept, reject,
   abort, close, send garbage, stay silent, drop or add a context, answer
   roles and asynchronous operations, misbehave on release, connect back
   for a move, and record what it received. It shares no code
   with the worker (Python `ssl`/OpenSSL), so a defect in one cannot hide a
   defect in the other.
6. **No verification bypass anywhere in non-test code**
   (`TestNoTLSVerificationBypass` scans the Go and Python sources outside
   `internal/fakepeer` and test files for `InsecureSkipVerify`, `CERT_NONE`,
   `_create_unverified_context`, a Common Name fallback and a disabled
   host-name check).

Implementation notes, card DVT-0.2/4 (2026-11-19, Hermes/Claude, DRAFT for
approval):

1. **DICOMweb client on the standard library.** The worker's `qido`,
   `wado` and `stow` commands use `http.client` over a socket wrapped by
   the one TLS context factory, one connection per request
   (`Connection: close`), no redirect following, and a strict multipart
   parser written for LibreDVT (RFC 2046/2387: boundary only from the
   Content-Type, CRLF-anchored delimiters, closing delimiter required).
   No new dependency.
2. **Facts in the worker, decisions in Go.** The worker reports exchanges
   (`HTTPInfo` with status, headers, body size/SHA-256/excerpt, part
   facts), resolved query keys and keywords (it has the DICOM dictionary;
   Go has none, DVT-SRS-080), the values of the checked tags per QIDO
   object, per-part DICOM facts, metadata values and STOW response items.
   `engine/dicomweb.go` holds the output to its schema (exchange order,
   closed value sets, redacted `Authorization`, TLS facts on every https
   request); `runner/dicomweb.go` builds every assertion. Pixel comparison
   and object validation reuse the v0.1 `compare` and validation engines on
   the received parts.
3. **`from_store` searches one UID at a time** on the level's unique key,
   so an archive's default page size cannot hide an object; `wado
   from_store` retrieves each stored study and expects exactly the stored
   instances (as v0.1 `move`). With `compare_pixels` and no
   `transfer_syntax`, LibreDVT asks for `transfer-syntax=*` (stored syntax):
   without a parameter PS3.18 lets a server answer Explicit VR Little
   Endian, which the pixel check would report as a transcode.
4. **Go DICOMweb test server** `internal/fakepeer/web.go` (test only, same
   import restriction): `net/http`, `mime/multipart` and `encoding/json`
   with about 50 fault switches (wrong boundary, truncated multipart,
   non-DICOM part, wrong UIDs, failed instances reported as success,
   redirects, oversized bodies, a token echoed into an error page). It
   records each request's `Authorization`, the SHA-256 of each STOW part and
   the maximum number of requests in progress at once (counted before any
   response byte is written, so a sequential client can never be reported
   as parallel; `TestWebConcurrencyMeasurement` shows parallel requests are
   caught).
5. **`tls_reject` on DICOMweb targets** reuses the probe with one bare HTTP
   request (`--base-url`); see `cybersecurity.md` for the HTTP 400 rule.

Implementation notes, card DVT-0.2/5 (2026-11-22, Hermes/Claude, DRAFT for
approval):

1. **One runner for CLI and web.** `Config.runner` in `cmd/libredvt` builds
   the plan runner for both `libredvt serve` and `libredvt run`; only the
   secrets directory differs (web: `secrets_dir`; CLI: none). Parity tests
   run one plan and one target through both paths and compare verdicts,
   assertions, problems, exchanges and instances (DVT-SRS-146).
2. **Target forms on the target-file schema.** `web.TargetFromForm` maps
   the two forms (DIMSE, DICOMweb) to `store.Target` and calls the same
   `Normalize` as a target file; fields of the other protocol are copied so
   they are rejected as in a file. Unknown form fields are refused, so an
   inline secret cannot be posted. Saving also checks that every referenced
   file lies under `secrets_dir` (`Target.CheckRefsUnder`, no file read);
   the page shows the run-time file check (`LoadSecrets`, values dropped).
3. **Reports.** `report.EndpointIdentity` collects TLS versions, ciphers,
   distinct peer certificates (with validity at the start of the run) and
   Implementation Class UID/Version Name pairs from the evidence. The HTML
   template renders it and each step's evidence; JUnit gets the same facts
   as properties and every assertion in `system-out`. `result.Run` gained
   `target_info` (omitted when empty), so v0.1 runs round-trip unchanged
   (golden files from the v0.1 code in `report/testdata`).
4. **Template set per server.** `report.Template()` parses a fresh template
   set: html/template cannot clone a set that has already rendered, which
   failed the web UI when a report had been written earlier in the same
   process (found by the parity test).
5. **Bundled example plans** in `modules/dvt/plans/`: `libredcm-smoke-tls`,
   `generic-dicom-tls-audit` (no lab-only step), `generic-dicomweb-audit`
   (keeps no response-body excerpts).

Test-only configuration items added by v0.2 (recorded in the tool
validation when first used): Orthanc and its DICOMweb plugin (GPL-3.0 /
AGPL-3.0, used only as an unmodified test container, not distributed with
LibreDVT; first used in card DVT-0.2/4: `orthancteam/orthanc:26.11.1@sha256:25738bcd515926ac8d33cacf09729a410a32c0a65d6cb8e61bd86fce81a4cd30`,
Orthanc 1.13.1, DICOMweb plugin 1.24), DCMTK 3.6.7 (BSD, already used for
LibreDCM conformance).

**Printable reports (card DVT-0.2/6, DRAFT for approval).**

The HTML report is self-contained (inline stylesheet, no script). For a PDF
deliverable the user prints it from a browser. The embedded stylesheet has
one `@media print` block: light colours whatever the reader's colour scheme,
every `<details>` section open (Chromium's `::details-content`), no scroll
boxes or height limits that would clip content, rows and headings kept
together, and the first (step name) column broken only between words
(DVT-SRS-157). No PDF library is added: the PDF of the sample audit was
printed with Chromium 155 headless (`--print-to-pdf`), a documentation tool
outside the product. Report markup is unchanged, so v0.1 reports still
render identically (DVT-SRS-145).

## 8. v0.3 design (DRAFT)

Written 2026-12-11 by Hermes/Claude (issue #48, card L4a) from the design
spike in `evidence/v0.3-design/`. Scope: `v0.3-plan.md`; requirements
DVT-SRS-160…185 (SRS §13–§17).

### 8.1 Platform

- Worker base image moves from `python:3.12-slim-bookworm` (OpenSSL 3.0.22)
  to `python:3.12-slim-trixie` (OpenSSL 3.5), pinned by digest. Python stays
  at 3.12 so the only platform variable is the OS and OpenSSL (DVT-HAZ-013).
  The Debian `openssl` package is added for the command-line tool; its
  version must equal the library's (DVT-SRS-160).
- The Go build stage is unchanged (`golang:<v>-bookworm`): Go's TLS stack is
  not used for any check.
- The 0.2.0 image stays available for the comparison run of DVT-SRS-161.

### 8.2 Why the probe uses the `openssl` command-line tool

Python's `ssl` module (3.12, 3.13 and 3.14) cannot report the negotiated
key-exchange group or set the offered groups (spike result). The options
were:

| Option | Verdict |
|---|---|
| `openssl s_client` from the image, run by the worker as a subprocess | **Chosen.** Same OpenSSL as the worker; independent of LibreDCM; offer set exactly with `-groups`; output formats pinned by parser tests on recorded real output (DVT-SRS-166) |
| Go `crypto/tls` in the Go backend | Rejected: LibreDCM uses the same TLS stack, so a defect in it would hide in both the product and the tester (independence rule, DVT-SRS-080) |
| ctypes calls into libssl through Python's SSL object | Rejected: depends on CPython internals, can crash the worker, hard to validate |
| Waiting for a Python version with a group API | Rejected: not available in any released Python checked |

Rules for the subprocess (same as the other engines): fixed argument vector,
no shell; the host, port, server name and offer come from the validated
target; the client key reaches `openssl` only as a file path (DVT-SRS-153);
timeout and output cap; the exit status and both output streams are kept in
the evidence. The Go side decides every verdict from the worker's JSON, as
for all other steps.

*Implemented in card L4c (issue #58):* the worker command `pq-probe` runs
`s_client -nocommands -no_ticket -showcerts -verify_return_error
-min_protocol … -groups <offer>` (until 0.3 `-no-interactive` instead of
`-nocommands`, see §8.3) with `-servername`/`-verify_hostname` (or
`-verify_ip`), the target's CA file and, when configured, its client
certificate. It removes session state (`SSL-Session:` block, tickets,
resumption secrets) before returning the output; Go parses it
(`internal/engine/pq.go`: exact line formats, exact group table, every
other output an engine error) and decides (`internal/runner/pq.go`). The
`default` offer is OpenSSL 3.5's default list written out
(`*X25519MLKEM768/*x25519:secp256r1/x448:secp384r1:secp521r1/ffdhe2048:ffdhe3072`),
so an OpenSSL update cannot change it unnoticed. Recorded real outputs
in `internal/engine/testdata/sclient/` pin the formats. One finding from
them: when certificate or host-name verification fails, `s_client` still
prints the negotiated group and a session line; such a probe is a TLS
problem and its group is never used. A second, from the comparison run's
DCMTK "AES" peer: the `New, …, Cipher is …` line names the *cipher's*
protocol version (`SSLv3` for AES128-SHA, `TLSv1.0` for
ECDHE-RSA-AES128-SHA in a TLS 1.2 session), so the version is read from
the `Protocol:` line, and a TLS 1.2 session with a static-RSA suite (no
ephemeral key) is recorded as key exchange `RSA`, class `classical`.

### 8.3 Probe and verdict logic

- One probe per offer (`default`, `classical`, `pq`, `cnsa`), sequentially
  (DVT-SRS-155). A probe ends after the handshake: for DIMSE no
  A-ASSOCIATE-RQ is sent, so the target logs a TLS connection without an
  association.
- Group names are mapped by an exact table to `pq-hybrid`, `pq` or
  `classical`; unknown names and unknown output formats are engine errors
  (DVT-SRS-166).
- "Classical refused" is credited only when a `pq` or `cnsa` probe to the
  same target completed in the same step (DVT-SRS-168), so a target that
  refuses every handshake cannot pass `pq-required`.
- *Added in issue #75:* a fifth probe, `tls12` (classical groups, TLS 1.2
  only, `s_client -max_protocol TLSv1.2`; the worker echoes the limit and
  Go checks it). A server that supports TLS 1.3 answers the `classical`
  probe on TLS 1.3, so without it the TLS 1.2 path, which DICOM PS3.15
  B.12/B.13 servers must keep and which cannot carry ML-KEM, was never
  seen; a hybrid-only TLS 1.3 server that still allowed RSA key transport
  on TLS 1.2 would have passed `pq-required`. Classical acceptance is reported as a
  warning naming the TLS version (decision 43, DVT-SRS-189). The PQC
  readiness audit plans are plan files only: no new step type.
- *Added on 2026-12-27:* the `classical` offer has a key share for X25519
  only. A server that refuses instead of asking for another key share hides
  that it accepts other groups, and a server may accept a classical group the
  offer does not name (X448). So before a refusal earns a pass
  (`pq-required`, `cnsa`), four `classical-keys` probes offer every
  classical TLS 1.3 group OpenSSL 3.5 has, each with its key share (at most
  four per handshake, OpenSSL's limit), and a last one repeats a post-quantum offer, to show that the target still answers
  (DVT-SRS-174). This confirmation is also why alert 10, which Java sends for
  "no common group", can count as a refusal of the classical offers
  (DVT-SRS-173).
- *Added in issue #104:* a TLS 1.3 client completes its handshake before the
  server has checked the client certificate. The 0.3 probe closed the
  connection at once (`s_client -no-interactive`), so a rejection was seen or
  missed by timing. The worker now holds `s_client`'s stdin open and
  writes nothing. If the target sent a CertificateRequest on TLS 1.3, it
  waits for the target to end the connection, for a session ticket (a server
  that asked for a certificate can send one only after the client's flight,
  RFC 8446 4.6.1), or for 5 seconds; otherwise it closes at once. It
  reports what ended the connection, how long it waited and whether a ticket
  came; Go decides the answer (DVT-SRS-171).
- *Added in issue #73:* the `cnsa` probe limits the TLS 1.3 suites to
  TLS_AES_256_GCM_SHA384 (`s_client -ciphersuites`; the worker echoes the
  suites and Go checks the echo), and the `cnsa` level asserts group and
  cipher separately: a Go server picks AES-128 when it is offered, so the
  group alone proved nothing about AES-256 (DVT-SRS-186).
- *Added in issue #73:* Go's `crypto/x509` (Go 1.26) parses ML-DSA
  certificates with an unknown key and signature algorithm. LibreDVT reads
  the two algorithm identifiers itself with `encoding/asn1` (standard
  library, no new dependency) and names ML-DSA-44/65/87 only by exact OID
  with absent parameters (RFC 9881); everything else stays unrecognised
  (DVT-SRS-187). Each certificate, signature type and probe also gets an
  information-only authentication class (DVT-SRS-188).
- Certificate algorithms come from the chain the target presents
  (`openssl s_client -showcerts`), so they are the same certificates the
  data connections verify (DVT-SRS-167). *Changed in card L4c:* the PEM
  blocks are parsed in Go with `crypto/x509` instead of reading the text
  of `openssl x509`, because a structured parse cannot misread a changed
  text layout (a DVT-HAZ-011 cause). Independence is kept: this reads
  certificate fields, it is not the TLS stack under test, and the key
  types are checked against certificates made by OpenSSL (`s_server`
  peers, recorded fixtures) as well as by Go.
- *Added in 0.4:* the revocation handshake (`revocation-probe`, §8.4) asks for an uncompressed
  certificate (`s_client -no_rx_cert_comp`). Java 27 compresses its certificates for a
  client that allows it (RFC 8879), and the output then shows no Certificate message.
- The *Endpoint identity* probe (DVT-SRS-170) is information only and is
  never an input to a verdict.

### 8.4 Per-target TLS settings and revocation

New fields in a target's `tls` block, with defaults that keep v0.2
behaviour: `legacy_ciphers: refuse`, `old_version_probes: allowed`,
`revocation: check` (decision log entry 30); existing
`move_client_cert: required` already applies per target (decision 14).
`plan-schema.md` is updated with the fields when cards L4d/L4e build them.
Built in card L4d (issue #65): `legacy_ciphers: allow` adds the worker
option `--legacy-ciphers` to the target's own connections and to its
`tls_reject` probes (a probe would otherwise be "refused" for the wrong
reason), never to the key-exchange probes; Go classifies the negotiated
suite (TLS 1.2 suites other than ECDHE/DHE have no forward secrecy) and
adds the warning or, under `refuse`, an engine error. The `refuse` offer
is Python's default list, the v0.2 offer, unchanged. `old_version_probes`
is enforced in Go before the worker is called. The run records the
target's TLS settings and its failed handshakes (`tls_settings`,
`handshake_failures`, evidence model §3).
Revocation was built in card L4e (issue #67; decision log entries 33–36).
Once per run, after the steps, the worker runs one more handshake,
`openssl s_client -status -msg`, with empty stdin and
`-no-interactive` (no application data sent), and returns only the hex of
the server's Certificate and CertificateStatus handshake messages, the
verify result, the protocol and the OCSP summary line. Go decodes the
messages exactly (RFC 8446 §4.4.2 and RFC 5246 §7.4.2 / RFC 6066 §8):
every length must add up, and any surplus, unknown type or contradiction
with OpenSSL's own summary is an engine error. The chain and the stapled
OCSP response come from those bytes, never from OpenSSL's text. Go then
checks the leaf and each intermediate (not self-signed anchors) against
three sources. The first is a stapled OCSP response (`x/crypto/ocsp`;
signature by the issuer or by an issuer-signed responder with the
OCSP-signing EKU; serial; thisUpdate/nextUpdate). The second is the
target's CRL files (`crypto/x509`; issuer signature; currency). The third,
only with `revocation_lookups: allowed`, is the certificate's own HTTP(S)
CRL distribution points and OCSP URLs. For lookups the worker's `fetch`
command makes one request at a time, with no proxy, no redirects, no
Authorization header, no client certificate, and the plan's
`max_response_bytes`. A revocation in any valid source wins. Otherwise a
certificate is good if any source says so validly, undetermined if
sources existed but none could tell, and `no_source` if there were none.
The chain takes the worst status. The result applies to each step whose
own connection verified the same leaf (SHA-256 recorded by the step):
v0.2 steps get the assertion `tls.revocation`, and v0.1 steps get a
message and, for a warning, the verdict pass with warnings. `no_source`
under `check` adds nothing to steps (entry 33), so 0.2 plans keep their
verdicts. The issuer of an intermediate is looked up in the target's CA
file or the image trust store.

### 8.5 Test peers

Test-only, never shipped: the Go `internal/fakepeer` server with
`CurvePreferences` set to hybrid-only, classical-only or Go's default, and
certificates on P-384 (new default, card L3), RSA-3072, and, as positive
controls, P-256, RSA-2048 and Ed25519; OpenSSL 3.5 `s_server` (default,
hybrid-only, `SecP384r1MLKEM1024`); OpenSSL 3.0 `s_server` from the 0.2.0
image as a real classical peer; DCMTK from Debian trixie (linked to OpenSSL
3.5) for the DICOM TLS cross-check. Go peers log
`ConnectionState().CurveID`, which is the independent reference for every
probe result (DVT-SRS-165).

### 8.6 Tool configuration items that change

| Item | Change |
|---|---|
| Worker base image | `python:3.12-slim-bookworm` → `python:3.12-slim-trixie`, digest-pinned |
| OpenSSL (library and `openssl` tool) | 3.0 → 3.5 (Debian trixie); tool newly used as an engine |
| dicom3tools, dicom-validator, pydicom, pynetdicom | Same versions, reinstalled on the new base; covered by DVT-SRS-161 |
| DCMTK (test-only cross-check peer) | Debian trixie package, OpenSSL 3.5 |

## 9. v0.4 design: workflow services (DRAFT)

Written 2026-12-23 by Hermes/Claude (issue #102, card W0) after the design
spike in `evidence/v0.4-design/`. Requirements: `SRS.md` §18–§22; schema:
`plan-schema.md` §6. `mwl` and `mpps` are built so far (cards W1 and W2,
`evidence/v0.4-mwl/`, `evidence/v0.4-mpps/`). `commit` and
`emulate` move to 0.5 (decision-log entry 79).

### 9.1 Where the work happens

The split stays: the worker talks DICOM and reports facts, Go decides
(decision log entry 54). No new library enters the image. New worker
commands:

| Command | Lifetime | Output |
|---|---|---|
| `mwl` | one query | one JSON document; for a `production` target without values (DVT-SRS-192) |
| `mpps` | one step or phase | one JSON document |
| `commit` | request, listener and wait in one process | one JSON document |
| `emulate` | the whole plan | one JSON line per event, read by Go while the plan runs; ends when Go closes its standard input |

`emulate` is the first worker command that streams. Go checks every line
against the schema as it arrives; an unknown or broken line, or an exit
before Go asked for it, is an engine error.

The attributes a later step needs from a worklist item stay in Go's memory
for the run and reach the worker on standard input, not on the command line.

The clean-up after an unfinished `mpps` step (DVT-SRS-225) is a separate
worker call on a new association, started by Go. So it also runs when the
worker crashed, the association broke or the run was cancelled.

### 9.2 What the spike showed

| Question | Result | Effect on the design |
|---|---|---|
| Can pynetdicom 3.0.4 receive a commitment report in every way the standard allows? | Yes: on the same association, on a new one (the target proposes the SCP role), and before the N-ACTION response | One `commit` command; the listener is always on, because Orthanc reports on a new association even when the first is still open |
| Do independent SCPs refuse what they must? | dcm4che `mppsscp` answers 0x0106, 0x0111, 0x0112, 0x0120 and 0x0110 with Error ID 0xA710, as PS3.4 F.7.2 says | The exact codes can be expected; other failure codes are only a warning |
| Do independent worklist servers return every requested key? | `wlmscpfs` does, and ignores incomplete items. Orthanc's plugin leaves out attributes its file does not hold, Type 1 included | The return-key check finds a real fault in a real product; Orthanc serves as its positive control |
| What does a query without matching keys do? | Both servers return the whole worklist | A matching key is required |
| Can pynetdicom play the PACS/RIS side? | Yes for DCMTK `findscu`, dcm4che `findscu` and `modality --mpps`, and Orthanc as commitment SCU | The emulator can be built on it |
| What happens on a malformed association request? | dcm4che `stgcmtscu` and `modality --stgcmt` send presentation context ID 2 (PS3.8 allows only odd IDs). pynetdicom's reactor thread ends with an exception, the client waits without an answer, and the server reports nothing | DVT-SRS-262. Candidate, to be proven in card W3: check the first PDU with the worker's own PS3.8 code (used by `associate`) before pynetdicom handles it |

### 9.3 Test configuration items

Test only, never in the image (decision log entry 55):

| Item | Version | Use | Licence |
|---|---|---|---|
| DCMTK | 3.6.9 (Debian trixie) | `wlmscpfs`; `findscu -W` against the emulator | BSD |
| DCMTK, other versions | 3.6.7 (OpenSSL 3.0, as in §7) and 3.7.0 (conda-forge, OpenSSL 3.5.10) | TLS peers for `tls_pq`, the comparison with 0.3.0 and client certificates | BSD |
| Orthanc | the image already used since 0.2 (1.13.1, `sha256:25738bcd…`), with its Worklists plugin | worklist; commitment as SCP and as SCU | GPL-3.0 / AGPL-3.0 |
| dcm4che tools (new) | `dcm4che/dcm4che-tools:5.35.1@sha256:b5a622b6e2050ca24c38788b5defa71347bfc9f76e3aa467266d4d8cc9bbd6ce` | `mppsscp`; `dcmqrscp` (the only peer here that reports on the same association); `mppsscu`, `modality` and `findscu` against the emulator | MPL-1.1 / GPL-2.0 / LGPL-2.1 |
| Go peer `internal/fakepeer` | this repository | scripted wrong answers for the positive controls | — |

dcm4che cannot test the emulator's commitment service because of the context
ID fault above; Orthanc does that. Evaluation of dcm4che:
`docs/qms/tool-validation/README.md` and SOP-DEV-QMS-0006 §6.
