#!/bin/bash
# Release signing for Libre RWS (PQC plan LS-Q-06, issue #71, card L7b).
#
# Run by the key holder (Patrick) on his workstation. ssh-keygen asks for
# each key's passphrase itself; this script never reads, stores or passes a
# passphrase. Every signature is verified against the repository's
# allowed_signers file right after it is made.
#
#   scripts/qms/release-sign.sh tag  <tag> <commit> <message-file>
#       annotated tag signed with the hybrid ML-DSA-44+Ed25519 key
#   scripts/qms/release-sign.sh sums <SHA256SUMS>
#       <SHA256SUMS>.mldsa44-ed25519.sig and <SHA256SUMS>.rsa3072.sig
#
# Keys: $LIBRE_RELEASE_KEY_DIR (default ~/.ssh/libre-release), files
# release-mldsa44-ed25519 and release-rsa3072 (+ .pub). Allowed signers:
# $LIBRE_RELEASE_ALLOWED_SIGNERS (default docs/qms/release-signing/
# allowed_signers in this repository). Both overrides exist for the tests.
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/../.." && pwd)
KEYDIR=${LIBRE_RELEASE_KEY_DIR:-$HOME/.ssh/libre-release}
ALLOWED=${LIBRE_RELEASE_ALLOWED_SIGNERS:-$ROOT/docs/qms/release-signing/allowed_signers}
PRINCIPAL=release@librerws
HYBRID=release-mldsa44-ed25519
RSA=release-rsa3072

die() { echo "release-sign: $*" >&2; exit 1; }

# The key must be one of the allowed signers, so a wrong or stale key is
# refused before anything is signed.
check_key() {
	local k=$KEYDIR/$1
	[ -f "$k" ] && [ -f "$k.pub" ] || die "key $k (and $k.pub) not found"
	local blob
	blob=$(cut -d' ' -f2 "$k.pub")
	grep -v '^#' "$ALLOWED" | grep -qF " $blob" || die "$k.pub is not in $ALLOWED"
}

hybrid_supported() { ssh -Q key | grep -qx ssh-mldsa44-ed25519; }

cmd_sums() {
	local f=$1
	[ -f "$f" ] || die "$f not found"
	hybrid_supported || die "this OpenSSH ($(ssh -V 2>&1)) cannot make ssh-mldsa44-ed25519 signatures"
	check_key $HYBRID
	check_key $RSA
	for k in $HYBRID $RSA; do
		local out=$f.${k#release-}.sig
		rm -f "$f.sig" "$out"
		echo "Signing $f with $k (enter its passphrase)"
		ssh-keygen -Y sign -f "$KEYDIR/$k" -n file "$f"
		mv "$f.sig" "$out"
		ssh-keygen -Y verify -f "$ALLOWED" -I "$PRINCIPAL" -n file -s "$out" < "$f" \
			|| die "the new signature $out does not verify"
	done
	echo "Signed and verified: $f.mldsa44-ed25519.sig, $f.rsa3072.sig"
}

cmd_tag() {
	local tag=$1 commit=$2 msg=$3
	[ -f "$msg" ] || die "message file $msg not found"
	git rev-parse --verify -q "$commit^{commit}" >/dev/null || die "$commit is not a commit"
	git rev-parse -q --verify "refs/tags/$tag" >/dev/null && die "tag $tag already exists"
	hybrid_supported || die "this OpenSSH ($(ssh -V 2>&1)) cannot make ssh-mldsa44-ed25519 signatures"
	check_key $HYBRID
	echo "Signing tag $tag at $(git rev-parse --short "$commit") with $HYBRID (enter its passphrase)"
	git -c gpg.format=ssh -c "user.signingkey=$KEYDIR/$HYBRID.pub" tag -s -F "$msg" "$tag" "$commit"
	git -c "gpg.ssh.allowedSignersFile=$ALLOWED" tag -v "$tag" \
		|| { git tag -d "$tag" >/dev/null; die "the new tag $tag does not verify; deleted it"; }
	echo "Signed and verified tag $tag. Push it with: git push origin $tag"
}

case "${1:-}" in
sums) [ $# -eq 2 ] || die "usage: $0 sums <SHA256SUMS>"; cmd_sums "$2" ;;
tag) [ $# -eq 4 ] || die "usage: $0 tag <tag> <commit> <message-file>"; cmd_tag "$2" "$3" "$4" ;;
*) die "usage: $0 tag <tag> <commit> <message-file> | sums <SHA256SUMS>" ;;
esac
