# LibreDVT (DICOM Validation & Test)

LibreDVT validates DICOM objects and tests DICOM services through a web
interface and a command line. It is a module of Libre RWS that runs in its own
container, separate from LibreDCM and Libre WT, and treats the system under
test as a black box reached only over DICOM.

> **Test data only.** LibreDVT stores uploaded files and reports until you
> delete them. Do not upload real patient data.

LibreDVT is a quality-system tool, not a medical device. Its results are used
as verification records, so it is validated as a high-risk tool
(SOP-DEV-QMS-0011). Design file: [`docs/dhf/libredvt/`](../../docs/dhf/libredvt/SRS.md).

> **This manual describes LibreDVT 0.4.** A function marked v0.2, v0.3 or v0.4
> was added in that version; the rest is from v0.1. What each version brought is in
> the release notes in [`docs/releases/`](../../docs/releases/). Decisions on
> defaults are in the [decision log](../../docs/dhf/libredvt/decision-log.md).
> Storage Commitment, emulators and certificate management are planned for v0.5.
>
> **Audits made with 0.2:** LibreDVT 0.2 did not check certificate revocation
> (CRL/OCSP), so a revoked certificate that was otherwise valid passed. LibreDVT
> 0.3 and later check it (see *Association and TLS tests*).
>
> **Known defects of LibreDVT 0.3.0, fixed for 0.4:**
>
> - `tls_pq` at `pq-required` can pass although the server still accepts
>   classical key exchange (x448 or a finite-field group; with a faulty
>   server, also P-256).
> - `tls_pq` can pass although the server rejects LibreDVT's client
>   certificate. Until 0.4, add an `echo` step to the plan.
> - `tls_pq` fails wrongly for Java servers: at every level on Java without
>   post-quantum groups (such as Java 21), and at `pq-required` and `cnsa` on
>   a Java server that accepts post-quantum groups only.
> - Every step that uses TLS fails against a Java 27 server with "no
>   Certificate message". `revocation: off` on the target avoids it, but then
>   revocation is not checked.
>
> Repeat a 0.3.0 `pq-required` result with 0.4 before you rely on it.
>
> Development builds (version `dev`, `ci`, `0.4.0-dev`, a local build) identify on the
> DICOM network as `1.3.6.1.4.1.67686.1.3.1.0.0` / `LIBREDVT_DEV`; released
> builds, tagged pre-releases such as `0.4.0-rc.1` included, send
> `LIBREDVT_<major>_<minor>` (e.g. `LIBREDVT_0_4`).

## What it does

| Area | What |
|---|---|
| Object validation | Files, folders or zip archives are checked with dicom3tools `dciodvfy` (IOD, encoding, VR/VM), pydicom `dicom-validator` (IOD rules from the DICOM standard 2026d) and, across all files, `dcentvfy` (consistent patient/study/series attributes). Non-DICOM files fail. If an engine cannot check a file, the file fails. |
| Service tests | C-ECHO, C-STORE in each file's own transfer syntax, C-FIND (Study Root), C-MOVE to a built-in Storage SCP with a check that exactly the expected instances come back and their pixel data is byte-identical, and association rejection tests. |
| Workflow tests (v0.4) | Modality Worklist queries (`mwl`) and Modality Performed Procedure Step (`mpps`); see *Worklist and MPPS tests*. |
| Test plans | YAML plans with `verifies:` requirement IDs; strict parsing; JUnit XML and self-contained HTML reports; results history. |
| Safety | Targets are `lab` or `production`; steps that write data (such as store, move and `mpps`) only run against `lab`; a worklist query may run against `production` within limits. A target without a class is `production`. |

The engines (dicom3tools, dicom-validator, pydicom, pynetdicom) are
deliberately **not** the libraries LibreDCM uses, so a bug in LibreDCM's DICOM
stack cannot hide in its own test (DVT-SRS-080).

**Known risks:** read [KNOWN-RISKS.md](KNOWN-RISKS.md) before you rely on a result.
The web interface shows a warning after login until you accept it for that version;
`libredvt risks` prints the document.

## Run it

