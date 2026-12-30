# LibreDVT cybersecurity notes

| | |
|---|---|
| Document | DHF-DVT-CYBER |
| Status | **Built and verified for 0.4.0.** Approved for 0.4.0 by the merge of the pull request that changed this line (SOP-DEV-QMS-0001 §5.3; decision-log entry 106). "DRAFT" in the sections below is the state when each was written; parts for 0.5 stay drafts (written 2026-11-10 by Hermes/Claude) |
| Related | `risk-management.md` (DVT-HAZ-002, DVT-HAZ-003), `architecture.md`, [`decision-log.md`](decision-log.md) (decisions of 2026-12-01) |

LibreDVT is an internal test tool, not a cyber device under FD&C §524B. It
still handles possibly sensitive files and talks DICOM to other systems, so
the controls below apply.

| Asset / interface | Threat | Control |
|---|---|---|
| Web UI (port 8095) | Unauthorised access; credential guessing; CSRF | Login required for everything except `/login` and `/healthz` (DVT-SRS-061); no default password, start refused without one; password compared in constant time with the configured secret; session cookie `HttpOnly`, `SameSite=Strict`, `Secure` when served over TLS; inactivity timeout; CSRF token on every POST (DVT-SRS-062); login rate limit (DVT-SRS-062); published on 127.0.0.1 by default (DVT-SRS-063). A second cookie, `libredvt_known_risks`, records that the known risks were accepted in this browser (DVT-SRS-282); it holds a hash of version and document, no secret, and gives no access; same attributes as the session cookie, kept for one year |
| Uploaded files and reports | PHI disclosure; path traversal through zip entries or file names | Synthetic-data warning (DVT-SRS-066); delete function (DVT-SRS-045); uploads stored under random IDs; zip entries with absolute paths or `..` rejected; size limits on uploads and zip expansion |
| Engine execution | Command injection through file names or plan values | Engines run with `exec` argument vectors, never a shell; arguments come from stored file paths under the data directory and validated plan fields (AE titles ≤ 16 chars, ports 1–65535, hosts without spaces) |
| Built-in Storage SCP (port 11115) | Unsolicited stores filling the disk | Runs only during a move step (DVT-SRS-026); accepts only the AE titles of the step's target; published on 127.0.0.1 by default |
| Test targets | Tests run against a clinical PACS | Production guard (DVT-SRS-028) |
| Data at rest | Other local users reading results | Data directory files written 0600 and directories 0750, owned by the container user (uid 10001) |
| Supply chain | Vulnerable engine or base image | Every Python package pinned (indirect ones too) and base images by digest (DVT-SRS-065); image scanned with Trivy in CI (blocking for fixed HIGH/CRITICAL OS packages, CI job `libredvt`) |

DICOM TLS to targets is not in v0.1 (planned for v0.2 with the association
and security tests).

## v0.2 threat model: outbound connections (DRAFT for approval)

Written 2026-11-19 by Hermes/Claude for issue #34. v0.2 adds outbound DICOM
TLS, outbound HTTP(S) to DICOMweb servers, deliberate refusal probes, and
new secrets (bearer tokens, client private keys). Targets may belong to
clients and other vendors (intended use, user T4), so LibreDVT must protect
the client's credentials and systems as well as its own results.

### Data flow and trust boundaries

```mermaid
flowchart LR
  subgraph Host["Auditor workstation or CI (trusted)"]
    U[Operator browser or CLI]
    subgraph C["libre/dvt container, uid 10001"]
      G[Go: web UI, runner, verdicts, redaction]
      W[Python worker: pynetdicom, ssl, http.client]
      D[(Data directory: targets, runs, reports)]
    end
    S[(Secrets: token files, client keys, CA files)]
  end
  subgraph Net["Client or vendor network (untrusted)"]
    TD[DIMSE target, optional TLS]
    TW[DICOMweb target, HTTP or HTTPS]
    O[Other origins: redirect or Retrieve URL hosts]
  end
  U -- "HTTPS or HTTP, 127.0.0.1, login + CSRF" --> G
  G -- "exec, argv without secrets" --> W
  S -. "read-only mount" .-> W
  S -. "read for redaction scan" .-> G
  G --> D
  W -- "DICOM over TLS 1.2+" --> TD
  TD -- "C-MOVE to built-in SCP, TLS 1.2+" --> W
  W -- "HTTPS, bearer token to own origin only" --> TW
  W -. "never contacted" .-> O
```

The boundary that matters for v0.2 is between the container and the
client's network: everything a target sends is untrusted input, and
nothing secret may cross it except the bearer token to the target's own
origin over TLS (or loopback HTTP).

### Threats and controls

| Interface / asset | Threat | Control |
|---|---|---|
| DICOM TLS to targets | Man in the middle; a target with a wrong or expired certificate reported as secure | TLS 1.2+ only; chain verified against the target's CA or the trust store; host name checked against subjectAltName; no bypass setting exists (DVT-SRS-100…-103); TLS details recorded (DVT-SRS-107) |
| Refusal probes (`tls_reject`) | The probe itself leaks credentials or data over a weak or plaintext connection | Probes send no token, no client certificate and no DICOM data beyond the association request or HTTP request line (DVT-SRS-106) |
| DICOMweb requests | Token sent in clear; token sent to a redirect or Retrieve URL host; token sent to the wrong target | Bearer only over HTTPS or loopback HTTP (DVT-SRS-112); token only to the target's own origin (DVT-SRS-111); redirects never followed (DVT-SRS-151); Retrieve URLs to other origins never requested (DVT-SRS-132) |
| Built-in Storage SCP with TLS | Unsolicited stores; a peer impersonating the target | Runs only during a move step (DVT-SRS-026); TLS 1.2+ with LibreDVT's own certificate; peer certificate verified against the target's CA, required by default (DVT-SRS-108); 127.0.0.1 by default |
| Bearer tokens, client keys, SCP key | Disclosure in reports, logs, stored runs, process list, error messages | File references only, no inline fields (DVT-SRS-141); never in worker argv or environment (DVT-SRS-153); `Authorization` redacted; every artefact scanned for configured secrets before writing, a hit fails the run (DVT-SRS-152); web-managed references limited to `secrets_dir`; Compose mounts secrets read-only as Docker secrets |
| Responses from untrusted targets | Memory or disk exhaustion; parser bugs triggered by hostile multipart, JSON or DICOM | Size and count limits on bodies, parts, JSON and pages, fail on reaching them (DVT-SRS-154, -117); strict multipart parser (DVT-SRS-120); worker runs per request as non-root, its crash is an engine error (DVT-SRS-150); received data stays under the run's directory |
| Target configuration (web UI) | Authenticated user aims LibreDVT at arbitrary hosts (server-side request forgery) or reads arbitrary files through a CA/key path | Targets editable only after login with CSRF (DVT-SRS-061, -062); certificate and secret paths limited to `secrets_dir`; outbound requests only to configured targets, one at a time (DVT-SRS-155) |
| Client systems | Overload or data written into a production system during an audit | Data steps only against `lab` targets (DVT-SRS-028, -134); one request at a time (DVT-SRS-155); page maximum; audits need the client's written authorisation (user docs) |
| Audit reports | Report shared with a client exposes another client's data or secrets | Synthetic test data only; secret scan; one target per run; report records target identity and certificate fingerprint for the right client |

