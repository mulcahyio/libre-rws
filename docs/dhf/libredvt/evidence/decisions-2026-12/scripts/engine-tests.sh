#!/bin/bash
# Issue #44: LibreDVT real-engine tests (CI job `libredvt` step), image build
# with VERSION=ci and the offline check, on the change's commit. The run
# wrote to a scratch folder (as 02-engine-tests.log and 03-image.log); the
# logs were copied here as 02-engine-tests.log and 02b-image-offline.log.
# Only the paths were made relative for this copy.
#   bash docs/dhf/libredvt/evidence/decisions-2026-12/scripts/engine-tests.sh OUTDIR   # from the repository root
cd "$(git rev-parse --show-toplevel)" || exit 2
OUT=${1:?output folder}
echo "commit $(git rev-parse HEAD) $(date -Is)" > "$OUT/02-engine-tests.log"
docker build -f deploy/docker/Dockerfile.dvt --target test --progress plain . >> "$OUT/02-engine-tests.log" 2>&1
rc=$?
echo "engine-tests exit: $rc" >> "$OUT/02-engine-tests.log"
echo "commit $(git rev-parse HEAD) $(date -Is)" > "$OUT/03-image.log"
docker build -f deploy/docker/Dockerfile.dvt --build-arg VERSION=ci -t libre/dvt:ci-dec44 . >> "$OUT/03-image.log" 2>&1
rc2=$?
echo "image build exit: $rc2" >> "$OUT/03-image.log"
docker run --rm --network none libre/dvt:ci-dec44 validate /opt/libredvt/plans/fixtures/ct_explicit_le.dcm >> "$OUT/03-image.log" 2>&1
rc3=$?
echo "offline validate exit: $rc3" >> "$OUT/03-image.log"
echo "DONE $rc $rc2 $rc3" >> "$OUT/03-image.log"
