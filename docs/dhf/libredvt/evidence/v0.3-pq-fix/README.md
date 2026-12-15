# LibreDVT 0.3 card L4c-fix: post-quantum gap-analysis fixes (issue #73)

Evidence for DVT-SRS-186, -187 and -188 and the refined DVT-SRS-168 ([SRS](../../SRS.md),
[decision log](../../decision-log.md) entries 42–44). Source of the change: gap analysis
LS-DVT-PQC-GAP-001 v1.0 (Libre Systems), wet-signed by Patrick Mulcahy on
2026-12-14 (decisions LS-DVT-Q-01…03 approved), fixes A1–A3 for gaps G1,
G3, G4 and G7. Recorded 2026-12-14 on branch `feat/libredvt-0.3-pq-fix`
(from master `5545383`). Every test, mutation and image build used a
snapshot of the work tree (`git ls-files -co --exclude-standard`, without
`docs/`), never the live tree.

Written by Hermes (Claude). Patrick Mulcahy approves.

## What was found (before the change)

Live probes on 2026-12-14 (vault `Attachments/LibreDVT PQC Gap Analysis
2026-12-14/probe-evidence.md`):

- **G1, false pass (DVT-HAZ-011):** with the `cnsa` offer as shipped
  (`-groups SecP384r1MLKEM1024`, default TLS 1.3 suites) a Go 1.26 server
  negotiated SecP384r1MLKEM1024 with **TLS_AES_128_GCM_SHA256**, and the
  `cnsa` level only checked the group. CNSA 2.0 requires AES-256.
