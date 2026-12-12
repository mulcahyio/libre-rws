# LibreDVT 0.3 design spike: OpenSSL 3.5 on Debian trixie (2026-12-11)

Card L4b pre-check, run by Hermes (Claude) before the 0.3 design inputs were
written, to answer two questions that decide the design: do the TLS 1.0/1.1
refusal probes (DVT-SRS-105, decision 15) still work on OpenSSL 3.5, and can
the worker see which key-exchange group a handshake used?

Scripts (in this folder) ran from one working folder (`hs3.sh` reuses the certificate and `cli.py` written by `hs.sh`) in throw-away containers; the server certificate
is a fresh self-signed P-384 certificate for `localhost`.

| Script | Image | What it does |
|---|---|---|
| `probe.py` | `python:3.12-slim-bookworm`, `python:3.12-slim-trixie`, `python:3.13-slim-trixie`, `python:3.14-slim-trixie` | Prints Python and OpenSSL versions, looks for a negotiated-group API in `ssl`, builds TLS 1.0/1.1 client contexts at `@SECLEVEL=0` |
| `hs.sh` | `python:3.12-slim-trixie` + Debian `openssl` | Real TLS 1.0 and 1.1 handshakes (Python client → `openssl s_server -tls1 / -tls1_1`); `openssl s_client` group reports against a PQ-capable and a classical-only (`-groups X25519:P-256`) server |
| `hs2.sh` | same | `s_client` with single-group offers against a default OpenSSL 3.5 server |
| `hs3.sh` | same | Python 3.12 client (default context) → `openssl s_server -trace`: which groups Python offers and which the server selects |

## Results

| Question | Result |
|---|---|
| Versions | trixie: Python 3.12.16 with OpenSSL 3.5.9 (`python:3.12-slim-trixie` library) / OpenSSL 3.5.10 (Debian `openssl` package and `python:3.14-slim-trixie`). bookworm (LibreDVT 0.2.0 image): OpenSSL 3.0.22 |
| TLS 1.0 / 1.1 at security level 0 on OpenSSL 3.5 | **Work.** `TLSv1 HANDSHAKE OK TLSv1 ECDHE-ECDSA-AES256-SHA`, `TLSv1_1 HANDSHAKE OK TLSv1.1 ECDHE-ECDSA-AES256-SHA`. Python 3.13+ prints a DeprecationWarning for these versions |
| Negotiated group from Python `ssl` | **Not available** in 3.12, 3.13 or 3.14: no `SSLSocket.group()`, no `SSLContext.set_groups()` / `get_groups()` |
| Python client default offer to an OpenSSL 3.5 server | TLS 1.3 handshake OK (group not visible to Python). Server trace: client offered `X25519MLKEM768:x25519:secp256r1:x448:secp384r1:secp521r1:ffdhe2048:ffdhe3072` (key shares X25519MLKEM768 and x25519); server selected **X25519MLKEM768**. No SecP384r1MLKEM1024 in the default list |
| `s_client`, default offer → default 3.5 server | `Negotiated TLS1.3 group: X25519MLKEM768`, `Peer signature type: ecdsa_secp384r1_sha384` |
| `s_client`, default offer → classical-only server | `Peer Temp Key: X25519, 253 bits` (no `Negotiated` line) |
| `s_client -groups X25519` / `P-256` / `P-384` → default 3.5 server | `Peer Temp Key: X25519, 253 bits` / `Peer Temp Key: ECDH, prime256v1, 256 bits` / `Peer Temp Key: ECDH, secp384r1, 384 bits` |
| `s_client -groups X25519MLKEM768:X25519` → default 3.5 server | `Negotiated TLS1.3 group: X25519MLKEM768` |
| `s_client -tls1_2` → default 3.5 server | `Peer Temp Key: X25519, 253 bits`, `Protocol: TLSv1.2` |
| PQ-only offer → classical-only server | Refused: `ssl/tls alert handshake failure … SSL alert number 40`, `Negotiated TLS1.3 group: <NULL>` |
| `-groups SecP384r1MLKEM1024` → **default** 3.5 server | Refused (alert 40): the default OpenSSL 3.5 server group list does not include it; a CNSA-level server must configure it |

One run of `hs.sh`/`hs2.sh` printed nothing for the first probe; re-running
with a 3-second wait after starting `s_server` gave the result above (server
start-up timing, not a TLS result).

## Consequences for the design

1. Decision 15 (TLS 1.0/1.1 probes at security level 0) keeps working on
   trixie; no engine error by default.
2. Key-exchange evidence must come from a separate probe handshake by the
   `openssl` command-line tool, parsed with exact formats: PQ groups appear
   as `Negotiated TLS1.3 group:`, classical groups (and all TLS 1.2) only as
   `Peer Temp Key:`; a refusal prints `<NULL>`.
3. "Classical refused" can only be credited when the same target accepted a
   PQ offer in the same run; otherwise a server that refuses everything
   would pass.
4. A CNSA-level check needs a test peer configured with
   `SecP384r1MLKEM1024`; the default 3.5 server is not one.
