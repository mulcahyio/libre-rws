# LibreDVT 0.4.0 release notes

Approved by Patrick Mulcahy on 2026-12-31. Prepared by Hermes (Claude) from the notes of rc.3.
Tag `libredvt-v0.4.0`, commit `7a9e0be`. LibreDVT is a quality-system tool (high risk), **not a
medical device** and not for clinical use. No independent reviewer took part in its design review.
Evidence: [release image](../dhf/libredvt/evidence/v0.4-release/README.md),
[full validation](../dhf/libredvt/evidence/v0.4-final/README.md).

## What is new since 0.3

- **`mwl` step:** queries a Modality Worklist and checks every returned item, with
  an optional IHE RAD-5 profile. Patient values from a production system are not
  kept in reports or stored results. Without TLS they still cross the network
  unencrypted (KR-15).
- **`mpps` step:** creates, changes and completes a procedure step on a lab
  system and checks that the server refuses what it must refuse.
- **Test IDs:** prefix with letters, number range and UID arc can be set, so test
  data is easy to tell from production data.
- **DICOM conformance statement** for LibreDVT itself.
- **Known risks:** a document in the image and a warning after login.
- **Image:** glibc security update; `pip` removed.

## Results that change

Repeat a saved `tls_pq` run before relying on an old result.

- `tls_pq` now fails when the server rejects LibreDVT's client certificate.
- `tls_pq` finds more servers that still accept classical key exchange. **A pass
  at `pq-required` or `cnsa` from 0.3.0 can have been wrong.**
- A Java server that accepts only post-quantum connections can now pass.
- The certificates of Java 27 servers are read.
- The built-in Storage SCP accepts only its own Called AE Title.
- A server that rejects an association at once is now always shown as rejecting it.

## Known limits

The full list with risk levels is in
[`KNOWN-RISKS.md`](../../modules/dvt/KNOWN-RISKS.md).

- `tls_pq` cannot find a server that accepts only a group OpenSSL 3.5 cannot
  offer.
- LibreDVT cannot connect to a server that accepts only SecP384r1MLKEM1024.
- `cnsa` fails wrongly against LibreDCM at `tls_policy: cnsa`.
- A client key in OpenSSL's default ML-DSA format is refused with a misleading
  message ([#103](https://github.com/mulcahyio/libre-rws/issues/103)).
- The built-in Storage SCP prefers an uncompressed transfer syntax when a sender offers
  several in one presentation context, so the sender may decompress.
- Uploaded files are stored unencrypted (KR-10), everyone uses the same admin password (KR-11),
  and the web interface uses HTTP unless a certificate is set up (KR-12).
- The engine tests failed once in 76 runs during validation. The failing test and
  the cause are not known (KR-14).
- The base image has known vulnerabilities without a fix in Debian; the assessment
  is in [`cybersecurity.md`](../dhf/libredvt/cybersecurity.md). The last scan is of 2026-12-31.
- Storage Commitment, emulators and certificate management: planned for 0.5.

## Security notes

- Security fixes since 0.3.0: glibc update in the image; `pip` removed.
- Nothing in the image has a known vulnerability with a fix in Debian 13 (scan of 2026-12-31).
- The tag is signed with the hybrid ML-DSA-44+Ed25519 release key
  ([how to check](../qms/release-signing/README.md)).

## Upgrade

Plans and targets from 0.3 run unchanged. The bundled plans give the same verdicts as with 0.3.0; see
*Results that change* for `tls_pq`.
