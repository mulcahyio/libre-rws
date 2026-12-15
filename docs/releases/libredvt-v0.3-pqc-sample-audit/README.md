# Sample audit reports: PQC readiness audit with a gateway (LibreDVT 0.3.0-dev)

**DRAFT for approval.** Written by Hermes (Claude), 2026-12-15, for
Patrick Mulcahy's Mulcahy.io sample deliverable (issue #75, card L4f,
decision log entry 43). Synthetic lab set-up; no client, no patient data.

| File | What |
|---|---|
| `sample-pqc-modality-direct-report.html` | Target 1, the legacy device reached directly: the HTML report exactly as LibreDVT wrote it |
| `sample-pqc-modality-via-gateway-report.html` | Target 2, the same kind of device behind a TLS gateway: the HTML report exactly as LibreDVT wrote it |
| `*.pdf` | Each HTML printed with Chromium 159 headless (`--print-to-pdf --no-pdf-header-footer`), Letter, with a "Page X of Y" footer added by `evidence/v0.3-pq-audit/scripts/stamp-pages.py`; 8 pages each |

SHA-256 (HTML): direct
`3549ca72ef7c514e6746409260f760eb9694603db6770b22a721b04ab53666e2`, via
gateway `5d2a24eab48f40362cee391a055b36cbd32be88c149591fd3a1a73a33be4274c`.
Both are byte-identical to the files of the same names in the verification
record (`docs/dhf/libredvt/evidence/v0.3-pq-audit/system-run/`), where the
run JSON, JUnit file and log of each run are kept.

## How they were made

`docs/dhf/libredvt/evidence/v0.3-pq-audit/scripts/pq-audit-system.sh`: the
development image `libre/dvt:0.3.0-dev-pqaudit` ran the bundled *PQC
readiness audit (DIMSE)* plan, unchanged, from the command line against two
targets registered as class `production` (the plan is read-only):

1. **`example-clinic-modality-direct`**: DCMTK 3.6.7 `storescp` with TLS on
   OpenSSL 3.0 (Debian bookworm), RSA-2048 certificate, AE title
   `LEGACYMOD`, answering as `modality.lab.example`: a deliberately
   classical device.
2. **`example-clinic-modality-via-gateway`**: a `storescp` on an internal
   network only, plain DICOM, behind a TLS gateway (stunnel 5.74 on Debian
   trixie, OpenSSL 3.5.9) answering as `gateway.lab.example` with a P-384
   certificate. The gateway is set up as DICOM PS3.15 B.13 asks (TLS 1.2
   and TLS 1.3) with the post-quantum hybrid groups first:
   `curves = X25519MLKEM768:SecP384r1MLKEM1024:secp384r1`.

**Anonymised by set-up, not by editing.** The names in the reports are the
names the systems really used: `*.lab.example` host names, a throw-away CA
"Example Clinic Lab CA" (P-384, valid three days), LibreDVT calling as
`AUDITOR`. Nothing in the files was changed after LibreDVT wrote them.
When you show them to prospects, say they were made against lab systems.

## What the two reports show (the gateway two-target example)

| | Legacy device, direct | Same device behind the gateway |
|---|---|---|
| Verdict | **fail** | **pass with warnings** |
| Key exchange, default offer | TLS 1.3, secp256r1 (classical) | TLS 1.3, X25519MLKEM768 (post-quantum hybrid) |
| `pq` and `cnsa` offers | refused | X25519MLKEM768; SecP384r1MLKEM1024 with AES-256 |
| Classical accepted on TLS 1.3 (finding) | yes, secp256r1 | yes, secp384r1 |
| Classical accepted on TLS 1.2 (finding) | yes, DHE 2048-bit | yes, secp384r1 |
| Certificate | RSA-2048: flagged | P-384: not flagged |
| Authentication | classical (quantum-vulnerable; NIST IR 8547 note) | classical (quantum-vulnerable; NIST IR 8547 note) |
| v0.2 TLS checks (verified chain and host name, C-ECHO, plaintext/TLS 1.0/TLS 1.1 refused) | pass | pass |

The gateway gives the link post-quantum hybrid key exchange for every client
that offers it, without touching the device. It still accepts classical key
exchange: on TLS 1.2 because B.12/B.13 require TLS 1.2 (which cannot carry
ML-KEM), and on TLS 1.3 because OpenSSL uses one group list for both
versions. Both findings say so in the report. With the plan set to
`pq-required` both targets fail (`evidence/v0.3-pq-audit/system-run/pq-required-*`):
that level is for links where both ends are controlled and leaves B.12/B.13.

## What they do not show

They are not a certification or a penetration test, and they do not call
either system "quantum-safe": they show which algorithms each endpoint
negotiated and presented in that run. Authentication is classical in both
(no ML-DSA certificates yet; LS-PQC-PLAN-001 L9). See *What a report does
not prove* in [`modules/dvt/README.md`](../../../modules/dvt/README.md). A
real client audit needs written permission to test.
