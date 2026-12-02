#!/bin/bash
# Same Trivy image and flags as .github/workflows/qms.yml (blocking OS-package gate).
# Usage: bash trivy.sh IMAGE...
TRIVY=aquasec/trivy@sha256:8f6bb947dbc528902e11f2f5be52f7b519f6a39d5d148f41166f2040499768fb
cd /home/odin1971/Documents/GitHub/libre-rws || exit 2
for img in "$@"; do
  echo "== $img"
  docker run --rm -v /var/run/docker.sock:/var/run/docker.sock -v "$PWD":/repo:ro -w /repo "$TRIVY" \
    image --quiet --pkg-types os --severity HIGH,CRITICAL --ignore-unfixed \
    --ignorefile .trivyignore.yaml --exit-code 1 "$img"
  rc=$?
  echo "== $img rc=$rc"
done
