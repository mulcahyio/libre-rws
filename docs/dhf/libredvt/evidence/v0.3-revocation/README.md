# LibreDVT 0.3 card L4e: certificate revocation (issue #67)

Evidence for DVT-SRS-180, -181 and -182 (decision log entries 30, 33–38).
Recorded 2026-12-14 on branch `feat/libredvt-0.3-revocation` (from master
`8f39b48`). Every test, mutation and comparison run used a snapshot of the
work tree (`git ls-files -co --exclude-standard`, without `docs/`), never
the live tree; the snapshot was compared file by file with the committed
tree (`cmp`) before the commit.

Written by Hermes (Claude). Patrick Mulcahy approves.

## What was built

- **Worker** (`libredvt_worker.py`): `revocation-probe` runs one
  `openssl s_client -status -msg -no-interactive` handshake
  with empty stdin (no data sent) and returns only the hex of the server's
  Certificate and CertificateStatus handshake messages, the verify result,
  protocol and OCSP summary line. `fetch` makes one HTTP(S) GET (CRL) or
  POST (OCSP) with no proxy, no redirect, no Authorization header, no
  client certificate, only `http`/`https`, body capped.
- **Go decides** (`engine/revocation.go`): exact decoding of the messages
  (RFC 8446 §4.4.2, RFC 5246 §7.4.2, RFC 6066 §8; any length, type or
  contradiction is an engine error), then CRL (`crypto/x509`) and OCSP
  (`x/crypto/ocsp`) checks with signature, serial, responder EKU and
  validity times; revocation wins; the chain takes the worst status.
- **Runner** (`runner/revocation.go`): one probe per run after the steps;
  the result goes to every step whose own connection verified the same
  leaf (v0.2 assertion `tls.revocation`, v0.1 message/verdict); `no_source`
  under `check` adds nothing (decision 33).
- **Target settings** `tls.revocation` (`off`/`check`/`require`, default
  `check`), `tls.crl_files`, `tls.revocation_lookups` (default `off`),
  checked before any connection; web UI target form (also gains the L4d
  fields `legacy_ciphers` and `old_version_probes`, which it lacked).
- **Reports**: HTML section "Certificate revocation", JUnit properties
  `revocation*`, CLI lines, run JSON `revocation` (evidence model).

## Results

| File | What | Result |
|---|---|---|
| `00-unit-tests.log` | `rws-go test -count=1 -v ./modules/dvt/...` | 135 passed, 0 failed |
| `01-engine-tests.log` | engines suite in `libre/dvt-devtest:pq` with the snapshot's worker | 167 passed, 0 failed |
| `03-mutation.log` | `scripts/mutation-revocation.py`, 43 mutants (decoder, decision, lookups, runner, worker) | 43 killed, 0 survived, 0 invalid; files restored byte-identical |
| `04-system-compare.log` | `libre/dvt:0.2.0` vs `libre/dvt:0.3.0-dev-rev`, same peers and PKI | 9 runs, 0 differences; secret check 101 artefacts, 0 leaks |
| `05-trivy.log` | pinned Trivy 0.76.2 on `libre/dvt:0.3.0-dev-rev` | OS HIGH/CRITICAL fixable: 0 (gate exit 0) |
| `06-gate.log` | vet (plain, official, engines), race tests of the whole repository, official tests, gosec, govulncheck, trace/needs/mdlinks/dcs, QMS tool tests | all clean; gosec 0 findings; govulncheck none |
| `07-image-equivalence.log` | tested image vs a rebuild from `git archive` of the commit | six content hashes identical |

Image `libre/dvt:0.3.0-dev-rev` =
`sha256:c9d9dbe58115332c4fe249c4ec5f1b513e031ab07713c52d7aed8f55749aeb92`,
built from the snapshot; its non-test sources were checked identical
(`cmp`, 0 differences) to the work tree after the last test-only change.

### Positive controls (real OpenSSL 3.5 peers)

`TestRealRevocation` runs an `s_server` with a P-384 root → intermediate →
leaf chain and a recording HTTP server for the CRL and OCSP responder, all
through the real worker:

| Case | Expected and seen |
|---|---|
| good leaf, OCSP stapled (TLS 1.3) | leaf `stapled_ocsp:good` |
| revoked leaf, stapled (TLS 1.3 and TLS 1.2) | run `revoked` |
| no staple, no CRL file, lookups off | `no_source`, no request made |
| revoked leaf, CRL file | `crl_file:revoked` |
| revoked / good leaf, lookups allowed | `crl_lookup` + `ocsp_lookup`, requests exactly `GET /inter.crl`, `POST /ocsp` |
| `revocation: off` | no probe, no request, no certificates |

Across the test: 4 lookups recorded, none with an Authorization or Cookie
header, never more than one at a time. `TestRealRevocationLookupFailures`:
a redirect is not followed (one request seen), a 2 MiB CRL against a
1 MiB limit is refused with the limit named, `file:` URLs are refused, an
unreachable server gives `undetermined` (warn under `check`, fail under
`require`), and a probe whose host name does not verify gives
`undetermined` naming why.

Recorded fixtures (`modules/dvt/internal/engine/testdata/revocation/`,
README there): real `s_client` output for TLS 1.3/1.2 with and without a
staple; the decoder returns the exact stapled bytes `s_server` was given.

### Real systems (comparison run, image B)

| Run | Revocation record |
|---|---|
| LibreDCM, Orthanc (DICOMweb), DCMTK TLS/AES profiles | `no_source`: no staple, no CRL file, lookups off; one leaf checked (the RC PKI has no intermediate); verdicts unchanged |
| DCMTK plain port, DCMTK wrong host | `undetermined` ("revocation probe handshake failed: …"); those steps had no verified connection, so nothing was applied; verdicts unchanged (both fail as designed in 0.2) |
| v0.1 conformance plan (no TLS) | no record |

## Mutation history (first run, before the final one)

The first run (on an earlier snapshot) killed 38 of 43. The four survivors
were test gaps, two of them real:

- **E22 responder EKU**: the "responder without EKU" test used a responder
  from another PKI, so it was rejected for its signature, not its EKU;
  `x/crypto/ocsp` does not check the EKU. Test now uses a responder of the
  same PKI without the EKU (and a separate "signed by another PKI" case).
- **W5 Authorization header**: the header check ran over a list the test
  had cleared before its last case (which makes no request), so it checked
  nothing. Headers are now kept for the whole test and their count (4) is
  asserted.
- **E05 left-over bytes**: no test had trailing bytes with consistent
  lengths; added.
- **R03 no source**: the early return only matters for a step that saw
  another leaf; cases added for `check` (nothing) and `require` (fail).
- E03 did not compile (unused variable) and was restated.

## Test changes to existing tests (deviation, listed for review)

Every run against a TLS target now makes one more connection (the
revocation probe, before the identity probe). Tests that count the peer's
connections were not loosened: `stepConns` drops the two run-level probe
connections only after asserting they carried no data. The post-quantum
probe tests compare every handshake group the peer logged one to one with
the probes, so their targets set `revocation: off`; revocation has its own
engines tests.

## Open

- Decision log entry 38: under `require`, an intermediate with no
  revocation source fails the steps. Confirmed (Final) by Patrick on
  2026-12-14: "Decision 38, yes make the default = yes."
- Push and PR approved by Patrick 2026-12-14 ("Yes push and open the
  PR"); merge waits for his OK.
