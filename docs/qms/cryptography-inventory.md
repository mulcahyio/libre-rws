# Cryptography inventory (source of the CBOM)

| | |
|---|---|
| Owner | Libre Systems (QMS) |
| Procedure | SDP §4.2 (rule 7), SOP-DEV-QMS-0011 (tool `scripts/qms/cbom.py`) |
| Introduced | issue #79, card L1 (LS-PQC-PLAN-001), 2026-12-15 |
| Status | **DRAFT for approval** (written by Hermes/Claude; Patrick Mulcahy approves) |

This file lists every cryptographic asset of LibreDCM, Libre WT, LibreDVT
and the LibreKey client copy, where the code uses it, and every use of a
flagged algorithm with the reason it is allowed.

- `scripts/qms/cbom.py --check` runs in CI (`verify`). It fails when the
  code and this file disagree: a new crypto import, a new flagged use or a
  stale row. Flagged uses are those of SDP §4.2 rule 1, plus RSA below
  3072, SHA-1, MD5, DES, RC4, TLS below 1.2 and OpenSSL `SECLEVEL=0`.
- `cbom.py --write` turns the Assets table into one CycloneDX 1.6 CBOM per
  product (`cbom-<product>.cdx.json`), published with the SBOM.

**Adding a flagged use** needs a written risk assessment in the PR, an
entry in the module's `cybersecurity.md` (SDP §4.2 rule 7), and then a row
below. Test files (`*_test.go`, `testdata/`) are not product code and are
not scanned.