```sh
printf '%s' 'choose-a-long-admin-password' > deploy/compose/libredvt-admin-password.txt
docker compose -f deploy/compose/docker-compose.dvt.yml up -d --build
# open http://127.0.0.1:8095 and log in with that password
```

The web UI (8095) and the Storage SCP (11115) are published on 127.0.0.1.
Set `LIBRE_DVT_BIND_IP` to expose them on a network, and put TLS in front of
the web UI (or set `LIBRE_DVT_TLS_CERT` / `LIBRE_DVT_TLS_KEY`) when you do.

### Testing LibreDCM

1. Put LibreDVT and LibreDCM on one Docker network, e.g.
   `docker network create dicomtest` and `docker network connect dicomtest libredvt`
   (and the same for the LibreDCM container).
2. Tell LibreDCM where LibreDVT's Storage SCP is, so C-MOVE can deliver:
   `LIBRE_DCM_REMOTE_AES=LIBREDVT=libredvt:11115`.
3. In LibreDVT, add a target named `libredcm-lab`: host = the LibreDCM
   container name, port 11112, called AE = LibreDCM's AE title, calling AE
   `LIBREDVT`, class **lab**. If LibreDCM has a calling-AE allow-list, add
   `LIBREDVT` to it.
4. Under **Test plans**, run the bundled *LibreDCM conformance* plan.

## Command line

```sh
docker run --rm --network dicomtest libre/dvt:dev run \
  -host libredcm -port 11112 -called-aet LIBREDCM -lab \
  -junit /tmp/junit.xml /opt/libredvt/plans/libredcm-conformance.yaml

docker run --rm -v "$PWD/files":/files:ro libre/dvt:dev validate /files
```

`run` exits 0 only when every step passed, 1 when a step failed or did not
run, and 2 when the plan is invalid. `validate` exits 0 only when no file
failed.

`run -targets FILE` looks the plan's target up in a YAML target file instead
of the data directory's registry. The file uses the v0.2 target schema
(`docs/dhf/libredvt/plan-schema.md` §2): `dimse` or `dicomweb` targets, an
optional `tls` block, and a bearer token only as `auth.token_file`, a path
to a file holding it. Unknown fields, inline secrets (`token`, `password`,
`private_key`) and switches that would turn off certificate checks are
refused (exit 2).

Since v0.2, plans may contain the step types
`associate`, `tls_reject`, `qido`, `wado` and `stow`; they are checked
strictly and against the target's protocol. `qido`, `wado` and `stow` run
only against `lab` targets. Configured secrets never appear in reports, stored runs or
process arguments; if one is found in any output it is replaced by
`[REDACTED]` and the run fails.

### Association and TLS tests (v0.2)

```yaml
name: Vendor PACS association and TLS
target: vendor-pacs-lab          # a dimse target with a tls block
timeout: 10s
steps:
  - id: negotiation
    type: associate
    contexts:
      - {abstract_syntax: "1.2.840.10008.1.1", transfer_syntaxes: ["1.2.840.10008.1.2"], expect: accepted}
      - {abstract_syntax: "1.2.840.10008.5.1.4.1.1.2", transfer_syntaxes: ["1.2.840.10008.1.2.1", "1.2.840.10008.1.2"],
         expect: accepted, expect_transfer_syntax: "1.2.840.10008.1.2.1"}
      - {abstract_syntax: "1.2.840.10008.5.1.4.1.1.2", transfer_syntaxes: ["1.2.840.10008.1.2.4.50"], expect: rejected}
    async_ops: {invoked: 4, performed: 4}
    expect: {max_pdu: 16384, impl_class_uid: "1.2.3.4", impl_version: "VENDOR_1"}
  - {id: plaintext-refused, type: tls_reject, mode: plaintext}
  - {id: tls11-refused,     type: tls_reject, mode: tls_version, tls_version: "1.1"}
  - {id: client-cert-required, type: tls_reject, mode: no_client_cert}
```

