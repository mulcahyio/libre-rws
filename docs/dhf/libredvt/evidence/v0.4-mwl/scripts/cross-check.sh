#!/usr/bin/env bash
# LibreDVT 0.4 W1: the mwl step against independent worklist servers, with
# synthetic data in throw-away containers.
#   - DCMTK 3.6.9 wlmscpfs, told to return the character set of the worklist
#     file (-csk)
#   - the same server as it starts by default (-cs0): it returns ISO_IR 100
#     text without Specific Character Set, which PS3.4 K.4.1.1.3.2 does not
#     allow, so the step must FAIL (DVT-SRS-206)
#   - Orthanc with its Worklists plugin (pinned by digest)
# Orthanc is expected to FAIL the return-key check: in the design spike it
# left out Type 2 keys its file did not hold. The step must name them.
#
#   DVT=<image built from this tree> TK=<image with DCMTK 3.6.9> \
#     bash docs/dhf/libredvt/evidence/v0.4-mwl/scripts/cross-check.sh OUTDIR
# Exits 0 only when every run ended as stated here and no value of a returned
# item is in an artefact of a production run.
set -u
DVT=${DVT:?LibreDVT image built from this tree}
TK=${TK:?image with DCMTK 3.6.9}
ORT=orthancteam/orthanc:26.11.1@sha256:25738bcd515926ac8d33cacf09729a410a32c0a65d6cb8e61bd86fce81a4cd30
HERE=$(cd "$(dirname "$0")" && pwd)
OUT=${1:?output folder}; mkdir -p "$OUT"; OUT=$(cd "$OUT" && pwd); chmod 777 "$OUT"
W=$(mktemp -d); chmod 777 "$W"
N=dvt04mwl; bad=0
clean() { docker rm -f $N-wl $N-wl0 $N-ort >/dev/null 2>&1; docker network rm $N >/dev/null 2>&1; }
trap clean EXIT; clean; docker network create $N >/dev/null || exit 2

echo "commit $(git -C "$HERE" rev-parse HEAD), uncommitted files: $(git -C "$HERE" status --porcelain -- . ../../../../../../modules | wc -l), $(date -u +%Y-%m-%dT%H:%M:%SZ)"
for i in "$DVT" "$TK" "$ORT"; do echo "image $i $(docker inspect -f '{{.Id}}' "$i")"; done
docker run --rm --entrypoint wlmscpfs "$TK" --version 2>&1 | head -1

docker run --rm -u 0 -v "$HERE":/s:ro -v "$W":/w --entrypoint python3 "$DVT" /s/fixtures.py || exit 2
docker run -d --name $N-wl --network $N --network-alias wl -v "$W/wl/dcmtk":/wl --entrypoint wlmscpfs "$TK" -v -csk -dfp /wl 11112 >/dev/null
docker run -d --name $N-wl0 --network $N --network-alias wl0 -v "$W/wl/dcmtk":/wl --entrypoint wlmscpfs "$TK" -v -dfp /wl 11112 >/dev/null
docker run -d --name $N-ort --network $N --network-alias ort -v "$W/wl/orthanc":/wl -e WORKLISTS_PLUGIN_ENABLED=true -e ORTHANC__AUTHENTICATION_ENABLED=false \
  -e ORTHANC_JSON='{"Worklists":{"Enable":true,"Directory":"/wl","DeleteWorklistsOnStableStudy":false},"DicomAet":"ORTHANC","DicomModalities":{"mod":["DVTMOD","mod",11115]},"DicomCheckCalledAet":true}' "$ORT" >/dev/null
for _ in $(seq 40); do docker logs $N-ort 2>&1 | grep -q "Orthanc has started" && break; sleep 1; done