### Residual risks and open points

- Python's `ssl` module (OpenSSL in the pinned base image) may refuse to
  offer TLS 1.0/1.1 at its default security level. Then `tls_reject` with
  `tls_version` is an engine error (fail), which is safe but blocks that
  check. Card DVT-0.2/3 showed the pinned image does offer both when the
  probe lowers the security level (TLS 1.0 and 1.1 handshakes completed
  against the Go test peer and DCMTK's AES profile).
- The redaction scan finds configured secret values only. A secret the
  operator never configured (e.g. typed into a plan name) cannot be known;
  the user guide says not to.
- Certificate revocation (CRL/OCSP) is not checked in v0.2. Recorded as a
  known limitation in the user documentation, the release notes and the
  tool risk analysis (Patrick Mulcahy's decision 16 of 2026-12-01,
  [`decision-log.md`](decision-log.md)). Revocation checking is planned for
  the next version: policy card `t_05481380`, implementation card
  `t_14d8327d` (board `libredvt-v02`).

### Decisions of 2026-12-01 affecting security behaviour

Source: Patrick Mulcahy's answers to status report
DVT-MSR-2026-11-adhoc-1026 (Google Doc
`105SeQ3hOAHBQeHPIZ_1NC2hrXDQPKRECYsxDBy0_gpo`, last edited 2026-12-01
09:55 EST), recorded in [`decision-log.md`](decision-log.md).

- **Final:** bearer tokens over `http://` only to loopback (7); a TLS-version
  probe the image cannot perform is an engine error (8); bearer tokens ≥ 16
  characters of the RFC 6750 set, one line (9); no clear-text fallback for a
  target with a `tls` block (12); STOW warnings fail unless
  `allow_warnings` (18); Retrieve URLs on another origin are never
  requested (19).
- **Interim, current safer default kept until evaluated:** legacy-only
  cipher servers fail the handshake with no option to allow them (13, card
  `t_3cb6c112`); the Storage SCP requires the target's client certificate
  on TLS moves unless the target sets `move_client_cert: optional` (14,
  `t_f4a11c8c`); refusal probes at OpenSSL security level 0 without
  credentials (15, `t_b31c3bb8`); HTTP 400 counts as a DICOMweb plaintext
  refusal (17, `t_bb9a41fb`); body excerpts 64 KiB for user plans, 0 in the
  bundled DICOMweb audit (21, `t_f2b91699`); referenced files outside
  `secrets_dir` refused on save (22, `t_4e4f195b`); any TLS field turns TLS
  on (23, `t_1f5efeae`). Patrick asked for settings 13–16 to be per allowed
  connection (by AE title), not global; whether that means LibreDVT
  per-target settings, LibreDCM per-calling-AE settings or both is to be
  confirmed in the cards.
- **Development builds** now identify as `LIBREDVT_DEV` / `LIBREDCM_DEV`
  (decision 2, issue #44). Identification only; no change to any network,
  TLS or secret path.

### Implemented controls (card DVT-0.2/2, 2026-11-19, DRAFT for approval)

- Strict target schema in the registry and in target files: unknown
  fields, inline secret fields (`token`, `password`, `private_key`) and
  switches such as `insecure_skip_verify`, `verify` or `check_hostname`
  are rejected (DVT-SRS-140, -141, -103). A registry with one bad record
  is not loaded at all.
- Bearer tokens over `http://` only to `localhost`, 127.0.0.0/8 or ::1
  (DVT-SRS-112), checked when the target is loaded.
- Referenced files are checked at the start of each network step:
  absolute path, regular, non-empty, at most 1 MiB, and under
  `secrets_dir` for web UI runs. Errors name the field, never the content
  (DVT-SRS-141).
- Tokens must be one line of at least 16 RFC 6750 token characters, so
  they cannot inject a header and the scan finds them in every artefact.
- Every process LibreDVT starts (worker and dicom3tools) is refused when a
  configured secret, or its base64 or URL-encoded form, appears in its
  argument vector or environment (DVT-SRS-153).
- Step results, the finished run and the JSON/HTML/JUnit bytes are each
  scanned for the configured secrets; a hit is replaced by `[REDACTED]`
  and fails the run (DVT-SRS-152, `evidence-model.md` §7).
- Until the TLS engine exists, a DIMSE target with a `tls` block refuses
  every step instead of connecting in clear text. (Superseded by card
  DVT-0.2/3 below.)

### Implemented controls (card DVT-0.2/3, 2026-11-19, DRAFT for approval)

- DIMSE TLS is built. Every connection to a TLS target (the `associate`
  step and the v0.1 `echo`, `store`, `find`, `move`, `reject` steps) uses
  one client context: TLS 1.2 or the target's 1.3 minimum, certificate
  chain to the target's CA file or the image trust store, host name checked
  against subjectAltName only (no Common Name fallback), optional client
  certificate. A policy check refuses a context without these values
  (DVT-SRS-100…-104).
- A v0.1 step against a TLS target fails unless the worker reports a
  verified TLS connection with a version, so a clear-text or unverified
  fallback can never pass (DVT-SRS-100, -107).
- TLS facts (version, cipher, peer subject, issuer, SANs, validity,
  SHA-256 fingerprint, whether a client certificate was offered) are in the
  evidence and the step messages of every TLS step (DVT-SRS-107).
- `tls_reject` probes carry no client certificate, no key and no token, and
  send at most the A-ASSOCIATE-RQ. Go refuses a probe result that says a
  client certificate was sent, and passes the probe only the CA path, never
  the key pair (DVT-SRS-105, -106). Only a clear refusal passes; a timeout,
  connection error or local error is a problem, not a pass.
- The CA file and the client certificate/key pair are checked in Go before
  any connection; messages name the field, never the content.
- The built-in Storage SCP listens with TLS for a move to a TLS target,
  verifies the target's client certificate against the target's CA and
  requires it by default (`move_client_cert: required`). Without
  `scp_tls_cert`/`scp_tls_key` the move fails; there is no clear-text
  fallback (DVT-SRS-108).
- No verification bypass exists in non-test code; an architecture test
  scans the Go and Python sources for one (DVT-SRS-103).
- Cipher suites: the client uses OpenSSL's default list for the pinned
  image (forward-secret suites). A server offering only legacy suites, for
  example DCMTK's retired AES profile (AES128-SHA), fails the handshake.
  That is a fail-closed result; the report shows the TLS alert. The
  refusal probes, by contrast, offer TLS 1.0/1.1 at OpenSSL security level
  0 so they can see whether a server still accepts them; the pinned image
  can offer both (shown against the Go test peer and DCMTK).

### Implemented controls (card DVT-0.2/4, 2026-11-19, DRAFT for approval)

- DICOMweb client in the worker on the standard library (`http.client`
  over the same TLS context factory). One request per connection, the next
  only after the previous one closed: a target never sees parallel traffic
  (DVT-SRS-155; the Go test server measured at most 1 request in progress,
  counted before any response byte is written; its own test shows parallel
  requests are counted as parallel).
- Redirects are never followed. A 3xx fails the step with its `Location`
  recorded; a 307 on a STOW is not re-sent; the other origin receives
  nothing (DVT-SRS-151).
- The bearer token is read by the worker from its file, checked (one line,
  RFC 6750 characters, at least 16), and sent only to the base URL's own
  origin. Over `http://` it is sent only to a loopback host; the worker
  checks this a third time after the target schema and the runner
  (DVT-SRS-111, -112). Retrieve URLs from STOW responses are recorded and
  never requested; one pointing to another origin gives a warning.
- Every exchange records the `Authorization` value as `[REDACTED]` (and
  `Set-Cookie` response headers likewise). Go refuses worker output with an
  unredacted `Authorization` value as an engine error (DVT-SRS-118).
- Refusal probes against DICOMweb targets send one bare `GET …/studies`
  with no headers beyond Host, Accept and Connection: no token, no client
  certificate (DVT-SRS-106). An HTTP 400 answer counts as a refusal (TLS
  servers answer a clear-text request on their port with 400 and do not
  serve it); any other HTTP status shows the request was served.
- Size limits on the response body, DICOM JSON documents, multipart part
  size and part count, and the page count; reaching one fails the step and
  never truncates (DVT-SRS-154). A body shorter than its Content-Length is
  a protocol error.
- DICOMweb steps run only against `lab` targets; production and
  unclassified targets receive no connection (DVT-SRS-134, shown with the
  Go test server's connection count).
- Shown end to end: the real worker against the Go test server echoing the
  `Authorization` header into its error page: the token is caught,
  redacted and the run fails; a clean run against Orthanc with a token
  over loopback leaves no token form in any of 30 artefacts.
- Known limitation: some HTTPS front ends (for example nginx with
  `ssl_verify_client on`) answer a request without a client certificate
  with HTTP 400 after the handshake; LibreDVT counts that as a refusal. A
  plain-HTTP server that answers LibreDVT's bare search with 400 would also
  count as refusing clear text; such a server is not known, and any other
  status fails the probe.

### Implemented controls (card DVT-0.2/5, 2026-11-22, DRAFT for approval)

- Web target forms: secrets are file paths only. The forms have no field
  for a secret value, and any field the server does not know (`token`,
  `password`, `private_key`, a verification switch) refuses the whole form
  (DVT-SRS-141, -103). Error messages name the field and never echo a value.
- A referenced file (CA, client certificate, client key, token) outside
  `secrets_dir` is refused when the target is saved, not only when it runs,
  so a web user cannot point LibreDVT at an arbitrary host file. The target
  table shows paths and the result of the run-time file check (`ok` or the
  problem by field name); file contents are read only to check them and
  never reach a page, log line or the registry (test: the token and the key
  body appear in no page and no file of the data directory).
- Login, sessions, CSRF tokens on every form (the new forms included), the
  security headers and the content security policy are unchanged. Pages
  stay server-rendered without JavaScript.
- Reports now show HTTP headers and body excerpts from the evidence. The
  `Authorization` value is `[REDACTED]` before it reaches the evidence, and
  every artefact is still scanned for configured secrets before it is
  written (DVT-SRS-152). Body excerpts can contain data returned by a
  third-party target; the bundled *Generic DICOMweb audit* sets
  `max_body_excerpt_bytes: 0`, and the README tells users to do the same on
  systems that may hold real data (decision 21 of 2026-12-01: interim
  default pending evaluation card `t_f2b91699`).

### Release candidate 0.2.0-rc.1 (card DVT-0.2/6, 2026-11-23, DRAFT for approval)

- No new network, authentication or storage path in this card. The only
  code change is a print stylesheet for the HTML report (DVT-SRS-157); it
  is part of the embedded stylesheet and adds no script, font or remote
  resource, so the content security policy is unchanged.
- Secret check on the release-candidate system run: the synthetic bearer
  token (plain, base64 and base64url forms) and every private-key line of
  the synthetic PKI were searched in all 56 artefacts (run JSON, HTML,
  JUnit, logs, DCMTK and server logs): 0 hits
  (`evidence/v0.2-rc/03-system-run.log`).
- TLS behaviour against independent servers confirmed by their own logs:
  DCMTK `storescp` with its default profile negotiated TLS 1.3 with
  LibreDVT and recorded "unsupported protocol" / "wrong version number" for
  the TLS 1.0, 1.1 and plaintext probes; the retired AES profile recorded
  TLS 1.0 and 1.1 handshakes (reported by LibreDVT as findings) and "no
  shared cipher" for LibreDVT's verified client; the wrong-host server
  recorded "sslv3 alert bad certificate" (LibreDVT refused the certificate).
- Operating rules for client audits are in the user guide
  (`modules/dvt/README.md`, *Running a client audit safely*): lab targets
  only, written consent that names the systems, the window and the tests,
  secrets in files under `secrets_dir`, no body excerpts on systems that
  may hold real data, reports shared only with the client.
- Unchanged limits: no CRL/OCSP (known limitation, decision 16); LibreDVT is not a vulnerability scanner or
  penetration test and does not test cipher-suite lists, renegotiation or
  other TLS weaknesses beyond the checks in its plans.
- gosec and govulncheck on the release-candidate commit: see the PR and
  `evidence/v0.2-rc/05-local-gate.log`.

### Vulnerability intake: base image OS packages (issue #42, 2026-12-01, DRAFT for approval)

SOP-DEV-QMS-0010 intake record. All three CVEs are public with Debian fixes, so
this record is not confidential.

| | |
|---|---|
| Found | 2026-12-01, CI job `libredvt`, blocking Trivy 0.76.2 OS-package gate (run 46674457769 on PR #21). The same tree passed on 2026-11-23; Debian published the fixes after that |
| Image | `libre/dvt:ci` on `python:3.12-slim-bookworm@sha256:935c3c5b12357a7e10caa9c1e6ca5692344d97cf229832ef584be2cec9fc03df` (Debian 12.15) |
| CVE-2025-6020 (HIGH) | libpam0g, libpam-modules, libpam-modules-bin, libpam-runtime 1.5.2-6+deb12u2, fixed in 1.5.2-6+deb12u3. Directory traversal in PAM modules. LibreDVT does not use PAM (no login, no `su`; the entrypoint runs as uid 10001), so not reachable in normal use |
| CVE-2026-124851 (HIGH) | libzstd1 1.5.4+dfsg2-5, fixed in 1.5.4+dfsg2-5+deb12u1. Information disclosure. Not used by LibreDVT's code paths that we know of |
| CVE-2026-85091 (HIGH) | zlib1g 1:1.2.13.dfsg-1, fixed in 1:1.2.13.dfsg-1+deb12u1. Heap overflow in `gz_vacate()`. Python links zlib, so a reachable path cannot be ruled out (for example compressed data in a test object) |
| Assessment | LibreDVT is a QMS tool on a lab network, not a device. Fixed anyway because the fixes exist and the gate requires it (SOP-010 §3); no exception was considered |
| Fix | Base bumped to the current upstream digest `sha256:44cf1793efa7c7a476bb0f2cff81443f4a072c90c1cb127e2924933daa3e8c64` (built 2026-11-24; Python 3.12.16 as before). That digest still ships the old packages, so `Dockerfile.dvt` upgrades exactly these six packages to exactly the fixed versions from `bookworm-security`. No blanket upgrade: the build fails if a version is gone, and `TestImageIsPinnedNonRootAndOffline` now rejects unpinned apt packages and `apt-get upgrade` (DVT-SRS-065) |
| Fixed | 2026-12-01 (branch `fix/dvt-image-cves`). Local Trivy run with the CI image and flags: `libre/dvt:ci` 0 findings, exit 0; before the fix 6 findings, exit 1 (`evidence/image-cves-2026-12/`) |
| Other images | Same check on 2026-12-01: `libre/dcm:ci` 0 (with the existing libssl3 entry in `.trivyignore.yaml`), `libre/wt:ci` 0. No change needed |
| Follow-up | Remove the package pins when an upstream base digest contains the fixes (the pinned versions then fail to install once Debian supersedes them, which forces the review) |

## v0.3 threat model additions (DRAFT)

Added 2026-12-11 by Hermes/Claude (issue #48, card L4a). Context:
vulnerability intake VULN-2026-001 (NSA PQC advisory of 2026-12-02) and the
SDP §4.2 cryptography rule.

### What changes

1. **Worker OpenSSL 3.0 → 3.5.** Python's `ssl` does not set the group
   list, so the worker's TLS client uses OpenSSL 3.5's default list.
   Verified in the design spike (`evidence/v0.3-design/hs3.sh`, `s_server
   -trace`): the Python 3.12 client on trixie offered `X25519MLKEM768,
   x25519, secp256r1, x448, secp384r1, secp521r1, ffdhe2048, ffdhe3072`
   and the server selected X25519MLKEM768. LibreDVT's own connections to
   PQ-capable targets therefore get harvest-now-decrypt-later protection.
   `SecP384r1MLKEM1024` is not in this default list. Classical groups stay in the offer,
   because most targets don't support PQ yet (the tool must still connect to
   them to test them).
2. **New outbound connections: probe handshakes** (DVT-SRS-165). They carry
   no DICOM data, HTTP request or bearer token. They present the target's
   configured client certificate when asked; the private key reaches the
   `openssl` tool only as a file path (DVT-SRS-153).
3. **New outbound connections: revocation lookups** (DVT-SRS-180, -181) to
   CRL distribution points and OCSP responders named in certificates: a new
   trust boundary (third-party CA infrastructure). Controls: only URLs from
   the certificate or the target configuration, one at a time, size limits,
   no credentials, every URL recorded; the target decides whether network
   lookups are allowed (air-gapped audits use CRL files).
4. **New engine:** the `openssl` command-line tool, run as a subprocess with
   a fixed argument vector (architecture §8.2).

### Threats and controls

| Threat | Control |
|---|---|
| Misreported post-quantum status gives a client false assurance (DVT-HAZ-011) | Exact parsing and group table, engine error on anything unknown, refusal credited only after an accepted PQ probe, probe results cross-checked against test peers' logs, report wording rule (DVT-SRS-166, -168, -169) |
| A classical weakness in 256-bit elliptic curves (intake VULN-2026-001) breaks LibreDVT's own x25519 or P-256 connections to a target that supports nothing better (added 2026-12-18, issue #89, card L8) | Accepted: the worker keeps OpenSSL 3.5's default offer, hybrid ML-KEM first, so a post-quantum-capable target gets a hybrid group (item 1 above); x25519 and P-256 stay in the offer because the tool must connect to classical targets to test them (flagged-accepted assets A06/A07 in `docs/qms/cryptography-inventory.md`); the report names the group of every probe, so a classical connection is visible. Test PKIs use P-384 (issue #56) |
| Revocation responder used to track audits or leak credentials | No credentials, recorded URLs, lookups optional per target (DVT-SRS-181); implemented in card L4e (issue #67): lookups are off by default (decision 34), go only to the HTTP(S) URLs in the certificate, one at a time, with no Authorization header, cookie, client certificate, proxy or redirect, capped at `max_response_bytes`, and each one is listed in every report (`TestRevocationLookups`, `TestRealRevocation`, `TestRealRevocationLookupFailures`) |
| Forged or stale revocation data makes a revoked certificate look good (DVT-HAZ-012) | CRLs and OCSP responses count only when signed by the certificate's issuer (OCSP: or an issuer-signed responder with the OCSP-signing EKU), for that serial, and current; an expired, not-yet-valid or unsigned response is "cannot be determined", never good; a revocation in any valid source wins over a good answer from another (`TestCheckRevocationCases`) |
| Crafted handshake output makes the probe see another chain or staple | The worker returns only handshake message bytes; Go checks every length and type, and any contradiction with OpenSSL's own summary is an engine error (DVT-SRS-182; `TestDecodeProbeErrors`); the result applies only to steps that saw the same leaf SHA-256 |
| Hostile `openssl` output (a target echoing crafted text into the handshake output) confuses the parser | Only fixed-format lines from `s_client`'s own report section are read; contradicting lines are an engine error (DVT-SRS-166) |
| Legacy cipher suites allowed for one target leak into others | Setting is per target, default `refuse`, recorded and warned on every step that used one (DVT-SRS-175); implemented in card L4d (issue #65): the worker option is set from that target's record only, and under `refuse` a non-forward-secret suite on a step connection is an engine error, never a pass (`TestLegacyCipherSetting`, `TestRealLegacyCiphers`, mutation evidence `v0.3-tls-settings/`) |
| `allow` hides a weak connection in a clean-looking report | Step verdict at best pass with warnings, the suite named in the step, the setting in every report's TLS settings line (DVT-SRS-175) |
| A disabled old-version probe reads as "refusal shown" | `old_version_probes: refused` fails the step with "not tested", sends no ClientHello (DVT-SRS-177, decision 8; `TestRealOldVersionProbesRefused`) |
| Failed handshakes hard to attribute | Run-level list by target, called AE title or base URL, endpoint, error class and offer in every report format (DVT-SRS-176) |

### Residual risk and open points

- LibreDVT's own connections still fall back to classical groups with
  classical targets; this is needed to test them, and audits use synthetic
  data only (intended use). Recorded, not changed.
- Default of `revocation` is `check` (decision log entry 30, 2026-12-11):
  a revoked certificate fails, an undeterminable status warns; `require`
  per target fails on unknown status too. LibreDVT 0.2 does
  not check revocation; 0.3 and later do.
- ML-DSA certificates are not tested in 0.3 (no peer to test against yet;
  LS-PQC-PLAN-001 L9).
### Vulnerability intake: Go 1.26.12 and base image OS packages (issue #51, 2026-12-11, DRAFT for approval)

SOP-DEV-QMS-0010 intake record. All advisories are public with fixes available.

| | |
|---|---|
| Found | 2026-12-11, CI run 48914610606 on PR #49 (documents only): jobs `verify` (govulncheck), `image-scan` and `libredvt` (Trivy 0.76.2 OS-package gate). `master` passed before the upstream releases |
| Go | GO-2026-7037 and -7039 (multipart/form parsing; reachable from the LibreDVT web UI: `web.Server.loginPost`, `validatePost`), GO-2026-7049, -7051, -7052 (net/http client and HTTP/2; reachable only from test peers in LibreDVT). Fixed in go1.26.12 and `golang.org/x/net` v0.64.0 |
| OS packages | CVE-2026-136270 (glibc `libc6`, `libc-bin` 2.36-9+deb12u14 → deb12u15) and CVE-2026-53613 (util-linux: `bsdutils`, `libblkid1`, `libmount1`, `libsmartcols1`, `libuuid1`, `mount`, `util-linux`, `util-linux-extra` 2.38.1-5+deb12u3 → deb12u4) in `python:3.12-slim-bookworm@sha256:44cf1793…` (still the newest digest on 2026-12-11) |
| Assessment | LibreDVT is a QMS tool on a lab network with login, CSRF and a login rate limit; the Go issues are resource-exhaustion class. Fixed because fixes exist and the gate requires it (SOP-010 §3); no exception |
| Fix | Go 1.26.12 for CI and the build stage (digest `sha256:3b99e9aa…`); x/net v0.64.0; the ten OS packages upgraded to exact fixed versions in `Dockerfile.dvt` next to the issue #42 pins |
| Follow-up | Remove the package pins when an upstream base digest contains the fixes; the trixie base planned for LibreDVT 0.3 (card L4b) replaces this image anyway |

### Implemented: worker on Debian trixie / OpenSSL 3.5 (card L4b, issue #54, 2026-12-12, DRAFT for approval)

- Base image `python:3.12-slim-trixie` (digest-pinned); OpenSSL library,
  `openssl` tool and legacy provider pinned together to Debian
  3.5.10-1~deb13u1, so the probe engine and the worker's TLS always share one
  OpenSSL. `libzstd1` pinned to its security fix (CVE-2026-124851). The
  bookworm pins of issues #42 and #51 (PAM, zstd, zlib, glibc, util-linux)
  no longer apply. Trivy OS gate: 0 findings; library scan: 0 HIGH/CRITICAL
  (`evidence/v0.3-trixie/05-trivy.log`).
- The worker's own TLS client now offers X25519MLKEM768 first (spike,
  `evidence/v0.3-design/hs3.sh`); with the targets of the comparison run
  the negotiated TLS version and cipher were unchanged.
- The `versions` self-check runs `/usr/bin/openssl version` and `openssl
  list -tls-groups` with a fixed argument vector, a minimal `PATH`, a 10 s
  timeout and a 4 KiB output cap; a failure is reported as
  "unavailable: ...", never hidden.
- Comparison run artefacts: 0 secret leaks in 101 files
  (`06-secret-check.log`, with negative control).

### Implemented: P-384 test PKI (card L3, issue #56, 2026-12-12, DRAFT for approval)

The synthetic test PKI of `internal/fakepeer` (test only, never shipped)
issues P-384 authorities and leaves by default (was P-256), so LibreDVT's
TLS positive controls now run against the interim classical choice of SDP
§4.2. Leaves can be RSA-3072, or, for positive controls of DVT-SRS-167,
P-256, RSA-2048 or Ed25519. All engine tests and TLS positive controls pass
unchanged on the P-384 PKI.

### Implemented: post-quantum checks (card L4c, issue #58, 2026-12-12, DRAFT for approval)

New engine and step, against the v0.3 threats above (DVT-HAZ-011):

| Threat / cause | Control in the code | Verified by |
|---|---|---|
| `openssl` output in a new format misread | Go reads only exact line formats; anything else, a missing line or two contradicting lines is an engine error (`internal/engine/pq.go`) | `TestParseSClientRecordedOutput` on 16 recorded real outputs, `TestParseSClientEngineErrors` (26 malformed variants); mutants M04, M05, M09 |
| Substring matching of group names | Exact group table; `x25519` is never `X25519MLKEM768` | `TestGroupClassTable`; mutants M01, M02 |
| `Peer Temp Key` (classical) read as post-quantum | Only `Negotiated TLS1.3 group:` names reach the table as PQ; temp keys map to classical names only | mutant M03 |
| Wrong protocol version from the `New,` line (it names the cipher's version: `SSLv3`, `TLSv1.0`), found when the identity probe met DCMTK's AES-profile peer | Version read from the `Protocol:` line only; static-RSA TLS 1.2 recorded as `RSA` (classical, no ephemeral key) | fixtures `classical-x25519-tls12-cbc`, `classical-rsa-key-transport-tls12`; engine-error variants for a missing or contradicting `Protocol:` line |
| A group printed although verification failed (found in the recorded output: `s_client` prints the group and a session line after a host-name mismatch) | Verification result checked first; such a probe is a TLS problem, its group is never used | fixtures `hostname-mismatch`, `verify-failed-group-shown`; mutants M06, M07 |
| A probe refused for another reason counted as "classical refused" | Only TLS alerts 40, 71 and, when it is all the target sent, 10 refuse a classical TLS 1.3 offer (DVT-SRS-173), and the refusal is confirmed before it counts (DVT-SRS-174); any other alert, close or timeout is a problem; a refusal counts only after a completed `pq`/`cnsa` probe in the same step | `TestTLSPQLevels` (server that refuses everything), `TestPQProbeOpenSSLPeers/refuses_everything`; mutants M08, M17 |
| A `pq-required` or `cnsa` pass for a server that accepts a classical TLS 1.3 group which the `classical` offer does not name (X448, ffdhe) or sends no key share for, when the server refuses instead of asking for one (found 2026-12-27) | The refusal is confirmed by four `classical-keys` probes (a key share for every classical TLS 1.3 group OpenSSL 3.5 has, brainpool included) and a completed post-quantum probe after them (DVT-SRS-174); `tls12` names every curve of 224 bits or more (DVT-SRS-189). Left over: what OpenSSL 3.5 cannot offer (for example the SM2 and GOST groups, or a server that accepts only curves, keys or ciphers below OpenSSL's default security level) | `TestTLSPQConfirmsClassicalRefusal`, `TestParseSClientClassicalRefusal`, `TestPQProbeOpenSSLPeers` (hybrid and X448, hybrid and ffdhe3072); `TestPQProbeNeedsKeyShare`, `TestPQProbeTLS12Curves`; `evidence/v0.4-pq-refusal-confirm/`, `evidence/v0.4-pq-classical-groups/` |
| Default offer changing with an OpenSSL update | `default` written out (OpenSSL 3.5's list), not taken from the build; OpenSSL ≥ 3.5, library = tool, every offered group supported, else engine error | `TestCheckOpenSSL`, `TestTLSPQOpenSSLEngineError`; mutants M10–M12, M22 |
| Probe results presented as properties of the data connections; "quantum-safe" wording | Statement in every report format, per-probe offer/group/time; template and source scan for the forbidden phrases | `TestReportsShowProbes`, `TestNoQuantumSafeWording`; mutants M26–M28 |
| Session secrets in the evidence | Worker drops the session block, tickets and resumption secrets; Go discards any output that still holds one | `TestPQProbeWorkerContract`; mutant M16 |
| A target that rejects LibreDVT's client certificate passes `tls_pq` (TLS 1.3: the alert arrives after the client's handshake; issue #104) | The probe waits for the target's answer; a rejection, or a close without a sign of acceptance, fails the step; a result without the wait is an engine error | `TestClientAuthRecordedOutput`, `TestClientAuthFailsClosed`, `TestTLSPQClientAuth`, `TestPQClientAuthRepeated`, `TestPQClientAuthStep`; mutation run `evidence/v0.4-tls-client-auth/` |
| Probe sends data or credentials | `s_client` with nothing written to its stdin (until 0.3: `-no-interactive`); DICOMweb probes send no HTTP request and no token; client certificate only as file paths | Go peers record no PDU after the handshake; the DICOMweb peer records 0 requests (`TestPQProbeDICOMweb`); mTLS peer sees the configured certificate (`TestPQProbeMutualTLS`) |
| A `pq-required` or `cnsa` pass for a server that still accepts classical key exchange on TLS 1.2 (RSA key transport or ECDHE) while refusing classical TLS 1.3 groups (issue #75) | `tls12` probe (TLS 1.2 only) must be refused at `pq-required` and `cnsa`, credited only after a completed `pq` or `cnsa` probe | `TestTLSPQLevels` (hybrid TLS 1.3 + RSA key transport on TLS 1.2 fails), `TestPQProbeOpenSSLPeers`, mutation run `evidence/v0.3-pq-audit/` |
| A classical handshake the target accepts goes unreported in the audit, or its TLS version is misstated (decision 43) | Findings `tls_pq.classical_tls13_accepted` / `tls_pq.classical_tls12_accepted` from the negotiated protocol version of each completed `classical`/`tls12` probe | `TestTLSPQClassicalFindings`, `TestPQCReadinessAuditDIMSE`, `TestPQCReadinessAuditDICOMweb` |
| A `cnsa` pass on a session that used AES-128 (found 2026-12-14, gap analysis LS-DVT-PQC-GAP-001 G1, issue #73) | `cnsa` offer limited to TLS_AES_256_GCM_SHA384; separate `tls_pq.cnsa_cipher` assertion; worker echo of the suites checked in Go | `TestTLSPQCNSACipherAndGroup`, `TestPQCNSAPeers` (Go peer held to AES-256, AES-128-only peer fails); mutation run `evidence/v0.3-pq-fix/` |
| ML-DSA certificates failed as "unrecognised", or another unknown algorithm passed as ML-DSA (G3) | Exact OID table, parameters absent, only when `crypto/x509` reports the algorithm unknown | `TestCertAlgorithmsMLDSA` (OpenSSL 3.5 fixtures, SLH-DSA and NULL-parameter controls), `TestPQMLDSAPeers` |
| A classical (RSA/ECC) certificate presented as fine without saying it is quantum-vulnerable (G4) | Authentication class and NIST IR 8547 note on every certificate, signature type and probe; information only | `TestAuthSummary`, `TestReportsShowAuthentication` |
| Flagged certificate algorithm missed | Exact key/curve/size rules (only P-384/P-521, RSA ≥ 3072, no EdDSA, no SHA-1); unrecognised algorithms never count as not flagged | `TestCertAlgorithms`, `TestPQCertificatesGoPeers` (P-384, RSA-3072, P-256, RSA-2048, Ed25519, P-256 intermediate), `TestTLSPQUnrecognisedNeverPasses`; mutants M13–M15, M21 |

Reference for every probe result: the peer's own record of the group it
chose (Go `ConnectionState().CurveID`, OpenSSL 3.5 `s_server -trace`
ServerHello key share), compared probe by probe in the engine tests
(DVT-SRS-165). Evidence: `evidence/v0.3-pq/`.

Residual: `s_client` is SOUP (Debian `openssl` 3.5.10, already in the SOUP
list with the library). Its text output can change in a later OpenSSL;
the pinned version and the recorded-output tests make such a change an
engine error, not a wrong result.

### Cryptographic bill of materials (issue #79, 2026-12-15, PQC plan item L1, DRAFT for approval)

LibreDVT's assets are in [`docs/qms/cryptography-inventory.md`](../../qms/cryptography-inventory.md),
checked against the code in CI (`scripts/qms/cbom.py --check`) and published
as `cbom-libredvt.cdx.json`. LibreDVT's flagged uses are all deliberate in a
tester, and the inventory gives the reason for each:

- probe offers with classical groups (a tester must offer what peers accept
  in order to see it). Since 2026-12-27 the `tls12` and `classical-keys`
  probes also offer X448, finite-field, brainpool, secp256k1, secp224 and
  binary curves (asset A24). Risk: such a group could be weak or its code
  less used. Accepted: only `openssl s_client` offers them, in a
  probe that sends no DICOM or HTTP data and closes after the handshake; the
  server certificate is verified as in every probe; groups below OpenSSL's
  default security level stay off. LibreDVT's own connections do not use
  these offers;
- tables that recognise P-256, Ed25519, SHA-1 and MD5 so that they can be
  flagged; nothing is signed or hashed with them;
- test-peer certificates used as positive controls;
- the `tls_reject` TLS 1.0/1.1 probe at OpenSSL `SECLEVEL=0`, which the
  target must refuse.

## v0.4 threat model additions: workflow services (DRAFT)

Added 2026-12-23 by Hermes/Claude (issue #102, card W0). Only the `mwl`
and `mpps` parts are built so far (cards W1 and W2, `evidence/v0.4-mwl/`,
`evidence/v0.4-mpps/`). The other parts
move to 0.5 (decision-log entry 79). In 0.4
the Storage SCP during a `move` step is still the only listener, so of the
changes below only item 3 applies.

### What changes

1. **LibreDVT listens for longer.** Until 0.3 the only listener was the
   Storage SCP during a `move` step. New: a listener for commitment reports
   during a `commit` step (up to 30 minutes per wait), and the PACS/RIS
   emulator for the length of a plan.
2. **LibreDVT connects to a port the plan names.** The emulator sends
   commitment reports to the device under test.
3. **LibreDVT reads worklists, which hold patient data.** On a lab system
   they should be synthetic. On a production system they are real.

```mermaid
flowchart LR
  subgraph C["libre/dvt container"]
    G[Go: runner, verdicts]
    W[Python worker: SCU steps]
    E["Emulator / commitment listener<br/>only during a plan or step"]
  end
  T["PACS/RIS under test"]
  D["Modality under test (lab)"]
  X["Any other host"]
  W -- "C-FIND, N-CREATE, N-SET, N-ACTION" --> T
  T -- "commitment report" --> E
  D -- "listed AE titles only" --> E
  E -- "commitment report, target host only" --> D
  X -. "rejected and recorded" .-> E
  E -- "events, one JSON line each" --> G
```

### Threats and controls

| Threat | Control |
|---|---|
| An unknown system sends data to the listener | Calling and called AE titles checked against the plan (DVT-SRS-242, -261). An AE title is not proof of identity: with a `tls` block the peer also needs a client certificate from the target's CA (DVT-SRS-197). Port published on 127.0.0.1 unless the installer changes it (DVT-SRS-063) |
| The listener is left open | Bound only during the plan or step; closed on pass, failure, cancel and worker death (DVT-SRS-260) |
| A malformed association request stops the listener, and the run hangs or passes. Seen in the spike: a presentation context ID of 2 ended pynetdicom's reactor thread, the client got no answer, and nothing reported it | The request is checked before pynetdicom handles it; the connection is closed and recorded; the run fails; a dead listener is an engine error (DVT-SRS-262) |
| Disk or memory filled through the emulator | Limits on associations, instances and bytes; received objects deleted with the run (DVT-SRS-261, -265) |
| A device under test sends real patient studies | Objects without the test marker are refused before anything is written; only the SOP Instance UID is recorded (DVT-SRS-265). The data still reaches the worker's memory |
| Patient data from a production worklist in reports | Narrow query without patient keys (DVT-SRS-191); the worker drops the values, and Go refuses a result that holds one (DVT-SRS-192) |
| An `mpps` step changes a real order | Lab targets only (DVT-SRS-190); order data only from a worklist item with the test marker (DVT-SRS-194); an instance that would stay IN PROGRESS is set to DISCONTINUED (DVT-SRS-225). Patient and order values reach the worker on standard input, not on the command line |
| Synthetic identifiers collide with production ones | Test IDs always hold a letter and are never given out twice; the UID arc is checked at start (DVT-SRS-226 to -228). LibreDVT cannot know a site's own number ranges: choosing a free prefix and arc is up to the user |
| The commitment report is used to reach other hosts from LibreDVT | The host is always the target's; only the port comes from the plan (DVT-SRS-266) |
| A forged commitment report makes a bad archive look good | Report accepted only for the step's random Transaction UID, from the target's AE title, over TLS when the target has it (DVT-SRS-242, -244). Without TLS a host on the same network could still forge one; the report shows whether TLS was used |

### Residual risk and open points

- Without TLS, AE titles are the only check on who connects. Run emulator
  plans on an isolated lab network.
- The container publishes one DICOM port (11115). An emulator on another
  port needs that port published by the installer; the user guide will say so.
- Masking protects LibreDVT's records, not the network: a clear-text
  worklist query on a production network carries patient data in the clear,
  as the modality's own query does.

### Vulnerability intake: findings of 0.4.0-rc.1 (2026-12-28)

Found by the full Trivy report of the release candidate
([evidence](evidence/v0.4-rc/README.md), F2). 0.3.0 has the same packages.

| Item | Detail |
|---|---|
| CVE-2026-146838 (HIGH), glibc | Heap overflow in `wcrtomb` and `wcsrtombs`, which convert wide characters to the process's character set, when that set is CP1255 (Hebrew, Yiddish). No fix in Debian 13 yet |
| Assessment | **Not reachable in the image as shipped.** A program must first load a CP1255 locale. The image has only `C`, `C.UTF-8` and `POSIX`; the Hebrew and Yiddish locales cannot be loaded, and the files needed to make one are not there ([check](evidence/v0.4-rc/findings/locale-check.log)). The locale comes from the environment (`LANG=C.UTF-8`), never from a DICOM object or a network peer; LibreDVT does not set another one, and `dciodvfy` and `dcentvfy` do not import `setlocale` or these functions (`dcentvfy` checked 2026-12-30). Only someone who can already change the image or its environment could change this |
| Related set | CP1258 (Vietnamese) is named by some sources too; its locale cannot be loaded either |
| Other glibc flaws | CVE-2026-115819, -121757, -121758, -124024, -84243 (MEDIUM), CVE-2026-100290, -126765 (LOW): fixed in Debian 2.41-12+deb13u6 (DSA-6693-1). `libc6` and `libc-bin` are upgraded to it |
| `pip` 25.0.1 | CVE-2025-8869, CVE-2026-13346, -3219, -6357, -8643 (MEDIUM), CVE-2026-1703 (LOW). LibreDVT never runs `pip`; it is removed from the image after the engines are installed, with the copy in `ensurepip` |
| sqlite, util-linux, ncurses, dpkg, perl, acl, systemd (HIGH, no fix) | The worker and its libraries do not load sqlite (checked in a running worker). LibreDVT starts only the worker, the DICOM validators and `openssl`, as uid 10001 |
| Follow-up | Upgrade glibc again when Debian fixes CVE-2026-146838; re-check the list at each release. Do not add locales to the image before that |

### Vulnerability intake: entries of 0.4.0-rc.3 not rated HIGH (2026-12-28)

Every entry with its reason: [evidence](evidence/v0.4-rc3-scan-assessment/README.md).

| Item | Detail |
|---|---|
| Found | 180 entries of the full Trivy report of rc.3 (83 MEDIUM, 68 LOW, 29 not rated), 116 different vulnerabilities. None has a fix in Debian 13 |
| Not used | 90 vulnerabilities are in programs and libraries LibreDVT neither starts nor loads |
| Used in part | 22 are in glibc, OpenSSL, the C++ library, util-linux, xz and bzip2, but the affected function is not used or a condition is missing. Example: CVE-2026-120664 (OpenSSL) needs a program that goes on after a certificate error; every `s_client` call has `-verify_return_error` |
| Not ruled out | 4 are in C++ headers (CVE-2026-102010, -114691, -115455, -115456). `dciodvfy` and `dcentvfy` may contain the code. A crash gives an engine error, never a pass; both run as uid 10001 |
| Decision | Accepted for 0.4.0 (approved by Patrick Mulcahy 2026-12-28, decision-log entry 98); scan and assess again at each release; search the dicom3tools source for the four C++ flaws for the next version |

### Vulnerability intake: new entries in the scan of the final 0.4.0 build (2026-12-30)

The packages are those of rc.3; the list of known vulnerabilities grew. Reasons:
[evidence](evidence/v0.4-final/README.md#vulnerability-scan).

| Item | Detail |
|---|---|
| Found | 253 entries in the full Trivy report. 12 vulnerabilities are new, none rated yet, none with a fix in Debian 13 |
| sqlite | CVE-2026-161338, -161339, -162305, -162306, -162307, -162312. LibreDVT does not use sqlite |
| perl | CVE-2026-147836, -147837. LibreDVT does not use perl. The publisher gives no description yet |
| OpenSSL | CVE-2026-107495, -72896, -133887, -136763. Each needs a function or an engine that LibreDVT does not use |
| Decision | Accepted for 0.4.0 (Patrick Mulcahy 2026-12-30, decision-log entry 103); scan and assess again at each release |

## Static analysis (2026-11-10)

gosec v2.30.0 on `modules/dvt`: 26 findings, triaged to 0 open. Fixed: file
modes tightened to 0600 (G306/G302), unchecked `Close` errors (G104).
Annotated with reasons (22 `#nosec` in total, including engine `exec`
calls): path findings on paths built from validated IDs, fixed names or the
operator's own command-line arguments (G703/G304), multipart parsing whose
body is capped by `http.MaxBytesReader` (G120), downloads of LibreDVT's own
escaped reports (G705), the embedded stylesheet (G203), and the session
cookie's `Secure` flag, which is set whenever the UI is served over TLS
(G124).
