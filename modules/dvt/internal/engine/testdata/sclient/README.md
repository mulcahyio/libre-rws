# Recorded `openssl s_client` output (DVT-SRS-166)

Real output of `openssl s_client` (OpenSSL 3.5.10, image `libre/dvt:0.3.0-dev`,
Debian trixie) against OpenSSL 3.5.10 `s_server` peers, recorded on
2026-12-12 by Hermes (Claude) for issue #58 and cleaned with the worker's
own `_pq_clean` (session block, tickets and resumption secrets removed;
the raw TLS 1.2 and ticket output held `Master-Key` / `Resumption PSK`
lines). Each case has `.out` (stdout), `.err` (stderr) and `.exit`. The
certificates are throw-away self-signed test certificates (CN=peer.test).

| Case | Server | Offer |
|---|---|---|
| `hybrid-default` | default 3.5 | default |
| `hybrid-pq-offer` | default 3.5 | pq |
| `noninteractive-hybrid` | default 3.5 | default, with `-no-interactive -no_ticket` (as the worker runs it) |
| `noninteractive-refused` | `-groups X25519:P-256` | pq, with `-no-interactive -no_ticket` |
| `cnsa-with-tickets` | `-groups SecP384r1MLKEM1024` | cnsa (post-handshake tickets in the raw output) |
| `cnsa-refused-by-default-server` | default 3.5 | cnsa: refused, alert 40 |
| `classical-x25519-tls13` | `-groups X25519:P-256` | default |
| `classical-x25519-tls12` | `-tls1_2` | default (TLS 1.2: `SSL-Session` block in the main output) |
| `classical-p384` | `-groups P-384` | classical |
| `classical-ffdhe2048` | `-groups ffdhe2048 -tls1_3` | default |
| `refused-alert40` | `-groups X25519:P-256` | pq |
| `verify-failed-group-shown` | RSA-2048 certificate, client trusts another CA | default: verification fails, yet a group line is printed |
| `hostname-mismatch` | default 3.5 | `-verify_hostname wrong.test`: verification fails, group and session lines printed |
| `connect-refused` | nothing listening | default |

Recording scripts: `docs/dhf/libredvt/evidence/v0.3-pq/scripts/record-sclient.sh`.

Added the same day after the comparison run's DCMTK "AES" peer gave
`New, SSLv3, Cipher is AES128-SHA` (the `New,` line names the *cipher's*
protocol version; the negotiated version is on the `Protocol:` line):

| Case | Server | Offer |
|---|---|---|
| `classical-rsa-key-transport-tls12` | RSA-2048 certificate, `-tls1_2 -cipher AES128-SHA` | default: static RSA key transport, no ephemeral key, `New, SSLv3` |
| `classical-x25519-tls12-cbc` | RSA-2048 certificate, `-tls1_2 -cipher ECDHE-RSA-AES128-SHA` | default: `New, TLSv1.0` although the protocol is TLS 1.2 |

Recorded with `docs/dhf/libredvt/evidence/v0.3-pq/scripts/record-sclient-rsa.sh`.

The `cnsa` cases were recorded with the 0.3-design `cnsa` offer
(SecP384r1MLKEM1024 only, default TLS 1.3 suites). Issue #73 changed the
offer to `SecP384r1MLKEM1024:MLKEM1024` with TLS_AES_256_GCM_SHA384 only;
the server's answer in these fixtures (SecP384r1MLKEM1024, AES-256) is the
same under the new offer, and unit tests set the offer fields themselves.

The `tls12-*` cases (issue #75, DVT-SRS-189) were recorded on 2026-12-15
in `libre/dvt:0.3.0-dev-pqfix` (OpenSSL 3.5.10) with the worker's exact
arguments for the `tls12` offer, by
`docs/dhf/libredvt/evidence/v0.3-pq-audit/scripts/record-sclient-tls12.sh`,
against s_server peers: default (`tls12-x25519-default35`), hybrid groups
only (`tls12-refused-hybrid-only`, alert 40), TLS 1.3 only
(`tls12-refused-tls13-only`, alert 70) and SecP384r1MLKEM1024 + P-384
(`tls12-p384`). The `SSL-Session:` block was then removed with the
worker's own `_pq_clean` (as the worker does), so no session key is kept.

The `mtls-*` cases (issue #104, DVT-SRS-171) were recorded on 2026-12-26 with
OpenSSL 3.5.10 (conda-forge build) through the worker's own `pq-probe`
command, by
`docs/dhf/libredvt/evidence/v0.4-tls-client-auth/scripts/record-sclient-mtls.py`,
against s_server peers that require a client certificate from TEST CA A
(`-Verify 1 -verify_return_error`): trusted, untrusted (TEST CA B) and no
certificate, on TLS 1.3 and with the `tls12` offer, and trusted with
`-num_tickets 0`. Their `.end` file holds the worker's facts about the end of
the connection.

`pq-refused-java-alert10` (DVT-SRS-173) was recorded on 2026-12-27 with
OpenSSL 3.5.9 through the worker's `pq-probe` command against dcm4che 5.35.1
`storescp` on Java 21 (Corretto 21.0.12.1), `pq` offer. Java knows none of the
groups and answers with alert 10 and nothing else.

The next seven (DVT-SRS-173, -174) were recorded on 2026-12-27 with OpenSSL
3.5.9 through the worker's `pq-probe` command. `faulty.py` is in
`docs/dhf/libredvt/evidence/v0.4-pq-refusal-confirm/scripts/`.

| Case | Server | Offer |
|---|---|---|
| `classical-refused-java-alert10`, `keys-refused-java-alert10` | dcm4che 5.35.1 `storescp` on Java 27 (Corretto 27.0.1.1), post-quantum groups only | classical, classical-keys |
| `keys-refused-alert40` | `s_server -groups X25519MLKEM768 -tls1_3` | classical-keys |
| `classical-refused-faulty-alert40`, `keys-accepted-faulty-p256` | `faulty.py 40` | classical, classical-keys: P-256 accepted |
| `classical-refused-alert71` | `faulty.py 71` | classical |
| `keys-accepted-x448` | `s_server -groups X25519MLKEM768:X448 -tls1_3` | classical-keys |
