# LibreDVT 0.3 card L4f: PQC readiness audit plans (issue #75)

Evidence for DVT-SRS-185 (re-worded) and DVT-SRS-189, and the refined
DVT-SRS-168 ([SRS](../../SRS.md)), implementing
[decision log](../../decision-log.md) entry 43 (LS-DVT-Q-02, wet-signed by
Patrick Mulcahy on 2026-12-14 in gap analysis LS-DVT-PQC-GAP-001).
Recorded 2026-12-15 on branch `feat/libredvt-0.3-pq-audit` (from master
`16671ba`, the merge of PR #74). Every test, mutation and image build used
a snapshot of the work tree (`git ls-files -co --exclude-standard`,
without `docs/`), never the live tree.

Written by Hermes (Claude). Patrick Mulcahy approves.

## What decision 43 asked, and what was built

> the PQC readiness audit plan's pass/fail core is `tls_pq` at
> `pq-preferred` with `certificates: no-flagged`. Acceptance of a classical
> handshake is a named finding that says whether it came through TLS 1.2
> (which DICOM PS3.15 B.12/B.13 servers must support) or a classical TLS 1.3
> group; `pq-required` stays available for links where both ends are
> controlled. The report adds TLS 1.3 support, groups per offer,
> authentication class and a gateway two-target example.

- **Bundled plans** `modules/dvt/plans/pqc-readiness-audit-dimse.yaml` and
  `-dicomweb.yaml`: the v0.2 TLS checks plus `tls_pq` at `pq-preferred`
  with `no-flagged`. Read-only (no lab-only step). Plan files only: no new
  step type.
- **`tls12` probe** (fifth offer: the classical groups, `s_client
  -max_protocol TLSv1.2`, whatever the target's minimum; the worker echoes
  `tls_max` and Go checks it). Needed for the decision's TLS 1.2 / TLS 1.3
  distinction: a server that supports TLS 1.3 answers the `classical` probe
  on TLS 1.3, so its TLS 1.2 path was never seen. A protocol_version alert
  (70) to this offer, with no certificate, session or group, is a refusal
  (recorded real output); for every other offer it stays a problem.
- **Named findings** (warnings) at `compatible` and `pq-preferred`:
  `tls_pq.classical_tls13_accepted` and `tls_pq.classical_tls12_accepted`,
  decided from the negotiated protocol version of each completed `classical`
  or `tls12` probe, one per ID, each with the B.12/B.13 reason and the NIST
  IR 8547 note.
- **`pq-required` and `cnsa`** now also need the `tls12` probe refused
  (`tls_pq.tls12_refused`, credited like the `classical` refusal). Found
  while building: a server with hybrid-only TLS 1.3 that still allowed RSA
  key transport on TLS 1.2 would have passed `pq-required` before; shown
  with recorded real outputs combined in `TestTLSPQLevels` (`hybridRSA12`:
  the hybrid-only server's TLS 1.3 answers and the recorded
  `classical-rsa-key-transport-tls12`), not against one real server.
- **Report:** no new section. The probe lines already show the TLS version
  per offer (TLS 1.3 support), the groups offered and negotiated per offer
  (now with "on TLS 1.2 only" for `tls12`), and the authentication class
  (L4c-fix); the findings appear with the step's assertions. The gateway
  two-target example is the sample in
  `docs/releases/libredvt-v0.3-pqc-sample-audit/`.

## Results

| File | What | Result |
|---|---|---|
| `00-unit-tests.log` | `rws-go test -count=1 -v ./modules/dvt/...` | 142 top-level tests passed, 0 failed (139 before + 3 new) |
| `01-engine-tests.log` | `docker build -f deploy/docker/Dockerfile.dvt --target test` (as CI) from the final snapshot `snap-l4f-final` | 178 top-level tests passed, 0 failed (173 before + 5 new); 107 subtests passed, 0 failed; 10 packages ok |
| `02-system-run.log`, `system-run/` | `scripts/pq-audit-system.sh`: the bundled DIMSE plan, unchanged, against DCMTK 3.6.7 on OpenSSL 3.0 (direct, RSA-2048) and the same kind of DCMTK behind an stunnel gateway on OpenSSL 3.5.9 (P-384, B.13 settings, hybrid groups first); the same two with a `pq-required` copy of the plan (only the level line differs); plain `s_client` cross-check of both | direct: **fail** (default offer secp256r1, RSA-2048 flagged, both findings: TLS 1.3 secp256r1 and TLS 1.2 DHE-2048); via gateway: **pass with warnings** (X25519MLKEM768, `cnsa` SecP384r1MLKEM1024 with AES-256, both findings with secp384r1); `pq-required`: both fail (`classical_refused`, `tls12_refused`). The `s_client` cross-check gives the same groups. Secret check 21 artefacts, 0 leaks |
| `03-mutation.log` | `scripts/mutation-pq-audit.py`, 22 mutants (6 engine, 2 worker against real peers, 10 level/finding, 4 bundled-plan) | 22 killed, 0 survived, 0 invalid; files restored byte-identical |
| `04-system-compare.log`, `compare-run/` | `libre/dvt:0.2.0` vs `libre/dvt:0.3.0-dev-pqaudit`, the 0.2 plans against LibreDCM, Orthanc + DICOMweb, DCMTK in four set-ups and the v0.2 sample PACS | 9 runs, 156 assertions, **0 differences**; secret check 101 artefacts, 0 leaks |
| `05-trivy.log` | pinned Trivy 0.76.2 (CI digest) on `libre/dvt:0.3.0-dev-pqaudit` | OS HIGH/CRITICAL fixable: 0 (gate exit 0) |
| `06-gate.log` | gosec v2.30.0 on `modules/dvt`, govulncheck v1.9.0, fmt, vet (plain, official, engines), race tests of the whole repository, official tests, trace (3 modules), needs (3 modules), mdlinks with a negative control, dcs, QMS tool tests, gitleaks | all exit 0; the link check reported 1 broken link with one link of the sample README broken on purpose, 0 after restoring; gitleaks: see `07` |
| `07-image-equivalence.log` | `git archive` of the commit, every file outside `docs/` compared with the snapshot the image and the engines run were built from | 547 files: 546 identical; `CHANGELOG.md` differs by two words reworded after the snapshot (not in the image, read by no test); 0 extra files. gitleaks v8.30.1: no leaks in the 189 changed files or the branch commits |
| `sclient-tls12/`, `scripts/record-sclient-tls12.sh` | the recorded `tls12` outputs (OpenSSL 3.5.10 s_server: default, hybrid-only, TLS 1.3-only, SecP384r1MLKEM1024 + P-384), cleaned with the worker's `_pq_clean`; copied to `modules/dvt/internal/engine/testdata/sclient/tls12-*` | x25519 / alert 40 / alert 70 / secp384r1 |

Image `libre/dvt:0.3.0-dev-pqaudit` =
`sha256:86780a3db7f649c756b39768c287b818c6fe01ea522e22e3fc86456f647b1de5`,
built from snapshot `snap-l4f-final`, whose files were compared with the
work tree before the build (`cmp`, 0 differences).

### Positive controls with real peers (engines tests)

| Test | Peer | Expected and seen |
|---|---|---|
| `TestPQCReadinessAuditDIMSE/classical-only_peer` | Go DIMSE peer, X25519 + P-384 only | fail: `tls_pq.default_pq` x25519, findings TLS 1.3 x25519 and TLS 1.2 x25519 |
| `…/Go_default_(hybrid,_accepts_classical)` | Go 1.26 defaults | pass with warnings: the two findings |
| `…/Go_default,_target_minimum_TLS_1.3` | same, target set to TLS 1.3 minimum | the same two findings (the `tls12` probe ignores the target minimum) |
| `…/hybrid-only,_P-384_certificate` | Go, X25519MLKEM768 + SecP384r1MLKEM1024 | pass (TLS 1.2 refused: no shared group) |
| `…/hybrid-only,_P-256_certificate` | same, P-256 leaf | fail: certificate and signature type flagged |
| `TestPQCReadinessAuditDICOMweb/classical-only_HTTPS_peer` | Go HTTPS, P-384 group only | fail: `default_pq` secp384r1 and both findings; 0 HTTP requests |
| `…/hybrid,_TLS_1.3_only` | Go HTTPS, hybrid groups, TLS 1.3 minimum | pass (`tls12` refused with alert 70); 0 HTTP requests |
| `TestPQProbeOpenSSLPeers` | OpenSSL 3.5 s_server: default, hybrid-only, cnsa, refuses-all | `tls12`: completed x25519 / refused / refused / refused; every probe's group equals the s_server log (ServerHello, or ServerKeyExchange for TLS 1.2) |
| `TestPQProbeGoPeers` | Go peers | every probe's group, `tls12` included, equals the Go peer's CurveID log |

## Deviations

1. The first engines run (`libre/dvt-devtest:pqaudit`, also the image the
   mutation run used for its "real" mutants) was built from snapshot
   `snap-l4f-eng`, taken before a documentation paragraph was appended to
   `modules/dvt/internal/engine/testdata/sclient/README.md`. That file is
   not read by any test. The engines run recorded here (`01`) was repeated
   from `snap-l4f-final`, identical to the commit.
2. DVT-SRS-185 and -168 were re-worded in place, not retired: both are
   Draft and unreleased (they become Active in card L4g). New behaviour has
   a new ID (DVT-SRS-189).
3. The SRS-185 acceptance text before this card named an OpenSSL 3.0
   (bookworm) peer inside the engines tests. The test image has only
   OpenSSL 3.5, so the OpenSSL 3.0 control is the system run against DCMTK
   on OpenSSL 3.0 (`system-run/`), and the SRS text now says so.
4. The step badge in the HTML step table shows "passed" for the
   `pqc-readiness` step whose verdict is "pass with warnings" (the run
   verdict at the top and the step's details say "pass with warnings").
   Unchanged v0.2 behaviour, not part of this card; noted for L4g.

## Not covered

- Pure ML-KEM groups in the `pq` offer, and an ML-DSA test PKI (L9).
- A server that accepts TLS 1.2 only through a cipher suite outside
  OpenSSL 3.5's default list (for example legacy CBC or static-RSA suites
  disabled by default): the `tls12` probe uses OpenSSL's default TLS 1.2
  list, as the v0.2 TLS checks do; the legacy-cipher target setting is not
  applied to probes (offers are fixed, DVT-SRS-165).
