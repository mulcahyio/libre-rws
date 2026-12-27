# Test plan: a refused classical offer is confirmed before it counts

**DRAFT for approval.** Written 2026-12-27 by Claude, before the change was
built and before the first run. Asked for by Patrick Mulcahy on 2026-12-27
("Yes, start 1 to 3"), with the limit of 10 attempts.

## 1. Purpose

Two defects of `tls_pq` at the levels `pq-required` and `cnsa`:

- **Wrong failure:** a Java server that accepts only post-quantum groups
  refuses other offers with TLS alert 10, which LibreDVT takes for a fault.
- **False pass** (DVT-HAZ-011): the `classical` offer has a key share for
  x25519 only. A server that refuses instead of asking for another key share
  (HelloRetryRequest) is credited with refusing classical key exchange, while
  it accepts a client that starts with another classical group.

## 2. The change under test

At `pq-required` and `cnsa` a refused `classical` offer counts only when

1. the target sent nothing but alert 40, 71 or 10;
2. a second probe, `classical-keys`, is refused in the same way. It has key
   shares for x25519, secp256r1, secp384r1 and secp521r1 and also lists x448
   and ffdhe2048 to ffdhe8192;
3. after that, the `pq` offer (`cnsa` when `pq` did not complete before) completes again.

## 3. Servers

| Name | Product | Java |
|---|---|---|
| `storescp` | dcm4che 5.35.1 `storescp` | Corretto 21, 25, 27; OpenJDK 28 early access |
| `arc` | dcm4chee-arc-light 5.36.0 (WildFly 42, PostgreSQL, LDAP), a full archive | Corretto 21, 25, 27 (`scripts/dcm4chee.Dockerfile`) |
| `faulty-40`, `-71`, `-10` | made up (`scripts/faulty.py`): OpenSSL accepts X25519MLKEM768 and P-256; a front refuses a ClientHello without a key share for one of them | – |
| `x448` | OpenSSL `s_server`, X25519MLKEM768 and X448 | – |

Settings of the Java servers (`jdk.tls.namedGroups`), TLS 1.2 and 1.3:
`normal` (Java's default), `pq-only` (X25519MLKEM768, SecP256r1MLKEM768,
SecP384r1MLKEM1024), `cnsa-only` (SecP384r1MLKEM1024). Java 21 knows no
post-quantum group, so it runs with `normal` only. All certificates are P-384
TEST certificates; no client certificate is asked for.

## 4. Expected verdicts

| Setting | compatible | pq-preferred | pq-required | cnsa |
|---|---|---|---|---|
| `normal`, Java 21 | pass | fail | fail | fail |
| `normal`, Java 25 to 28 | pass | pass | fail | fail |
| `pq-only` | pass | pass | **pass** | **pass** |
| `cnsa-only` | fail | fail | fail | **pass** |
| `faulty-*`, `x448` | not run | not run | fail | fail |

"Pass" includes "pass with warnings". Every cell is run 5 times.

## 5. Independent references

- `openssl s_client` with only classical groups, once with each of X25519,
  P-256, P-384, P-521 and X448 first on TLS 1.3, and once on TLS 1.2.
- DCMTK 3.7.0 `echoscu`, a DICOM client that offers classical groups only.
- An `echo` step of LibreDVT in each plan, where the setting allows it: the
  server is a working DICOM server.

## 6. Criteria

| ID | Criterion |
|---|---|
| D1 | Every verdict is as in section 4 |
| D2 | No engine error and no "problem" in any run against a Java server |
| D3 | The 5 runs of a cell give the same verdict and the same answer to every offer |
| D4 | `pq-required` or `cnsa` passes only when every reference client is refused. For `normal`, `faulty-*` and `x448` at least one is accepted |
| D5 | A pass at `pq-required` or `cnsa` shows the `classical-keys` probe refused and the later control probe completed; no such probe is made at the other two levels |
| D6 | The `echo` step passes for `normal` and `pq-only` |
| D7 | Before the change (`master` `82929fb`): `pq-only` fails at `pq-required` and `cnsa` on Java 25 and 27, for `storescp` and `arc`, and `faulty-40` passes `pq-required`. Otherwise this test would not show the defects |
| D8 | The earlier test against DCMTK, Orthanc and dcm4che with client certificates (`../v0.4-tls-client-auth-thirdparty/`, 320 runs) passes again |

## 7. Attempts

As in the earlier plan: an attempt is one complete run; every cause and change
goes in `attempts.md`; no criterion is relaxed to get a pass; at most 10
attempts. D7 is run once first, before the change is built (`reproduction.log`).

Known before this plan: a small Java TLS server gave the wrong failure on Java
25 and 27, and the faulty server the false pass; dcm4chee starts and answers
a DICOM echo without TLS on Java 21, 25 and 27.

## 8. Limits known in advance

- Not the released LibreDVT image (see the earlier plan); CI covers that.
- dcm4chee ships with Java 21; Java 25 and 27 are put in for this test.
- The faulty server is made up. No product that behaves so is known.
- No commercial PACS and no hardware device.
