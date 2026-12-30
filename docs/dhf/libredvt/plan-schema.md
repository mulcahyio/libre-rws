# LibreDVT target and plan schema (v0.2)

| | |
|---|---|
| Document | DHF-DVT-SCHEMA |
| Status | **Built and verified for 0.4.0.** Approved for 0.4.0 by the merge of the pull request that changed this line (SOP-DEV-QMS-0001 §5.3; decision-log entry 105). "DRAFT" in the sections below is the state when each was written; parts for 0.5 stay drafts (written 2026-11-19 by Hermes/Claude for issue #34; §6 added 2026-12-23 for v0.4, issue #102) |
| Related | `SRS.md` §3 and §6–§12, `evidence-model.md`, `architecture.md`, `cybersecurity.md` |

This document fixes the v0.2 schema before code, so the later cards
implement one design. It extends the v0.1 plan format (`architecture.md`
§4). Every v0.1 plan and target stays valid and means the same thing
(DVT-SRS-142, -110).

## 1. Rules for every file

- **Strict parsing.** YAML plans and target files are decoded with
  known-field checking; the JSON target registry is decoded with
  unknown fields disallowed. An unknown field, a wrong type, a field that
  belongs to another protocol or step type, a missing required field, or a
  second YAML document is an error before any step runs (DVT-SRS-040, -140,
  -142).
- **No insecure switch.** There is no field that turns off certificate or
  host-name verification, or allows TLS below 1.2. Names such as
  `insecure_skip_verify`, `verify`, `check_hostname` or `allow_insecure` are
  unknown fields and rejected like any other (DVT-SRS-103).
- **Secrets by reference only.** A secret is a path to a file
  (`token_file`, `client_key_file`). Fields such as `token`, `password`,
  `bearer` or `private_key` do not exist and are rejected (DVT-SRS-141). The
  file is read when the step starts; a missing, empty or non-regular file
  fails the step before any connection.
- **Paths.** Secret and certificate paths must be absolute. In the web UI
  they must lie under the secrets directory (default `/run/secrets`, setting
  `secrets_dir`), so a web user cannot point LibreDVT at an arbitrary file.

## 2. Targets

A target is one system under test. The web UI stores targets in the
registry (`targets.json` in the data directory). `libredvt run -targets
FILE` reads the same records from a YAML file (`targets:` list) (DVT-SRS-146).

### 2.1 Common fields

| Field | Type | Required | Default | Rule |
|---|---|---|---|---|
| `name` | string | yes | | 1–64 of `A-Z a-z 0-9 . _ -`, unique |
| `class` | `lab` or `production` | no | `production` | missing means production (DVT-SRS-020) |
| `protocol` | `dimse` or `dicomweb` | no | `dimse` | v0.1 records have none and stay DIMSE (DVT-SRS-110) |
| `tls` | TLS block (§2.4) | no | none | DIMSE: TLS on when present. DICOMweb: only with an `https` base URL |

### 2.2 DIMSE target (`protocol: dimse`)

| Field | Type | Required | Default | Rule |
|---|---|---|---|---|
| `host` | string | yes | | DNS name or IP address, no spaces |
| `port` | integer | yes | | 1–65535 |
| `called_aet` | string | yes | | AE title rules of `plan.ValidAET` |
| `calling_aet` | string | no | `LIBREDVT` | AE title rules |

`base_url` and `auth` are not allowed on a DIMSE target.

### 2.3 DICOMweb target (`protocol: dicomweb`)

| Field | Type | Required | Default | Rule |
|---|---|---|---|---|
| `base_url` | string | yes | | `http` or `https`; host; optional port and path; no user-info, query or fragment (DVT-SRS-110). Requests go to paths under it |
| `auth.type` | `none` or `bearer` | no | `none` | No other type in v0.2 (decision D2) |
| `auth.token_file` | absolute path | with `bearer` | | file holding the token on one line; never echoed (DVT-SRS-111, -141) |

Rules: `bearer` with an `http` base URL is allowed only when the host is a
loopback address (DVT-SRS-112). A `tls` block with an `http` base URL is
rejected. `host`, `port`, `called_aet` and `calling_aet` are not allowed on a
DICOMweb target.

### 2.4 TLS block

| Field | Type | Required | Default | Rule |
|---|---|---|---|---|
| `min_version` | `"1.2"` or `"1.3"` | no | `"1.2"` | nothing lower exists (DVT-SRS-100) |
| `ca_file` | absolute path | no | image trust store | PEM CA certificates the target's chain must reach (DVT-SRS-101) |
| `server_name` | string | no | target host | name checked against the certificate's subjectAltName (DVT-SRS-102) |
| `client_cert_file` | absolute path | no | | PEM; both or neither of the pair (DVT-SRS-104) |
| `client_key_file` | absolute path | no | | PEM private key; secret |
| `move_client_cert` | `required` or `optional` | no | `required` | DIMSE only: whether the built-in Storage SCP demands the target's client certificate during a TLS move (DVT-SRS-108, decision 14) |
| `legacy_ciphers` | `refuse` or `allow` | no | `refuse` | `allow` adds RSA key-transport TLS 1.2 suites (no forward secrecy) to the offer for this target only; every step that used one passes with a warning at best (DVT-SRS-175, decision 13). v0.3 |
| `old_version_probes` | `allowed` or `refused` | no | `allowed` | `refused`: a `tls_reject` step in mode `tls_version` sends nothing and fails with "old-version probes disabled for this target" (DVT-SRS-177, decision 15). v0.3 |
| `revocation` | `off`, `check` or `require` | no | `check` | Certificate revocation of the target's leaf and intermediates (DVT-SRS-180, -182; decisions 30, 33–36). A revoked certificate fails the steps that saw it. `check`: a status that cannot be determined from an existing source warns; no source at all is recorded as information only. `require`: both fail. `off`: not checked. v0.3 |
| `crl_files` | list of absolute paths | no | | CRL files (PEM or DER), at most 16; checked like `ca_file` before any connection (must exist; under the secrets directory in the web UI). v0.3 |
| `revocation_lookups` | `off` or `allowed` | no | `off` | `allowed`: fetch the CRL distribution points and ask the OCSP responders named in the certificates, over HTTP(S), one at a time, without credentials, redirects or proxy, each body capped at `limits.max_response_bytes`; every URL is recorded (DVT-SRS-181, decision 34). v0.3 |

### 2.5 Example target file

```yaml
targets:
  - name: vendor-pacs-lab
    class: lab
    protocol: dimse
    host: pacs.lab.example
    port: 2762
    called_aet: VENDORPACS
    tls:
      ca_file: /run/secrets/client-lab-ca.pem
      client_cert_file: /run/secrets/libredvt-client.pem
      client_key_file: /run/secrets/libredvt-client.key
  - name: vendor-web-lab
    class: lab
    protocol: dicomweb
    base_url: https://pacs.lab.example/dicom-web
    auth:
      type: bearer
      token_file: /run/secrets/vendor-web-token
    tls:
      ca_file: /run/secrets/client-lab-ca.pem
```

## 3. Plans

### 3.1 Plan fields

| Field | Type | Required | Default | Rule |
|---|---|---|---|---|
| `name` | string | yes | | as v0.1 |
| `target` | string | for network steps | | target name; the CLI may override it |
| `timeout` | duration | no | `30s` | per network operation, 1 s – 30 min (DVT-SRS-029) |
| `limits` | limits block (§3.3) | no | defaults | DVT-SRS-154 |
| `steps` | list | yes | | at least one |

### 3.2 Steps

Common step fields stay as in v0.1: `id`, `type`, `verifies`. A step type
must match the target's protocol (DVT-SRS-142).

| Type | Protocol | Lab only | Fields (all others rejected) |
|---|---|---|---|
| `validate` | none | no | `files` |
| `echo` | dimse | no | none |
| `store` | dimse | yes (DVT-SRS-028) | `files` |
| `find` | dimse | no (v0.1 rule; approved 2026-12-01, decision 6 in `decision-log.md`) | `studies` or `from_store` |
| `move` | dimse | yes (DVT-SRS-028) | `from_store` or `files`/`studies`, `compare_pixels` |
| `reject` | dimse | no | `calling_aet`, `called_aet` |
| `associate` | dimse | no | `contexts`, `expect`, `async_ops` |
| `tls_reject` | dimse or dicomweb | no | `mode`, `tls_version` |
| `tls_pq` (v0.3) | dimse or dicomweb | no | `level`, `certificates` |
| `qido` | dicomweb | yes (DVT-SRS-134) | `level`, `study`, `series`, `query`, `includefield`, `fuzzymatching`, `limit`, `offset`, `expect_uids`, `from_store`, `expect_none`, `require_attributes` |
| `wado` | dicomweb | yes (DVT-SRS-134) | `level`, `study`, `series`, `instance`, `from_store`, `transfer_syntax`, `compare_pixels`, `metadata`, `compare_attributes`, `validate`, `files` |
| `stow` | dicomweb | yes (DVT-SRS-134) | `files`, `study`, `batch_size`, `allow_warnings`, `verify_retrieve` |

#### `associate` (DVT-SRS-090…-096)

| Field | Type | Rule |
|---|---|---|
| `contexts` | list, 1–128 | each: `abstract_syntax` (UID), `transfer_syntaxes` (1–16 UIDs), `expect` (`accepted` or `rejected`), optional `expect_transfer_syntax` (UID, only with `accepted`), optional `roles` (`scu`, `scp` booleans) with `expect_roles` |
| `expect.association` | `accepted` or `rejected` | default `accepted`; with `rejected`, `contexts` may be a single context and `expect.reject` is required |
| `expect.reject` | `result`, `source`, `reason` integers | PS3.8 Table 9-21 values |
| `expect.max_pdu` | integer | optional |
| `expect.impl_class_uid` | UID | optional |
| `expect.impl_version` | string | optional |
| `async_ops` | `invoked`, `performed` integers 0–65535 | optional; proposes the Asynchronous Operations Window |

#### `tls_reject` (DVT-SRS-105, -106)

| Field | Type | Rule |
|---|---|---|
| `mode` | `plaintext`, `tls_version` or `no_client_cert` | required |
| `tls_version` | `"1.0"` or `"1.1"` | required with `mode: tls_version`, not allowed otherwise |

The target must have TLS (a `tls` block or an `https` base URL), otherwise
the plan is rejected.

#### `tls_pq` (v0.3, DVT-SRS-165…-169)

| Field | Type | Rule |
|---|---|---|
| `level` | `compatible`, `pq-preferred`, `pq-required` or `cnsa` | required |
| `certificates` | `any`, `no-flagged` or `cnsa` | optional, default `any` |

The step makes five probe handshakes, one per offer (`default`,
`classical`, `pq`, `cnsa`, `tls12`, SRS §12), in that order, each a TLS handshake
only: no DICOM PDU, no HTTP request, no token. The target's client
certificate is presented when the target has one configured. The target
must have TLS (a `tls` block or an `https` base URL). The step fails with
an engine error when the OpenSSL check of DVT-SRS-160 fails. What each
level requires is in DVT-SRS-168; a refused `classical` probe counts only
after a completed `pq` or `cnsa` probe in the same step. At `pq-required`
and `cnsa` up to five more probes confirm it: `classical-keys` and
`classical-keys-2` to `-4` must be refused too, and a repeated `pq` or `cnsa`
probe must complete after them (DVT-SRS-174). The `cnsa` probe
offers SecP384r1MLKEM1024 and MLKEM1024 with the TLS 1.3 suite
TLS_AES_256_GCM_SHA384 only, and the `cnsa` level checks the negotiated
group and cipher separately (DVT-SRS-186). The `tls12` probe offers
classical curves on TLS 1.2 only. At `compatible` and `pq-preferred` a
classical handshake the target accepted is a warning that names the TLS
version (`tls_pq.classical_tls13_accepted`,
`tls_pq.classical_tls12_accepted`); at `pq-required` and `cnsa` the
`tls12` probe must be refused as well (DVT-SRS-189). The bundled plans
`pqc-readiness-audit-dimse.yaml` and `pqc-readiness-audit-dicomweb.yaml`
use `pq-preferred` with `no-flagged` (DVT-SRS-185).

When the target asks for a client certificate and rejects the configured
one, or its absence, the step fails at every level
(`tls_pq.client_certificate`, DVT-SRS-171); the negotiated groups are still
reported. On TLS 1.3 the rejection arrives after the handshake, so the probe
then keeps the connection open, without sending anything, until the target
answers or 5 seconds have passed. A target that sends no session ticket
therefore makes each completed TLS 1.3 probe 5 seconds longer; the report says
`not rejected`, not `accepted`, because such a target never confirms.

```yaml
  - id: pq-audit
    type: tls_pq
    level: pq-required
    certificates: no-flagged
```

#### `qido` (DVT-SRS-113…-118)

| Field | Type | Rule |
|---|---|---|
| `level` | `studies`, `series` or `instances` | required |
| `study`, `series` | UID | optional; narrow the search resource |
| `query` | map of keyword or 8-hex-digit tag to string | keywords from the image's DICOM dictionary; unknown keywords rejected |
| `includefield` | list of keywords or tags, or `all` | optional |
| `fuzzymatching` | boolean | optional |
| `limit`, `offset` | integers | `limit` 1–1000; `offset` ≥ 0 and only with `limit` |
| `expect_uids` | list of UIDs | unique keys of the level expected in the result |
| `from_store` | boolean | expect what earlier `store`/`stow` steps sent |
| `expect_none` | boolean | expect no match; excludes `expect_uids` and `from_store` |
| `require_attributes` | list of keywords or tags | each must be present in every returned object |

One of `expect_uids`, `from_store` or `expect_none` is required.

#### `wado` (DVT-SRS-119…-127)

| Field | Type | Rule |
|---|---|---|
| `level` | `study`, `series` or `instance` | required unless `from_store` |
| `study`, `series`, `instance` | UID | as needed by the level |
| `from_store` | boolean | retrieve and expect what earlier steps sent |
| `files` | glob list | the instances expected back, when not `from_store` |
| `transfer_syntax` | UID or `*` | optional; lossy syntaxes with `compare_pixels` rejected (DVT-SRS-123) |
| `compare_pixels` | boolean | as DVT-SRS-025 |
| `metadata` | boolean | retrieve the metadata resource instead of instances |
| `compare_attributes` | list of keywords | with `metadata` only |
| `validate` | boolean | run the validation engines on each instance |

#### `stow` (DVT-SRS-128…-136)

| Field | Type | Rule |
|---|---|---|
| `files` | glob list | required; each must match at least one file |
| `study` | UID | optional; store into this study resource |
| `batch_size` | integer 1–100 | default 10 parts per request |
| `allow_warnings` | boolean | default false (DVT-SRS-130) |
| `verify_retrieve` | boolean | re-retrieve and compare (DVT-SRS-132) |

### 3.3 Limits (DVT-SRS-154, -117)

| Field | Default | Allowed |
|---|---|---|
| `max_response_bytes` | 512 MiB | 1 MiB – 4 GiB |
| `max_parts` | 1000 | 1 – 10000 |
| `max_part_bytes` | 256 MiB | 1 KiB – 2 GiB |
| `max_json_bytes` | 32 MiB | 64 KiB – 256 MiB |
| `max_pages` | 100 | 1 – 1000 |
| `max_body_excerpt_bytes` | 64 KiB | 0 – 1 MiB (how much raw body the evidence keeps) |

Reaching a limit fails the step; it never truncates and passes.

### 3.4 Example DICOMweb plan

```yaml
name: Vendor DICOMweb audit
target: vendor-web-lab
timeout: 60s
steps:
  - id: tls-plaintext-refused
    type: tls_reject
    mode: plaintext
  - id: stow-fixtures
    type: stow
    files: [fixtures/*.dcm]
  - id: qido-studies
    type: qido
    level: studies
    from_store: true
    require_attributes: [StudyInstanceUID, PatientID, StudyDate]
  - id: wado-and-compare
    type: wado
    from_store: true
    compare_pixels: true
```

## 4. LibreDVT settings for v0.2

Added to the LibreDVT configuration (`libredvt.yaml` or environment), not to
targets or plans:

| Setting | Environment | Default | Use |
|---|---|---|---|
| `scp_tls_cert` | `LIBRE_DVT_SCP_TLS_CERT` | none | server certificate of the built-in Storage SCP for TLS moves (DVT-SRS-108) |
| `scp_tls_key` | `LIBRE_DVT_SCP_TLS_KEY` | none | its private key (secret, file path) |
| `secrets_dir` | `LIBRE_DVT_SECRETS_DIR` | `/run/secrets` | directory web-managed targets may reference |

Empty environment values count as unset.

## 5. Implementation notes (card DVT-0.2/2, 2026-11-19)

Written by Hermes/Claude while implementing this schema. They settle
details the tables above leave open. **DRAFT for approval.**

1. **v0.1 step types keep v0.1 rules.** A v0.1 field with an empty or
   false value on another v0.1 step type is still accepted, as in v0.1.
   A v0.2 field on a v0.1 step type is rejected by its key. For v0.2 step
   types every key outside the table in §3.2 is rejected, whatever its
   value (`fuzzymatching: false` on a `wado` step fails).
2. **Rejected association.** With `expect.association: rejected`, the
   contexts carry no `expect` (nothing is negotiated) and `expect.reject`
   is required. `expect_transfer_syntax` must be one of the context's
   proposed transfer syntaxes.
3. **QIDO resources.** `level: studies` allows neither `study` nor
   `series`; `level: series` allows `study` only; `level: instances` allows
   both, and `series` needs `study`. Query values are at most 1024
   printable characters.
4. **Keywords.** Go checks keyword and tag syntax only. Whether a keyword
   exists in the DICOM dictionary is checked by the worker before any
   request (card DVT-0.2/4); Go has no DICOM dictionary (DVT-SRS-080).
5. **WADO.** `files` (the instances expected back) is required unless
   `from_store`. `metadata` excludes `compare_pixels`, `transfer_syntax` and
   `validate`.
6. **Target files.** The `calling_aet` default `LIBREDVT` applies to target
   files. Registry records from the web form always carry a calling AE
   title, as in v0.1.
7. **Bearer token file.** One line (a trailing newline is removed), at
   least 16 characters from the RFC 6750 token set
   (`A-Z a-z 0-9 - . _ ~ + /`, trailing `=`). Shorter or other values are
   refused. Reason: the artefact scan must find the token reliably, and
   these characters are never changed by JSON, HTML or XML escaping, so the
   scan finds it in every artefact (DVT-SRS-152). Spaces and line breaks
   are also refused so a token cannot inject an HTTP header.
8. **Referenced files** (CA, client certificate, key, token) must be
   regular, non-empty files of at most 1 MiB. The web UI's runs also
   require them under `secrets_dir`; the command line does not.
9. **Until the engines exist** (cards DVT-0.2/3 and /4), the new step
   types are parsed and checked but fail as an engine error without
   sending anything, and a v0.1 DIMSE step against a target with a `tls`
   block fails the same way, so LibreDVT never falls back to clear text.

## 6. v0.4 additions: workflow services (DRAFT)

Written 2026-12-23 by Hermes/Claude (issue #102, card W0). The `mwl`
step is built and verified (card W1, issue #107, `evidence/v0.4-mwl/` and
`evidence/v0.4-mwl-rad5/`), and so is `mpps` (card W2, issue #112,
`evidence/v0.4-mpps/`). §6.3 to §6.6 are not implemented; they move to 0.5
(decision-log entry 79).
Requirements: `SRS.md` §18–§22. All new steps are for `dimse` targets. The
rules of §1 apply.

| Type | Lab only | Fields (all others rejected) |
|---|---|---|
| `mwl` | no, with limits (DVT-SRS-191) | §6.1 |
| `mpps` | yes (DVT-SRS-190) | §6.2 |
| `commit` | yes | §6.3 |
| `store` with `synthetic` | yes (as every `store`) | §6.4 |
| `emulator_check` | yes (the whole plan) | §6.5 |

### 6.1 `mwl`

| Field | Type | Rule |
|---|---|---|
| `station_aet` | AE title | matching key; required for a `production` target |
| `start_date` | `YYYYMMDD`, `YYYYMMDD-YYYYMMDD` or `today` | matching key; required for a `production` target, there at most 7 days |
| `start_time` | `HHMMSS-HHMMSS` | matching key; only with `start_date` |
| `modality` | code string | matching key |
| `patient_id`, `patient_name`, `performing_physician` | string | matching keys; names may use `*` and `?`. The two patient keys are refused for a `production` target |
| `expect_items` | list of {`accession_number` or `sps_id`} | one of these three is required |
| `min_items` | integer ≥ 1 | |
| `expect_none` | boolean | excludes the other two |
| `max_items` | integer 1–1000 | default 100; at most 100 for a `production` target |
| `profile` | `ihe-rad-5` | optional; also asks for and checks the return keys of IHE RAD TF-2 Rev. 23.0, Table 4.5-3 (DVT-SRS-207, list in `evidence/v0.4-mwl-rad5/rad-5-return-keys.md`) |

At least one matching key is required. Reason: PS3.4 K.4.1.3.1 says a query
without one has no matches, but DCMTK and Orthanc both return the whole
worklist (`evidence/v0.4-design/`).

Also refused: a key without a value, a name key made of wild cards only,
`min_items` or more `expect_items` than `max_items`, and an expected item
listed twice. `today` is the local date of the machine LibreDVT runs on. A
date range and a time range together are one period, from the first date and
time to the last (PS3.4 Table K.6-1). `timeout` covers the whole query, from
the request to the final response.

### 6.2 `mpps`

| Field | Type | Rule |
|---|---|---|
| `final` | `completed` or `discontinued` | default `completed` |
| `from_worklist` | step id of an earlier `mwl` step | optional; without it LibreDVT makes up an unscheduled step |
| `item` | {`accession_number` or `sps_id`} | which item, when the query returned several marked ones |
| `from_store` | boolean | default true: reference what earlier `store` steps sent |
| `phase` | `both`, `start` or `finish` | default `both`; `start` and `finish` split the step around a `store` |
| `start` | step id | required with `phase: finish`: the step that created the instance |
| `refusals` | boolean | default true (DVT-SRS-222); not allowed with `phase: start` |

With `phase: start` the step passes on an accepted N-CREATE. If the plan ends
before its `finish` step, the clean-up of DVT-SRS-225 applies.

Also refused: `final`, `from_store`, `refusals` and `start` with `phase:
start`; `start` with `phase: both`; `from_worklist` and `item` with `phase:
finish`, which keeps the order of its `start` step; and a second `finish` for
the same `start`. `from_worklist` uses only a worklist step that passed.
Without it the step belongs to the study of the first stored instance, or to a
new one. `timeout` applies to each message.

### 6.3 `commit` (0.5)

| Field | Type | Rule |
|---|---|---|
| `wait` | duration 1 s – 30 min | default `60s` |
| `association` | `keep` or `release` | default `keep` (DVT-SRS-247) |
| `control` | boolean | default true (DVT-SRS-245) |

The instances are always those of the plan's earlier `store` steps. The
report comes to LibreDVT's calling AE title for this target, on the Storage
SCP port. The target must have that AE title, LibreDVT's address and the
port in its own configuration.

### 6.4 `store` with `synthetic` (0.5)

`synthetic` replaces `files`: {`count` 1–20 (default 2), `from_worklist`
(step id), `item` (as in §6.2), `modality` (required without
`from_worklist`)}.

### 6.5 `emulator` (plan block) and `emulator_check` (0.5)

| `emulator` field | Type | Rule |
|---|---|---|
| `aet` | AE title | required |
| `port` | integer 1024–65535 | default the Storage SCP port; not that port when the plan has `move` or `commit` steps |
| `calling_aets` | list, 1–8 | required; no wild card |
| `services` | list of `worklist`, `mpps`, `storage`, `commitment` | required |
| `worklist` | path of a YAML file, relative to the plan | required with the `worklist` service |
| `report` | `new` or `same` | default `new` |
| `report_port` | integer | required with `commitment` and `report: new`; the host is always the target's |
| `max_instances`, `max_bytes` | integers | defaults 500 and 1 GiB |

| `emulator_check` field | Type | Rule |
|---|---|---|
| `wait` | duration 1 s – 30 min | default `5m` |
| `expect` | list of `worklist_queried`, `mpps_started`, `mpps_completed`, `mpps_discontinued`, `stored`, `commitment_requested` | required, at least one |
| `min_stored` | integer ≥ 1 | default 1; only with `stored` |
| `match_worklist` | boolean | default true when the `worklist` service is on (DVT-SRS-268) |

The step ends when every expected event has happened or `wait` is over.

### 6.6 Example: modality emulation (0.5)

```yaml
name: Scheduled workflow against a lab PACS/RIS
target: vendor-pacs-lab
steps:
  - id: worklist
    type: mwl
    station_aet: LIBREDVT
    start_date: today
    min_items: 1
  - id: start
    type: mpps
    phase: start
    from_worklist: worklist
  - id: images
    type: store
    synthetic: {count: 2, from_worklist: worklist}
  - id: finish
    type: mpps
    phase: finish
    start: start
  - id: commit
    type: commit
    wait: 5m
```

## 7. LibreDVT settings for v0.4: test IDs (DRAFT)

Added 2026-12-26 by Claude (decision-log entries 68 and 69; DVT-SRS-226 to
-228). They belong to the LibreDVT configuration, not to targets or plans:

| Setting | Environment | Default | Rule |
|---|---|---|---|
| `test_ids.prefix` | `LIBRE_DVT_TEST_ID_PREFIX` | `TEST-` | letters, digits, `-`, `_`; at least one letter |
| `test_ids.first` | `LIBRE_DVT_TEST_ID_FIRST` | `1` | at least 1 |
| `test_ids.last` | `LIBRE_DVT_TEST_ID_LAST` | `99999999` | not below `first`; prefix and digits together at most 16 characters |
| `test_ids.uid_arc` | `LIBRE_DVT_TEST_UID_ARC` | the arc of QMS-REG-001 §6 | digits and periods, at most 43 characters; not DICOM's, and no other arc of Libre Systems |

Letters cannot be used in a UID (PS3.5 §9.1), so the prefix applies to
Patient ID, Accession Number and Study ID only.

The numbers given out are kept in `test-ids.json` in the data directory, by
prefix. A changed range goes round the numbers already used. Without a
lasting data directory the numbers start again at `first`.
