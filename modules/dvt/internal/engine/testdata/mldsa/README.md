# ML-DSA test certificates (DVT-SRS-187)

TEST certificates only (O=TEST LibreDVT), made on 2026-12-14 by Hermes
(Claude) for issue #73 with the LibreDVT image's own OpenSSL
(`OPENSSL_VERSION`) by
`docs/dhf/libredvt/evidence/v0.3-pq-fix/scripts/make-mldsa-fixtures.sh`.
The private keys were made in a temporary directory inside the container
and deleted; only certificates are kept.

| File | Key | Signed with |
|---|---|---|
| `ca-mldsa65.pem` | ML-DSA-65 | ML-DSA-65 (self-signed) |
| `ca-mldsa87.pem` | ML-DSA-87 | ML-DSA-87 (self-signed) |
| `ca-slhdsa.pem` | SLH-DSA-SHA2-128s | SLH-DSA-SHA2-128s: control, must stay unrecognised |
| `leaf-mldsa87-by-mldsa65.pem` | ML-DSA-87 | ML-DSA-65 |
| `leaf-mldsa87-by-mldsa87.pem` | ML-DSA-87 | ML-DSA-87 |
| `leaf-mldsa44-by-mldsa87.pem` | ML-DSA-44 | ML-DSA-87 |
| `leaf-p384-by-mldsa87.pem` | EC P-384 | ML-DSA-87 |