| Step | Passes when |
|---|---|
| `associate` | every context is accepted or rejected as expected (and with the expected transfer syntax and roles, when given), the named negotiated values match, and the association is released. With `expect: {association: rejected, reject: {result, source, reason}}` it passes only on exactly that A-ASSOCIATE-RJ. An abort, a closed connection, a PDU LibreDVT cannot parse or silence fails the step. A failed release is a warning. The report records max PDU, Implementation Class UID and Version Name, roles and the asynchronous operations reply |
| `tls_pq` (v0.3) | the target's key exchange and certificates meet the chosen `level`; see *Post-quantum key exchange* below |
| `tls_reject` | the target clearly refuses: clear text to the TLS port (`plaintext`), a TLS 1.0 or 1.1 handshake (`tls_version`), or a TLS client without a certificate (`no_client_cert`). A timeout or connection error is not a refusal and fails. Probes send no client certificate, key or token |

With a `tls` block, every step to the target (including v0.1 `echo`,
`store`, `find`, `move`, `reject`) uses TLS 1.2 or later, checks the
certificate chain against `ca_file` (or the image's trust store) and the
host name against the certificate's subjectAltName (or `server_name`).
There is no setting that turns these checks off, and no fallback to clear
text. Each TLS step reports the TLS version, cipher suite and the peer
certificate's subject, issuer, names, validity and SHA-256 fingerprint.
Servers that offer only legacy cipher suites (no forward secrecy) fail the
handshake, unless that target sets `legacy_ciphers: allow` (v0.3): LibreDVT
then also offers RSA key-transport suites to that target only, and every
step whose connection used one passes with a warning at best, naming the
suite. A target can set `old_version_probes: refused` (v0.3) when its
owner forbids TLS 1.0/1.1 offers: `tls_reject` steps for old versions then
send nothing and fail as "not tested". A `move` to a TLS target needs
`LIBRE_DVT_SCP_TLS_CERT` and `LIBRE_DVT_SCP_TLS_KEY`; the built-in Storage
SCP then requires the target's client certificate unless the target sets
`move_client_cert: optional`. Every report shows the target's TLS settings
and lists each failed TLS handshake by target and called AE title (or base
URL), with the error and what LibreDVT offered. These are per-target
settings (decisions 13–15 in the
[decision log](../../docs/dhf/libredvt/decision-log.md), entry 32).
Certificate revocation (v0.3): with `revocation: check` (the default) a
target's leaf and intermediate certificates are checked once per run
against an OCSP response the server staples, the CRL files in
`crl_files`, and, only if the target sets `revocation_lookups: allowed`,
the CRL and OCSP URLs in the certificates. A revoked certificate fails
the steps that used it. A status that cannot be determined warns (fails
under `require`). With no source at all the reports say "not checked: no
revocation source" and nothing else changes. `revocation: off` turns the
check off. Lookups carry no credentials, follow no redirects and are each
listed in the report (decisions 33–36).

The check asks the server for an uncompressed certificate, so it also works
with Java 27 servers, which compress it for clients that allow it (v0.4).

```yaml
targets:
  - name: old-modality-gateway
    class: lab
    host: gw.lab.example
    port: 11112
    called_aet: OLDGW
    calling_aet: LIBREDVT
    tls: {ca_file: /pki/lab-ca.pem, legacy_ciphers: allow, old_version_probes: refused,
          revocation: require, crl_files: [/pki/lab-inter.crl]}
```

### Post-quantum key exchange: `tls_pq` (v0.3, changed in v0.4)

```yaml
steps:
  - {id: use, type: echo}
  - {id: pq,  type: tls_pq, level: pq-required, certificates: no-flagged}
```

The step makes separate TLS handshakes ("probes") to see what the target
negotiates. It sends no DICOM message, HTTP request or token.

| `level` | Passes when |
|---|---|
| `compatible` | the default offer connects |
| `pq-preferred` | the default offer negotiates a post-quantum group; classical connections the target still accepts are warnings |
| `pq-required` | as `pq-preferred`, and the target refuses classical key exchange and TLS 1.2 |
| `cnsa` | the target negotiates SecP384r1MLKEM1024 or MLKEM1024 with `TLS_AES_256_GCM_SHA384`, and refuses classical key exchange and TLS 1.2 |

`certificates` is `any` (default), `no-flagged` or `cnsa`
([plan schema](../../docs/dhf/libredvt/plan-schema.md)).

**Confirmed refusals (v0.4).** At `pq-required` and `cnsa`, LibreDVT does not
trust one refusal. It offers classical key exchange four more times, with a key
share for every classical TLS 1.3 group OpenSSL 3.5 has (brainpool included),
and then checks that a post-quantum connection still works. The report shows
these as the `classical-keys` probes and a second `pq` or `cnsa` probe, so
expect ten probes instead of five. It stops early when the target accepts one:
the message "refused, but the classical-keys-3 offer was accepted" names the
classical group that the target still accepts.

**Refusal alerts (v0.4).** The report shows the TLS alert of each refusal. 40
and 71 are the ones the TLS standard names, 70 means the target does not speak
TLS 1.2, and Java servers send 10. Any other alert, a timeout or a closed
connection is a problem and fails the step.

**Client certificates (v0.4).** The step also fails when the target rejects
the configured client certificate, or asks for one and none is configured
(`tls_pq.client_certificate`). LibreDVT waits up to 5 seconds per probe for
that answer, only when the target asks for a certificate.

**Java servers.** To accept only post-quantum groups, Java 25 (tested:
25.0.5) and 27 need
`-Djdk.tls.namedGroups=X25519MLKEM768,SecP256r1MLKEM768,SecP384r1MLKEM1024`.
Java 21 has no post-quantum groups. Tested with dcm4che 5.35.1 and
dcm4chee-arc-light 5.36.0.

**Limits.** State these in the scope of an audit:

- Not detected: classical key exchange that OpenSSL 3.5 cannot offer, for
  example the Chinese SM2 and Russian GOST groups, or a server that accepts
  only curves, keys or ciphers below OpenSSL's default security level.
- LibreDVT's own DICOM and DICOMweb connections do not offer
  SecP384r1MLKEM1024. Against a target that accepts only that group, `echo`
  and the other steps cannot connect, even when `cnsa` passes.
- `cnsa` fails with alert 42 on a target that accepts the CNSA group but
  refuses AES-128 only after the handshake, as LibreDCM does at
  `tls_policy: cnsa`. The `cnsa` offer has AES-256 only; the `default` and `pq`
  offers also have AES-128, and LibreDCM picks it.
- Commercial PACS and hardware devices have not been tested.

### DICOMweb tests (v0.2)

```yaml
# targets.yaml (run -targets targets.yaml)
targets:
  - name: vendor-web-lab
    class: lab                     # qido, wado and stow run only against lab targets
    protocol: dicomweb
    base_url: https://pacs.lab.example:8443/dicom-web
    tls: {ca_file: /pki/ca.crt}
    auth: {type: bearer, token_file: /run/secrets/token}   # optional
```

```yaml
name: Vendor DICOMweb audit
target: vendor-web-lab
timeout: 60s
steps:
  - {id: plaintext-refused, type: tls_reject, mode: plaintext}
  - {id: stow, type: stow, files: [fixtures/*.dcm], verify_retrieve: true}
  - {id: qido-studies, type: qido, level: studies, from_store: true,
     require_attributes: [StudyInstanceUID, PatientID, StudyDate]}
  - {id: qido-paged, type: qido, level: studies, limit: 2, expect_uids: ["1.2.3", "1.2.4", "1.2.5"]}
  - {id: wado, type: wado, from_store: true, compare_pixels: true}
  - {id: wado-meta, type: wado, level: study, study: "1.2.3", files: [fixtures/a.dcm],
     metadata: true, compare_attributes: [PatientID, Modality]}
```

| Step | Passes when |
|---|---|
| `qido` | every search answers 200 (or 204 for no match) with `application/dicom+json`, the body is a DICOM JSON array, every object has the level's unique key and matches the query, the expected UIDs are all there (or none, with `expect_none`) and every `require_attributes` key is present. With `limit`, LibreDVT pages with `offset` until a short page; a page larger than `limit` fails |
| `wado` | the response is `multipart/related` with the boundary from its Content-Type and a closing delimiter, every part is `application/dicom` and a DICOM Part 10 object in the asked transfer syntax (header and file agree), exactly the expected instances come back (none missing, extra or twice) with the right Study, Series and SOP Instance UIDs, and, with `compare_pixels`, pixel data is byte-identical to the sent file. With `metadata`, the DICOM JSON metadata holds every expected instance and the compared attributes match the files |
| `stow` | every sent instance is in the Referenced SOP Sequence with its SOP Class, none is in the Failed SOP Sequence, and no unexpected instance is referenced. A failed instance fails the step even when the HTTP status is 200. Instance warnings fail unless `allow_warnings: true`. `verify_retrieve` reads each instance back and compares its pixel data |

The worker uses Python's standard library: one request at a time over the
same TLS settings as DIMSE (TLS 1.2+, chain and host name checked, no
bypass), redirects never followed, and size limits (`limits:` in the plan)
that fail the step instead of truncating. The bearer token is read from its
file, sent only to the base URL's own origin (over `http://` only to a
loopback host) and recorded as `[REDACTED]` everywhere. Retrieve URLs from
STOW responses are recorded but never requested. `tls_reject` works on
DICOMweb targets too.

