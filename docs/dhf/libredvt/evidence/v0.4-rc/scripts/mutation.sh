#!/bin/bash
# LibreDVT 0.4.0-rc.1: one group of mutation checks, on the test stage of the
# release candidate. Old scripts run unchanged; output folders are given here.
#   bash docs/dhf/libredvt/evidence/v0.4-rc/scripts/mutation.sh v02|v03|v04 TESTIMAGE OUTDIR
set -u
cd "$(git rev-parse --show-toplevel)" || exit 2
G=$1 IMG=$2; mkdir -p "$3"; O=$(cd "$3" && pwd); E=docs/dhf/libredvt/evidence; T=$(mktemp -d)
export TMPDIR=$T
sed "s#^OUT=.*#OUT=$O/v02#" $E/v0.3-trixie/scripts/mutation-all.sh > "$T/v02.sh"
case $G in
v02)
  # The v0.2 scripts run the engine tests as this user on a named cache volume,
  # which Docker creates for root on a new machine (first run: cards 3 and 4 stopped there).
  docker run --rm -v rws-gocache:/cache --entrypoint chmod "$IMG" 777 /cache
  bash "$T/v02.sh" "$IMG"
  # M15 again: MPPS joined the list of lab-only steps, so its old text no longer matches.
  sed -e 's/case Store, Move, Qido, Wado, Stow:/case Store, Move, Qido, Wado, Stow, MPPS:/' -e 's/case Store, Move, Qido, Wado:/case Store, Move, Qido, Wado, MPPS:/' \
    $E/v0.2-foundation/scripts/mutation-check.sh > "$T/m15.sh"
  git worktree add -q --detach "$T/m15" HEAD
  (cd "$T/m15" && DVT_WORK="$T/m15w" bash "$T/m15.sh") > "$O/v02/card2-m15-reaimed.log" 2>&1
  grep '^M15' "$O/v02/card2-m15-reaimed.log"; git worktree remove --force "$T/m15" ;;
v03) # part 2 of the 0.3 script, then the mutants it had re-aimed
  sed -e "s#^OUT=.*#OUT=$O/v03#" -e '/^echo "== part 1/,/^bash .*rc-mutation-v02/d' $E/v0.3-rc/scripts/mutation-all.sh > "$T/v03.sh"
  bash "$T/v03.sh" "$IMG"
  python3 $E/v0.3-rc/scripts/mutation-retarget.py > "$O/v03/retarget.log" 2>&1; echo "retarget exit $? :: $(tail -1 "$O/v03/retarget.log")" ;;
v04)
  mkdir -p "$O/v04"
  ENGINES_IMG=$IMG python3 $E/v0.4-rc/scripts/mutation-reaim.py mpps all > "$O/v04/mwl-mpps.log" 2>&1; echo "mwl-mpps exit $? :: $(grep -E '^total' "$O/v04/mwl-mpps.log" | paste -sd';' -)"
  docker run --rm -v "$PWD":/repo -w /repo "$IMG" python3 -B $E/v0.4-tls-client-auth/scripts/mutation-client-auth.py worker > "$O/v04/client-auth-worker.log" 2>&1
  echo "client-auth-worker exit $? :: $(tail -1 "$O/v04/client-auth-worker.log")" ;;
esac 2>&1 | tee "$O/$G-summary.log"
echo "not killed, all logs:"; grep -rniE 'surviv|invalid|not found|not applied|setup error|no build' "$O" --include='*.log' | grep -viE 'survived[ :]*0|0 survived|invalid[ :]*0|total [0-9]+.*survived 0, invalid 0' | cut -c1-300 | tee "$O/$G-open.txt"
git status --porcelain -- modules
