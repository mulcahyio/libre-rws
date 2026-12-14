#!/bin/bash
# Repeat the v0.1 reject step against LibreDCM with a packet capture on LibreDCM's side (issue #59).
N=${N:-20}; NET=flake-net; DCM=${DCM:-libre/dcm:ci}; IMG=${IMG:-libre/dvt:0.2.0}
docker rm -f flake-dcm flake-cap >/dev/null 2>&1; docker network rm $NET >/dev/null 2>&1; docker network create $NET >/dev/null
docker run -d --name flake-dcm --network $NET --network-alias libredcm-plain -e LIBRE_DCM_LOG_FORMAT=text $DCM >/dev/null
for _ in $(seq 1 40); do [ "$(docker inspect -f '{{.State.Health.Status}}' flake-dcm)" = healthy ] && break; sleep 1; done
docker run -d --name flake-cap --net container:flake-dcm -v $PWD:/cap alpine:3 sh -c 'apk add -q tcpdump >/dev/null 2>&1 && tcpdump -i any -nn -U -w /cap/reject.pcap "tcp port 11112"' >/dev/null
sleep 8
cat > plan.yaml <<'P'
name: reject only
target: libredcm-lab
steps:
  - {id: reject-wrong-called-ae, type: reject, called_aet: NOT-LIBREDCM}
P
printf 'targets:\n  - {name: libredcm-lab, class: lab, protocol: dimse, host: libredcm-plain, port: 11112, called_aet: LIBREDCM, calling_aet: LIBREDVT}\n' > targets.yaml; chmod 644 targets.yaml plan.yaml
f=0
for i in $(seq 1 $N); do
  docker run --rm --name dvt-runner --network $NET -v $PWD:/out $IMG run -targets /out/targets.yaml -target libredcm-lab /out/plan.yaml > run.log 2>&1
  if grep -q "^failed" run.log; then f=$((f+1)); echo "run $i: FAILED at $(date -u +%T)"; fi
done
echo "$IMG: reject failed $f of $N"
sleep 2; docker rm -f flake-cap flake-dcm >/dev/null; docker network rm $NET >/dev/null
