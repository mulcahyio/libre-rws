# LibreDVT manual and system-level verification

Requirements verified outside `go test`. Format: `- <ID>: <how>`. Read by
`scripts/qms/trace.py --module libredvt --prefix DVT`.

Runs below were done on 2026-11-10 by Hermes/Claude on branch
`feat/libredvt-v0.1` (image `libre/dvt:0.1.0-dev`, LibreDCM image built from
the same branch). Logs and screenshots: vault note *LibreDVT*.

- DVT-SRS-081: `libredvt run` of `modules/dvt/plans/libredcm-conformance.yaml` against a LibreDCM container (6 fixtures: Explicit VR LE, RLE, JPEG Baseline, JPEG Lossless, JPEG-LS, JPEG 2000): echo, called-AE rejection, store, find and move with pixel comparison all passed, exit 0; `scripts/conformance.sh` (DCMTK 3.6.7) on the same fixtures and LibreDCM also passed (2026-11-10)
- DVT-SRS-064: the image ran `validate` and `iod` with `--network none` using the built-in 2026d standard (2026-11-10)
- DVT-SRS-060: web UI exercised over HTTP against the running image: login, add `lab` and `production` targets, run the bundled plan (pass on the lab target; store/move refused and run failed on the production target), upload and validate a file (fail with dciodvfy findings), report downloads (2026-11-10)

Runs below were done on 2026-11-22 by Hermes/Claude on branch
`feat/libredvt-0.2-ui` (card DVT-0.2/5; image `libre/dvt:v02-ui`, LibreDCM
image `libre/dcm:v02-foundation`, Orthanc `orthancteam/orthanc:26.11.1`
digest-pinned). Logs, reports and screenshots:
`docs/dhf/libredvt/evidence/v0.2-ui/`. DRAFT for approval.