### Web UI, reports and example plans (v0.2)

**Targets page.** Two forms: *DIMSE target* (host, port, AE titles, class,
and an optional DICOM TLS block) and *DICOMweb target* (base URL, class,
authentication none or bearer, optional TLS settings for an `https` URL).
The forms use the same schema as a target file: what `run -targets`
refuses, the web UI refuses too, including any extra field such as an
inline `token`. Secrets are entered as **file paths** only (CA file, client
certificate and key, token file). They must lie under `LIBRE_DVT_SECRETS_DIR`
(default `/run/secrets`; mount your files there). The table shows each
target's protocol, endpoint, TLS settings and authentication by path, and
checks the referenced files (`ok`, or the problem by field name). It never
shows a file's contents. Any TLS field turns TLS on, so a forgotten check box
never means clear text.

**Reports.** HTML, JUnit and JSON show, for v0.2 steps:

- the target's protocol, endpoint and class;
- an *Endpoint identity* section: TLS versions and cipher suites seen, the
  server certificate (subject, issuer, subjectAltName, validity, SHA-256,
  verified or not, days left at the start of the run) and the
  Implementation Class UID and Version Name the system announced;
- per step: every exchange (protocol, operation, endpoint, outcome, HTTP
  status or association result, time), TLS details, association results
  with each presentation context, HTTP request and response headers (the
  `Authorization` value is always `[REDACTED]`), body size, hash and a short
  excerpt, multipart parts, per-instance results (remote result and reason,
  pixel comparison, Retrieve URL) and every assertion with expected value,
  actual value and outcome.

