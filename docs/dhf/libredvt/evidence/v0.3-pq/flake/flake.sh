#!/bin/bash
# Repeat the v0.1 LibreDCM conformance plan against one LibreDCM plain container, N times per image.
N=${N:-12}; NET=flake-net; DCM=libre/dcm:ci
docker rm -f flake-dcm >/dev/null 2>&1; docker network rm $NET >/dev/null 2>&1; docker network create $NET >/dev/null
docker run -d --name flake-dcm --network $NET --network-alias libredcm-plain -e LIBRE_DCM_LOG_FORMAT=text -e LIBRE_DCM_REMOTE_AES=LIBREDVT=dvt-runner:11115 $DCM >/dev/null
for _ in $(seq 1 40); do [ "$(docker inspect -f '{{.State.Health.Status}}' flake-dcm)" = healthy ] && break; sleep 1; done
printf 'targets:\n  - {name: libredcm-lab, class: lab, protocol: dimse, host: libredcm-plain, port: 11112, called_aet: LIBREDCM, calling_aet: LIBREDVT}\n' > targets.yaml; chmod 644 targets.yaml
for img in libre/dvt:0.2.0 libre/dvt:0.3.0-dev libre/dvt:0.3.0-dev-pq; do
  f=0
  for i in $(seq 1 $N); do
    docker run --rm --name dvt-runner --network $NET -v $PWD:/out $img run -targets /out/targets.yaml -target libredcm-lab /opt/libredvt/plans/libredcm-conformance.yaml > run.log 2>&1
    grep -q "^failed .*reject-wrong-called-ae" run.log && f=$((f+1)) && grep "reject-wrong" run.log | cut -c1-120
  done
  echo "$img: reject-wrong-called-ae failed $f of $N"
done
docker rm -f flake-dcm >/dev/null; docker network rm $NET >/dev/null
