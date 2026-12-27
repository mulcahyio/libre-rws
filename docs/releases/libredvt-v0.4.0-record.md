# LibreDVT 0.4.0 release record

**DRAFT, not a release.** Prepared 2026-12-27 by Claude from the
[release checklist](../qms/release-checklist.md) for the scope of decision-log
entry 79. Nothing is tagged, built or approved. A tick means done and checked;
"early" means checked on `master` `8b89ff9` and to be repeated on the release
commit. **P** marks what only Patrick Mulcahy can do.

**Scope:** the `mwl` and `mpps` steps, test IDs, the corrected post-quantum and
client-certificate checks, the conformance statement. Storage Commitment, the
modality and PACS/RIS emulators and certificate management: 0.5.

## Decide first

- [ ] **P** Fix the remaining false pass of `tls_pq` before the release
  candidate, or release with it as a stated limit (see *Open anomalies*). A fix
  changes the code, so it comes before the validation below.

## Before tagging

- [x] **P** Wording of the scope split and its merge approved (2026-12-27,
  decision-log entry 80, PR #126)
- [ ] SRS, architecture, risk file, cybersecurity file and SOUP list current.
  Left: the v0.4 residual-risk statement (`risk-management.md`), written with
  the validation results
- [ ] `trace.py`, `needs.py`: early, with the split: 144 of 144 active LibreDVT
  requirements verified, every requirement traced to a user need
- [ ] `govulncheck ./...`: early, CI run 52151984049: no vulnerabilities found
- [ ] SBOM of the release build
- [ ] CBOM: early, 0 problems; attach `cbom-libredvt.cdx.json`
- [ ] Open anomalies reviewed, each with a safety assessment (table below;
  **P** accepts them)
- [ ] Base images pinned by digest: yes for `Dockerfile.dvt`; record the Go
  version of the release build
- [ ] Watch items (entry 44) re-checked on the release day. First look on
  2026-12-27, from web search, not from the publishers' own status pages:
  - Supplement 254: no sign of a final text; in June 2026 it was being
    prepared for public comment. The minutes call it "Digital Signature and
    Media Storage Security Update", while entry 44 follows it for TLS: check
    that the number is still the right one.
  - `draft-ietf-tls-mlkem`: approved by the IESG in September 2026, then
    reported on hold at the RFC Editor. Not an RFC.
  - CISA minimum elements for a CBOM: not published; expected by March 2027.

## Verification of the exact build

- [ ] Tool validation (SOP-DEV-QMS-0011, high risk) of image `0.4.0-rc.1`, as
  for 0.3 ([evidence](../dhf/libredvt/evidence/v0.3-rc/README.md)): engine
  tests, all mutation scripts, every plan bundled with 0.3.0 against the
  released 0.3.0, wire cross-checks for `tls_pq`, `mwl` and `mpps`, and the
  search for secrets. The image itself has not been run against dcm4che,
  dcm4chee, DCMTK and Orthanc yet (issue #120)
- [ ] Comparison with 0.3.0: verdicts that differ on purpose (`tls_pq`,
  Java 27, Called AE Title) listed one by one
- [ ] LibreDVT conformance plan against LibreDCM, and LibreDVT's engine
  positive controls
- [ ] Image built from the tag, digest recorded; `make vet test` on the tag
- [ ] Not applicable, LibreDCM only: PostgreSQL and S3 suites, cluster
  failover, NATS outage, installer upgrade
- [ ] Test report written; **P** signs it

## Review and release

- [ ] **P** Design review with a reviewer independent of the work; minutes
- [ ] Release notes, CHANGELOG section 0.4.0, security notes. The conformance
  statement is version 0.4 (approved, entry 80)
- [ ] `libredvt version` shows 0.4.0; associations show `LIBREDVT_0_4`
- [ ] `SHA256SUMS` over every asset, source archive included
- [ ] **P** Tag `libredvt-v0.4.0` and `SHA256SUMS` signed
  (`release-sign.sh tag`, `sums`)
- [ ] Both signatures checked, output saved here
- [ ] **P** Signed tag pushed. GitHub release with SBOM, CBOM, `SHA256SUMS`,
  signatures and this record
- [ ] Downloaded assets checked again
- [ ] **P** This record approved (signature)

## After release

- [ ] Artifacts archived
- [ ] Vault note updated

## Open anomalies

The assessments are proposals. LibreDVT is not a medical device; "effect" is
the effect on a test result.

| Issue | What | In 0.3.0 | Effect | Proposal |
|---|---|---|---|---|
| [#120](https://github.com/mulcahyio/libre-rws/issues/120) | `tls_pq` can pass at `pq-required` and `cnsa` although the server accepts classical key exchange: brainpool groups, a server that needs a key share for X448 or a finite-field group, or a group on TLS 1.2 only that LibreDVT does not offer | yes, and more cases | **False pass** (DVT-HAZ-011) | Fix before the release candidate |
| #120 | LibreDVT cannot connect to a target that accepts only SecP384r1MLKEM1024 | yes | Fails, never passes | Release with it; documented |
| #120 | `cnsa` fails wrongly against LibreDCM at `tls_policy: cnsa` | yes | Wrong failure | Release with it; documented |
| [#103](https://github.com/mulcahyio/libre-rws/issues/103) | A client key in OpenSSL's default ML-DSA format is refused with a misleading message | yes | Fails before connecting | Release with it; name it in the release notes |

Size of the #120 fix, tried on OpenSSL 3.5.9 with test servers on 2026-12-27:
a longer group list in the `tls12` offer finds brainpool and X448 on TLS 1.2,
and an offer with brainpool and X448 key shares finds both on TLS 1.3. OpenSSL
sends at most four key shares at once, so TLS 1.3 needs two or three more
probes at these two levels. No new library. It changes DVT-SRS-174 and -189 and
needs their tests, mutants and the real-server runs again.
