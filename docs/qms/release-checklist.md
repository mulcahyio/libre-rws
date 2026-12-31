# Release checklist (design transfer)

Copy this list into the release record `docs/releases/<version>-record.md`
and tick each item. A release without a complete record is not a release.

## Before tagging
- [ ] All PRs in the milestone merged; each has a linked issue and a filled-in template
- [ ] SRS, architecture, risk file, cybersecurity file and SOUP list current
- [ ] `python3 scripts/qms/trace.py --check`: every non-retired requirement verified by at least one test (or a documented manual test)
- [ ] `govulncheck ./...`: no unassessed findings; each finding documented with exploitability and patient-safety impact
- [ ] SBOM generated for the release build (`sbom.cdx.json`)
- [ ] CBOM: `python3 scripts/qms/cbom.py --check --write cbom` passes on the release commit; the product's `cbom-<product>.cdx.json` is attached next to the SBOM; any new Flagged-uses row since the last release has its risk assessment (SDP §4.2 rule 7)
- [ ] LibreDVT releases: [known-risks document](../../modules/dvt/KNOWN-RISKS.md) reviewed against the anomaly list, the residual-risk statement and the vulnerability scan of this release; its version line names this release (the image build checks this, DVT-SRS-283); risk levels approved
- [ ] Unresolved anomaly list reviewed; each open anomaly has a safety impact assessment and none is unacceptable
- [ ] Base image pinned by digest; Go toolchain version recorded
- [ ] LibreDVT releases: post-quantum watch items re-checked and the result written in the record (LibreDVT decision log entry 44): DICOM Supplement 254 status, draft-ietf-tls-mlkem status, CISA CBOM minimum elements

## Verification of the exact build
- [ ] Container image built from the tag; image digest recorded
- [ ] Builds that run tests kept their full log (never `docker build -q`)
- [ ] Image of every release candidate and of the release saved (`docker save`) with its SHA-256, before the machine or CI runner that built it is gone
- [ ] CI results used as evidence committed the same day (GitHub deletes CI artifacts after 90 days)
- [ ] `make vet test` and `make test-postgres` (and S3 suite) pass on the tag; logs archived
- [ ] System tests: DCMTK conformance and LibreDVT conformance plan, both passing (incl. JPEG, JPEG 2000, RLE, JPEG-LS); LibreDVT engine positive controls pass, cluster failover, NATS outage, installer upgrade from previous release (Linux and Windows)
- [ ] Signed test report written

## Review and release
- [ ] External Design Review held (human reviewer from outside Libre Systems, SOP-DEV-QMS-0002 §6.1); minutes recorded. Without such a reviewer: interim review held and recorded, absence stated (§6.2). An Internal Design Review (AI) doesn't tick this item
- [ ] Release notes, CHANGELOG, INSTALL, DICOM Conformance Statement and security notes updated
- [ ] Labeling: version and (after clearance) UDI shown by `-version` and the admin `/version` endpoint
- [ ] `SHA256SUMS` lists every release asset, including the source archive (`git archive` of the tag)
- [ ] Tag signed with `scripts/qms/release-sign.sh tag` (hybrid ML-DSA-44+Ed25519 key) and `SHA256SUMS` signed with `scripts/qms/release-sign.sh sums` (hybrid and RSA-3072), by the key holder only ([release signing](release-signing/README.md))
- [ ] Both checked with `scripts/qms/release-verify-signatures.sh` (`tag` and `sums`), output saved in the release record
- [ ] Signed tag pushed; GitHub release with SBOM, `SHA256SUMS`, both `.sig` files and release record attached
- [ ] Downloaded assets checked again: `release-verify-signatures.sh sums` and `sha256sum -c SHA256SUMS`
- [ ] Release record approved (signature) by QA

## After release
- [ ] Artifacts archived (image digest, binaries, SBOM, record) as the device master record
- [ ] Offline mirror made and logged in the [records index](records-index.md): repository, issues and pull requests, export of Drive `LibreRWS/QMS` (SOP-DEV-QMS-0001 §7.3)
- [ ] Vault project note updated with a handoff
