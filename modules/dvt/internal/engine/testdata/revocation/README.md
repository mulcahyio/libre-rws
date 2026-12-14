# Revocation probe fixtures (card L4e, issue #67)

Recorded on 2026-12-14 with OpenSSL 3.5.10 in `libre/dvt:0.3.0-dev-tls`, so
the decoder is tested against what `openssl s_client -status -msg` really
prints, not against hand-made text.

- `mkpki.sh` makes a synthetic P-384 PKI in `pki/`: root, intermediate
  (`rev-inter`), leaves `good` and `revoked` (SAN `peer.test`, 127.0.0.1;
  CRL distribution point `http://crl.test/inter.crl`, OCSP
  `http://ocsp.test/`), an OCSP responder certificate, `inter.crl` (lists
  `revoked`) and the OCSP responses `good.ocsp.der` and
  `revoked.ocsp.der` (`openssl ocsp -index`). No key is kept here: only
  certificates, the CRL and the responses.
- `cap.sh` runs `s_server` with `-cert_chain` and, where named,
  `-status_file` (stapling), and captures the client side with
  `-status -msg`, for TLS 1.3 and TLS 1.2 with and without a staple. It
  also passed `-showcerts`, which the worker does not; the PEM lines that
  adds are not handshake-message lines and the parser ignores them. The
  worker's own flags are exercised against real peers by
  `TestRealRevocation`.
- The `*.json` files are the worker's `revocation-probe` output for those
  captures: hex of the server's Certificate and CertificateStatus
  messages, verify result, protocol and OCSP summary line.

The OCSP responses are current until 2026-12-15T17:16Z and the CRL until
2026-12-16T17:16Z; tests that decide on
them pass a fixed time (`fixtureNow`), and the runner tests use only cases
that do not depend on validity times (revoked, no source, lookups failing,
another leaf).
