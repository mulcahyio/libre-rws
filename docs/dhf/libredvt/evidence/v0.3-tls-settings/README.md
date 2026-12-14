# Evidence: LibreDVT 0.3 per-target TLS settings (card L4d, issue #65)

**DRAFT for approval.** Written 2026-12-14 by Hermes (Claude). Requirements
DVT-SRS-175, -176, -177 (SRS §15, Draft until the 0.3 tool validation, card
L4g). Decisions 13–15 and decision log entry 32. Tool hazards DVT-HAZ-006
(a weak connection or a missing check must never look clean), DVT-HAZ-004,
DVT-HAZ-013 (comparison with the released version).

## What was built

| Setting (target `tls` block) | Default | Effect |
|---|---|---|
| `legacy_ciphers: refuse \| allow` | `refuse` (v0.2 offer, unchanged) | `allow` adds RSA key-transport TLS 1.2 suites (no forward secrecy) to that target's offer only. Every step whose own connection used one gets a warning naming the suite (v0.2 steps: assertion `tls.forward_secrecy`, outcome `warn`; v0.1 steps: a "warning: legacy cipher suite" message and verdict pass with warnings). Under `refuse` such a connection is an engine error |
| `old_version_probes: allowed \| refused` | `allowed` | `refused`: a `tls_reject` step in mode `tls_version` sends nothing and fails with "old-version probes disabled for this target … not tested" |
| `move_client_cert: required \| optional` | `required` | unchanged (already per target since v0.2, decision 14); now shown in every report |

Every run against a TLS target records `tls_settings` and
`handshake_failures` (each failed handshake of a connection meant to
succeed: target, called AE title or base URL, host:port, error class,
detail, what LibreDVT offered). HTML (card "TLS settings and failed
handshakes"), JUnit (`tls_settings`, `tls.handshake_failure.N`), CLI and
JSON show both.

Correction made while starting: DVT-SRS-175 said v0.2 offers "only
forward-secret AEAD suites". The worker's v0.2 offer (Python's default
list, measured in the image) is forward-secret ECDHE/DHE suites with
AES-GCM, ChaCha20-Poly1305 **and AES-CBC-SHA256/384**. `refuse` keeps that
list exactly; the requirement text was corrected.

## Results

| File | What it shows |
|---|---|
| `01-engine-tests.log` | Engine-test stage of the image (real worker, real peers): **155 distinct tests passed, 0 failed** (145 before this card), including `TestRealLegacyCiphers` and `TestRealOldVersionProbesRefused` |
| `03-mutation.log`, `scripts/mutation-tls.py` | 20 mutants of the suite classification, both setting rules, the probe exclusion, the failed-handshake list, the offer text, the engine and worker arguments, the verdict amendment, the reports and the store default: **20 of 20 killed**, none invalid, files restored byte-identical (first run) |
| `04-system-compare.log`, `system-run/` | DVT-SRS-161 comparison, `libre/dvt:0.2.0` vs this build (`sha256:571d504b…`), every bundled plan and the DCMTK/Orthanc cross-checks: **9 runs, 0 differences**, no INFO changes; secret check 0 leaks in 101 artefacts |
| `05-interop-dcmtk-aes.log`, `interop-dcmtk-aes/`, `scripts/interop-dcmtk-aes.sh` | A real legacy device: DCMTK 3.6.7 `storescp +pa` (retired "AES" profile: TLS_RSA_WITH_AES_128_CBC_SHA only, TLS 1.0–1.2), bundled generic DICOM TLS audit plan, three target records differing only in their settings (below) |
| `06-gate.log` | vet (plain, official, engines), race tests of the whole repository, official tests, gosec 0 findings, govulncheck "No vulnerabilities found", trace (DCM 72/72, DVT 93/93), needs, mdlinks, DCS check |
| `07-image-equivalence.log` | the tested image against a rebuild from the commit |

Real legacy device (`05`):

| Target record | Association and echo over TLS | Old-version probes | Failed handshakes listed |
|---|---|---|---|
| default (`refuse`) | fail: "TLS alert SSLV3_ALERT_HANDSHAKE_FAILURE" | run, fail (TLS 1.0 and 1.1 accepted) | 2, by target `dcmtk-aes-default`, called AE `STORESCP`, offer "TLS 1.2 or later, forward-secret suites only" |
| `legacy_ciphers: allow` | **pass with warnings**: TLSv1.2 `AES128-SHA`, the warning names the suite | run, fail (accepted) | 0 |
| plus `old_version_probes: refused` | pass with warnings | fail: "old-version probes disabled for this target … not tested" | 0 |

Positive controls with an independent reference (`TestRealLegacyCiphers`):
a Go peer offering only `TLS_RSA_WITH_AES_128_GCM_SHA256` fails the
handshake under `refuse` (listed with called AE `FAKEPEER`, class `tls`;
the peer saw a failed handshake and no A-ASSOCIATE-RQ) and passes with a
warning under `allow`; the suite in the warning (`AES128-GCM-SHA256`) is
the one the peer recorded (`ConnectionState().CipherSuite`). A modern peer
gives no warning under either setting. `TestRealOldVersionProbesRefused`:
with `refused` a peer that would accept TLS 1.0 sees no connection for the
step; with the default the probe runs and shows TLS 1.0 accepted.

## Notes

- Probe connections (`tls_reject`, `tls_pq`) are not checked for legacy
  suites and are not listed as failed handshakes: their offers and
  refusals are their result. A `tls_reject` probe does get the target's
  `legacy_ciphers` setting, so a legacy-only target allowed to use legacy
  suites is not "refused" for the wrong reason in mode `no_client_cert`.
  The key-exchange probes never get it (their offers are fixed,
  DVT-SRS-165).
- Writing the tests found one bug before commit: after the cipher check
  amended a step's evidence, the old "verdict pass" summary line stayed in
  the messages of an `associate` step, because that step adds its TLS
  notes after the summary. `AmendEvidence` now finds the line wherever it
  is (mutant M17 covers it).
- The interop was run twice: once on an earlier build of the same code,
  then on the final image; the log is the final run.
- The engine tests, the comparison and the interop used images built from
  a snapshot of the uncommitted tree; `07-image-equivalence.log` compares
  the tested image with a rebuild from the commit.
- In the CLI step table a v0.1 step that passed with a warning still shows
  status `passed` (as v0.2 steps with warnings always have); the warning is
  in its message, the run verdict is "pass with warnings", and HTML and
  JUnit show the verdict.
