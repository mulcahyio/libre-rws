# Evidence: P-384 self-signed certificates and test PKIs (issue #56, PQC plan item L3)

**DRAFT for approval.** Written 2026-12-12 by Hermes (Claude). Requirement
DCM-SRS-103 (new); LibreDVT test PKI (`modules/dvt/internal/fakepeer`, test
only). Context: VULN-2026-001, SDP §4.2, LS-PQC-PLAN-001 L3.

| File | What it shows |
|---|---|
| `mutation.sh`, `mutation.log` | 6 mutants of `gencert.go` (P-256 default, RSA-2048, SHA-256 for RSA and for ECDSA, P-256 accepted, key-type check after the directory is created): **6 of 6 killed** by `TestGenCertKeyTypes` / `TestGenCertRefusesOtherKeyTypes`, none invalid; file restored byte-identical. A first version of the script counted a mutant that did not compile as killed and compared the restored file with `master`; both fixed before the logged run |
| `interop.sh`, `interop.log` | the real `libredcm -gen-cert` in the LibreDCM image writes a P-384 (`ecdsa-with-SHA384`) and an RSA-3072 (`sha384WithRSAEncryption`) certificate (checked with the host's `openssl x509`); `-gen-cert-key p256` exits 1 and creates nothing; DCMTK 3.6.7 `echoscu +tls` trusting only the LibreDCM certificate gets **C-ECHO Success from both**; trusting the other certificate fails with "certificate verify failed" (negative controls) |
| `gate.log` | fmt, vet (plain, official, engines), race tests, official tests, gosec, govulncheck ("No vulnerabilities found"), trace/needs (LibreDCM 72/72 active verified; LibreDVT 93/93), mdlinks, dcs; LibreDVT engine-test stage on the P-384 test PKI: 10 packages ok, **124 distinct tests passed, 0 failed** (123 before + the new `fakepeer` test). One script flaw (gosec status taken from `tail`) corrected at the end of the log |

Existing installations keep their P-256 certificate (DCM-SRS-042: never
replaced without `-gen-cert-force`); `deploy/workstation/INSTALL.md` says how
to rotate.