**Classical fallback groups.** LibreDCM's DICOM listener and control API
set their groups from the TLS policy level (`platform/tlspolicy`, issue
#81). X25519 and P-256 are accepted only at the `compatible` level; the
default `pq-preferred` accepts hybrids and P-384.

The other TLS endpoints leave Go's `CurvePreferences` unset, so Go 1.27
`crypto/tls` (same as 1.26) offers its default groups:

- first X25519MLKEM768, SecP256r1MLKEM768 and SecP384r1MLKEM1024;
- then X25519, P-256, P-384 and P-521, for peers without post-quantum
  support (SDP §4.2 rule 4).

Those endpoints are the Libre WT web UI and client, the LibreDCM clients
(NATS, PostgreSQL, S3, the C-ECHO test) and gonetdicom. Their classical
groups are assets A06 and A07 below. They come from the TLS default, not
from our code, so the scanner cannot point at a line for them (cards L2b
and L5).

## Assets

| Asset | Products | Name | Type | Primitive | Functions | NIST QL | Status | Purpose |
|---|---|---|---|---|---|---|---|---|
| A01 | libredcm, librewt, libredvt | TLS 1.3 | protocol | other | other | 0 | approved | DICOM TLS (PS3.15 B.13), HTTPS control API and web UIs, LibreDVT checks and probes |
| A02 | libredcm, librewt, libredvt | TLS 1.2 | protocol | other | other | 0 | approved | Minimum version everywhere (DICOM PS3.15 B.12/B.13 require it); LibreDVT `tls12` probe |
| A03 | libredcm, librewt, libredvt | X25519MLKEM768 | algorithm | kem | keygen, encapsulate, decapsulate | 3 | approved | Preferred TLS 1.3 key exchange (hybrid; Go and OpenSSL 3.5 default) |
| A04 | libredcm, librewt, libredvt | SecP384r1MLKEM1024 | algorithm | kem | keygen, encapsulate, decapsulate | 5 | approved | CNSA-strength hybrid TLS 1.3 key exchange (Go default list); LibreDVT `pq`/`cnsa` probes |
| A05 | libredcm, librewt, libredvt | ECDH P-384 | algorithm | key-agree | keygen, keyderive | 0 | approved | Interim classical TLS key exchange (SDP §4.2 rule 3) |
| A06 | libredcm, librewt, libredvt | ECDH X25519 | algorithm | key-agree | keygen, keyderive | 0 | flagged-accepted | Fallback for peers without post-quantum support (Go TLS default list, SDP §4.2 rule 1 "logged fallback"); LibreDVT `classical`/`tls12` probe offers and group tables |
| A07 | libredcm, librewt, libredvt | ECDH P-256 | algorithm | key-agree | keygen, keyderive | 0 | flagged-accepted | Same fallback as A06; LibreDVT probe offers, and the tables that recognise P-256 groups and signature schemes in order to flag them |
| A08 | libredcm, librekey | ECDSA P-384 with SHA-384 | algorithm | signature | keygen, sign, verify | 0 | approved | `libredcm -gen-cert` default key and self-signature (SDP §4.2 rule 3); the classical half of LibreKey licence v2 signatures (A21, A22) |
| A09 | libredcm | RSA-3072 with SHA-384 | algorithm | signature | keygen, sign, verify | 0 | approved | `libredcm -gen-cert -gen-cert-key rsa3072` |
| A10 | libredcm, librewt, libredvt | X.509 certificate and OCSP signature verification | algorithm | signature | verify | 0 | approved | Verifying peer certificate chains and OCSP responses; the algorithms are the peer's (LibreDVT reports and flags them) |
| A11 | libredcm, librekey, libredvt | Ed25519 | algorithm | signature | keygen, sign, verify | 0 | flagged-accepted | LibreKey licence v1 signatures, verified by LibreDCM's licence client (replaced by the v2 hybrid, cards L6a/L6b); LibreDVT recognises Ed25519 certificates to flag them and uses one as a test-peer positive control |
| A12 | libredvt | ECDSA P-256 (test peer) | algorithm | signature | keygen, sign | 0 | flagged-accepted | LibreDVT test peers (`fakepeer`): a P-256 certificate that the `no-flagged` check must fail (positive control) |
| A13 | libredvt | RSA-2048 (test peer) | algorithm | signature | keygen, sign | 0 | flagged-accepted | LibreDVT test peers: an RSA-2048 certificate that the `no-flagged` check must fail (positive control) |
| A14 | libredvt | SHA-1 (recognition) | algorithm | hash | other | 0 | flagged-accepted | LibreDVT recognises SHA-1 certificate signatures in order to flag them; it never computes SHA-1 |
| A15 | libredvt | MD5 (recognition) | algorithm | hash | other | 0 | flagged-accepted | LibreDVT recognises MD5/MD2 certificate signatures in order to flag them; it never computes MD5 |
| A16 | libredvt | TLS 1.0/1.1 | protocol | other | other | 0 | flagged-accepted | LibreDVT `tls_reject` probes that the target must refuse (the worker allows these versions, at `SECLEVEL=0`, only for that probe) |
| A17 | libredcm, librewt, libredvt, librekey | SHA-256 | algorithm | hash | digest | 2 | approved | Integrity hashes and fingerprints (files, plans, certificates, configuration, licence key IDs, known-risks document) |
| A18 | librewt | Argon2id | algorithm | kdf | keyderive | 0 | approved | Libre WT password hashing |
| A19 | libredcm, librewt, libredvt, librekey | Operating-system CSPRNG | algorithm | drbg | generate | 0 | approved | Keys, salts, tokens, session IDs, UIDs (`crypto/rand`) |
| A20 | libredcm, librewt, libredvt | Constant-time comparison | algorithm | other | other | 0 | approved | Token, password-hash and CSRF comparisons (`crypto/subtle`) |
| A21 | libredcm, librekey | Composite ML-DSA-65 + ECDSA P-384 (SHA-512) | algorithm | signature | keygen, sign, verify | 3 | approved | LibreKey licence v2 signatures, standard build: both halves must verify (`id-MLDSA65-ECDSA-P384-SHA512`, draft-ietf-lamps-pq-composite-sigs-19; Go 1.27 `crypto/mldsa`; issue #84, DCM-SRS-109) |
| A22 | libredcm, librekey | Composite ML-DSA-87 + ECDSA P-384 (SHA-512) | algorithm | signature | keygen, sign, verify | 5 | approved | LibreKey licence v2 signatures, CNSA build (`id-MLDSA87-ECDSA-P384-SHA512`) |
| A23 | libredcm, librekey | SHA-512 | algorithm | hash | digest | 0 | approved | Pre-hash of LibreKey licence v2 composite signatures (A21, A22) |
| A24 | libredvt | ECDH and DHE with other classical groups (probe offers) | algorithm | key-agree | keygen, keyderive | 0 | flagged-accepted | LibreDVT `tls12` and `classical-keys` probe offers only, to find out whether a target accepts them: X448, ffdhe2048 to ffdhe8192, brainpool P256r1/P384r1/P512r1, secp256k1, secp224r1/k1 and the binary curves sect233 to sect571. Never used for DICOM or HTTP data |

**NIST QL** is the NIST post-quantum security category (FIPS 203/204/205):

- ML-KEM-768 is category 3 and ML-KEM-1024 is category 5, so the hybrids
  that contain them (A03, A04) carry those categories.
- SHA-256 is category 2.
- 0 means a classical public-key algorithm, which is quantum-vulnerable
  (NIST IR 8547 deprecates them after 2030), or an item the category does
  not apply to.

## Imports

| Package | Crypto imports | Assets |
|---|---|---|
| `modules/dicom/cmd/libredcm` | crypto, crypto/ecdsa, crypto/elliptic, crypto/rand, crypto/rsa, crypto/sha256, crypto/tls, crypto/x509, crypto/x509/pkix | A01, A02, A03, A05, A08, A09, A17, A19 |
| `modules/dicom/internal/control` | crypto/sha256, crypto/tls | A01, A02, A03, A17 |
| `modules/dicom/internal/gateway` | crypto/sha256, crypto/tls | A01, A02, A03, A04, A05, A06, A07, A10, A17 |
| `modules/dicom/internal/index` | crypto/rand | A19 |
| `modules/dvt/internal/engine` | crypto/ecdsa, crypto/ed25519, crypto/elliptic, crypto/rsa, crypto/sha256, crypto/x509, crypto/x509/pkix, golang.org/x/crypto/ocsp | A10, A17 |
| `modules/dvt/internal/fakepeer` | crypto, crypto/ecdsa, crypto/ed25519, crypto/elliptic, crypto/rand, crypto/rsa, crypto/sha256, crypto/tls, crypto/x509, crypto/x509/pkix | A01, A05, A12, A13, A19 |
| `modules/dvt/internal/plan` | crypto/sha256 | A17 |
| `modules/dvt/internal/runner` | crypto/rand, crypto/sha256, crypto/tls, crypto/x509 | A10, A17, A19 |
| `modules/dvt/internal/store` | crypto/rand, crypto/tls, crypto/x509 | A10, A19 |
| `modules/dvt/internal/web` | crypto/rand, crypto/sha256, crypto/subtle | A17, A19, A20 |
| `modules/dvt/worker` | hashlib, openssl-cli, ssl | A01, A02, A03, A04, A05, A17, A24 |
| `modules/wt/cmd/librewt` | crypto/tls | A01, A02, A03, A04, A05, A06, A07 |
| `modules/wt/internal/accounts` | crypto/rand, crypto/subtle, golang.org/x/crypto/argon2 | A18, A19, A20 |
| `modules/wt/internal/dcmclient` | crypto/rand, crypto/tls, crypto/x509 | A01, A02, A03, A10, A19 |
| `modules/wt/internal/fakedcm` | crypto/sha256 | A17 |
| `modules/wt/internal/web` | crypto/rand, crypto/sha256, crypto/subtle | A17, A19, A20 |
| `platform/dicomuid` | crypto/rand | A19 |
| `platform/runtime` | crypto/subtle, crypto/tls | A01, A02, A03, A20 |
| `platform/tlspolicy` | crypto/tls | A01, A02, A03, A04, A05, A06, A07 |
| `third_party/gonetdicom/ae` | crypto/tls | A01, A02, A03 |
| `third_party/gonetdicom/dicomweb` | crypto/tls | A01, A02, A03 |
| `third_party/librekey/fingerprint` | crypto/rand, crypto/sha256 | A17, A19 |
| `third_party/librekey/license` | crypto/ecdsa, crypto/ed25519, crypto/elliptic, crypto/mldsa, crypto/rand, crypto/sha256, crypto/sha512, crypto/x509 | A08, A11, A17, A19, A21, A22, A23 |
| `third_party/librekey/request` | crypto/rand | A19 |

## Flagged uses

| File | Use | Asset | Reason |
|---|---|---|---|
| `modules/dvt/internal/engine/pq.go` | Ed25519 | A11 | Recognises an Ed25519 certificate key so that the `no-flagged` check can flag it (DVT-SRS-167); nothing is signed |
| `modules/dvt/internal/engine/pq.go` | MD5 | A15 | Recognises MD5/MD2 certificate signatures in order to flag them (DVT-SRS-167) |
| `modules/dvt/internal/engine/pq.go` | P-256 | A07 | `default`, `classical` and `tls12` probe offers: a tester must offer what peers accept in order to see it (DVT-SRS-165, -189). Also the group and signature-scheme tables that classify P-256 as flagged |
| `modules/dvt/internal/engine/pq.go` | SHA-1 | A14 | Recognises SHA-1 certificate signatures in order to flag them (DVT-SRS-167) |
| `modules/dvt/internal/engine/pq.go` | X25519 | A06 | Probe offers and group tables, as for P-256 |
| `modules/dvt/internal/engine/pq.go` | secp256k1 | A24 | `tls12` probe offer and group tables: a server that accepts only this curve on TLS 1.2 passed `pq-required` unseen before (DVT-SRS-189, DVT-HAZ-011). The probe sends no DICOM or HTTP data |
| `modules/dvt/internal/fakepeer/certs.go` | Ed25519 | A11 | Test-peer certificate that the `no-flagged` check must fail (positive control); compiled only into tests |
| `modules/dvt/internal/fakepeer/certs.go` | P-256 | A12 | Test-peer certificate, positive control as above |
| `modules/dvt/internal/fakepeer/certs.go` | RSA<3072 | A13 | Test-peer RSA-2048 certificate, positive control as above |
| `platform/tlspolicy/tlspolicy.go` | P-256 | A07 | LibreDCM TLS policy level `compatible` only: a logged fallback for requestors that offer nothing better (SDP §4.2 rule 1). The default `pq-preferred` does not accept it (DCM-SRS-104). Also the name `secp256r1` for logs and metrics |
| `platform/tlspolicy/tlspolicy.go` | X25519 | A06 | As for P-256: the `compatible` level only, and the name `x25519` for logs |
| `modules/dvt/worker/libredvt_worker.py` | SECLEVEL=0 | A16 | Only for the `tls_reject` TLS 1.0/1.1 probe, which needs SHA-1 signatures to reach the server's version check; the target must refuse the probe (DVT-SRS-105) |
| `modules/dvt/worker/libredvt_worker.py` | TLS<1.2 | A16 | The same `tls_reject` probe: TLS 1.0 and 1.1 are offered so that the target's refusal can be checked (DVT-SRS-105) |
| `third_party/librekey/license/composite.go` | Ed25519 | A11 | Names and parses v1 (Ed25519) public keys so that v1 licence files still verify until the v1 cut-off (licence design D6); never signs. New licence files are v2 only (A21/A22, decision of 2026-12-16) |
| `third_party/librekey/license/license.go` | Ed25519 | A11 | LibreKey licence v1 format: verification only, while a build embeds a v1 key; v1 files show admins a notice to replace them (DCM-SRS-110). Signing v1 was removed in L6b (issue #84); new files are v2 hybrid (A21, A22). Removed at the v1 cut-off. Licensing never affects DICOM services (HAZ-010) |

## Cryptographic libraries in the images (OpenSSL per image)

Measured on 2026-12-18 from the images (issue #89, card L8): `dpkg` status
files of the distroless images, `dpkg-query`/`openssl version` in the
LibreDVT image, `apk info` in the Alpine images. This section is not read
by `cbom.py`; re-measure it when a base image, Go or OpenSSL changes.

| Image | Base (as in the Dockerfile or compose file) | OpenSSL in the image | Used for TLS? | TLS library in use |
|---|---|---|---|---|
| `libre/dcm` (LibreDCM) | `gcr.io/distroless/base-debian12:nonroot`, digest `7f0c72cd…` | `libssl3` 3.0.20-1~deb12u2 (no ML-KEM) | No: the binary loads only libc, libdl and libpthread (`readelf -d`, `cybersecurity.md` §5a) | Go 1.27.5 `crypto/tls` (assets A01–A07, policy levels of `platform/tlspolicy`) |
| `libre/wt` (Libre WT) | `gcr.io/distroless/static-debian12:nonroot` (tag, not yet a digest: issue #47) | none | n/a | Go 1.27.5 `crypto/tls`, default groups (card L5) |
| `libre/dvt` (LibreDVT, QMS tool) | `python:3.12-slim-trixie`, digest `5b5fe805…` | `openssl`, `libssl3t64`, `openssl-provider-legacy` 3.5.10-1~deb13u1, pinned together (DVT-SRS-160) | Yes: Python `ssl` and the `openssl s_client` probe engine | OpenSSL 3.5.10: ML-KEM hybrid groups, ML-DSA certificates |
| `nats:2.11-alpine` (reference deployment, customer-run) | tag | `libssl3` 3.5.6-r0 | No: `nats-server` v2.11.17 is a Go program | Go `crypto/tls` of the NATS build (card L11) |
| `postgres:16-alpine` (reference deployment, customer-run) | tag | `libssl3` 3.5.10-r0 | Yes, server TLS when enabled | OpenSSL 3.5.10; groups as the site configures them (card L11) |
| `haproxy:3.0-alpine` (cluster example, customer-run) | tag | `libssl3` 3.5.10-r0 | Yes, when TLS is terminated there | OpenSSL 3.5.10 (card L11) |

The reference deployment images are third-party products the customer runs
and patches (`cybersecurity.md` §2.3). Which group each of their links
negotiates with LibreDCM is card L11.
