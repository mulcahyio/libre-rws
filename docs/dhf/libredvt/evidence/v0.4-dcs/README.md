# Evidence: LibreDVT DICOM Conformance Statement

**DRAFT for approval.** Recorded 2026-12-27 by Claude, for
[dicom-conformance-statement.md](../../dicom-conformance-statement.md).

| File | What it shows |
|---|---|
| `peer.log` | What LibreDVT sent and answered, read by a recorder with its own PDU parser: `echo`, `reject`, `associate`, `mwl`, `store`, `find`, `move`, `mpps`, and the request headers of QIDO-RS, STOW-RS and WADO-RS. During the first C-MOVE the peer also probes LibreDVT's Storage SCP |
| `facts.md` | SOP classes, transfer syntaxes and TLS suites, printed by the libraries in the image |
| `scripts/` | `peer.py` (recorder and test SCP), the plans and targets, `facts.py`, and `build.py`, which puts the tables into the statement (`--check` compares them) |

LibreDVT was an image built from `3cb112d` as version `0.4.0-dev-3cb112d`. The
product code is the same as on `master` at `def71e4`. pynetdicom 3.0.4,
pydicom 3.0.2, OpenSSL 3.5.9; the release image has a later OpenSSL 3.5
version. Files sent: `CT_small.dcm`, `MR_small.dcm` and `JPEG2000.dcm`, the
public test files of pydicom.

All eight DIMSE steps passed. The `stow` and `wado` steps failed as expected:
the small HTTP server only records requests and answers 204.

**Limits.** The test SCP behind the recorder uses pynetdicom, as LibreDVT does;
only the recorder is independent. Not recorded here: TLS connections, C-CANCEL,
`tls_reject`, `tls_pq`, and the DISCONTINUED clean-up. For those the statement
relies on the code and on the evidence of the features themselves.
