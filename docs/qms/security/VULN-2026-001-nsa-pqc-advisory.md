# VULN-2026-001: NSA advisory to accelerate the move to post-quantum cryptography

| | |
|---|---|
| Record | VULN-2026-001 (QMS-SOP-010 vulnerability intake) |
| Status | **Open: assessed, response planned.** Closed when the Phase 1 items below are released |
| Opened | 2026-12-11 (Hermes/Claude, on the approval of LS-Q-02) |
| Source | Threat intelligence (QMS-SOP-010 §3), not an external report: no reporter, no embargo |
| Decision | LS-PQC-PLAN-001 v1.0, decision LS-Q-02 "Treat the NSA advisory as a vulnerability intake under SOP-010", approved by Patrick Mulcahy by wet signature on 2026-12-05 |
| Products | LibreDCM, Libre WT, LibreDVT (QMS tool), LibreKey (client copy `third_party/librekey`) |
| Issue | [#48](https://github.com/mulcahyio/libre-rws/issues/48) |

This record is kept in the repository because everything in it is public
(the advisory, the joint statement and our own open source). Per
QMS-SOP-010 §4 an external report with unpublished detail would instead go
to a private GitHub security advisory and the Drive vulnerability log.

## 1. What was announced

| Date | Issuer | Content |
|---|---|---|
| 2026-12-02 | NSA | Cybersecurity advisory *Immediate Actions Push Toward PQC*: owners and vendors of national-security systems should "immediately accelerate" the move to post-quantum cryptography, citing "recent discoveries that impact the security of some cryptographic systems currently in use" disclosed by AI companies. The inventory list flags "elliptic curves other than P-384 or P-521 for ECDH or ECDSA, EdDSA, … pairing-based cryptography". Steps: inventory; TLS 1.3 with PQC or hybrid key exchange and weaker curves removed; PQC CAs (RSA-3072 or P-384 as base); re-issue certificates and re-sign software; update products; isolate what can't be upgraded |
| 2026-12-02 | ONCD, NSA, CISA (joint statement) | "Not an immediate and widespread threat", but upgrade "expeditiously" |

No CVE, no technical details and no attack against a specific algorithm
have been published. Reading the flag list as "P-256, X25519 and Ed25519 are
weaker than thought" is an expert interpretation (Filippo Valsorda,
2026-12-02), not an official statement; this record treats it as a cautious
planning assumption, as LS-PQC-PLAN-001 does. Sources and the wider
regulatory context: LS-PQC-PLAN-001 §2.

## 2. Scope: where our products use the flagged algorithms

Code inventory on `master` at `875d395` (2026-12-11), excluding tests:
`grep -rn "CurvePreferences\|CipherSuites\|MinVersion\|ed25519\.\|ecdsa\.\|elliptic\.\|rsa\.Generate\|CurveID" --include=*.go modules platform third_party/librekey`
and `grep -rn "ssl\.\|SSLContext\|set_ciphers\|SECLEVEL" modules/dvt/worker`.

| Product | Use | Flagged algorithm | Evidence |
|---|---|---|---|
| LibreDCM | DICOM TLS server (`gateway.go:201`), admin/control HTTPS (`platform/runtime/runtime.go:175`), echo clients | No `CurvePreferences`, so Go 1.26 offers hybrid **X25519MLKEM768** first; with peers that lack it, falls back to **X25519 or P-256** silently (the negotiated group is not logged) | `go.mod` `go 1.26.0`; code above |
| LibreDCM | `-gen-cert` self-signed certificates | ECDSA **P-256** | `modules/dicom/cmd/libredcm/gencert.go:35` |
| Libre WT | HTTPS server and LibreDCM control client | Same Go default as LibreDCM; WT↔DCM is often plain HTTP | `modules/wt/cmd/librewt/main.go:156`, `modules/wt/internal/dcmclient/client.go:73` |
| LibreKey | Licence signatures, verified offline | **Ed25519** | `third_party/librekey/license/license.go` |
| LibreDVT | Python worker TLS client/server (all DICOM TLS and DICOMweb checks) | OpenSSL **3.0.22** (Debian bookworm base): no ML-KEM, so only classical groups (X25519, P-256, …); cannot test or report PQ key exchange | `deploy/docker/Dockerfile.dvt:30`; `docker run --entrypoint python3 libre/dvt:0.2.0 -c "import ssl; print(ssl.OPENSSL_VERSION)"` → `OpenSSL 3.0.22 25 Aug 2026` |
| LibreDVT | Synthetic test PKI | ECDSA **P-256** | `modules/dvt/internal/fakepeer/certs.go:74,121` (test-only package) |
| Release process | Tags and `SHA256SUMS` | Unsigned (signing method open, `libre-qms` card `t_8e545526`) | Release records LibreDCM 0.2.0-beta.1, LibreDVT 0.2.0 |
| All | SHA-256, argon2id, AES | Not affected by the advisory | |