- DVT-SRS-146: through the web UI (curl with the page's CSRF token): a DIMSE TLS target (`libredcm-tls-lab`), a DICOMweb target with bearer token file and CA file (`dicomweb-lab`) and a production DIMSE target saved through the new forms; a token file outside `secrets_dir` refused with the field named; the three bundled plans run from the plans page (2026-11-22)
- DVT-SRS-156: *LibreDCM smoke (DIMSE + TLS)* passed against LibreDCM in TLS mode (5 of 5 steps), *Generic DICOM TLS audit* passed against the same LibreDCM (5 of 5), *Generic DICOMweb audit* passed against Orthanc + DICOMweb over HTTPS (8 of 8); the synthetic token in no downloaded artefact and no file of the data directory (2026-11-22). The DCMTK `+tls` comparison of the DICOM TLS audit is part of card DVT-0.2/6
- DVT-SRS-145: the run pages of those three runs (HTML report body) and the downloaded HTML/JUnit/JSON files show the target protocol, endpoint and class, the endpoint identity (TLS 1.3, cipher, LibreDCM's and Orthanc's certificate subject, issuer, SAN, validity, SHA-256, LibreDCM's Implementation Class UID) and per-instance STOW/WADO results; screenshots in light and dark checked by eye (2026-11-22)

Runs below were done on 2026-11-23 by Hermes/Claude on branch
`feat/libredvt-0.2-rc` (card DVT-0.2/6; image `libre/dvt:0.2.0-rc.1` built
from `015f3b3`, LibreDCM image `libre/dcm:dvt-0.2-rc` from the same commit,
DCMTK 3.6.7 `rws-e2e-dcmtk`, Orthanc `orthancteam/orthanc:26.11.1`
digest-pinned). Logs and reports: `docs/dhf/libredvt/evidence/v0.2-rc/`.
DRAFT for approval.

- DVT-SRS-156: from the command line, *LibreDCM smoke (DIMSE + TLS)* passed against LibreDCM in TLS mode (5 of 5 steps), *Generic DICOM TLS audit* passed against the same LibreDCM (5 of 5), *Generic DICOMweb audit* passed against Orthanc + DICOMweb over HTTPS with a bearer token file (8 of 8). The DICOM TLS audit agrees with DCMTK `+tls`: against DCMTK `storescp` it passed with the default TLS profile and failed with the expected findings without TLS (plaintext accepted), with the retired AES profile (TLS 1.0 and 1.1 accepted) and with a certificate for another host; DCMTK `echoscu` and the DCMTK server logs state the same facts (26 of 26 checks as expected, 7 of 7 agreement checks) (2026-11-23)
- DVT-SRS-081: the v0.1 *LibreDCM conformance* plan passed unchanged with the release-candidate image against LibreDCM (echo, called-AE rejection, 6 of 6 stored, 4 studies found, 6 of 6 moved back with identical pixel data) (2026-11-23)
- DVT-SRS-152: the synthetic token (three encodings) and all private-key lines in none of the 56 artefacts of the system run (2026-11-23)
- DVT-SRS-157: the sample audit report (`docs/releases/libredvt-v0.2.0-rc.1-sample-audit/`) printed to PDF with Chromium 155 headless: 4 Letter pages, light background, step names unbroken, no clipped text; the Orthanc DICOMweb report of card DVT-0.2/5 printed with the new stylesheet shows every HTTP exchange section open (28 sections, request headers visible, `Authorization` redacted). Checked by eye from page images (2026-11-23)

Runs below were done on 2026-12-18 by Hermes/Claude for issue #91 (card
L4g; image `libre/dvt:0.3.0-rc.1` `sha256:42900ff9…`, built from a snapshot
of `09dd808`; LibreDCM `libre/dcm:dvt-0.3-rc` from the same snapshot). Logs
and reports: `docs/dhf/libredvt/evidence/v0.3-rc/`. Approved by Patrick Mulcahy in chat on 2026-12-18 (decision 47); wet-signed 2026-12-19 (REC-0005).

- DVT-SRS-161: comparison run (`04-system-compare.log`): the released `libre/dvt:0.2.0` and the release candidate ran the same 9 plan runs in one invocation against the same peers and the same synthetic PKI (LibreDCM TLS and plain, Orthanc + DICOMweb over HTTPS with a bearer token, DCMTK 3.6.7 `storescp` with TLS, without TLS, with the retired AES profile and with a wrong-host certificate, the sample audit target): 9 of 9 runs with the same verdict, step status and assertion outcomes (156 assertions), 0 differences and no changed evidence flagged for review; 0 secret leaks in 101 artefacts (2026-12-18)
- DVT-SRS-185: the bundled PQC readiness audit plans, unchanged, against third-party TLS stacks (`03-crosscheck.log`): DCMTK 3.6.9 on Debian trixie / OpenSSL 3.5.9 with a P-384 certificate: fail (the server picks secp256r1 even from the default offer); DCMTK 3.6.7 on OpenSSL 3.0.22 with RSA-2048: fail; Orthanc 26.11.1 (OpenSSL 3.5.9) over HTTPS: pass with warnings (X25519MLKEM768 by default; classical accepted on TLS 1.3 and TLS 1.2). Each verdict agrees with the wire facts below under DVT-SRS-168 (2026-12-18)
- DVT-SRS-165: the same runs captured with tcpdump in each server's network namespace and decoded with Wireshark tshark 4.6.9 (a TLS parser other than OpenSSL), group code points named from the IANA registry: every probe LibreDVT reported (18 of 18: five `tls_pq` offers and the Endpoint identity probe per target) matches the captured handshakes with the same ClientHello offer and protocol version (same version and group, or refused: no ServerHello); a copy of one report with the default-probe group changed is caught (exit 1). DCMTK's own `echoscu` (3.6.9, OpenSSL 3.5) connected to the DCMTK 3.6.9 server over TLS (2026-12-18)

Runs below were done on 2026-12-27 by Claude, LibreDVT built from `d9f5d10`.
Plan, attempts and logs:
`docs/dhf/libredvt/evidence/v0.4-tls-client-auth-thirdparty/`. DRAFT for approval.

- DVT-SRS-171: `tls_pq` against DCMTK 3.7.0, Orthanc 26.11.1 (DICOM TLS and DICOMweb) and dcm4che 5.35.1 (Java 21), all requiring a client certificate: passed 40 of 40 with a trusted certificate, failed 120 of 120 with an untrusted, expired or no certificate; each verdict agrees with `echoscu` or `curl` and with the server's log (2026-12-27)
- DVT-SRS-172: the JSON, HTML and JUnit files of those runs name the configured certificate, name none when none is configured, and hold no private-key line (2026-12-27)
- DVT-SRS-173: the same dcm4che server refuses the `pq` and `cnsa` offers with alert 10; recorded as refused, and the step passes at `compatible` with a trusted certificate (2026-12-27)

Runs below were done on 2026-12-27 by Claude, LibreDVT built from `3cb112d`.
Plan, attempts and logs:
`docs/dhf/libredvt/evidence/v0.4-pq-refusal-confirm/`. DRAFT for approval.

- DVT-SRS-173, DVT-SRS-174: `tls_pq` against dcm4che 5.35.1 `storescp` and dcm4chee-arc-light 5.36.0 on Java 21, 25 and 27 (`storescp` also on 28 early access), with default, post-quantum-only and CNSA-only groups: 340 of 340 verdicts as expected; three faulty servers and one that accepts X448 failed `pq-required` and `cnsa` in 40 of 40 runs (2026-12-27)