JUnit carries the same facts as properties (`target.*`, `identity.*`,
`exchange.N.*`, `instance.N`) and every assertion in `system-out`.
`libredvt run` prints the target and the endpoint identity. Runs stored by
v0.1 load and render as before.

Response excerpts can contain data the target returns. On a client system
that holds real data, set `limits: {max_body_excerpt_bytes: 0}` in the plan
(the bundled *Generic DICOMweb audit* does).

**Bundled example plans** (in `/opt/libredvt/plans`, listed under
*Test plans* with their step types):

| Plan | Target it expects | What it checks |
|---|---|---|
| *LibreDCM smoke (DIMSE + TLS)* (`libredcm-smoke-tls.yaml`) | `libredcm-tls-lab`: dimse, class lab, `tls` with LibreDCM's CA | Verification and CT Image Storage accepted with Explicit VR Little Endian, Modality Worklist rejected; C-ECHO and C-STORE over TLS; plaintext and TLS 1.1 refused |
| *Generic DICOM TLS audit* (`generic-dicom-tls-audit.yaml`) | `dicom-tls-lab`: dimse with `tls` | verified TLS 1.2+ association, C-ECHO, plaintext, TLS 1.0 and TLS 1.1 refused. Sends no images, so it also runs against a production-class target |
| *Generic DICOMweb audit* (`generic-dicomweb-audit.yaml`) | `dicomweb-lab`: dicomweb, class lab, `https` base URL | plaintext and TLS 1.1 refused; STOW-RS of the six sample images with read-back; QIDO-RS at study, series and instance level and a no-match search; WADO-RS with byte-for-byte pixel comparison |
| *PQC readiness audit (DIMSE)* (`pqc-readiness-audit-dimse.yaml`) | `dicom-tls-lab`: dimse with `tls` | the Generic DICOM TLS audit checks plus five probe handshakes (`tls_pq` at `pq-preferred`, `certificates: no-flagged`): fails unless the default offer negotiates a post-quantum hybrid group and no certificate or signature type uses a flagged algorithm; a classical handshake the target still accepts is a warning that says whether it came through TLS 1.2 or TLS 1.3. Read-only |
| *PQC readiness audit (DICOMweb)* (`pqc-readiness-audit-dicomweb.yaml`) | `dicomweb-lab`: dicomweb with an `https` base URL | plaintext, TLS 1.0 and TLS 1.1 refused, plus the same probes (TLS handshakes only: no HTTP request, no token). Read-only |

