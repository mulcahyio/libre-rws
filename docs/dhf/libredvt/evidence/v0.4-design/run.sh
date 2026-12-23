#!/usr/bin/env bash
# LibreDVT 0.4 design spike: real peers, throw-away containers, synthetic data.
set -u
DVT=${DVT:-libre/dvt:0.3.0}
D4=dcm4che/dcm4che-tools:5.35.1@sha256:b5a622b6e2050ca24c38788b5defa71347bfc9f76e3aa467266d4d8cc9bbd6ce
ORT=orthancteam/orthanc:26.11.1@sha256:25738bcd515926ac8d33cacf09729a410a32c0a65d6cb8e61bd86fce81a4cd30
TK=${TK:-dvt-rc-dcmtk-trixie}   # Debian trixie + dcmtk 3.6.9
HERE=$(cd "$(dirname "$0")" && pwd); W=$(mktemp -d); chmod 777 "$W"
N=dvt04spike; PRE=dvt04s
clean() { docker ps -aq --filter "name=^$PRE-" | xargs -r docker rm -f >/dev/null 2>&1; docker network rm $N >/dev/null 2>&1; }
trap clean EXIT; clean; docker network create $N >/dev/null
py() { docker run --rm --network $N --name $PRE-py --network-alias mod -u 0 -v "$HERE":/s:ro -v "$W":/w --entrypoint python3 "$DVT" "$@"; }
d4() { local n=$1; shift; docker run --rm --network $N --name $PRE-$n --network-alias "$n" -v "$W":/w --entrypoint /bin/sh "$D4" -c "$*" 2>&1; }
sec() { printf '\n== %s\n' "$*"; }
py /s/fixtures.py

sec "wlmscpfs (DCMTK)"
docker run -d --name $PRE-wl --network $N --network-alias wl -v "$W/wl/dcmtk":/wl --entrypoint wlmscpfs $TK -v -dfp /wl 11112 >/dev/null; sleep 2
py /s/scu.py mwl wl 11112 WLM
docker logs $PRE-wl 2>&1 | grep -i -E "^[EW]:" | sort | uniq -c | head

sec "Orthanc: worklist, then Storage Commitment"
docker run -d --name $PRE-ort --network $N --network-alias ort -v "$W/wl/orthanc":/wl -e WORKLISTS_PLUGIN_ENABLED=true -e ORTHANC__AUTHENTICATION_ENABLED=false \
  -e ORTHANC_JSON='{"Worklists":{"Enable":true,"Directory":"/wl","DeleteWorklistsOnStableStudy":false},"DicomAet":"ORTHANC","DicomModalities":{"mod":["DVTMOD","mod",11115],"pacs":["DVTPACS","emu",11112]},"DicomCheckCalledAet":true}' $ORT >/dev/null
for _ in $(seq 40); do docker logs $PRE-ort 2>&1 | grep -q "Orthanc has started" && break; sleep 1; done
py /s/scu.py mwl ort 4242 ORTHANC
docker run --rm --network $N --name $PRE-st -v "$W":/w --entrypoint storescu $TK -aet DVTMOD -aec ORTHANC ort 4242 /w/img/1.dcm && echo "stored 1.dcm"
py /s/scu.py commit ort 4242 ORTHANC new
py /s/scu.py commit ort 4242 ORTHANC same

sec "mppsscp (dcm4che), default validation"
docker run -d --name $PRE-mp --network $N --network-alias mp --entrypoint /opt/dcm4che/bin/mppsscp $D4 -b MPPSSCP:11112 --directory /tmp/mpps >/dev/null; sleep 5
py /s/scu.py mpps mp 11112 MPPSSCP

for m in same new; do
  sec "dcmqrscp (dcm4che), commitment, $m association"
  F=""; [ $m = same ] && F=--stgcmt-same-assoc
  docker run -d --name $PRE-qr$m --network $N --network-alias qr$m --entrypoint /bin/sh $D4 -c \
   "printf 'DVTMOD=mod:11115\n' >/tmp/ae.properties; mkdir -p /tmp/m; exec /opt/dcm4che/bin/dcmqrscp -b QRSCP:11112 --dicomdir /tmp/m/DICOMDIR --ae-config /tmp/ae.properties $F" >/dev/null; sleep 6
  docker run --rm --network $N --name $PRE-st -v "$W":/w --entrypoint storescu $TK -aet DVTMOD -aec QRSCP qr$m 11112 /w/img/1.dcm && echo "stored 1.dcm"
  py /s/scu.py commit qr$m 11112 QRSCP $m
  docker logs $PRE-qr$m 2>&1 | grep -E "WARN|ERROR|Exception" | head -5
