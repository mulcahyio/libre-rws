#!/bin/bash
# Card t_a5bbed57: LibreDVT image rebuild, engine positive controls, offline check, Trivy.
S=/home/odin1971/.hermes/profiles/librewt/cache/scratch/cves
cd /home/odin1971/Documents/GitHub/libre-rws || exit 2
echo "commit $(git rev-parse HEAD) dirty=$(git status --porcelain | wc -l)"
docker build --no-cache -f deploy/docker/Dockerfile.dvt --target test --progress plain . > "$S/libredvt-engine-tests.txt" 2>&1
rc=$?; echo "engine tests (docker build --target test) rc=$rc"
docker build -f deploy/docker/Dockerfile.dvt --build-arg VERSION=ci -t libre/dvt:ci . > "$S/build-dvt.txt" 2>&1
rc=$?; echo "image build rc=$rc"
docker run --rm --network none libre/dvt:ci validate /opt/libredvt/plans/fixtures/ct_explicit_le.dcm > "$S/offline.txt" 2>&1
rc=$?; echo "offline validate rc=$rc"
docker run --rm --entrypoint dpkg-query libre/dvt:ci -W libpam0g libpam-modules libpam-modules-bin libpam-runtime libzstd1 zlib1g
docker run --rm --entrypoint python3 libre/dvt:ci -c "import sys,zlib,ssl; print(sys.version.split()[0], 'zlib', zlib.ZLIB_RUNTIME_VERSION, ssl.OPENSSL_VERSION)"
bash "$S/trivy.sh" libre/dvt:ci libre/dcm:ci libre/wt:ci > "$S/after.txt" 2>&1
grep -E "^== .* rc=" "$S/after.txt"
grep -cE -- "^(=== RUN|--- PASS|--- FAIL|--- SKIP)" "$S/libredvt-engine-tests.txt"
echo "PASS lines: $(grep -c -- '--- PASS' "$S/libredvt-engine-tests.txt") FAIL: $(grep -c -- '--- FAIL' "$S/libredvt-engine-tests.txt") SKIP: $(grep -c -- '--- SKIP' "$S/libredvt-engine-tests.txt")"
grep -E "^#[0-9]+ [0-9.]+ (ok|FAIL|---)\s" "$S/libredvt-engine-tests.txt" | sed 's/^#[0-9]* [0-9.]* //' | grep -E "^(ok|FAIL)"
echo DONE
