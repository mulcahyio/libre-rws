#!/usr/bin/env bash
# LibreDVT 0.4 W1: packet capture of the mwl step against DCMTK 3.6.9
# wlmscpfs, decoded with Wireshark's tshark and compared with LibreDVT's
# report (risk-management.md §2.3, "one packet capture per service").
# Synthetic data (fixtures.py), throw-away containers.
#
#   DVT=<image built from this tree> TK=<image with DCMTK 3.6.9> \
#     bash docs/dhf/libredvt/evidence/v0.4-mwl/scripts/wire-check.sh OUTDIR
set -u
DVT=${DVT:?LibreDVT image built from this tree}
TK=${TK:?image with DCMTK 3.6.9}
SHOOT=nicolaka/netshoot@sha256:7c6d613e96cbd29bc74f2d1d35035eeb2ec5e7b1cfbbc3277bd697bc3db7b40a
HERE=$(cd "$(dirname "$0")" && pwd)
OUT=${1:?output folder}; mkdir -p "$OUT"; OUT=$(cd "$OUT" && pwd); chmod 777 "$OUT"
W=$(mktemp -d); chmod 777 "$W"
N=dvt04wire
clean() { docker rm -f $N-wl $N-cap >/dev/null 2>&1; docker network rm $N >/dev/null 2>&1; }
trap clean EXIT; clean; docker network create $N >/dev/null || exit 2

echo "commit $(git -C "$HERE" rev-parse HEAD), $(date -u +%Y-%m-%dT%H:%M:%SZ)"
for i in "$DVT" "$TK" "$SHOOT"; do echo "image $i $(docker inspect -f '{{.Id}}' "$i")"; done
docker run --rm --entrypoint sh "$SHOOT" -c 'tcpdump --version 2>&1 | head -1; tshark --version | head -1'
docker run --rm -u 0 -v "$HERE":/s:ro -v "$W":/w --entrypoint python3 "$DVT" /s/fixtures.py || exit 2
docker run -d --name $N-wl --network $N --network-alias wl -v "$W/wl/dcmtk":/wl --entrypoint wlmscpfs "$TK" -v -csk -dfp /wl 11112 >/dev/null
docker run -d --name $N-cap --net container:$N-wl --cap-add NET_RAW --cap-add NET_ADMIN -v "$W":/cap \
  --entrypoint tcpdump "$SHOOT" -i any -U -s 0 -w /cap/mwl.pcap tcp port 11112 >/dev/null
sleep 3

cat > "$OUT/targets.yaml" <<'EOF'
targets:
  - {name: wl-lab, class: lab, protocol: dimse, host: wl, port: 11112, called_aet: WLM, calling_aet: DVTMOD}
  - {name: wl-prod, class: production, protocol: dimse, host: wl, port: 11112, called_aet: WLM, calling_aet: DVTMOD}
EOF
run() { # label target step-fields
  printf 'name: %s\ntarget: %s\ntimeout: 10s\nsteps:\n  - {id: q, type: mwl, %s}\n' "$1" "$2" "$3" > "$OUT/$1.yaml"
  docker run --rm --network $N -v "$OUT":/out "$DVT" run -targets /out/targets.yaml -target "$2" \
    -json "/out/$1-run.json" "/out/$1.yaml" > "$OUT/$1.log" 2>&1
  echo "$1: exit $? :: $(tail -1 "$OUT/$1.log")"
}
range="station_aet: DVTMOD, start_date: 20261223-20261224"
run wire-range wl-lab "$range, min_items: 2"
run wire-limit wl-lab "$range, max_items: 1, min_items: 1"
run wire-prod wl-prod "$range, min_items: 2"
sleep 1; docker stop -t 5 $N-cap >/dev/null
docker run --rm -v "$W":/cap:ro --entrypoint tshark "$SHOOT" -r /cap/mwl.pcap -d tcp.port==11112,dicom -Y dicom -V \
  > "$OUT/decoded.txt" 2> "$OUT/tshark.err"
python3 "$HERE/wire-check.py" "$OUT/decoded.txt" "$OUT/wire-range-run.json" "$OUT/wire-limit-run.json" "$OUT/wire-prod-run.json"