- **G3, false fail:** Go 1.26.12 `crypto/x509` parses RFC 9881 ML-DSA
  certificates with an unknown key and signature algorithm (no error), so
  LibreDVT marked them "unrecognised" and `no-flagged`/`cnsa` failed. The
  image's `s_client` itself completes the handshake (`Peer signature type:
  mldsa87`).
- **G4:** P-384 and RSA-3072 certificates were shown only as "ok"; NIST
  IR 8547 (final, 2026) deprecates every RSA and elliptic-curve algorithm
  after 2030.
- **G7:** CNSA 2.0 allows ML-KEM-1024 alone; the `cnsa` offer did not
  offer `MLKEM1024`.

## What was built

- **`cnsa` offer and level (DVT-SRS-186):** offer
  `SecP384r1MLKEM1024:MLKEM1024` with `s_client -ciphersuites
  TLS_AES_256_GCM_SHA384`; the worker echoes the suites it used and Go
  refuses a result whose echo differs; the level asserts the group
  (`tls_pq.cnsa_group`, SecP384r1MLKEM1024 or MLKEM1024) and the cipher
  (`tls_pq.cnsa_cipher`) separately. Reports show the offered suites.
- **ML-DSA recognition (DVT-SRS-187):** when `crypto/x509` reports the key
  or signature algorithm unknown, Go reads the algorithm identifier from
  the raw SubjectPublicKeyInfo / certificate with `encoding/asn1` (standard
  library; no new dependency, `go.mod`/`go.sum` unchanged) and names
  ML-DSA-44/65/87 by exact OID with absent parameters (RFC 9881).
  ML-DSA-87 counts as CNSA. Any other unknown algorithm stays
  "unrecognised" (fails `no-flagged` and `cnsa`, as before).
- **Authentication class (DVT-SRS-188):** every certificate, handshake
  signature type and completed probe gets `post-quantum` or `classical`,
  classical always with "quantum-vulnerable; NIST IR 8547: deprecated after
  2030, disallowed after 2035", or "not determined". Information only: no
  verdict uses it. Shown in HTML (Endpoint identity, probe table), JUnit
  properties, the CLI identity line and run JSON.

## Results

| File | What | Result |
|---|---|---|
| `00-unit-tests.log` | `rws-go test -count=1 -v ./modules/dvt/...` | 139 top-level tests passed, 0 failed (135 before + 4 new) |
| `01-engine-tests.log` | `docker build -f deploy/docker/Dockerfile.dvt --target test` (as CI) from the final snapshot `snap-pqfix3` | 173 top-level tests passed, 0 failed (167 before + 6 new); 100 subtests passed, 0 failed; 10 packages ok |
| `03-mutation.log` | `scripts/mutation-pq-fix.py`, 22 mutants (8 cnsa, 6 ML-DSA, 8 authentication class; 4 of them against the real worker and real peers) | 22 killed, 0 survived, 0 invalid; files restored byte-identical |
| `03a-mutation-first-run.log` | first run of the same script | 21 killed, 1 **invalid**: mutant A03 (`if false {` left the loop variable unused, so it did not compile). The mutant was rewritten to `if c == "x" {` and the whole run repeated (`03-mutation.log`). Kept as a deviation. |
| `04-system-compare.log` | `libre/dvt:0.2.0` vs `libre/dvt:0.3.0-dev-pqfix`, same peers and PKI (LibreDCM TLS and plain, Orthanc + DICOMweb, DCMTK 3.6.7 in four set-ups, sample PACS) | 9 runs, 156 assertions, **0 differences**; secret check 101 artefacts, 0 leaks |
| `05-trivy.log` | pinned Trivy 0.76.2 (CI digest) on `libre/dvt:0.3.0-dev-pqfix` | OS HIGH/CRITICAL fixable: 0 (gate exit 0) |
| `06-gate.log` | fmt, vet (plain, official, engines), race tests of the whole repository, official tests, gosec v2.30.0 on `modules/dvt`, govulncheck v1.9.0, trace (3 modules), needs (3 modules), mdlinks, dcs, 26 QMS tool tests | all exit 0 after one fix: `needs.py --module libredvt` first reported the 3 new requirements without a user need; they were added to UN-12 and the re-run is in the log |
| `07-image-equivalence.log` | `git archive` of commit `9c84587`, every file outside `docs/` compared with the snapshot the image and the engines run were built from | 532 files, 0 differences, 0 extra files |

Image `libre/dvt:0.3.0-dev-pqfix` =
`sha256:5454ddf9cae44b1f4ee2a6a7afce1680ba113c40029c588f467eebdfa2c80cf8`,
built from the snapshot `snap-pqfix3`, whose files were compared with the
work tree before the build (`cmp`, 0 differences).

### Positive controls with real peers (engines tests)

| Test | Peer | Expected and seen |
|---|---|---|
| `TestPQCNSAPeers/Go_SecP384r1MLKEM1024_peer` | Go 1.26 `crypto/tls`, P-384 certificate, SecP384r1MLKEM1024 only (picks AES-128 when offered) | `cnsa` + `certificates: cnsa` pass; cnsa probe SecP384r1MLKEM1024 with TLS_AES_256_GCM_SHA384; groups equal the Go peer's CurveID log |
| `TestPQCNSAPeers/AES-128_only` | OpenSSL 3.5 `s_server -groups SecP384r1MLKEM1024 -ciphersuites TLS_AES_128_GCM_SHA256` | `cnsa` fails (`tls_pq.cnsa_group: refused`) |
| `TestPQCNSAPeers/ML-KEM-1024_only` | `s_server -groups MLKEM1024` | `cnsa` passes, cnsa probe MLKEM1024 with AES-256; groups equal `s_server -trace` (code point 514) |
| `TestPQCNSAPeers/ML-KEM-768_only` | `s_server -groups MLKEM768` | `cnsa` fails |
| `TestPQMLDSAPeers/mldsa87/cnsa` | `s_server`, ML-DSA-87 CA → ML-DSA-87 leaf (made by the image's OpenSSL in the test) | passes; signature type `mldsa87`, leaf ML-DSA-87/ML-DSA-87, authentication post-quantum |
| `TestPQMLDSAPeers/mldsa65/no-flagged` | ML-DSA-65 CA → ML-DSA-87 leaf | passes (`no-flagged`) |
| `TestPQMLDSAPeers/mldsa65/cnsa` | same | fails on `tls_pq.certificate_cnsa` (ML-DSA-65 signature) |

Unit-level controls: `TestTLSPQCNSACipherAndGroup` (recorded `cnsa`
session altered to AES-128 fails on `tls_pq.cnsa_cipher`; to MLKEM1024
passes; to MLKEM768 fails), `TestCertAlgorithmsMLDSA` (fixtures in
`modules/dvt/internal/engine/testdata/mldsa/`, made by
`scripts/make-mldsa-fixtures.sh` with the image's OpenSSL 3.5.10; SLH-DSA
and ML-DSA-with-NULL-parameters stay unrecognised; a P-384 key signed with
ML-DSA-87 is classical), `TestAuthSummary`, `TestPQProbeWorkerContract`
(suites passed and echo checked), `TestReportsShowAuthentication`.

## Deviations

1. Mutation run 1 had one invalid mutant (A03, did not compile); fixed and
   the full run repeated (above).
2. An image built while the mutation run was editing snapshot
   `snap-pqfix2` could have contained a mutant (the pitfall the snapshot
   rule exists for). It was never used for a test: it was discarded and
   `libre/dvt:0.3.0-dev-pqfix` was rebuilt from a separate snapshot
   (`snap-pqfix3`) checked identical to the work tree.
3. SRS rows DVT-SRS-168 and the `cnsa` offer definition (SRS §12 terms)
   were refined in place rather than retired: both are Draft and
   unreleased (they become Active in card L4g). New behaviour has new IDs
   (DVT-SRS-186…188).
4. The recorded `s_client` fixtures of the `cnsa` cases were recorded with
   the earlier `cnsa` offer; the server's answer (SecP384r1MLKEM1024,
   AES-256) is unchanged under the new offer (note added to
   `testdata/sclient/README.md`).

## Open before push

- **gitleaks scan of the changed and new files** and the append of the
  link-check negative control to `06-gate.log`: the command that did both
  waited for an approval prompt that timed out (2026-12-14), so it did not
  run and was not retried. The negative control itself ran in an earlier
  command (`README.md` link broken on purpose: 1 broken; restored: 0). An
  earlier gitleaks run on the same set of files, before the comparison
  run and the README were finished, found no leaks. Both are to be re-run
  with Patrick present before the push.

## Not covered

- Revocation checking of an ML-DSA-signed CRL or OCSP response: Go's
  `crypto/x509` cannot verify ML-DSA signatures, so by design (a source
  counts only when its signature verifies, DVT-SRS-180) such a source
  should give "undetermined", never "good". **Not tested here**; noted
  for card L9 (PQ CA).
- Pure ML-KEM groups in the `pq` offer: unchanged (the `pq` offer is the
  hybrid groups; LS-DVT-PQC-GAP-001 only asked for ML-KEM-1024 in `cnsa`).
