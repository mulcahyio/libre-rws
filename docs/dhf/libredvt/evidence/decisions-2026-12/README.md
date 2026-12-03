# Evidence: Patrick Mulcahy's decisions of 2026-12-01 and the development-build name (issue #44)

Written by Hermes (Claude), 2026-12-01, for issue #44 (Kanban card
t_903c499f). Code commit under test: `d6e4399` (branch
`chore/decisions-2026-12`). Later commits on the branch change documents
and evidence only.

## What changed

Decision 2 of status report DVT-MSR-2026-11-adhoc-1026 (approved
alternative, recorded in [`../../decision-log.md`](../../decision-log.md)):
a build without a release version sends the Implementation Version Name
`<NAME>_DEV` instead of `<NAME>_0_0`. The Implementation Class UID stays
`1.3.6.1.4.1.67686.1.<p>.1.0.0`. Released builds still send
`<NAME>_<major>_<minor>`.

- `platform/dicomuid`: `Released(version)`; `Implementation` returns
  `<NAME>_DEV` for every version that is not released (not
  `MAJOR.MINOR[...]`, a part above 999, or 0.0).
- LibreDCM: `buildinfo.Implementation()` is the one source of truth;
  `dcm` takes its values from it (DCM-SRS-102, replaces DCM-SRS-098).
- LibreDVT: its own copy of the rule (it must not share code with
  LibreDCM, DVT-SRS-080) gives `LIBREDVT_DEV` (DVT-SRS-158, replaces
  DVT-SRS-082). The Implementation Class UID for development builds was
  kept as `…0.0`; nothing depended on a different value.

## Files

| File | What it shows |
|---|---|
| [`../decisions-2026-12-01.txt`](../decisions-2026-12-01.txt) | Plain-text copy of Patrick's answers (Google Doc `105SeQ3hOAHBQeHPIZ_1NC2hrXDQPKRECYsxDBy0_gpo`, last edited 2026-12-01 09:55 EST). Line endings normalised to LF; text unchanged |
| `01-mutation-check.log` | `scripts/mutate-dec.py`: 10 mutants (M1–M6 shared/LibreDCM: dev suffix back to `_0_0`, 0.0.x counted as released, dev branch skipped, releases forced to the dev name, wrong product in `buildinfo`, build version ignored; D1–D4 LibreDVT: the same ideas plus the worker arguments ignoring the build version). Every mutant builds; **10 of 10 killed**; source restored clean |
| `02-engine-tests.log` | `scripts/engine-tests.sh`: LibreDVT test stage (`go test -v -tags engines ./modules/dvt/...` with the real engines): 10 packages ok, 122 distinct tests passed (195 PASS lines with subtests), 0 failed, 0 skipped, exit 0. Same counts as the release candidate |
| `02b-image-offline.log` | LibreDVT image built with `VERSION=ci`; offline `validate` check (no network) exit 0 |
| `03-wire-check.log` and `03-*.log` | `scripts/wire-check.sh`, DCMTK 3.6.7 as the independent peer. LibreDCM `VERSION=ci` announced `1.3.6.1.4.1.67686.1.1.1.0.0` / `LIBREDCM_DEV` and `VERSION=0.2.0` announced `…1.1.1.0.2` / `LIBREDCM_0_2` in the A-ASSOCIATE-AC (`echoscu -d`); LibreDVT `VERSION=ci` announced `1.3.6.1.4.1.67686.1.3.1.0.0` / `LIBREDVT_DEV` in its A-ASSOCIATE-RQ (`storescp -d`). No `_0_0` name in the development-build logs. Negative control: the check rejects the release log for the development expectation. Expectations were written in the script before the run, from `docs/qms/uid-registry.md` §4 |
| `scripts/` | The scripts above and the echo plan |
| `04-local-gate.log` | Full local gate on `d0cbf9b`: fmt (0 files), vet and vet with `official` tags exit 0, race tests 26 packages ok / 0 FAIL, third-party fork tests ok, official-tag tests 23 packages ok / 0 FAIL, gosec v2.30.0 exit 0, govulncheck v1.9.0 exit 0 (no called vulnerabilities), trace checks LibreDCM 71/71, LibreDVT 93/93, Libre WT 37/37 active requirements verified, needs checks 0 untraced and 0 retired citations, mdlinks 84 files 0 broken, dcs.py 0 problems, QMS tool tests 26 OK, `bash -n` on the evidence scripts |

The pull request reports the GitHub CI result.

## Not re-run

Recorded evidence from earlier cards (for example the release-candidate
system run and the sample audit) still shows `LIBREDCM_0_0`; it was made
before this change and is not edited (decision 26).