cat > "$OUT/targets.yaml" <<'EOF'
targets:
  - {name: wl-lab, class: lab, protocol: dimse, host: wl, port: 11112, called_aet: WLM, calling_aet: DVTMOD}
  - {name: wl-prod, class: production, protocol: dimse, host: wl, port: 11112, called_aet: WLM, calling_aet: DVTMOD}
  - {name: wl0-lab, class: lab, protocol: dimse, host: wl0, port: 11112, called_aet: WLM, calling_aet: DVTMOD}
  - {name: ort-lab, class: lab, protocol: dimse, host: ort, port: 4242, called_aet: ORTHANC, calling_aet: DVTMOD}
  - {name: ort-prod, class: production, protocol: dimse, host: ort, port: 4242, called_aet: ORTHANC, calling_aet: DVTMOD}
EOF

run() { # label target want(0 pass, 1 fail) text-in-the-log step-fields
  printf 'name: %s\ntarget: %s\ntimeout: 10s\nsteps:\n  - {id: q, type: mwl, %s}\n' "$1" "$2" "$5" > "$OUT/$1.yaml"
  docker run --rm --network $N -v "$OUT":/out "$DVT" run -targets /out/targets.yaml -target "$2" \
    -junit "/out/$1-junit.xml" -html "/out/$1-report.html" -json "/out/$1-run.json" "/out/$1.yaml" > "$OUT/$1.log" 2>&1
  local rc=$? ok=yes
  [ "$rc" = "$3" ] || ok=NO
  [ -s "$OUT/$1-run.json" ] || ok=NO
  [ -z "$4" ] || grep -q -- "$4" "$OUT/$1-run.json" || ok=NO
  [ $ok = yes ] || bad=$((bad + 1))
  echo "$1: exit $rc, as stated: $ok"
}
day="station_aet: DVTMOD, start_date: 20261223, modality: CT"
echo "== wlmscpfs"
run wl-day           wl-lab  0 "" "$day, expect_items: [{sps_id: ZQXS1}]"
run wl-range         wl-lab  0 "" "station_aet: DVTMOD, start_date: 20261223-20261224, min_items: 2"
run wl-patient       wl-lab  0 "" "patient_id: ZQXID3, expect_items: [{accession_number: ZQXA3}]"
run wl-none          wl-lab  0 "" "station_aet: NOBODY, start_date: 20261223, expect_none: true"
run wl-none-minimum  wl-lab  1 "mwl.min_items" "station_aet: NOBODY, start_date: 20261223, min_items: 1"
run wl-wrong-item    wl-lab  1 "mwl.expected_item" "$day, expect_items: [{sps_id: ZQXS2}]"
run wl-limit         wl-lab  1 "max_items (1)" "station_aet: DVTMOD, start_date: 20261223-20261224, max_items: 1, min_items: 1"
run wl-prod-masked   wl-prod 0 '"masked":' "$day, min_items: 1"
run wl-prod-refused  wl-prod 1 "DVT-SRS-191" "$day, patient_id: \"1\", min_items: 1"
echo "== wlmscpfs without -csk: text without its character set must fail"
run wl0-no-charset   wl0-lab 1 "PatientName needs a Specific Character Set" "$day, expect_items: [{sps_id: ZQXS1}]"
echo "== Orthanc: the return-key check must fail and name what is missing"
run ort-day          ort-lab  1 " absent" "$day, min_items: 1"
run ort-prod-masked  ort-prod 1 " absent" "$day, min_items: 1"

echo "== returned values in the artefacts"
held() { grep -l -a -E "ZQX|19010203|67686\.9\.3\.1000\.[0-9]" "$OUT/$1"-* "$OUT/$1.log" 2>/dev/null | wc -l; }
for l in wl-prod-masked ort-prod-masked; do n=$(held $l); echo "$l: in $n files"; [ "$n" = 0 ] || bad=$((bad + 1)); done
n=$(held wl-day); echo "wl-day (lab, negative control): in $n files"; [ "$n" -gt 0 ] || bad=$((bad + 1))
grep -h -o "[A-Za-z.]* absent" "$OUT/ort-day-run.json" | sort -u | sed 's/^/Orthanc: /'
docker logs $N-wl > "$OUT/server-wlmscpfs.log" 2>&1; docker logs $N-wl0 > "$OUT/server-wlmscpfs-default.log" 2>&1; docker logs $N-ort > "$OUT/server-orthanc.log" 2>&1
echo "not as stated: $bad"
[ $bad = 0 ]