The PQC readiness reports state which algorithms were negotiated and
presented; they never call a system "quantum-safe". DICOM PS3.15 B.12/B.13
require a DICOM TLS server to support TLS 1.2, which cannot carry ML-KEM, so
a conformant server shows the TLS 1.2 finding. To see what a TLS gateway in
front of a legacy device changes, register both as targets and run the plan
against each (example: [`docs/releases/libredvt-v0.3-pqc-sample-audit/`](../../docs/releases/libredvt-v0.3-pqc-sample-audit/README.md)).

Choose another target when you run a plan if yours has another name. Run
audits only against systems you have written permission to test; plans that
store images need a `lab` target.

### Running a client audit safely (v0.2)

LibreDVT can audit another vendor's DICOM or DICOMweb system for a client
(for example as a Mulcahy.io interoperability or TLS audit). It connects to
the client's system as an ordinary DICOM or DICOMweb client. Do it only
like this:

1. **Written consent first.** Get the client's written permission before
   any connection. It names the systems (host, port or base URL, AE
   titles), the time window, the tests (the plan files), whether images may
   be stored, who receives the report, and a contact who can stop the test.
   No consent, no test: LibreDVT cannot check this for you.
2. **Lab or test systems only.** Register the client's system with class
   `lab` only when it is a test system the client agreed may receive test
   images. Anything else is `production` (the default when no class is
   set): LibreDVT then refuses `store`, `move`, `stow`, `qido` and `wado`.
   It also refuses `mpps`. `echo`, `associate`, `tls_reject`, `tls_pq`, C-FIND
   and, within limits, `mwl` still run against production targets, so do not point them at a clinical system unless the
   consent says so.
   A worklist query (`mwl`) on a production system returns **real patient
   data**. LibreDVT drops the values and does not put them in the report, but
   without TLS they cross the network unencrypted. Use a target with a `tls`
   block, or get the client's written agreement to the clear-text query.
3. **Synthetic data only.** The bundled plans use the public sample images
   in the image (no patient data). Never load real patient files into
   LibreDVT. Ask the client to delete the stored test studies afterwards, or
   delete them yourself if the consent allows it.
4. **Secrets in files.** Put the client's CA certificate, client
   certificate and key, and bearer token in files under `secrets_dir`
   (default `/run/secrets`), readable only by you. Never type a secret into
   a plan, a target name or a note: LibreDVT redacts and scans for the
   configured secrets, but cannot know a value you did not configure.
5. **No response bodies from real systems.** On a system that may hold
   real data, keep `limits: {max_body_excerpt_bytes: 0}` in the plan (the
   bundled *Generic DICOMweb audit* does), so no returned data reaches the
   report.
6. **Gentle by design.** LibreDVT sends one association or HTTP request at
   a time and caps paging and response sizes. Still agree the window with
   the client and stop if they ask.
7. **Keep and share carefully.** Give the report only to the people named
   in the consent. Delete runs and uploads from LibreDVT when the job is
   done (*Results* page).

**What a report proves.** In that run, at that time, against that
endpoint: which associations and presentation contexts the system accepted
or refused, the TLS version, cipher and certificate it presented and
whether that certificate verified for its host name against the CA you
gave, whether it refused plaintext, TLS 1.0 and TLS 1.1 (and connections
without a client certificate, if the plan asks), and, for DICOMweb, whether
it stored, found and returned the sample images unchanged. Every check is
listed with the expected and the actual value; anything LibreDVT could not
check is a failure, never a pass.

