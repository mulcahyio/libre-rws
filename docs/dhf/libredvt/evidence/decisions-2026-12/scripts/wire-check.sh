#!/bin/bash
# Issue #44 (decision 2 of 2026-12-01): wire check of the development-build
# and release-build identification with DCMTK 3.6.7 as the independent peer.
#   1. LibreDCM image built with VERSION=ci (development) and VERSION=0.2.0
#      (release): DCMTK echoscu -d logs what LibreDCM announces in the
#      A-ASSOCIATE-AC.
#   2. LibreDVT image built with VERSION=ci (development): an echo plan runs
#      against DCMTK storescp -d, whose log shows what LibreDVT announces in
#      the A-ASSOCIATE-RQ.
# Expectations (written before the run, from docs/qms/uid-registry.md §4):
#   LibreDCM ci     -> 1.3.6.1.4.1.67686.1.1.1.0.0 / LIBREDCM_DEV
#   LibreDCM 0.2.0  -> 1.3.6.1.4.1.67686.1.1.1.0.2 / LIBREDCM_0_2
#   LibreDVT ci     -> 1.3.6.1.4.1.67686.1.3.1.0.0 / LIBREDVT_DEV
#
#   bash docs/dhf/libredvt/evidence/decisions-2026-12/scripts/wire-check.sh   # from the repository root
cd "$(git rev-parse --show-toplevel)" || exit 1
E=docs/dhf/libredvt/evidence/decisions-2026-12
DCMTK=rws-e2e-dcmtk
NET=dec44-net
echo "commit $(git rev-parse --short HEAD), $(date -u +%Y-%m-%dT%H:%M:%SZ)"
fail=0
check() { # label expected-uid expected-name log
  local uid name
  # The first "Their ..." lines are printed before the peer answered (empty);
  # the last ones hold what the peer sent.
  uid=$(grep "Their Implementation Class UID:" "$4" | tail -n1 | sed 's/.*UID: *//' | tr -d '\r ')
  name=$(grep "Their Implementation Version Name:" "$4" | tail -n1 | sed 's/.*Name: *//' | tr -d '\r ')
  if [ "$uid" = "$2" ] && [ "$name" = "$3" ]; then echo "PASS $1: $uid / $name"; else echo "FAIL $1: got '$uid' / '$name', want '$2' / '$3'"; fail=1; return 1; fi
}
docker build -q -f deploy/docker/Dockerfile.dicom --build-arg VERSION=ci -t libre/dcm:dec44-ci . >/dev/null || { echo "FAIL build dcm ci"; exit 1; }
docker build -q -f deploy/docker/Dockerfile.dicom --build-arg VERSION=0.2.0 -t libre/dcm:dec44-rel . >/dev/null || { echo "FAIL build dcm rel"; exit 1; }
docker image inspect libre/dvt:ci-dec44 >/dev/null 2>&1 || docker build -q -f deploy/docker/Dockerfile.dvt --build-arg VERSION=ci -t libre/dvt:ci-dec44 . >/dev/null
for i in libre/dcm:dec44-ci libre/dcm:dec44-rel libre/dvt:ci-dec44 $DCMTK; do echo "image $i $(docker inspect -f '{{.Id}}' "$i")"; done
echo "libredcm -version: ci=$(docker run --rm libre/dcm:dec44-ci -version) rel=$(docker run --rm libre/dcm:dec44-rel -version)"
docker network create $NET >/dev/null
docker run -d --name dec44-dcm-ci --network $NET libre/dcm:dec44-ci >/dev/null
docker run -d --name dec44-dcm-rel --network $NET libre/dcm:dec44-rel >/dev/null
docker run -d --name dec44-scp --network $NET --entrypoint storescp $DCMTK -d 11113 >/dev/null
sleep 6
docker run --rm --network $NET --entrypoint echoscu $DCMTK -d -aec LIBREDCM dec44-dcm-ci 11112 > $E/03-echoscu-libredcm-ci.log 2>&1; echo "echoscu ci exit $?"
docker run --rm --network $NET --entrypoint echoscu $DCMTK -d -aec LIBREDCM dec44-dcm-rel 11112 > $E/03-echoscu-libredcm-0.2.0.log 2>&1; echo "echoscu rel exit $?"
docker run --rm --network $NET -v "$PWD/$E/scripts":/plans:ro libre/dvt:ci-dec44 run -host dec44-scp -port 11113 -called-aet STORESCP /plans/echo.yaml > $E/03-libredvt-ci-run.log 2>&1; echo "libredvt run exit $?"
sleep 1
docker logs dec44-scp > $E/03-storescp-libredvt-ci.log 2>&1
check "LibreDCM VERSION=ci (A-ASSOCIATE-AC)" 1.3.6.1.4.1.67686.1.1.1.0.0 LIBREDCM_DEV $E/03-echoscu-libredcm-ci.log
check "LibreDCM VERSION=0.2.0 (A-ASSOCIATE-AC)" 1.3.6.1.4.1.67686.1.1.1.0.2 LIBREDCM_0_2 $E/03-echoscu-libredcm-0.2.0.log
check "LibreDVT VERSION=ci (A-ASSOCIATE-RQ)" 1.3.6.1.4.1.67686.1.3.1.0.0 LIBREDVT_DEV $E/03-storescp-libredvt-ci.log
grep -q "_0_0" $E/03-echoscu-libredcm-ci.log $E/03-storescp-libredvt-ci.log && { echo "FAIL a _0_0 name appears"; fail=1; } || echo "PASS no _0_0 name in the development-build logs"
# Negative control: the same check with the development expectation on the
# release log must fail, otherwise check() proves nothing.
saved=$fail
if check "negative control: release log against the development expectation" 1.3.6.1.4.1.67686.1.1.1.0.0 LIBREDCM_DEV $E/03-echoscu-libredcm-0.2.0.log >/dev/null; then
  echo "FAIL negative control passed"; fail=1
else
  echo "PASS negative control: check() rejects the release log for the development expectation"; fail=$saved
fi
docker rm -f dec44-dcm-ci dec44-dcm-rel dec44-scp >/dev/null
docker network rm $NET >/dev/null
echo "wire check: $([ $fail = 0 ] && echo PASS || echo FAIL)"
exit $fail