Not in scope of our code but in the deployment: PostgreSQL, NATS and MinIO
servers inherit PQ support from their TLS library (OpenSSL 3.5+ needed);
modalities and older PACS usually lack PQ key exchange.

## 3. Assessment (QMS-SOP-010 §5)

1. **Confirmed and scoped:** §2. Configuration dependence: the DICOM and
   HTTP exposures apply only where TLS is on; where it is off, HAZ-009's
   existing plain-text exposure dominates.
2. **Technical severity:** no CVSS score. There is no specific
   vulnerability or published attack to score; the record will be
   re-assessed if one is published.
3. **Patient-safety risk** (QMS-SOP-003 §6.3):
   - *Confidentiality* (HAZ-009, harm S4): **harvest now, decrypt later**.
     PHI captured today from a classical-fallback DICOM TLS session could be
     decrypted when a capable attack exists. Exploitability today: **low**
     (needs network capture plus a cryptanalytic capability that is not
     public) → P2 → **R**, unchanged from HAZ-009's residual risk.
   - *Integrity/authenticity* (HAZ-012, HAZ-010): forged LibreKey licences
     or forged certificates if Ed25519/P-256 signatures were broken.
     Licensing never affects DICOM services (HAZ-010 control,
     DCM-SRS-058), so a forged licence is a revenue risk, not a
     patient-safety risk. Exploitability today: low → P2 → **R**.
   - *LibreDVT* (QMS tool, DVT-HAZ-006): the tool cannot detect a
     classical fallback, so a report cannot show whether a target uses PQ
     key exchange. This is a missing capability, not a false pass: LibreDVT
     does not claim PQ security today. New tool hazard to add in LibreDVT
     0.3: a report that suggests PQ protection the connection did not have.
4. **Controlled** risk (FDA postmarket guidance): the residual risk of
   patient harm is acceptable with existing controls; no field action, no
   21 CFR 806 report, no customer advisory required. No released version
   needs an urgent patch.
5. **Threat model and risk file:** new threat "classical weakness in
   256-bit ECC; harvest now, decrypt later of PHI" to be added to the
   LibreDCM, Libre WT and LibreDVT cybersecurity files (card L8).

## 4. Response (QMS-SOP-010 §6)

Category "controlled risk, medium/low" would allow the next scheduled
release. Patrick Mulcahy decided to go faster (LS-Q-03: start Phase 1 now).
Work is tracked on Kanban board `libre-pqc`:

| Item | Change | Products |
|---|---|---|
| P0.2 | Standing cryptography rule in the SDP (§4.2) | All |
| L1 | Cryptographic bill of materials (CBOM) in CI, with a gate on flagged algorithms | All |
| L2 | TLS policy levels (`compatible`, `pq-preferred` default, `pq-required`, `cnsa`), negotiated group logged and counted, stricter levels per calling AE title (LS-Q-04) | LibreDCM, Libre WT |
| L3 | P-384 by default for `-gen-cert` and the LibreDVT test PKI | LibreDCM, LibreDVT |
| L4 | LibreDVT worker on OpenSSL 3.5, negotiated-group and certificate-algorithm checks, classical-fallback finding, PQC readiness audit plan (LibreDVT 0.3) | LibreDVT |
| L5 | Libre WT ↔ LibreDCM HTTPS by default | Libre WT |
| L6 | LibreKey licence v2, hybrid Ed25519 + ML-DSA-65 (LS-Q-05; classical half amended to ECDSA P-384 on 2026-12-16, LS-PQC-PLAN-001-AMD-01) | LibreKey |
| L7 | Release signing with a hybrid `ssh-mldsa44-ed25519` key and RSA-3072 in parallel (LS-Q-06) | Release process |
| L8 | Cybersecurity and risk files, SOUP, DICOM Conformance Statement, FDA cybersecurity narrative | All |
| L9–L11 | Private PQ CA, customer PQC posture note, server-side dependencies on OpenSSL 3.5+ | All |

## 5. Disclosure

No advisory or CVE: nothing in our products is newly vulnerable compared
with other users of the same algorithms, and the source is public. Release
notes of each Phase 1 release describe the change; the customer PQC posture
note (L10) explains what LibreDCM negotiates.

## 6. Log

| Date | Entry | By |
|---|---|---|
| 2026-12-11 | Intake opened, scoped from the code inventory, assessed as controlled; response = Phase 1 of LS-PQC-PLAN-001 | Hermes (Claude) |
| 2026-12-18 | Threat model and risk files updated (assessment item 5, card L8, issue #89): LibreDCM TM-36, TM-37 and risk file §2b; Libre WT WT-TM-20, WT-TM-21; LibreDVT v0.3 threat table; OpenSSL per image in the cryptography inventory; cryptographic-agility narrative in LibreDCM `cybersecurity.md` §5e. Done so far: L1, L2, L3, L4a–f, L6 (code), L7. Open: L2b, L4g, L5, L6 key ceremony, L9–L11 | Hermes (Claude) |
