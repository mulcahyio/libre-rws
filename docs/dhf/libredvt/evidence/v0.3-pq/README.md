# Evidence: LibreDVT 0.3 post-quantum checks (card L4c, issue #58)

**DRAFT for approval.** Written 2026-12-12 by Hermes (Claude). Requirements
DVT-SRS-160 (engine-error part), -165, -166, -167, -168, -169, -170 (SRS
§13–§14, still Draft: they become Active with the 0.3 tool validation, card
L4g). Tool hazard DVT-HAZ-011 (false post-quantum claim), DVT-HAZ-013.
Design: architecture §8 (with the L4c notes added there).

## What was built

- Worker command `pq-probe`: one `openssl s_client` handshake per call,
  fixed argument vector, no shell, timeout and output caps, nothing sent
  after the handshake (`-no-interactive`, empty stdin); session state and
  secrets removed before the output leaves the worker.
- Go (`internal/engine/pq.go`): exact-format parser, exact group table,
  certificate algorithms (`crypto/x509`), handshake signature types,
  OpenSSL check of DVT-SRS-160; (`internal/runner/pq.go`): the `tls_pq`
  step (levels and certificate expectations of DVT-SRS-168) and the
  Endpoint identity probe of every run against a TLS target (DVT-SRS-170).
- Reports (HTML, JUnit, JSON, CLI): probe table with offer, offered groups,
  time, outcome, version, group, class, signature type and certificate
  algorithms, the probe statement (DVT-SRS-169), and *Key exchange* under
  Endpoint identity.

## Results