**What a report does not prove.** It is not a certification, a penetration
test or a vulnerability scan. It does not show that the system is secure
or DICOM-conformant in general, that other ports, AE titles, clients or
configurations behave the same, or that the system will behave the same
tomorrow. LibreDVT 0.2 does not check certificate revocation (CRL/OCSP);
0.3 checks it only from the sources described above. LibreDVT does not test cipher
lists beyond what its own client and probes offer, or any DICOM service
outside the plan. Say so in the audit's scope.

**PDF.** The HTML report prints cleanly: open it in a browser and print to
PDF, or use Chromium headless:
`chromium --headless --no-pdf-header-footer --print-to-pdf=report.pdf report.html`.
Every evidence section is printed open. A sample audit (HTML and PDF) is in
[`docs/releases/libredvt-v0.2.0-rc.1-sample-audit/`](../../docs/releases/libredvt-v0.2.0-rc.1-sample-audit/README.md).

## Test plans

```yaml
name: My PACS smoke test
target: my-lab-pacs        # target name in LibreDVT
timeout: 30s               # per DICOM operation (default 30s)
steps:
  - {id: validate, type: validate, files: [fixtures/*.dcm]}
  - {id: echo,     type: echo,     verifies: [DCM-SRS-001]}
  - {id: reject,   type: reject,   called_aet: WRONG-AE}
  - {id: store,    type: store,    files: [fixtures/*.dcm]}
  - {id: find,     type: find,     from_store: true}
  - {id: move,     type: move,     from_store: true, compare_pixels: true}
```

| Step | Fields | Passes when |
|---|---|---|
| `validate` | `files` | no file fails validation |
| `echo` | | C-ECHO status is Success |
| `reject` | `calling_aet` and/or `called_aet` | the association is rejected |
| `store` | `files` | every file gets status Success (target must be `lab`) |
| `find` | `studies` or `from_store` | every study is returned with a final Success |
| `move` | `files`, or `studies` + `files`, or `from_store`; `compare_pixels` | final Success, and exactly the expected instances received (target must be `lab`). With `compare_pixels`, the pixel data must also be identical, and compressed images must keep their transfer syntax. A change between uncompressed transfer syntaxes is noted, not failed, so a pass does not prove that the transfer syntax was kept. Fails when the target calls LibreDVT's Storage SCP by another AE title than `LIBRE_DVT_SCP_AE` (v0.4) |

| `mwl` (v0.4) | see *Worklist and MPPS tests* | every returned item matches the keys, and the expected items are there |
| `mpps` (v0.4) | see *Worklist and MPPS tests* | the procedure step is created and completed, and the server refuses what it must refuse (target must be `lab`) |

File patterns are relative to the plan file and must each match at least one
file. Unknown fields or step types reject the whole plan before anything runs.

### Worklist and MPPS tests (v0.4)

```yaml
name: Worklist and MPPS on a lab system
target: my-lab-ris
steps:
  - {id: worklist, type: mwl,  station_aet: CT1, start_date: today, min_items: 1}
  - {id: mpps,     type: mpps, final: completed}
```

**`mwl`** queries the Modality Worklist and checks every returned item against the
keys you gave.

| Field | Meaning |
|---|---|
| `station_aet`, `start_date`, `start_time`, `modality`, `patient_id`, `patient_name`, `performing_physician` | matching keys; at least one is required. `start_date` is `YYYYMMDD`, a range `YYYYMMDD-YYYYMMDD`, or `today` |
| `expect_items`, `min_items` or `expect_none` | what must come back; one of them is required |
| `max_items` | the most items allowed, 1 to 1000 (default 100) |
| `profile: ihe-rad-5` | also checks the return keys of IHE RAD-5 |

On a `production` target the step runs only with `station_aet` and a `start_date` of at
most 7 days, without `patient_id` or `patient_name`, and with `max_items` of at most
100. Otherwise it fails and sends nothing. LibreDVT keeps no returned values from a
production target, only whether each attribute was present, filled and matched.
**That protects the report, not the network:** without TLS the answer crosses the
network unencrypted, with real patient data.

