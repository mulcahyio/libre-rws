# LibreDVT 0.4.0 release candidate 2 (not tagged)

**DRAFT.** Written 2026-12-28 by Claude. Nothing is tagged or published.
LibreDVT is a quality-system tool (high risk), not a medical device.
Evidence: [`v0.4-rc2`](../dhf/libredvt/evidence/v0.4-rc2/README.md).

## What is new since 0.3

- **`mwl` step:** queries a Modality Worklist and checks every returned item, with
  an optional IHE RAD-5 profile. Patient values from a production system are not
  kept.
- **`mpps` step:** creates, changes and completes a procedure step on a lab
  system and checks that the server refuses what it must refuse.
- **Test IDs:** prefix with letters, number range and UID arc can be set, so test
  data is easy to tell from production data.
- **DICOM conformance statement** for LibreDVT itself.
- **Known risks:** a document in the image and a warning after login (after rc.2).
- **Image:** glibc security update; `pip` removed.

## Results that change

Repeat a saved `tls_pq` run before relying on an old result.

- `tls_pq` now fails when the server rejects LibreDVT's client certificate.
- `tls_pq` finds more servers that still accept classical key exchange. **A pass
  at `pq-required` or `cnsa` from 0.3.0 can have been wrong.**
- A Java server that accepts only post-quantum connections can now pass.
- The certificates of Java 27 servers are read.
- The built-in Storage SCP accepts only its own Called AE Title.
- A server that rejects an association at once is now always shown as rejecting it
  (after rc.2).

## Known limits

The full list with risk levels is in
[`KNOWN-RISKS.md`](../../modules/dvt/KNOWN-RISKS.md).

- `tls_pq` cannot find a server that accepts only a group OpenSSL 3.5 cannot
  offer.
- LibreDVT cannot connect to a server that accepts only SecP384r1MLKEM1024.
- `cnsa` fails wrongly against LibreDCM at `tls_policy: cnsa`.
- A client key in OpenSSL's default ML-DSA format is refused with a misleading
  message ([#103](https://github.com/mulcahyio/libre-rws/issues/103)).
- The base image has known vulnerabilities without a fix in Debian; the assessment
  is in [`cybersecurity.md`](../dhf/libredvt/cybersecurity.md).
- Storage Commitment, emulators and certificate management: planned for 0.5.