| File | What it shows |
|---|---|
| `01-engine-tests.log` | Engine-test stage of the image (real worker, real `openssl` 3.5.10): 10 packages ok, **144 distinct tests passed, 0 failed, 0 skipped** (237 PASS lines). Includes the new positive controls listed below |
| `04-system-compare.log`, `system-run/` | DVT-SRS-161 comparison, `libre/dvt:0.2.0` vs this build (`sha256:0a2513e6…`), same peers and PKI, every bundled plan and the DCMTK/Orthanc cross-checks: **9 runs, 156 assertions, 0 differences**; secret check 0 leaks in 101 artefacts (179 needles) |
| `08-identity-probes.log` | The Endpoint identity probe of every B run (DVT-SRS-170), against real systems: LibreDCM (Go 1.26) and Orthanc 26.11.1 → `TLSv1.3 X25519MLKEM768 pq-hybrid`; DCMTK 3.6.7 (OpenSSL 3.0) → `secp256r1 classical`; DCMTK AES profile → `TLSv1.2 RSA classical`; plain and wrong-host peers → "not determined" with the reason. All verdicts as on 0.2.0 |
| `mutation/mutation-pq.log`, `scripts/mutation-pq.py` | 28 mutants of the parser, group table, OpenSSL check, certificate rules, level rule, refusal credit, session-secret guard, identity probe and reports: **28 of 28 killed**, none invalid, files restored byte-identical. A first run (before two test additions) left M04, M26 and M28 alive; the tests were strengthened (a bad group line next to a valid temporary key; the statement and the refused probe's alert checked in their own report sections) and the whole set re-run after the parser change of finding 2 |
| `05-trivy.log` | Trivy (CI digest) on the tested image: OS 0, library 0 HIGH/CRITICAL |
| `first-run/` | The two comparison runs before the final one (see "Findings") |
| `flake/` | Repetition of the v0.1 reject step against LibreDCM with 0.2.0 and two 0.3 builds (issue #59) |
| `scripts/record-sclient*.sh` | How the recorded `s_client` outputs in `modules/dvt/internal/engine/testdata/sclient/` were made |

Positive controls with an independent reference (DVT-SRS-165): every probe's
group equals the group the peer itself recorded for that connection, probe
by probe, including the identity probe:

| Peer | Reference | Probe groups = peer log |
|---|---|---|
| Go `fakepeer`, hybrid only (X25519MLKEM768, SecP384r1MLKEM1024) | `ConnectionState().CurveID` | X25519MLKEM768, X25519MLKEM768, SecP384r1MLKEM1024, X25519MLKEM768 (classical refused) |
| Go, classical only (X25519, P-384) | same | x25519 ×3 (pq and cnsa refused) |
| Go 1.26 default | same | X25519MLKEM768, x25519, X25519MLKEM768, SecP384r1MLKEM1024, X25519MLKEM768 |
| Go, SecP384r1MLKEM1024 only | same | SecP384r1MLKEM1024 ×2 (default and classical refused) |
| OpenSSL 3.5 `s_server` default | `-trace` ServerHello key share | X25519MLKEM768, x25519, X25519MLKEM768, X25519MLKEM768 (cnsa refused) |
| `s_server -groups X25519MLKEM768:SecP384r1MLKEM1024` | same | X25519MLKEM768, X25519MLKEM768, SecP384r1MLKEM1024, X25519MLKEM768 |
| `s_server -groups SecP384r1MLKEM1024` | same | SecP384r1MLKEM1024 ×2 |
| `s_server -groups ffdhe8192` (refuses every offer) | same | none; `pq-required` fails with "refused, not credited" |
| Go DICOMweb peer over https | `CurveID` | X25519MLKEM768 ×3; **0 HTTP requests** received, token never used |

Level verdicts (DVT-SRS-168 acceptance criteria): classical-only peer fails
`pq-preferred`; default OpenSSL 3.5 peer fails `pq-required` (accepts
classical) and `cnsa` (no SecP384r1MLKEM1024); a peer that refuses every
handshake fails `pq-required` (refusal not credited); hybrid-only peer
passes `pq-required`; SecP384r1MLKEM1024 peer passes `cnsa`. Certificates
(DVT-SRS-167): P-256, RSA-2048, Ed25519 leaves and a P-256 intermediate are
flagged and fail `no-flagged`; P-384 and RSA-3072 pass; P-384 with SHA-384
passes `certificates: cnsa`, the P-256 intermediate chain fails it. A
mutual-TLS peer sees the configured client certificate in every probe and
no data after the handshake.

## Findings during the card

1. **`s_client` prints a group even when verification failed** (host-name
   mismatch, untrusted chain): exit 1 with `Negotiated TLS1.3 group:` and a
   `New, TLSv1.3` line. The parser checks the verification result first;
   such a probe is a TLS problem and its group is never used (recorded
   fixtures `hostname-mismatch`, `verify-failed-group-shown`).
2. **The `New,` line names the cipher's version, not the session's**
   (`New, SSLv3, Cipher is AES128-SHA` in a TLS 1.2 session). Found by the
   identity probe against DCMTK's AES-profile peer in the first comparison
   runs (`first-run/`), where it gave "not determined (engine: s_client
   output not recognised …)": safe, but wrong. Fixed: version from the
   `Protocol:` line, static-RSA suites recorded as `RSA` (classical); two
   new recorded fixtures. The final run shows `TLSv1.2 RSA classical`.
3. **Session secrets in `s_client` output**: TLS 1.2 prints `Master-Key`,
   TLS 1.3 tickets print `Resumption PSK`. The worker strips them; Go
   discards any output that still holds one (`TestPQProbeWorkerContract`).
4. **Intermittent v0.1 `reject` result against LibreDCM** (issue #59): the
   first comparison run showed one difference (reported as two lines, the
   step and the run verdict): `reject-wrong-called-ae`
   passed on 0.2.0 and failed on the 0.3 build ("no association rejection
   received"), although LibreDCM logged the rejection. Repeated 12 times per
   image: 0.2.0 failed 2/12, the L4b build 1/12, this build 2/12. It is an
   existing intermittent false fail (never a false pass), not caused by
   0.3; the second and final comparison runs show 0 differences. Needs a
   decision where to fix it (issue #59).

## Deviations and notes

- Engine tests at one point ran against the live work tree while the
  mutation script was editing it; that run was stopped and discarded, and
  every later test run used a snapshot of the tree. The rule is now in the
  project skill.
- The comparison script copied from L4b first lacked `secret-check.py`
  (run 1 reports "secret check exit 2"); the script was copied and the
  secret check ran in runs 2 and 3.
- Three v0.2 engine tests counted the peer's connections; every run against
  a TLS target now ends with the identity probe, so those tests now leave
  out the last connection after checking that it carried no data
  (`stepConns` in `assoc_engines_test.go`). No v0.2 expectation changed.
- `TestPQProbe*` engine tests use the image's own `openssl` 3.5.10 for the
  `s_server` peers; the classical OpenSSL 3.0 peer and the bundled audit
  plan come with card L4f.
- The tested images and this evidence were made from a snapshot of the
  uncommitted work tree. Before committing, every non-doc file of the
  snapshot was compared with the work tree (`cmp`, no differences). The
  image-equivalence check against a rebuild from the commit
  (`07-image-equivalence.log`, as in card L4b) is **still open**: the
  rebuild exists (`libre/dvt:0.3.0-dev-pq-verify`), but the hash
  comparison command waited for an approval that did not come in time,
  so it did not run. It runs before the push.
