# Evidence: release signing (issue #71, card L7b)

Recorded 2026-12-14 on branch `feat/release-signing`. Written by Hermes
(Claude); Patrick Mulcahy approves.

| File | What | Result |
|---|---|---|
| `01-tests-host.log` | `test_release_signing.py` on the workstation (OpenSSH 10.6p2, Arch) | 14 tests OK, none skipped |
| `02-tests-container.log` | the same in `deploy/docker/Dockerfile.sigtest` (the CI environment) | 14 tests OK, none skipped |
| `03-mutation.log` | `mutation-release-signing.py` on a snapshot, 11 mutants | 11 killed, 0 survived, 0 invalid; files restored byte-identical |
| `04-old-openssh.log` | Ubuntu 24.04 (OpenSSH 9.6p1) | hybrid tests skip with the reason; the RSA-3072 fallback verifies a good `SHA256SUMS` (exit 0) and rejects a tampered one (exit 1), reading the repository's `allowed_signers` with its hybrid line; a tag gives "CANNOT CHECK" (exit 2) |

All tests use throwaway keys made for each run, never the release keys.

## What the tests control

- Good: `SHA256SUMS` signed with both keys, both verify, each by its own key
  type; signed tag verifies.
- Must fail: tampered file (reason "incorrect signature"), either signature
  missing, one key's signature in the other key's file (an RSA signature
  cannot stand in for the hybrid one), keys not in `allowed_signers`,
  signatures for the `git` namespace used as file signatures, keys outside
  their validity window, unsigned, lightweight, intruder-signed and
  RSA-signed tags, a signed tag object re-published under another name.
- Signing refuses a key not in `allowed_signers` and never overwrites a tag.
- Old OpenSSH: falls back to the RSA-3072 signature and never skips it; a
  tag reports that it cannot be checked (exit 2), never "good".
- The committed `allowed_signers` holds exactly the two published keys with
  the fingerprints recorded in card L7a.

## Findings while building

- The first verifier accepted any listed key for either signature file, so
  the RSA key alone could have produced both. Found while writing the
  swap test; each file must now be made by its own key type
  (`test_sums_one_key_cannot_stand_in_for_both`, mutant V1).
- First mutation run: 10 of 13 killed. V2 (ssh-keygen's status ignored)
  survived because the test checked only "BAD", not the reason; the test
  now requires "incorrect signature". Two mutants were equivalent and are
  documented in the script instead of being run: the tag check's exit
  status (the required `Good "git" signature … MLDSA44-ED25519` line
  appears only for a valid listed signature) and the "tag already exists"
  guard (`git tag -s` refuses to overwrite by itself).
- On OpenSSH 9.6 the first line of `ssh-keygen -Y verify` output is the
  `invalid key` warning for the hybrid line; the verifier now reports the
  `Good …` line itself.
