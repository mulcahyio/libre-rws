#!/usr/bin/env bash
# LibreDVT 0.4, profile ihe-rad-5 (DVT-SRS-207) against independent worklist
# servers: DCMTK 3.6.9 wlmscpfs and Orthanc's Worklists plugin. Synthetic
# data (fixtures.py: one item per rule), throw-away containers.
#
#   DVT=<image built from this tree> TK=<image with DCMTK 3.6.9> \
#     bash docs/dhf/libredvt/evidence/v0.4-mwl-rad5/scripts/cross-check-rad5.sh OUTDIR
#
# Each broken item must fail with the profile, with the rule named, and pass
# without it. Three cases cannot be made with wlmscpfs and must pass there
# (seen with DCMTK's own findscu): it returns a requested Code Meaning that
# its file lacks as an empty element, which the rule allows, and it does not
# support the reason code sequence and leaves it out. The query is also read from DCMTK's own debug log. Exits 0 only
# when all of that holds and no returned value is in a production artefact.
set -u
DVT=${DVT:?LibreDVT image built from this tree}
TK=${TK:?image with DCMTK 3.6.9}
ORT=orthancteam/orthanc:26.11.1@sha256:25738bcd515926ac8d33cacf09729a410a32c0a65d6cb8e61bd86fce81a4cd30
HERE=$(cd "$(dirname "$0")" && pwd)
OUT=${1:?output folder}; mkdir -p "$OUT"; OUT=$(cd "$OUT" && pwd); chmod 777 "$OUT"
W=$(mktemp -d); chmod 777 "$W"
N=dvt04rad5; bad=0
clean() { docker rm -f $N-wl $N-ort >/dev/null 2>&1; docker network rm $N >/dev/null 2>&1; }
trap clean EXIT; clean; docker network create $N >/dev/null || exit 2

echo "commit $(git -C "$HERE" rev-parse HEAD), $(date -u +%Y-%m-%dT%H:%M:%SZ)"
for i in "$DVT" "$TK" "$ORT"; do echo "image $i $(docker inspect -f '{{.Id}}' "$i")"; done
docker run --rm -u 0 -v "$HERE":/s:ro -v "$W":/w --entrypoint python3 "$DVT" -B /s/fixtures.py || exit 2
docker run -d --name $N-wl --network $N --network-alias wl -v "$W/wl/dcmtk":/wl --entrypoint wlmscpfs "$TK" -d -csk -dfp /wl 11112 >/dev/null
docker run -d --name $N-ort --network $N --network-alias ort -v "$W/wl/orthanc":/wl -e WORKLISTS_PLUGIN_ENABLED=true -e ORTHANC__AUTHENTICATION_ENABLED=false \
  -e ORTHANC_JSON='{"Worklists":{"Enable":true,"Directory":"/wl","DeleteWorklistsOnStableStudy":false},"DicomAet":"ORTHANC","DicomModalities":{"mod":["DVTMOD","mod",11115]},"DicomCheckCalledAet":true}' "$ORT" >/dev/null
for _ in $(seq 40); do docker logs $N-ort 2>&1 | grep -q "Orthanc has started" && break; sleep 1; done

cat > "$OUT/targets.yaml" <<'EOF'
targets:
  - {name: wl-lab, class: lab, protocol: dimse, host: wl, port: 11112, called_aet: WLM, calling_aet: DVTMOD}
  - {name: wl-prod, class: production, protocol: dimse, host: wl, port: 11112, called_aet: WLM, calling_aet: DVTMOD}
  - {name: ort-lab, class: lab, protocol: dimse, host: ort, port: 4242, called_aet: ORTHANC, calling_aet: DVTMOD}
  - {name: ort-prod, class: production, protocol: dimse, host: ort, port: 4242, called_aet: ORTHANC, calling_aet: DVTMOD}
