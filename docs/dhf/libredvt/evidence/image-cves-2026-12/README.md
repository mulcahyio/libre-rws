# Evidence: LibreDVT image security fixes (issue #42)

**DRAFT for approval.** Written 2026-12-01 by Hermes (Claude). Human review
required. Re-validation of LibreDVT after a base-image change
(QMS-SOP-011; re-validation trigger in `docs/qms/tool-validation/README.md`,
section *LibreDVT 0.2 release candidate*). The vulnerability intake record is
in `docs/dhf/libredvt/cybersecurity.md` (*Vulnerability intake: base image OS
packages*).

Change under test: branch `fix/dvt-image-cves`, commit `dafec14` (the only
change under `modules/` and `deploy/`: `Dockerfile.dvt` and
`modules/dvt/cmd/libredvt/arch_test.go`). The engine tests and images were
built from `dafec14` with a clean tree; the system run from `685c28b`, which
only adds `scripts/system-run.sh` and `scripts/summarize.py` here.

- Base image: `python:3.12-slim-bookworm@sha256:935c3c5b12357a7e10caa9c1e6ca5692344d97cf229832ef584be2cec9fc03df`
  → `@sha256:44cf1793efa7c7a476bb0f2cff81443f4a072c90c1cb127e2924933daa3e8c64`
  (upstream build 2026-11-24, Debian 12.15, Python 3.12.16 in both).
- Added: `apt-get install --only-upgrade` of libpam0g, libpam-modules,
  libpam-modules-bin, libpam-runtime 1.5.2-6+deb12u3, libzstd1
  1.5.4+dfsg2-5+deb12u1, zlib1g 1:1.2.13.dfsg-1+deb12u1, exactly these
  versions (`bookworm-security`). The new upstream digest alone still has the
  vulnerable versions (checked with `dpkg-query`, 2026-12-01).
- Unchanged: engines and Python packages (`modules/dvt/worker/requirements.txt`),
  Go modules (`go.mod`, `go.sum`), the DICOM standard edition (2026d).

| File | What it shows |
|---|---|
| `01-trivy-before.log` | `scripts/trivy.sh` (Trivy 0.76.2, image digest and flags as in `.github/workflows/qms.yml`) on the image built from the base branch (`libre/dvt:ci-old`): 6 HIGH, exit 1, the same six findings as CI run 46674457769. This is also Trivy's positive control for this change. Same run: `libre/dcm:ci` 0, exit 0; `libre/wt:ci` 0, exit 0 |
| `02-engine-tests.log` | `docker build --no-cache -f deploy/docker/Dockerfile.dvt --target test` at `dafec14`: `go test -v -tags engines ./modules/dvt/...` with the real engines on the new base: 10 packages ok, 122 distinct tests passed (195 PASS lines with subtests), 0 failed, 0 skipped, exit 0. Same counts as the release-candidate run (`../v0.2-rc/02-engine-tests.log`) |
| `04-image-and-trivy-after.log` | `scripts/gate-dvt-image.sh`: the runtime image build (exit 0), the offline check of the CI job (`validate` with `--network none`: pass with the three known warnings, exit 0), the installed package versions (all six at the fixed versions; OpenSSL 3.0.22, zlib 1.2.13), then Trivy on `libre/dvt:ci`, `libre/dcm:ci`, `libre/wt:ci`: 0 findings, exit 0 each |
| `03-system-run.log`, `system-run/` | `scripts/system-run.sh`: the v0.2 release-candidate system run repeated unchanged on the new image (`libre/dvt:ci`) and `libre/dcm:ci` from this branch: LibreDCM TLS and plain, Orthanc + DICOMweb over HTTPS with a bearer token, DCMTK 3.6.7 in four set-ups, DCMTK `echoscu`, sample audit. **26 of 26 checks as expected**; secret check 0 leaks in 56 artefacts. `summarize.py` is a byte-identical copy of `../v0.2-rc/scripts/summarize.py` (expectations written for the release candidate) |
| `05-apt-pin-mutation.log` | `scripts/mut.sh`: mutation check of the new part of `TestImageIsPinnedNonRootAndOffline` (DVT-SRS-065). Baseline pass; 6 of 6 mutants killed (unpinned first, middle and last package, `apt-get -y upgrade`, `apt-get dist-upgrade`, an extra unpinned package); Dockerfile restored byte for byte |
| `scripts/` | the scripts above (they use a local scratch folder for working files) |

## Conclusion

The rebuilt LibreDVT image has no fixed HIGH or CRITICAL OS vulnerability
(Trivy exit 0 with the CI settings), and its behaviour is unchanged: every
real-engine test and every system-run check gave the same result as for the
release candidate. Fit for its v0.2 intended use, pending Patrick Mulcahy's
review.
