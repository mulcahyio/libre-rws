# Release signing (QMS procedure, PQC plan LS-Q-06)

How Libre RWS releases are signed and how anyone can check them. Issue
#71, Kanban `libre-pqc` cards L7a/L7b; decision 39 of the LibreDVT
decision log (release-signing keys stay outside every product).

## Keys

| Key | Type | Fingerprint | File in this folder |
|---|---|---|---|
| Primary | hybrid ML-DSA-44 + Ed25519 (`ssh-mldsa44-ed25519`) | `SHA256:ppVmX+7TkhzJSYGrykdXMa5nRHiRrI9nXrP+qEGibhE` | `release-mldsa44-ed25519.pub` |
| Parallel | RSA-3072 (`ssh-rsa`) | `SHA256:3WES4pGhYZdIp/jn/LwXaoH1JQKRs3bN4qjeViUnZic` | `release-rsa3072.pub` |

`allowed_signers` lists both under the principal `release@librerws` (a
label, not a mailbox), for the namespaces `git` (tags) and `file`
(`SHA256SUMS`), valid 2026-12-14 to 2028-12-14.

Why two keys: the hybrid key resists a future quantum computer, but only
OpenSSH 10.6 or later can check it (measured 2026-12-14: Arch Linux 10.6p2
can; Debian 13's 10.0p2 and Ubuntu 24.04's 9.6p1 cannot). RSA-3072 lets
everyone else check a release today. Older OpenSSH prints
`allowed_signers:N: invalid key` for the hybrid line and still checks the
RSA signature; that warning is expected.

## Custody

- Made on 2026-12-14 by Patrick Mulcahy on his workstation (OpenSSH
  10.6p2), in `~/.ssh/libre-release/` (folder `700`, private keys `600`),
  each to be protected by its own passphrase kept in his password manager
  (as advised; Hermes cannot see whether one was set).
- Backed up by him (his message of 2026-12-14: "ssh keys generated and
  backed up"). The method advised was two offline copies of the encrypted
  key files, with the passphrases kept apart from them; Hermes has not
  seen the backups.
- Hermes and every other AI tool see only the `.pub` files. Private keys
  and passphrases are never typed into a chat, a script argument, a CI
  secret or any Libre product. Only the key holder signs.
- GitHub cannot show "Verified" for the hybrid key type; the signature is
  checked with the commands below instead.

## Signing a release (key holder)

After the release checklist's verification steps, on the workstation:

```bash
scripts/qms/release-sign.sh tag <tag> <commit> <message-file>   # hybrid key; asks for its passphrase
scripts/qms/release-sign.sh sums <dir>/SHA256SUMS                # both keys; asks for each passphrase
```

Each signature is verified against `allowed_signers` right after it is
made; the script refuses a key that is not listed and never overwrites a
tag. Attach `SHA256SUMS`, `SHA256SUMS.mldsa44-ed25519.sig` and
`SHA256SUMS.rsa3072.sig` to the GitHub release.

## Checking a release (anyone)

From a clone of the repository at the release tag:

```bash
scripts/qms/release-verify-signatures.sh sums SHA256SUMS   # then: sha256sum -c SHA256SUMS
scripts/qms/release-verify-signatures.sh tag <tag>
```

Exit 0 means every signature it could check is good, 1 means a signature
is bad or missing, 2 means nothing could be checked with this OpenSSH (the
tag, on OpenSSH older than 10.6). Each signature file must be made by its
own key: an RSA signature in the hybrid file is refused. Without the
script:

```bash
ssh-keygen -Y verify -f docs/qms/release-signing/allowed_signers -I release@librerws -n file -s SHA256SUMS.rsa3072.sig < SHA256SUMS
git -c gpg.ssh.allowedSignersFile=docs/qms/release-signing/allowed_signers tag -v <tag>
```

The source archive in `SHA256SUMS` covers the tag's contents, so on an older
OpenSSH the RSA-3072 signature over `SHA256SUMS` still ties a download to
the release.

## Lost or compromised key

- **Lost** (both backups gone or passphrase forgotten): make a new pair per
  card L7a, add it to `allowed_signers` through a normal PR, and set
  `valid-before` of the lost key to the day it was lost. Releases signed
  before stay valid.
- **Compromised** (a private key or passphrase may be known to someone
  else): open a SOP-DEV-QMS-0010 security intake the same day, set the key's
  `valid-before` to the last date it was known safe, make and publish a new
  pair, re-sign the current releases, and say in the release notes which
  signatures to distrust.
- **Expiry**: new keys before 2028-12-14, added to `allowed_signers` next to
  the old ones, through a normal PR.

## Verification of these scripts

`scripts/qms/test_release_signing.py` (14 tests, throwaway keys) and the
mutation check in `evidence/`; CI runs the tests in
`deploy/docker/Dockerfile.sigtest` (OpenSSH 10.6, digest-pinned, Arch
Linux Archive snapshot of 2026-12-14) and fails if any is skipped. Evidence:
[`evidence/README.md`](evidence/README.md).