**`mpps`** creates a procedure step, completes or discontinues it, and checks that the
server refuses changes it must refuse. It runs only against `lab` targets.

| Field | Meaning |
|---|---|
| `final` | `completed` (default) or `discontinued` |
| `from_worklist`, `item` | take patient and order from an earlier `mwl` step. Only an item with the test marker is used. Without it LibreDVT makes up a patient and order (see *Test IDs*) |
| `from_store` | refer to the images of earlier `store` steps (default true) |
| `phase`, `start` | split the step in two around a `store` |
| `refusals` | test what the server must refuse (default true) |

If a plan stops early, LibreDVT tries to set a step that is still in progress to
discontinued. Check the lab system afterwards.

A pass shows what the server answered in that run. It is not proof of IHE conformance.
For `mpps`, LibreDVT does not read back what the server stored. All rules are in
[`plan-schema.md`](../../docs/dhf/libredvt/plan-schema.md) §6.1 and §6.2.

## Settings

| Variable | Default | Meaning |
|---|---|---|
| `LIBRE_DVT_ADMIN_PASSWORD_FILE` / `LIBRE_DVT_ADMIN_PASSWORD` | (required, ≥ 12 characters) | admin login |
| `LIBRE_DVT_LISTEN` | `:8095` | web address |
| `LIBRE_DVT_DATA` | `/var/lib/libredvt` | targets, uploads, results |
| `LIBRE_DVT_SCP_AE`, `LIBRE_DVT_SCP_PORT` | `LIBREDVT`, `11115` | built-in Storage SCP |
| `LIBRE_DVT_SESSION_IDLE` | `30m` | session inactivity timeout |
| `LIBRE_DVT_TLS_CERT`, `LIBRE_DVT_TLS_KEY` | | serve the UI over HTTPS |
| `LIBRE_DVT_ENGINE_TIMEOUT` | `2m` | per engine call |
| `LIBRE_DVT_SECRETS_DIR` | `/run/secrets` | web UI runs: certificate, key and token files a target references must lie here |
| `LIBRE_DVT_SCP_TLS_CERT`, `LIBRE_DVT_SCP_TLS_KEY` | | v0.2: certificate and key of the built-in Storage SCP for a `move` to a TLS target |

### Test IDs

A step that makes up its own patient and order (`mpps` without
`from_worklist`) numbers them, so you can tell them from your production
records:

| Variable | Setting in the file | Default | Meaning |
|---|---|---|---|
| `LIBRE_DVT_TEST_ID_PREFIX` | `test_ids.prefix` | `TEST-` | start of Patient ID, Accession Number and Study ID; letters, digits, `-`, `_`, at least one letter |
| `LIBRE_DVT_TEST_ID_FIRST`, `LIBRE_DVT_TEST_ID_LAST` | `test_ids.first`, `test_ids.last` | `1`, `99999999` | range of the numbers |
| `LIBRE_DVT_TEST_UID_ARC` | `test_ids.uid_arc` | Libre Systems' arc for synthetic data | start of every UID LibreDVT makes; use only an arc your organisation owns |

```yaml
test_ids:
  prefix: QA-
  first: 5000
  last: 5999       # QA-5000 to QA-5999
```

- Prefix and number together hold at most 16 characters (a DICOM limit), and
  a UID can hold no letters. LibreDVT does not start with settings that break
  a rule.
- A number is never used twice. When the range is used up, the step fails and
  sends nothing: set a wider range or another prefix.
- The used numbers are in `test-ids.json` in the data directory. Keep that
  directory on a volume; with `docker run --rm` and no named volume, every run
  starts again at the first number.
- When the step belongs to a study the plan stored, only the Patient ID is
  made up: that study has its own Accession Number and Study ID.

## Development

```sh
rws-go test -race ./modules/dvt/...                                     # unit tests, fake engines
docker build -f deploy/docker/Dockerfile.dvt --target test .            # positive controls with the real engines
python3 scripts/qms/trace.py --module libredvt --prefix DVT --check     # requirement trace
```

Changing an engine version (`worker/requirements.txt`) or a base-image digest
requires re-running the tool validation.
