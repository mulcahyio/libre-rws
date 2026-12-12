# Evidence: LibreDVT 0.3 card L4b — worker on Debian trixie / OpenSSL 3.5

**DRAFT for approval.** Written 2026-12-12 by Hermes (Claude) for issue
[#54](https://github.com/mulcahyio/libre-rws/issues/54) (Kanban `libre-pqc`
card L4b). Human review required. Requirements: DVT-SRS-160 (part: the
OpenSSL self-check; the engine-error rule for post-quantum steps comes with
those steps in card L4c) and DVT-SRS-161 (no verdict drift). Hazard:
DVT-HAZ-013. Design: architecture §8.1, `v0.3-plan.md`.

## What changed

- `deploy/docker/Dockerfile.dvt`: worker base `python:3.12-slim-bookworm`
  (OpenSSL 3.0.22) → `python:3.12-slim-trixie@sha256:5b5fe805…` (Debian 13.8,
  Python 3.12.16 as before). `openssl`, `libssl3t64` and
  `openssl-provider-legacy` pinned together to `3.5.10-1~deb13u1`;
  `libzstd1` pinned to its security fix `1.5.7+dfsg-1+deb13u1`; the bookworm
  pins of #42 and #51 removed with the bookworm base.
- Worker `versions` (in every result, DVT-SRS-008) adds `openssl-library`,
  `openssl-tool` and `openssl-tls-groups`; the tool runs with a fixed argument
  vector, no shell, 10 s timeout, 4 KiB output cap.
- New engine test `TestOpenSSLSelfCheck` (`// Verifies: DVT-SRS-160`).

Images: tested `libre/dvt:0.3.0-dev` (`sha256:df3e7b90…`, `LibreDVT
0.3.0-dev`); baseline `libre/dvt:0.2.0` (`sha256:148b5561…`, the released
image). Peers: `libre/dcm:ci` (`sha256:2f7e4973…`, `master` LibreDCM on
go1.26.12), DCMTK 3.6.7 `rws-e2e-dcmtk` (`sha256:a43f0e59…`, bookworm,
OpenSSL 3.0), Orthanc 26.11.1 + DICOMweb (digest-pinned).

## Files

| File | What it shows |
|---|---|
| `01-engine-tests.log` | `docker build -f deploy/docker/Dockerfile.dvt --target test` on trixie: `go test -v -tags engines ./modules/dvt/...` with the real engines: **10 packages ok, 123 distinct tests passed** (196 PASS lines with subtests; 0.2.0-rc.1 had 122 / 195), **0 failed, 0 skipped**, including `TestOpenSSLSelfCheck` |
| `02-compare-controls.log` | `scripts/compare.py` self-test on the v0.2-rc results copied as both sides: identical → exit 0; a flipped assertion outcome, a flipped step status and a dropped assertion → each reported, exit 1 |
| `03-selfcheck-negative-control.log` | `TestOpenSSLSelfCheck` with the engines stage on master's bookworm base: **FAIL** ("OpenSSL 3.0.22 … is older than 3.5"), as it must |
| `04-system-compare.log`, `system-run/` | `scripts/system-compare.sh`: both images run every bundled plan and the DCMTK cross-checks against the same peers and the same synthetic PKI, each pass on freshly started peers; `system-run/compare.md` is the comparison |
| `05-trivy.log` | Trivy 0.76.2 (CI digest) on `libre/dvt:0.3.0-dev`: OS gate 0 findings (exit 0), library scan 0 HIGH/CRITICAL (exit 0) |
| `06-secret-check.log` | `scripts/secret-check.py` on all 101 artefacts with the run's PKI: **0 leaks**; negative control with a planted token and key line: 2 leaks, exit 1 |
| `07-image-equivalence.log` | the tested image vs a rebuild from commit `e838b39`: binary, worker, plans, pip packages, Debian package set and built-in standard all identical (image IDs differ only by non-reproducible apt layers) |
| `mutation/` | `scripts/mutation-all.sh`: every v0.2 mutation check re-run with the trixie test image (results below) |
| `scripts/` | the scripts above |

## Results

**DVT-SRS-161, comparison of 0.2.0 (a) and the trixie build (b).** 9 runs,
**0 differences** in run verdicts, step statuses or assertion outcomes
(156 assertions compared), and no change even in the negotiated TLS
version and cipher of any step:

