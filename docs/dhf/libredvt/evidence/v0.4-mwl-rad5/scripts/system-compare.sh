#!/usr/bin/env bash
# DVT-SRS-195 comparison for this change: ../../v0.4-mwl/scripts/system-compare.sh
# with another output folder (the run files are not committed, the log is).
#
#   IMG_B=<image built from this tree> bash system-compare.sh OUTDIR   # from the repository root
set -eu
HERE=$(cd "$(dirname "$0")" && pwd)
OUT=${1:?output folder}
: "${IMG_B:?image built from this tree}"
mkdir -p "$OUT"; S="$(cd "$OUT" && pwd)/run-compare.sh"
sed -e "s#^OUT=.*#OUT=$(cd "$OUT" && pwd)/run#" -e 's#"$PWD/$OUT":/out#"$OUT":/out#' "$HERE/../../v0.4-mwl/scripts/system-compare.sh" > "$S"
exec bash "$S"
