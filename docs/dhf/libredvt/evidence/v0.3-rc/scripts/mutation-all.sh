#!/bin/bash
# LibreDVT 0.3.0-rc.1 (issue #91, card L4g): re-run every mutation check of
# LibreDVT, v0.2 and v0.3, on the release-candidate code.
#
#   part 1, v0.2 cards 2-6: v0.3-trixie/scripts/mutation-all.sh (itself the
#           v0.2-rc script) run unchanged except for its output folder, in a
#           git worktree of HEAD;
#   part 2, v0.3 cards: the mutation script of each card (L4b-L4f, the reject
#           engine and the gap-analysis fixes) run unchanged on one snapshot
#           of the work tree (git ls-files -co --exclude-standard). The only
#           edit, made in the snapshot's copies of the scripts: the dev test
#           image name is replaced by TESTIMAGE (each card had used its own
#           build of the same Dockerfile.dvt test stage).
#
#   bash docs/dhf/libredvt/evidence/v0.3-rc/scripts/mutation-all.sh TESTIMAGE   # from the repository root
# TESTIMAGE: the Dockerfile.dvt test stage of the release candidate,
# e.g. libre/dvt-test:0.3-rc.
cd "$(git rev-parse --show-toplevel)" || exit 1
IMG=${1:?test image}
REPO=$PWD
E=docs/dhf/libredvt/evidence
OUT=$REPO/$E/v0.3-rc/mutation
mkdir -p "$OUT"
echo "mutation re-run, head $(git rev-parse --short HEAD), image $IMG $(docker inspect -f '{{.Id}}' "$IMG"), $(date -u +%Y-%m-%dT%H:%M:%SZ)"

echo "== part 1: v0.2 cards 2-6 (worktree)"
sed "s#v0.3-trixie/mutation#v0.3-rc/mutation/v02#" $E/v0.3-trixie/scripts/mutation-all.sh > "${TMPDIR:-/tmp}/rc-mutation-v02.sh"
echo "part 1 script differs from v0.3-trixie only in: $(diff $E/v0.3-trixie/scripts/mutation-all.sh "${TMPDIR:-/tmp}/rc-mutation-v02.sh" | grep '^>' | paste -sd' ' -)"
bash "${TMPDIR:-/tmp}/rc-mutation-v02.sh" "$IMG"

echo "== part 2: v0.3 cards (snapshot)"
S=$(mktemp -d "${TMPDIR:-/tmp}/snap-rc-mut.XXXXXX")
git ls-files -co --exclude-standard | tar -cf - -T - | tar -xf - -C "$S"
for f in "$S"/$E/v0.3-*/scripts/mutation-*.py; do
  sed -i -e "s#\"libre/dvt-devtest:pq\"#\"$IMG\"#g" -e "s#\"libre/dvt-devtest:pqfix\"#\"$IMG\"#g" -e "s#\"libre/dvt-devtest:pqaudit\"#\"$IMG\"#g" "$f"
done
echo "image-name edits in the snapshot: $(cd "$S" && for f in $E/v0.3-*/scripts/mutation-*.py; do diff "$REPO/$f" "$f" | grep -c '^>' | sed "s#^#$(basename "$f")=#"; done | paste -sd' ' -)"
cd "$S" || exit 1
before=$(git -C "$REPO" ls-files modules | (cd "$S" && xargs sha256sum) | sha256sum)
mrun() { # label script [args]
  local l=$1; shift
  python3 "$@" > "$OUT/$l.log" 2>&1
  echo "$l exit $? :: $(grep -E 'total|killed|survived' "$OUT/$l.log" | tail -1)"
}
mrun L4b-reject   $E/v0.3-reject/scripts/mutation-reject.py "$S"
mrun L4c-pq       $E/v0.3-pq/scripts/mutation-pq.py
mrun L4c-fix      $E/v0.3-pq-fix/scripts/mutation-pq-fix.py "$S"
mrun L4d-tls      $E/v0.3-tls-settings/scripts/mutation-tls.py "$S"
mrun L4e-revoc    $E/v0.3-revocation/scripts/mutation-revocation.py "$S"
mrun L4f-pqaudit  $E/v0.3-pq-audit/scripts/mutation-pq-audit.py "$S"
after=$(git -C "$REPO" ls-files modules | (cd "$S" && xargs sha256sum) | sha256sum)
[ "$before" = "$after" ] && echo "snapshot module tree restored byte-identical" || echo "SNAPSHOT MODULE TREE CHANGED"
cd "$REPO" || exit 1
echo "done $(date -u +%Y-%m-%dT%H:%M:%SZ)"
