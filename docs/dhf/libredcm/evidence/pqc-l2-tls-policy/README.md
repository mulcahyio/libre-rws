# Card L2: LibreDCM TLS policy levels: verification evidence (issue #81)

DCM-SRS-104 to -108. Recorded 2026-12-15 on branch `feat/pqc-l2-tls-policy`
(from master `d1063d7`). Each run used a snapshot of the work tree. Written
by Hermes (Claude). Patrick Mulcahy approves.

## Results

| File | What | Result |
|---|---|---|
| `01-tests.log` | `vet` (default and `official` tags), `test -race` on all packages, `test -tags official`, govulncheck v1.9.0, gosec v2.30.0 on `platform` and `modules/dicom` (Go 1.26.12) | all exit 0; no vulnerabilities; no gosec issues |
| `02-mutation.log` | `mutation-tls-policy.py`: 28 mutants, each removing one control (groups per level, hybrid first, TLS 1.3 at pq-required/cnsa, the version/group/cipher checks, VerifyConnection, the default level, fail-closed parsing, the per-AE check, refused-handshake counting, audit fields, the admin level and its default) | 28 killed, 0 survived, 0 invalid; files restored byte-identical (an earlier run had 2 mutants that did not compile; their text was fixed and the run repeated) |
| `interop.sh`, `interop.log` | Real `libre/dcm:l2` image at each level, probed by DCMTK 3.6.7 `echoscu` (OpenSSL 3.0, real C-ECHO) and OpenSSL 3.5.10 `s_client` (one handshake per offer, with the client's own view of the group and cipher) | matrix below; matches DCM-SRS-104 in every cell |
| `06-gate.log` | `cbom.py --check`, trace and needs (3 modules), DICOM Conformance Statement check, link check with a negative control, QMS tool tests | all exit 0 (cbom 0 problems; LibreDCM 82 requirements, 77 active, all verified; needs 0 untraced; dcs 0 problems; 112 files, 0 broken links); negative control caught (1 broken link, exit 1) |

### Interoperability matrix (`interop.log`)

Each cell shows the outcome and the negotiated group, as reported by both
the client and LibreDCM's log.

| Client offer | compatible | pq-preferred (default) | pq-required | cnsa |
|---|---|---|---|---|
| DCMTK echoscu, OpenSSL 3.0 defaults (C-ECHO) | accepted, secp256r1 | accepted, secp384r1 | refused | refused |
| s_client X25519MLKEM768 | accepted | accepted | accepted | refused |
| s_client SecP384r1MLKEM1024, AES-256 only | accepted | accepted | accepted | **accepted** (TLS_AES_256_GCM_SHA384) |
| s_client SecP384r1MLKEM1024, default ciphers | accepted (AES-128) | accepted | accepted | refused (cipher) |
| s_client secp384r1, TLS 1.3 | accepted | accepted (classical, logged) | refused | refused |
| s_client secp384r1, TLS 1.2 only | accepted | accepted (classical, logged) | refused (alert 70) | refused (alert 70) |
| s_client x25519 | accepted | refused | refused | refused |
| s_client secp256r1 | accepted | refused | refused | refused |

- **Per calling AE.** `compatible` node with `tls_policy_by_ae: {PQONLY:
  pq-required}`. echoscu as `PQONLY` gets *Association Rejected, Calling AE
  Title Not Recognized*; the audit record gives the group
  (`detail="TLS policy pq-required does not accept key-exchange group
  secp256r1"`). The same client as `ECHOSCU` is accepted.
- **Fail closed.** `LIBRE_DCM_TLS_POLICY=quantum-safe` and
  `LIBRE_DCM_ADMIN_TLS_POLICY=pq-prefered` both stop the container (exit 1),
  with the setting named in the error.

## Findings

1. **Go picks the requestor's key share when it can.** Among the groups a
   level accepts, Go chooses one for which the client already sent a key
   share; the server's order decides only when none was sent. So DCMTK on
   OpenSSL 3.0 gets secp256r1 at `compatible`, not secp384r1. The DICOM
   Conformance Statement now says so (§11.2.5).
2. **The `cnsa` cipher rule is checked after the key exchange.** Go's TLS
   1.3 server cannot be told which cipher to prefer, so `VerifyConnection`
   refuses the connection. The client then sees TLS alert 42 (bad
   certificate), not 40. The refusal is correct; the alert name is Go's.
3. **Go clients cannot meet `cnsa`.** Go 1.26 offers TLS_AES_128_GCM_SHA256
   and cannot be limited to AES-256, which is why `admin.tls_policy` is a
   separate setting (issue #81, proposed default 3).

## Not covered here

- An end-to-end check by an independent tester (LibreDVT's PQC readiness
  audit against LibreDCM) is card `t_a37d2986`.
- Outgoing associations, LibreDCM's clients (L2b) and Libre WT (L5) are out
  of scope (issue #81).
