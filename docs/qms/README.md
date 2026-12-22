# Libre RWS quality system and design files

Libre RWS is developed as a future FDA-regulated medical device: the Libre RWS
PACS (21 CFR 892.2050, product code LLZ, Class II), with LibreDCM as its
archive component. LibreDCM on its own is a non-device software function
(FD&C Act §520(o)(1)(D)), but it is developed under this quality system so
its design file can support the system's 510(k).

> **Status: DRAFT.** Nothing here is approved yet. The QMS takes effect at
> the declared baseline release once the roles in `SDP.md` §9 are filled.

## Company procedures (`docs/qms/`)

| Document | Status |
|---|---|
| [SDP.md](SDP.md): software development plan, change workflow, rules for AI agents | Draft |
| [release-checklist.md](release-checklist.md): release / design transfer | Draft |
| [quality-manual.md](quality-manual.md): scope, quality policy, roles, process map, ISO 13485/QMSR cross-reference | Draft for approval (2026-11-10) |
| [sop-dev-qms-0001-document-record-control.md](sop-dev-qms-0001-document-record-control.md) with [validation/part11-github-drive.md](validation/part11-github-drive.md) (VAL-0001, executed) | Draft for approval (2026-11-10) |
| Other SOPs (design control, risk management, CAPA, complaints/MDR, supplier control, training, audits and management review, labeling/UDI, cybersecurity, tool validation) | See the procedure index in the quality manual §7.1 |
| [sop-dev-qms-0010-vulnerability-management.md](sop-dev-qms-0010-vulnerability-management.md) | Draft; mailbox, response times, ISAO and support policy need approval |
| [sop-dev-qms-0011-tool-validation.md](sop-dev-qms-0011-tool-validation.md) and [tool-validation/README.md](tool-validation/README.md) (executed 2026-11-10) | Draft for approval |
| [wi-001-development-process.md](wi-001-development-process.md): QMS-WI-001, how Libre RWS software is developed (change loop, release, signatures, record locations, standards); training material | Draft for approval (2026-12-18, issue #92) |
| [uid-registry.md](uid-registry.md): DICOM UID root `1.3.6.1.4.1.67686`, layout and allocation log (QMS-REG-001) | Layout approved 2026-11-17 (issue #30); text draft for approval |

## Design files (`docs/dhf/<module>/`)

### LibreDCM (`docs/dhf/libredcm/`)

| Document | Status |
|---|---|
| [gap-assessment.md](../dhf/libredcm/gap-assessment.md) | Done 2026-11-09 |
| [SRS.md](../dhf/libredcm/SRS.md) | Retrospective draft |
| [risk-management.md](../dhf/libredcm/risk-management.md): plan, hazard analysis with initial/residual risk, report | Draft for approval (2026-11-10); residual risk not yet acceptable overall (HAZ-013) |
| [cybersecurity.md](../dhf/libredcm/cybersecurity.md): security architecture views, scored threat model, SAST, fuzzing record | Draft for approval (2026-11-10) |
| [soup.md](../dhf/libredcm/soup.md) | Generated, draft evaluation |
| [manual-verification.md](../dhf/libredcm/manual-verification.md) | Pre-QMS evidence only |
| [generated/trace-matrix.md](../dhf/libredcm/generated/trace-matrix.md) | Generated |
| [generated/sbom.cdx.json](../dhf/libredcm/generated/sbom.cdx.json) | Generated |
| [intended-use.md](../dhf/libredcm/intended-use.md): intended use, limitations, users, use specification, user needs | Draft for approval (2026-11-10) |
| [anomalies.md](../dhf/libredcm/anomalies.md): known anomalies with safety impact | Draft, living list (2026-11-10) |
| [architecture.md](../dhf/libredcm/architecture.md): software items, interfaces, data flows, SOUP, topologies, segregation | Draft (2026-11-10), verified against the import graph |
| [detailed-design.md](../dhf/libredcm/detailed-design.md): class-C-depth units (store path, index/patient association, pixel-data integrity) | Draft for approval (2026-11-10) |
| DICOM Conformance Statement | Not started |

### Libre WT, future modules

Not started. Each module gets its own `docs/dhf/<module>/` with the same
documents and its own requirement prefix.

## Tools

```sh
python3 scripts/qms/trace.py --write     # trace matrix; --check fails on gaps
python3 scripts/qms/needs.py             # every requirement serves a user need
python3 scripts/qms/mdlinks.py           # relative Markdown links resolve
python3 scripts/qms/part11_check.py      # GitHub settings vs. the Part 11 validation (needs gh)
python3 scripts/qms/soup.py              # SOUP list from go.mod + SBOM
# SBOM and vulnerability scan (dev machine has no host Go; rws-go runs Go in Docker)
rws-go run github.com/CycloneDX/cyclonedx-gomod/cmd/cyclonedx-gomod@v1.12.0 mod -licenses -json -output docs/dhf/libredcm/generated/sbom.cdx.json .
rws-go run golang.org/x/vuln/cmd/govulncheck@v1.9.0 ./...
```

CI (`.github/workflows/qms.yml`) runs vet, race tests, govulncheck, the SBOM
and the trace check on every pull request.
