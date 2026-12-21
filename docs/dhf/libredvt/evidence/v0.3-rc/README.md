# Evidence: LibreDVT 0.3.0 release candidate 1 (card L4g)

**Approved by Patrick Mulcahy in chat on 2026-12-18** (decision 47; wet-signed record `DVT-REC-0.3.0-rc.1`, 2026-12-19, REC-0005). Written 2026-12-18 by Hermes (Claude) for issue
#91 (Kanban `libre-pqc` card L4g, `t_cb98788e`).
This folder is the verification record of the release candidate; the
tool-validation summary is in `docs/qms/tool-validation/README.md` (section
*LibreDVT 0.3 release candidate*), the residual-risk statement in
`docs/dhf/libredvt/risk-management.md` §6.

Code under test: `master` at `09dd808` (merge of PR #90). The branch
`feat/libredvt-0.3-rc` changes documents, evidence and the user guide:
`git diff --stat 09dd808 -- modules deploy go.mod go.sum platform third_party`
lists only `modules/dvt/README.md` (user guide; not embedded in the binary
or copied into the runtime image). Images were built from a `tar` snapshot
of the work tree (`git ls-files -co --exclude-standard`) at `09dd808`:

| Image | ID | Use |
|---|---|---|
| `libre/dvt:0.3.0-rc.1` (`--build-arg VERSION=0.3.0-rc.1`; `libredvt version` = `LibreDVT 0.3.0-rc.1`) | `sha256:42900ff9526652ed046ba16679b67a1a2546571842b115804708d098b1e26224` | the release candidate |
| `libre/dvt-test:0.3-rc` (test stage of `Dockerfile.dvt`) | `sha256:3dd352591bf472f63fbabe4ff3a96bccdcb5578571beee19a2df1be1989bc5fe` | engine tests, mutation runs |
| `libre/dcm:dvt-0.3-rc` | `sha256:c1653a5156fca4cca85466c4caa42e9e2bce23cd7f4d721f60a87123c8f0c178` | LibreDCM peer |
| `libre/dvt:0.2.0` (released) | `sha256:148b5561dc45e40ae325dccc190c1b90806dce530bb054465096da4006c8326f` | baseline of the comparison |

| File | What it shows |
|---|---|
| `01-engine-tests.log` | `go test -count=1 -v -tags engines ./modules/dvt/...` in the test-stage image: 10 packages ok, 178 distinct tests passed (285 PASS lines with subtests), 0 failed, 0 skipped, exit 0 |
| `02-mutation.log`, `mutation/` | `scripts/mutation-all.sh`: every mutation script of v0.2 and v0.3 re-run on the release-candidate code; `mutation/retarget.log`: the not-applied mutants re-aimed at the current code (`scripts/mutation-retarget.py`) |
| `03-crosscheck.log`, `crosscheck/` | `scripts/pq-crosscheck.sh`: the bundled PQC readiness audit plans against third-party TLS stacks on OpenSSL 3.5 and 3.0, each probe compared with a packet capture decoded by Wireshark (tshark); negative controls |
| `03a-crosscheck-run1.log`, `03b-crosscheck-run2.log` | the two earlier runs of the same script, whose secret check reported 2 false positives (see *Deviations and notes*) |
| `04-system-compare.log`, `compare-run/` | `scripts/system-compare.sh`: released 0.2.0 against the release candidate, same plans, peers and synthetic PKI (DVT-SRS-161) |
| `05-trace-evidence.md` | `scripts/trace-evidence.py 01-engine-tests.log`: per v0.3 requirement its tagged tests and whether each passed, or its manual record |
| `05a-trace-evidence-negative-controls.log` | the same script on two broken copies of the test log: rows flagged, exit 1 |
| `scripts/` | the scripts above; `compare.py`, `system-compare.sh` and `secret-check.py` are copies of the card L4f scripts with the changes stated in their headers |

## Results

**Requirements.** All 19 v0.3 rows (DVT-SRS-160, -161, -165…-170,
-175…-177, -180…-182, -185…-189) are `Active` (set in this card). 18 have
tagged tests, and every tagged test passed in the real-engine run;
DVT-SRS-161 ("no v0.1 or v0.2 verdict changes") has no tagged test and is
verified by the comparison run (`manual-verification.md`). `05-trace-evidence.md`:
19 of 19 verified, 0 problems. Negative controls (`05a-…`): with the PASS
lines of `TestPQCReadinessAuditDIMSE` removed, 3 rows flagged, exit 1; with
`TestRealRevocation`, `TestTLSPQLevels` and `TestPQProbeOpenSSLPeers`
marked FAIL, 7 rows flagged, exit 1 (each control also flags DVT-SRS-161,
whose manual record was written after the controls ran). `trace.py
--module libredvt --prefix DVT --check`: 112 of 112 active requirements
verified (113 rows, 1 retired).

**Mutation re-run.** All mutation scripts run unchanged on the
release-candidate code, on a snapshot (v0.3 cards; only the dev-test image
name replaced in the snapshot's copies, 5 one-line edits) and in a git
worktree (v0.2 cards, the v0.2-rc wrapper with only its output folder
changed). The snapshot's module tree was byte-identical afterwards and the
worktree clean. Mutants that could not be applied were counted from every
log line (`INVALID`, `PATTERN NOT FOUND`, `MUTANT NOT APPLIED`, `SETUP
ERROR`), not from the summaries, and compared with the 0.2 and per-card
records.

| Card | Log | Killed in the re-run | Re-aimed (`mutation/retarget.log`) | Total |
|---|---|---|---|---|
| DVT-0.2/2 foundation | `mutation/v02/card2-foundation.log` | 32 | — | 32 of 32 applicable (M18 not applicable, as in 0.2) |
| DVT-0.2/3 association and TLS | `mutation/v02/card3-assoc-tls.log` | 22 | G14 | 23 of 23 |
| DVT-0.2/4 DICOMweb | `mutation/v02/card4-dicomweb.log` | 41 | — | 41 of 41 |
| DVT-0.2/5 UI, CLI, reports, plans | `mutation/v02/card5-ui.log` | 19 | U9, W2 | 21 of 21 |
| DVT-0.2/6 printable report | `mutation/v02/card6-print.log` | 4 | — | 4 of 4 |
| Reject-step fix (issue #61, PR #64) | `mutation/L4b-reject.log` | 9 | — | 9 of 9 |
| L4c post-quantum checks | `mutation/L4c-pq.log` | 26 | M20, M25 | 28 of 28 |
| L4c-fix gap-analysis fixes | `mutation/L4c-fix.log` | 21 | C06 | 22 of 22 |
| L4d per-target TLS settings | `mutation/L4d-tls.log` | 20 | — | 20 of 20 |
| L4e revocation | `mutation/L4e-revoc.log` | 43 | — | 43 of 43 |
| L4f PQC readiness audit | `mutation/L4f-pqaudit.log` | 22 | — | 22 of 22 |
| **Total** | | **259** | **6** | **265 of 265 applicable killed, 0 survived** |

The six re-aimed mutants make the same fault as the original in the line as
it reads now (a later card had reworded it): U9 and C06 (a condition added
by L4c and L4f), W2 (rewritten by L4e), M20 (rewritten by L4c-fix), M25 (the
guard now exists twice since L4e; aimed at the identity-probe copy), G14
(rewritten by L4d). The script header names each.

**Cross-check against third-party TLS stacks on OpenSSL 3.5**
(`03-crosscheck.log`; v0.3 plan scope item 1). Peers, synthetic P-384 /
RSA-2048 PKI made for the run:

| Peer | TLS library | Certificate | Plan (bundled, unchanged) | Verdict |
|---|---|---|---|---|
| DCMTK 3.6.9 `storescp +tls` (Debian trixie `dcmtk 3.6.9-5+deb13u3`) | OpenSSL 3.5.9 (`libssl3t64 3.5.9-1~deb13u1`) | P-384 | PQC readiness audit (DIMSE) | fail |
| DCMTK 3.6.7 `storescp +tls` (`rws-e2e-dcmtk`) | OpenSSL 3.0.22 | RSA-2048 | PQC readiness audit (DIMSE) | fail |
| Orthanc 26.11.1 (`orthancteam/orthanc`, digest-pinned) over HTTPS | OpenSSL 3.5.9 (statically linked) | P-384 | PQC readiness audit (DICOMweb) | pass with warnings |

Each server's traffic was captured with tcpdump 4.99.6 in the server's own
network namespace and decoded with TShark 4.6.9 (a TLS parser other than
OpenSSL); `scripts/crosscheck.py` names group code points from the IANA
registry itself, not from LibreDVT's tables, and matches each probe
LibreDVT reported to the captured handshakes with the same offered group
list and maximum version. Expectations were written in the script before the
run:

| | Expectation | Result |
|---|---|---|
| E1 | every reported probe matches the wire | 18 of 18 probes (5 `tls_pq` offers and the endpoint-identity probe per peer), 0 mismatches |
| E2 | DCMTK 3.6.7 / OpenSSL 3.0: fail | fail (no ML-KEM: `pq` and `cnsa` offers refused, alert 40; TLS 1.2 with DH-2048) |
| E3 | DCMTK 3.6.9 and Orthanc: verdict not predicted, must agree with E1's wire facts | DCMTK 3.6.9: the server picks secp256r1 for every offer that allows it (HelloRetryRequest even when an X25519MLKEM768 key share is sent) and refuses the `pq` and `cnsa` offers (alert 40), so `default_pq` fails: **fail** agrees. Orthanc: X25519MLKEM768 for the default and `pq` offers, `cnsa` refused, classical accepted on TLS 1.3 (x25519) and TLS 1.2: **pass with warnings** agrees (classical acceptance is a named finding at `pq-preferred`) |
| E4 | DCMTK `echoscu` 3.6.9 (OpenSSL 3.5) to DCMTK 3.6.9 over TLS: exit 0 | exit 0, echo success |
| E5 | negative control: one reported group changed in a copy of a report | caught, exit 1 |

So a current DCMTK on OpenSSL 3.5 does not negotiate post-quantum key
exchange with its default `+tls` profile: the library supports ML-KEM, the
application's group list does not include it. This is a property of that
peer, reported correctly; LibreDVT's own probe shows the same as the wire.

**Comparison with the released 0.2.0** (`04-system-compare.log`,
DVT-SRS-161, DVT-HAZ-013): the released image and the release candidate
ran the same 9 plan runs in one invocation against the same LibreDCM (TLS
and plain), Orthanc + DICOMweb over HTTPS with a bearer token, DCMTK 3.6.7
in four set-ups (TLS, no TLS, the retired AES profile, a wrong-host
certificate) and the sample audit target. Runs compared: 9; differences in
verdicts, step status or assertion outcomes: **0** (156 assertions); no
changed evidence flagged for review. DCMTK `echoscu` agreed with the audits
as in 0.2.

**Secrets.** The synthetic bearer token (plain, base64, base64url), the
text `PRIVATE KEY`, every private-bearing line of each synthetic key and
each EC private scalar (hex and base64 at all three alignments): 0 hits in
the 101 artefacts of the comparison and the 24 of the final cross-check.
Planted controls (a private-bearing key line; the scalar in hex) are caught,
exit 1 (`03-crosscheck.log`).

**Release items deferred to this card** (grep of `v0.3-plan.md` and the
decision log):

- The four proposed defaults of the v0.3 plan, confirmed 2026-12-11, are
  recorded as decision-log entry 45, with how each was applied.
- Watch items of decision 44, reviewed 2026-12-18: DICOM Supplement 254
  (TLS updates) is still a draft, not final text; the pure ML-KEM TLS
  draft (`draft-ietf-tls-mlkem`) is not yet published as an RFC; CISA has
  not published minimum elements for a cryptographic bill of materials. No
  change to LibreDVT needed; reviewed again at the next release.
- Proposed default 4 (0.3.0 is the first signed release): the tag waits
  for Patrick Mulcahy's signature with the release-signing keys made on
  2026-12-14.

## Deviations and notes

- **Secret check false positive, fixed in the checker.** The first two
  cross-check runs (`03a-…`, `03b-…`) reported 2 leaks with the card L4f
  rule ("every private-key PEM line ≥ 40 characters"): line 3 of the two
  P-384 keys, found in the two reports that print the certificate. An EC
  PKCS#8 key embeds the public point, and that line decodes entirely to
  public-point bytes, which every certificate shows by design. The copy in
  `scripts/secret-check.py` now skips key lines whose decoded bytes lie
  inside the key's public key (`openssl pkey -pubout`), adds the private
  scalar as a needle, and names the needle that hit. The planted controls
  above show it still fails on private material. Run 1 printed only the
  last leak line (the script piped through `tail -2`); run 2 named both.
- **Re-aimed mutants.** Six mutants no longer applied as written (later
  cards reworded their lines); they were re-aimed, not dropped. Card 3's
  script reports such a mutant as "MUTANT NOT APPLIED" and still exits 0;
  G14 was found by reading the log. A first run of the re-aim script
  (`mutation/retarget-first-run.log`, without G14) reported W2 INVALID
  because the mutant left an import unused; W2 was rewritten to compile and
  all six were killed in `mutation/retarget.log`.
- **DCMTK trixie peer from the live Debian mirror.**
  `scripts/dcmtk-trixie.Dockerfile` pins the base image by digest but
  installs `dcmtk` from the current trixie mirror, so its image ID differs
  per build (three runs, three IDs). The package versions are recorded in
  each log and were identical in all three (`dcmtk 3.6.9-5+deb13u3`,
  `libssl3t64 3.5.9-1~deb13u1`).
- **`orthanc stored instances (REST)`** in `04-system-compare.log` shows an
  exec error, as in 0.2: the Orthanc image has no `curl`; informational
  only.
- **Leftovers:** containers and networks are removed by the scripts' exit
  traps; the synthetic PKIs and tokens stay in scratch directories under
  `$TMPDIR` until pruned.
- **Mislabelled log.** `scripts/mutation-all.sh` labels the reject-step
  mutation run `L4b-reject`; those mutants belong to the v0.1 reject-step
  fix (issue #61, PR #64, evidence `v0.3-reject/`), not to card L4b, whose
  mutation evidence is the v0.2 re-run (part 1). The label is kept so the
  log matches the script that produced it.
