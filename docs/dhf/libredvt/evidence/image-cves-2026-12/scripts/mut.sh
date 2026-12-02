#!/bin/bash
# Mutation check for the apt pinning part of TestImageIsPinnedNonRootAndOffline.
cd /home/odin1971/Documents/GitHub/libre-rws || exit 2
DF=deploy/docker/Dockerfile.dvt
cp "$DF" /home/odin1971/.hermes/profiles/librewt/cache/scratch/cves/Dockerfile.dvt.orig
run() { rws-go test -count=1 -timeout 90s -run TestImageIsPinnedNonRootAndOffline ./modules/dvt/cmd/libredvt/ >/home/odin1971/.hermes/profiles/librewt/cache/scratch/cves/mut-out.txt 2>&1; echo $?; }
echo "baseline rc=$(run)"
mut() {
  name=$1; shift
  python3 /home/odin1971/.hermes/profiles/librewt/cache/scratch/cves/sub.py "$DF" "$@" || { echo "$name: PATTERN NOT FOUND"; cp /home/odin1971/.hermes/profiles/librewt/cache/scratch/cves/Dockerfile.dvt.orig "$DF"; return; }
  rc=$(run)
  if [ "$rc" != 0 ]; then echo "$name: KILLED (rc=$rc) $(grep -m1 -E 'not pinned|blanket' /home/odin1971/.hermes/profiles/librewt/cache/scratch/cves/mut-out.txt)"; else echo "$name: SURVIVED"; fi
  cp /home/odin1971/.hermes/profiles/librewt/cache/scratch/cves/Dockerfile.dvt.orig "$DF"
}
mut M1-unpinned-zstd 'libzstd1=1.5.4+dfsg2-5+deb12u1' 'libzstd1'
mut M2-unpinned-pam-first 'libpam0g=1.5.2-6+deb12u3' 'libpam0g'
mut M3-unpinned-zlib-last 'zlib1g=1:1.2.13.dfsg-1+deb12u1' 'zlib1g'
mut M4-blanket-upgrade 'apt-get update \' 'apt-get update \
 && apt-get -y upgrade \'
mut M5-dist-upgrade 'apt-get update \' 'apt-get update \
 && apt-get dist-upgrade -y \'
mut M6-extra-unpinned-pkg 'zlib1g=1:1.2.13.dfsg-1+deb12u1 \' 'zlib1g=1:1.2.13.dfsg-1+deb12u1 curl \'
echo "final rc=$(run)"
git diff --quiet HEAD -- "$DF" && echo "Dockerfile identical to HEAD?: yes (unexpected)" || echo "Dockerfile restored to working version"
cmp "$DF" /home/odin1971/.hermes/profiles/librewt/cache/scratch/cves/Dockerfile.dvt.orig && echo restored-ok
