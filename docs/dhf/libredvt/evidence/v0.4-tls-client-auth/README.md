# Evidence: rejected client certificate in `tls_pq` (issue #104)

**DRAFT for approval.** Written 2026-12-26 by Claude. Shows that DVT-SRS-171
and -172 are met. TEST certificates only; no patient data.

These runs were made on a Linux machine without Docker, with the OpenSSL
packages of conda-forge (3.5.10 for the recordings and `01`, 3.5.9 for the
engine tests and mutants, to match that machine's Python). The engine tests also run
in the test stage of the LibreDVT image in CI; that is the run on the released
OpenSSL.

## Cause

A TLS 1.3 client finishes its handshake before the server has checked the
client certificate. The 0.3.0 probe closed the connection at once, so the
rejection alert was usually never read. With the connection held open, the
same server's alert (48 or 116) arrives. This was seen through `openssl`'s own
output, not in a packet capture, because a TLS 1.3 alert after the handshake is encrypted.

## Results

| File | What it shows |
|---|---|
| `01-before-after.log` | `scripts/compare-0.3.py`, OpenSSL server that requires a client certificate on TLS 1.3, 50 probes per case. 0.3.0 worker: untrusted certificate **50 of 50 undetected**, no certificate 22 of 50 undetected. Fixed worker: both rejected 50 of 50, trusted accepted 50 of 50 |
| `02-engine-tests.log` | Go and OpenSSL servers, TLS 1.2 and 1.3, trusted, untrusted and no certificate: 12 cases of 50 probes, one answer per case. The whole step for DIMSE and DICOMweb: 16 cases |
| `03-mutation.log` | `scripts/mutation-client-auth.py`: 24 of 24 mutants killed (20 in Go, 4 in the worker) |

`scripts/record-sclient-mtls.py` recorded the `mtls-*` fixtures of
`modules/dvt/internal/engine/testdata/sclient/`.

## Limits

- A TLS 1.3 server that sends no session ticket never confirms that it
  accepted the client. The report then says `not rejected` and the step can
  pass. A server that needs more than 5 seconds to reject a client would be
  missed; an `echo` step covers that.
- `s_client` holds back a small ticket until it exits. Such a server is
  reported as `accepted`, but only after the full 5 seconds.
- A server may accept the certificate in the handshake and refuse the client
  later, in the application. Only a step that uses the connection shows that.