done

emu() { docker rm -f $PRE-emu >/dev/null 2>&1; docker run -d --name $PRE-emu --network $N --network-alias emu -e MODE=$1 -e REPORT_HOST=$2 -e REPORT_PORT=$3 -v "$HERE":/s:ro -v "$W":/w --entrypoint python3 "$DVT" /s/emu.py >/dev/null; sleep 2; }
emulog() { echo "- emulator log"; docker logs $PRE-emu 2>&1 | grep -E "^EMU|Error" | sed 's/(0000,0002).*/response received/'; }

sec "pynetdicom emulator prototype against independent clients, report on a new association"
emu new cl 11114
echo "- DCMTK findscu -W, items returned:"; docker run --rm --network $N --name $PRE-fs --entrypoint findscu $TK -W -aet DVTMOD -aec DVTPACS -k "ScheduledProcedureStepSequence[0].Modality" -k PatientID emu 11112 2>&1 | grep -c "Find Response.*Pending"
echo "- dcm4che findscu -M MWL"; d4 cl "/opt/dcm4che/bin/findscu -b DVTMOD -c DVTPACS@emu:11112 -M MWL -r PatientID" | grep -E "C-FIND-RSP\[" | sed 's/.*C-FIND-RSP/C-FIND-RSP/'
echo "- dcm4che modality --mpps --stgcmt"; d4 cl "timeout 25 /opt/dcm4che/bin/modality --mpps --stgcmt -b DVTMOD@0.0.0.0:11114 -c DVTPACS@emu:11112 /w/img" | grep -E "RSP\[|RQ\[|ERROR|Exception" | sed 's/^.* - //'
emulog

sec "same emulator, Orthanc as Storage Commitment SCU"
emu new ort 4242
docker run --rm --network $N --name $PRE-st -v "$W":/w --entrypoint storescu $TK -aet DVTMOD -aec DVTPACS emu 11112 /w/img/1.dcm && echo "stored 1.dcm"
docker run --rm --network $N --name $PRE-rest --entrypoint python3 "$DVT" -c '
import json,time,urllib.request as u
b={"DicomInstances":[{"SOPClassUID":"1.2.840.10008.5.1.4.1.1.2","SOPInstanceUID":"1.3.6.1.4.1.67686.9.3.400.1.1.%s"%x} for x in ("1","77")]}
r=json.load(u.urlopen(u.Request("http://ort:8042/modalities/pacs/storage-commitment",json.dumps(b).encode())))
time.sleep(4); d=json.load(u.urlopen("http://ort:8042"+r["Path"])); print("Orthanc saw:",d["Status"],"success",[i["SOPInstanceUID"][-5:] for i in d.get("Success",[])],"failures",[(i["SOPInstanceUID"][-5:],i["Description"]) for i in d.get("Failures",[])])'
emulog

sec "dcm4che stgcmtscu against the emulator (even presentation context ID)"
emu same cl 11114
d4 cl "timeout 12 /opt/dcm4che/bin/stgcmtscu -b DVTMOD -c DVTPACS@emu:11112 --keep-alive --directory /tmp/r /w/img" | grep -E "ASSOCIATE-(RQ|AC|RJ)|ABORT|ERROR|Exception" | sed 's/^.* - //'; echo "stopped after 12 s: no answer to the association request"
emulog

sec "report sent before the N-ACTION response (pynetdicom on both sides)"
emu before cl 11114
docker run --rm --network $N --name $PRE-st -v "$W":/w --entrypoint storescu $TK -aet DVTMOD -aec DVTPACS emu 11112 /w/img/1.dcm && echo "stored 1.dcm"
py /s/scu.py commit emu 11112 DVTPACS same

sec "raw A-ASSOCIATE-RQ of dcm4che stgcmtscu"
docker rm -f $PRE-emu >/dev/null; docker run -d --name $PRE-raw --network $N --network-alias emu -v "$HERE":/s:ro --entrypoint python3 "$DVT" -u /s/rawrq.py >/dev/null; sleep 1
d4 cl "timeout 6 /opt/dcm4che/bin/stgcmtscu -b DVTMOD -c DVTPACS@emu:11112 /w/img" >/dev/null; docker logs $PRE-raw
