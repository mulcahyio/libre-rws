#!/bin/bash
# Check the signatures of a Libre RWS release (PQC plan LS-Q-06, issue #71).
# For anyone who downloads a release; needs only OpenSSH and git.
#
#   scripts/qms/release-verify-signatures.sh sums <SHA256SUMS>
#       checks <SHA256SUMS>.rsa3072.sig, and <SHA256SUMS>.mldsa44-ed25519.sig
#       when this OpenSSH has the hybrid key type (10.6 does; Debian 13's
#       10.0 and Ubuntu 24.04's 9.6 do not). Then check the files with
#       `sha256sum -c SHA256SUMS`.
#   scripts/qms/release-verify-signatures.sh tag <tag>
#       checks the tag's signature (hybrid key, so it needs that OpenSSH)
#
# Exit status: 0 all checked signatures good; 1 a signature is bad or
# missing; 2 nothing could be checked with this OpenSSH.
# $LIBRE_RELEASE_ALLOWED_SIGNERS overrides the allowed_signers file (tests).
# $LIBRE_RELEASE_ASSUME_NO_HYBRID=1 checks as an old OpenSSH would (tests);
# it can only make the check use the RSA-3072 signature, never skip it.
set -uo pipefail

ROOT=$(cd "$(dirname "$0")/../.." && pwd)
ALLOWED=${LIBRE_RELEASE_ALLOWED_SIGNERS:-$ROOT/docs/qms/release-signing/allowed_signers}
PRINCIPAL=release@librerws

hybrid_supported() {
	[ "${LIBRE_RELEASE_ASSUME_NO_HYBRID:-}" != 1 ] && ssh -Q key | grep -qx ssh-mldsa44-ed25519
}

verify_one() { # file sig label keytype
	# keytype is what ssh-keygen names the signing key (MLDSA44-ED25519 or
	# RSA): each signature file must be made by its own key, or one key
	# alone (say RSA) could stand in for both.
	if [ ! -f "$2" ]; then
		echo "BAD  $3: signature file $2 missing"
		return 1
	fi
	local out
	out=$(ssh-keygen -Y verify -f "$ALLOWED" -I "$PRINCIPAL" -n file -s "$2" < "$1" 2>&1)
	if [ $? -ne 0 ]; then
		echo "BAD  $3: $(tr '\r\n' '  ' <<<"$out")"
		return 1
	fi
	if ! grep -q "^Good \"file\" signature for $PRINCIPAL with $4 key SHA256:" <<<"$out"; then
		echo "BAD  $3: made by the wrong key: $(grep '^Good' <<<"$out" | head -1)"
		return 1
	fi
	echo "GOOD $3: $(grep '^Good' <<<"$out" | head -1)"
	return 0
}

cmd_sums() {
	local f=$1 rc=0
	[ -f "$f" ] || { echo "BAD  $f not found"; return 1; }
	verify_one "$f" "$f.rsa3072.sig" "RSA-3072 signature" RSA || rc=1
	if hybrid_supported; then
		verify_one "$f" "$f.mldsa44-ed25519.sig" "ML-DSA-44+Ed25519 signature" MLDSA44-ED25519 || rc=1
	else
		echo "NOTE hybrid ML-DSA-44+Ed25519 signature not checked: $(ssh -V 2>&1) lacks ssh-mldsa44-ed25519 (OpenSSH 10.6 has it)"
	fi
	[ $rc -eq 0 ] && echo "Signatures good. Now check the files: sha256sum -c $(basename "$f")"
	return $rc
}

cmd_tag() {
	local tag=$1
	if ! hybrid_supported; then
		echo "CANNOT CHECK tag $tag: it is signed with the hybrid key and $(ssh -V 2>&1) lacks ssh-mldsa44-ed25519."
		echo "Check SHA256SUMS instead (its RSA-3072 signature covers the source archive of the tag)."
		return 2
	fi
	# A signed tag object re-published under another name still carries
	# a good signature; its own name must be the one asked for.
	local inner
	inner=$(git cat-file tag "$tag" 2>/dev/null | sed -n 's/^tag //p' | head -1)
	if [ "$inner" != "$tag" ]; then
		echo "BAD  tag $tag: not a signed tag object of that name (its object says \"${inner:-none}\")"
		return 1
	fi
	local out
	out=$(git -c "gpg.ssh.allowedSignersFile=$ALLOWED" tag -v "$tag" 2>&1)
	local rc=$?
	if [ $rc -eq 0 ] && grep -q 'Good "git" signature for release@librerws with MLDSA44-ED25519 key SHA256:' <<<"$out"; then
		echo "GOOD tag $tag: $(grep 'Good "git" signature' <<<"$out")"
		return 0
	fi
	echo "BAD  tag $tag: $(tr '\n' ' ' <<<"$out" | cut -c1-300)"
	return 1
}

case "${1:-}" in
sums) [ $# -eq 2 ] || { echo "usage: $0 sums <SHA256SUMS>"; exit 2; }; cmd_sums "$2"; exit $? ;;
tag) [ $# -eq 2 ] || { echo "usage: $0 tag <tag>"; exit 2; }; cmd_tag "$2"; exit $? ;;
*) echo "usage: $0 sums <SHA256SUMS> | tag <tag>"; exit 2 ;;
esac
