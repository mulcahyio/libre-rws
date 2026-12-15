# Card L1: CBOM and flagged-algorithm check: validation evidence (issue #79)

Tool validation of `scripts/qms/cbom.py` under QMS-SOP-011, and the first
CBOMs. Recorded 2026-12-15 on branch `feat/cbom-l1` (from master `522dbe9`).
Written by Hermes (Claude). Patrick Mulcahy approves.

**Risk: high.** A check that passed silently would let a new P-256, X25519-only,
Ed25519 or other flagged use into a product unnoticed, which is what SDP
§4.2 rule 7 forbids.

## Results

| File | What | Result |
|---|---|---|
| `01-tests.log` | `python3 -m unittest -v scripts/qms/test_qms_tools.py` | 36 tests OK, 10 of them for `cbom.py`. The CBOM tests: clean inventory passes and `--write` gives identical CycloneDX 1.6 output twice; nine flagged forms each fail at the right file and line; allowed forms (RSA-3072, X25519MLKEM768) pass; test files and comments are ignored; an undeclared import fails; stale rows fail; a flagged use on an `approved` asset fails; an asset's products must match where it is used; the Python worker is scanned; `--write` writes nothing when the check fails |
| `02-mutation.log` | `mutation-cbom.py`: 16 mutants, each removing one control | 16 killed, 0 survived, 0 invalid; `cbom.py` restored byte-identical |
| `03-repo-check.log`, `cbom/` | `cbom.py --check --write` on the real tree | 20 assets, 23 packages with crypto imports, 11 accepted flagged uses, 0 problems. CBOMs: LibreDCM 14 assets, Libre WT 12, LibreDVT 17, LibreKey 3 |
| `04-schema.log` | Independent check: `cyclonedx-cli validate --input-version v1_6 --fail-on-errors` (OWASP CycloneDX CLI, image digest in the log) on all four CBOMs, plus a negative control with an invalid `assetType` | 4 of 4 valid; the negative control is rejected (exit 1) |
| `05-real-positive-controls.log` | One realistic regression at a time on a snapshot of the real tree, each reverted | All six fail with file and line: `-gen-cert` RSA-3072 → 2048, P-384 → P-256; gateway pinned to X25519; Libre WT minimum TLS 1.1; worker hashing with SHA-1; a new `crypto/md5` import in Libre WT |
| `06-gate.log` | `cbom.py --check`, trace and needs (3 modules), link check with a negative control, `dcs.py`, QMS tool tests, `qms.yml` parses | all exit 0; the link check reports 1 broken link with the SDP link broken on purpose, 0 after restoring |

## What the check does not see (residual)

- **Algorithms chosen by defaults or by a library rather than written in
  our code.** An example is Go's default TLS group list, which keeps X25519
  and P-256 as a fallback. These are declared by hand as assets (A06/A07),
  and the SBOM covers dependencies. A Go or library update that changes a
  default is caught by review of the release notes, not by this check.
- **Indirect forms.** Examples are an algorithm name built at run time or
  read from configuration, or a renamed import (`import e "crypto/ed25519"`
  is still inventoried as an import, but its uses are not matched).
  Reviewers keep SDP §4.2 in mind; gosec and code review remain the other
  controls.
- **Test code.** `*_test.go` and `testdata/` are not product code and are
  skipped on purpose.
