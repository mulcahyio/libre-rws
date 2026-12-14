#!/bin/bash
# DCMTK 3.6.7 echoscu against LibreDCM before and after the ARTIM change (issue #62).
for DCM in libre/dcm:ci libre/dcm:artim; do
  docker network create i62 >/dev/null; docker run -d --name i62dcm --network i62 --network-alias dcm "$DCM" >/dev/null
  for _ in $(seq 1 40); do [ "$(docker inspect -f '{{.State.Health.Status}}' i62dcm)" = healthy ] && break; sleep 1; done
  echo "== $DCM $(docker inspect -f '{{.Id}}' $DCM)"
  for i in 1 2 3; do
    s=$(date +%s.%N); docker run --rm --network i62 --entrypoint echoscu rws-e2e-dcmtk -aet LIBREDVT -aec WRONG_AE dcm 11112 > o.txt 2>&1; rc=$?; e=$(date +%s.%N)
    echo "wrong called AE, try $i: exit $rc, $(python3 -c "print(f'{$e-$s:.2f}')")s (incl. container start): $(grep -m1 -iE 'reject|abort|error' o.txt | tr -s ' ')"
  done
  docker run --rm --network i62 --entrypoint echoscu rws-e2e-dcmtk -aet LIBREDVT -aec LIBREDCM dcm 11112 > o.txt 2>&1; echo "correct called AE: exit $? $(grep -m1 -iE 'error|reject' o.txt)"
  docker logs i62dcm 2>&1 | grep -c "scp rejected association" | sed 's/^/LibreDCM log lines "scp rejected association": /'
  docker rm -f i62dcm >/dev/null; docker network rm i62 >/dev/null
done
rm -f o.txt