EOF
run() { # label target want(0 pass, 1 fail) text-in-the-report station extra-fields
  printf 'name: %s\ntarget: %s\ntimeout: 10s\nsteps:\n  - {id: q, type: mwl, station_aet: %s, start_date: 20261223, min_items: 1%s}\n' "$1" "$2" "$5" "$6" > "$OUT/$1.yaml"
  docker run --rm --network $N -v "$OUT":/out "$DVT" run -targets /out/targets.yaml -target "$2" \
    -junit "/out/$1-junit.xml" -html "/out/$1-report.html" -json "/out/$1-run.json" "/out/$1.yaml" > "$OUT/$1.log" 2>&1
  local rc=$? ok=yes
  [ "$rc" = "$3" ] || ok=NO
  [ -s "$OUT/$1-run.json" ] || ok=NO
  [ -z "$4" ] || grep -q -- "$4" "$OUT/$1-run.json" || ok=NO
  [ $ok = yes ] || bad=$((bad + 1))
  echo "$1: exit $rc, as stated: $ok"
}
P=", profile: ihe-rad-5"
lacks() { [ $s = ort ] && echo "1|$1: CodeMeaning absent in 1 of 1" || echo "0|"; }
for s in ort wl; do
  echo "== $s"
  run $s-ok $s-lab 0 "Rev. 23.0" RAD5OK "$P"
  run $s-prod-ok $s-prod 0 "Rev. 23.0" RAD5OK "$P"
  while IFS='|' read -r st want text; do
    run "$s-$st" $s-lab "$want" "$text" "$st" "$P"
    run "$s-$st-plain" $s-lab 0 "" "$st" ""
  done <<EOF
RAD5ACC|1|AccessionNumber has no value
RAD5REQ|$(lacks RequestedProcedureCodeSequence)
RAD5PROT|$(lacks ScheduledProtocolCodeSequence)
RAD5REAS|$(lacks ReasonForRequestedProcedureCodeSequence)
RAD5TWO|1|ReferencedStudySequence holds 2 references
RAD5OTHER|1|does not refer to the StudyInstanceUID
EOF
  run $s-prod-bad $s-prod 1 "does not refer to the StudyInstanceUID" RAD5OTHER "$P"
done

echo "== the query as DCMTK decoded it"
docker logs $N-wl > "$W/wl.log" 2>&1
python3 -B - "$W/wl.log" <<'EOF' || bad=$((bad + 1))
import re, sys
log = open(sys.argv[1], encoding="utf-8", errors="replace").read()
reqs = [r.split("====")[0] for r in log.split("Find SCP Request Identifiers:")[1:]]
reqs = reqs[::2]  # each query is logged twice: as received, then without the keys wlmscpfs does not support
seen = {}
for r in reqs:
    k = (len(re.findall(r"\(0008,0104\)", r)), len(re.findall(r"\(0040,100a\)", r)))
    seen[k] = seen.get(k, 0) + 1
print("requests by (Code Meaning, reason code sequence):", seen)
sys.exit(0 if seen == {(3, 1): 9, (0, 0): 6} else 1)  # with and without the profile
EOF
grep -a -m1 -A60 -i "Find SCP Request Identifiers" "$W/wl.log" > "$OUT/dcmtk-request.txt"

echo "== returned values in the artefacts"
held() { grep -l -a -E "ZQX|67686\.9\.3\.1000\.[0-9]" "$OUT/$1"-*.json "$OUT/$1"-*.html "$OUT/$1"-*.xml "$OUT/$1.log" 2>/dev/null | wc -l; }
for l in wl-prod-ok wl-prod-bad ort-prod-ok ort-prod-bad; do n=$(held $l); echo "$l: in $n files"; [ "$n" = 0 ] || bad=$((bad + 1)); done
n=$(held wl-ok); echo "wl-ok (lab, negative control): in $n files"; [ "$n" -gt 0 ] || bad=$((bad + 1))
echo "not as stated: $bad"
[ $bad = 0 ]
