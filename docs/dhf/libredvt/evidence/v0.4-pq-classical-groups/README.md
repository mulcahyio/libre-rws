# Evidence: classical groups the refusal check did not see

**DRAFT for approval.** Written 2026-12-27 by Claude. TEST certificates and
synthetic data only. Follow-up to `../v0.4-pq-refusal-confirm/` (issue #120,
first item).

## Defect

`tls_pq` at `pq-required` and `cnsa` passed servers that also accept classical
key exchange (DVT-HAZ-011), when the server:

| Server | Before | After |
|---|---|---|
| also accepts brainpoolP256r1, P384r1 or P512r1 on TLS 1.3 | pass | fail |
| also accepts brainpoolP256r1 on TLS 1.2 | pass | fail |
| accepts X448, one of the five ffdhe groups or a brainpool group only when the client starts with its key share | pass | fail |
| does the same with P-256, P-384 or P-521 | fail | fail |
| accepts only post-quantum groups | pass | pass |

`before.log`: the new tests with the code of commit `b10a573`. `after.log`: the
same tests with the fix. The "hybrid-only" and "x448" lines of `before.log`
fail only because the number of probes and the TLS 1.2 result changed.

## Fix

- Four `classical-keys` offers instead of one. Together they send a key share
  for all 13 classical TLS 1.3 groups of OpenSSL 3.5; it allows four per
  handshake. The first one that is not refused ends the series.
- `tls12` names all 20 curves of 224 bits or more. `TestPQProbeTLS12Curves`
  gets each of them recognised from a real server.
- The worker's OpenSSL must have every TLS 1.2 curve offered, or the step does
  not run.

## Checks

| Check | Result |
|---|---|
| Engine tests, OpenSSL 3.5.9 | `after.log` |
| Mutants of the offers, tables and conditions | `mutation.log`: 25 of 25 killed |
| Java servers, a faulty server, X448 and brainpool servers (`scripts/check.py`) | `thirdparty.log`: 22 servers, 156 runs, D1 to D6 met; dcm4che `storescp` on Java 21, 25, 27, 28 early access, dcm4chee-arc-light on 21, 25, 27; commit `c33bfc2` |
| Same curve list in OpenSSL 3.5.10 (Debian trixie, as in the release image) | checked with `openssl list -tls-groups` |

## Limits

- Not detected: what OpenSSL 3.5 cannot offer, for example the SM2 and GOST
  groups, or a server that accepts only curves, keys or ciphers below OpenSSL's
  default security level.
- The servers that need a key share are made up; no such product is known.
- Not the released LibreDVT image; no commercial PACS.
- A step at `pq-required` or `cnsa` makes up to ten connections instead of
  seven.
