#!/usr/bin/env bash
# LibreDVT 0.4 W2: the mpps step against dcm4che's mppsscp (Java, shares no
# code with LibreDVT or its worker), with a packet capture. Synthetic data,
# throw-away containers on their own network.
#
#   DVT=<image built from this tree> TK=<image with DCMTK 3.6.9> \
#     bash docs/dhf/libredvt/evidence/v0.4-mpps/scripts/cross-check-mpps.sh OUTDIR
#
# Three servers: "strict" checks every request against its own attribute
# lists; "lax" (--no-validate) accepts an N-CREATE that is not IN PROGRESS;
# "deaf" (--no-validate --ignore) keeps no state and accepts everything. The
# last two are positive controls made by software that is not ours.
# mpps-check.py then compares the report, the capture (tshark) and the files
# the strict server stored (DCMTK dcm2json).
set -u
DVT=${DVT:?LibreDVT image built from this tree}
TK=${TK:?image with DCMTK 3.6.9}
D4=dcm4che/dcm4che-tools:5.35.1@sha256:b5a622b6e2050ca24c38788b5defa71347bfc9f76e3aa467266d4d8cc9bbd6ce
SHOOT=nicolaka/netshoot@sha256:7c6d613e96cbd29bc74f2d1d35035eeb2ec5e7b1cfbbc3277bd697bc3db7b40a
HERE=$(cd "$(dirname "$0")" && pwd)
OUT=${1:?output folder}; mkdir -p "$OUT"; OUT=$(cd "$OUT" && pwd); chmod 777 "$OUT"
W=$(mktemp -d); chmod 777 "$W"; mkdir -m 777 "$W/strict" "$W/lax" "$W/stored"
N=dvt04mpps; bad=0
clean() { docker rm -f $N-strict $N-lax $N-deaf $N-cap >/dev/null 2>&1; docker network rm $N >/dev/null 2>&1; }
trap clean EXIT; clean; docker network create $N >/dev/null || exit 2

echo "commit $(git -C "$HERE" rev-parse HEAD), $(date -u +%Y-%m-%dT%H:%M:%SZ)"
for i in "$DVT" "$TK" "$D4" "$SHOOT"; do echo "image $i $(docker inspect -f '{{.Id}}' "$i")"; done
scp() { # name, options
  local n=$1; shift
  docker run -d --name "$N-$n" --network $N --network-alias "$n" -v "$W":/w --entrypoint /opt/dcm4che/bin/mppsscp "$D4" -b MPPSSCP:11112 "$@" >/dev/null
  for _ in $(seq 30); do docker logs "$N-$n" 2>&1 | grep -q "Start TCP Listener" && return; sleep 1; done
  echo "$n did not start"; exit 2
}
scp strict --directory /w/strict
scp lax --no-validate --directory /w/lax
scp deaf --no-validate --ignore
docker run -d --name $N-cap --net container:$N-strict --cap-add NET_RAW --cap-add NET_ADMIN -v "$W":/cap \
  --entrypoint tcpdump "$SHOOT" -i any -U -s 0 -w /cap/mpps.pcap tcp port 11112 >/dev/null
sleep 3

{ echo "targets:"; for t in strict lax deaf; do
  echo "  - {name: $t, class: lab, protocol: dimse, host: $t, port: 11112, called_aet: MPPSSCP, calling_aet: DVTMOD}"; done; } > "$OUT/targets.yaml"
run() { # label target want-exit text-in-the-report steps...
  local label=$1 target=$2 want=$3 text=$4; shift 4
  { printf 'name: %s\ntarget: %s\ntimeout: 10s\nsteps:\n' "$label" "$target"; for s in "$@"; do echo "  - {$s}"; done; } > "$OUT/$label.yaml"
  docker run --rm --network $N -v "$OUT":/out "$DVT" run -targets /out/targets.yaml -target "$target" \
    -junit "/out/$label-junit.xml" -html "/out/$label-report.html" -json "/out/$label-run.json" "/out/$label.yaml" > "$OUT/$label.log" 2>&1
  local rc=$? ok=yes
  [ "$rc" = "$want" ] && [ -s "$OUT/$label-run.json" ] || ok=NO
  [ -z "$text" ] || grep -q -- "$text" "$OUT/$label-run.json" || ok=NO
  [ $ok = yes ] || bad=$((bad + 1))
  echo "$label: exit $rc, as stated: $ok"
}
run completed strict 0 "" "id: m, type: mpps"
run discontinued strict 0 "" "id: m, type: mpps, final: discontinued"
run plain strict 0 "" "id: m, type: mpps, refusals: false"
run phases strict 0 "" "id: a, type: mpps, phase: start" "id: z, type: mpps, phase: finish, start: a"
run unfinished strict 0 "mpps.cleanup" "id: a, type: mpps, phase: start"
run lax lax 1 "mpps.refused.not_in_progress" "id: m, type: mpps"
run deaf deaf 1 "mpps.refused.after_final" "id: m, type: mpps"

echo "== assertions that did not pass"
for l in completed discontinued plain phases unfinished lax deaf; do
  python3 -B - "$OUT/$l-run.json" "$l" <<'EOF'
import json, sys
r = json.load(open(sys.argv[1]))
a = [x["outcome"] + ":" + x["id"] + " " + x["actual"] for s in r["steps"] for x in s["evidence"]["assertions"] if x["outcome"] != "pass"]
print(f"{sys.argv[2]}: verdict {r['verdict']}; {a or 'none'}; left open: {[u for s in r['steps'] for u in s['evidence']['mpps'].get('left_open') or []]}")
EOF
done
sleep 1; docker stop -t 5 $N-cap >/dev/null
docker run --rm -v "$W":/cap:ro --entrypoint tshark "$SHOOT" -r /cap/mpps.pcap -d tcp.port==11112,dicom -Y dicom -V > "$OUT/decoded.txt" 2> "$OUT/tshark.err"
docker run --rm -u 0 -v "$W":/w --entrypoint sh "$TK" -c 'cd /w/strict && for f in *; do dcm2json "$f" "/w/stored/$f.json" || exit 1; done; chmod -R a+rX /w'
cp "$W"/stored/*.json "$OUT/"
echo "== report, capture and stored files"
python3 -B "$HERE/mpps-check.py" "$OUT/decoded.txt" "$W/stored" "$OUT"/{completed,discontinued,plain,phases,unfinished}-run.json || bad=$((bad + 1))
echo "not as stated: $bad"
[ $bad = 0 ]