| Run | Target | Verdict a | Verdict b | Steps passed a / b |
|---|---|---|---|---|
| `rc-libredcm-smoke` | LibreDCM, TLS | pass | pass | 5 / 5 |
| `rc-dicom-tls-audit-libredcm` | LibreDCM, TLS | pass | pass | 5 / 5 |
| `rc-libredcm-conformance-v01` (v0.1 plan) | LibreDCM, plain | pass | pass | 5 / 5 |
| `rc-dicomweb-audit` | Orthanc + DICOMweb, HTTPS, bearer token | pass | pass | 8 / 8 |
| `xc-audit-dcmtk-tls` | DCMTK `+tls` | pass | pass | 5 / 5 |
| `xc-audit-dcmtk-plain` | DCMTK plain | fail (expected) | fail | 2 / 2 |
| `xc-audit-dcmtk-aes` | DCMTK retired AES profile | fail (expected) | fail | 1 / 1 |
| `xc-audit-dcmtk-wrong-host` | DCMTK, wrong-host certificate | fail (expected) | fail | 3 / 3 |
| `sample-dicom-tls-audit` | LibreDCM as `pacs.lab.example` | pass | pass | 5 / 5 |

Independent confirmation from the DCMTK server logs of pass b (not
LibreDVT's own output): the retired AES-profile server logged real
`TLSv1` and `TLSv1.1` handshakes from the 3.5 worker's refusal probes
(decision 15 works on OpenSSL 3.5 against a real peer), "no shared cipher"
for the verified client, "unsupported protocol" / "wrong version number"
on the correct server, and "sslv3 alert bad certificate" on the
wrong-host server. DCMTK `echoscu`: 11 runs, each with the same exit status as in the 0.2.0-rc.1 run (`v0.2-rc/system-run/dcmtk-echoscu-*.log`).

**DVT-SRS-160 (part).** Every result of the trixie build records
`openssl-library: OpenSSL 3.5.10 1 Dec 2026`, `openssl-tool: OpenSSL 3.5.10 1
Dec 2026 (Library: OpenSSL 3.5.10 1 Dec 2026)` and the TLS groups, including
`X25519MLKEM768`, `SecP256r1MLKEM768` and `SecP384r1MLKEM1024`
(`system-run/b-*-run.json`, key `versions`); the 0.2.0 results have none of
these keys.

**Mutation re-run** (`mutation/`, `scripts/mutation-all.sh`, test image
`libre/dvt-test:0.3-trixie` `sha256:c611daac…`, worktree of `aaf4f8a`, worker
mutants with the real engines on OpenSSL 3.5; worktree clean afterwards).
Same results as on 0.2.0-rc.1:

| Card | Log | trixie | 0.2.0-rc.1 |
|---|---|---|---|
| DVT-0.2/2 foundation | `mutation/card2-foundation.log` | 32 of 33 (M18 not applicable, as in 0.2) | 32 of 33 |
| DVT-0.2/3 association and TLS | `mutation/card3-assoc-tls.log` | 23 of 23 | 23 of 23 |
| DVT-0.2/4 DICOMweb | `mutation/card4-dicomweb.log` | 41 of 41 | 41 of 41 |
| DVT-0.2/5 UI, CLI, reports, plans | `mutation/card5-ui.log` | 21 of 21 | 21 of 21 |
| DVT-0.2/6 printable report | `mutation/card6-print.log` | 4 of 4 | 4 of 4 |
| **Total** | | **121 of 121 applicable killed** | 121 of 121 |

The TLS mutants (card 3: expired certificate accepted, host-name check
off, plaintext fallback, …) are still caught with OpenSSL 3.5.

## Deviations

1. **Secret check added after the run.** The v0.2 harness ran its secret
   check inside `summarize.py`, which the comparison harness replaced with
   `compare.py`. The missing check was noticed before anything was pushed;
   `scripts/secret-check.py` (same rule) was written, run on the artefacts
   with the run's PKI (0 leaks) with a negative control, and added to
   `system-compare.sh` for future runs.
2. **Run started before the first commit.** `04-system-compare.log` names
   HEAD `e20c4a9` (`master`) because the branch had no commit yet; the
   image was built from the working tree. `07-image-equivalence.log` shows
   the image content equals a rebuild from the committed tree.
3. **Harness version line.** The first run printed "invalid reference
   format" for the LibreDVT version line (a variable not set at that point);
   fixed in `system-compare.sh`. The versions are in the image list at the
   top of the log and in every `*-run.json`.
4. **Orthanc instance count line** fails ("curl: executable file not found")
   because the Orthanc image has no `curl`; the line is informational and
   inherited unchanged from the v0.2 script. Stored instances are checked by
   the DICOMweb audit itself (STOW/QIDO/WADO assertions).
5. **DCMTK peers stay on bookworm / OpenSSL 3.0** on purpose, so that only
   LibreDVT changes between the passes. A DCMTK built on trixie / OpenSSL 3.5
   is needed for the post-quantum cross-checks and comes with cards L4c/L4g.
