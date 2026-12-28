#!/bin/bash
# LibreDVT 0.4.0-rc.3: builds the release-candidate image from the unmodified
# Dockerfile.dvt and runs the system checks of the 0.3 release candidate and
# of every 0.4 change against that one image. Each check is the script of its
# own evidence folder; only image names and output folders are given here.
#
# Copy of ../../v0.4-rc2/scripts/system.sh. Changed: version and commit; new steps
# 12 (known risks in the image, warning in a real browser) and 13 (fast refusals).
#   bash docs/dhf/libredvt/evidence/v0.4-rc3/scripts/system.sh OUTDIR   # clean checkout, needs tag libredvt-v0.3.0
#
# summary.txt gets one line per check with its exit status; exit 0 only when all are 0.
set -u
cd "$(git rev-parse --show-toplevel)" || exit 2
O=${1:?output folder}; mkdir -p "$O"; O=$(cd "$O" && pwd); chmod 777 "$O"
E=docs/dhf/libredvt/evidence; H=$E/v0.4-rc/scripts
RC=libre/dvt:0.4.0-rc.3 OLD=libre/dvt:0.3.0 TK=dvt-rc-dcmtk-trixie
SRC=${SRC:-79c4526169c24d551f0f0b33a424f7a5913e0f2b}   # the code under test
T=$(mktemp -d); bad=0
step() { # name command...
  local n=$1 t0=$SECONDS; shift
  echo "::group::$n"; "$@" > "$O/$n.log" 2>&1; local rc=$?
  tail -25 "$O/$n.log" | cut -c1-400; echo "::endgroup::"
  echo "$n: exit $rc, $((SECONDS - t0)) s" | tee -a "$O/summary.txt"
  [ $rc = 0 ] || bad=1
  return $rc
}
tree() { git worktree add -q --detach "$T/$1" "$2"; }

echo "code under test: $SRC, $(date -u +%Y-%m-%dT%H:%M:%SZ)" | tee "$O/summary.txt"
step 00-same-code git diff --exit-code --stat "$SRC" -- modules deploy platform third_party go.mod go.sum || exit 1
tree src "$SRC"; tree v030 libredvt-v0.3.0; tree fix742 742ddf25ab5f916d93d55d55ef0dfa805c476f52
step 01-build-rc docker build -f "$T/src/deploy/docker/Dockerfile.dvt" --build-arg VERSION=0.4.0-rc.3 --progress plain -t $RC "$T/src" || exit 1
step 01-build-0.3.0 docker build -f "$T/v030/deploy/docker/Dockerfile.dvt" --build-arg VERSION=0.3.0 --progress plain -t $OLD "$T/v030"
step 01-build-742ddf2 docker build -f "$T/fix742/deploy/docker/Dockerfile.dvt" --build-arg VERSION=742ddf2 --progress plain -t dvt-xc:old "$T/fix742"
step 01-build-libredcm docker build -f "$T/src/deploy/docker/Dockerfile.dicom" --build-arg VERSION=dvt-0.4-rc3 -t libre/dcm:dvt-0.4-rc3 "$T/src"
step 01-build-dcmtk367 docker build -t rws-e2e-dcmtk -f $H/dcmtk367.Dockerfile $H
step 01-build-dcmtk369 docker build -t $TK -f $E/v0.3-rc/scripts/dcmtk-trixie.Dockerfile $H
step 01-build-dcmtk370 docker build -t dvt-xc-dcmtk -f $E/v0.4-tls-client-auth-thirdparty/scripts/dcmtk.Dockerfile $H
docker tag $RC dvt-xc:new
for v in 21 25 27 28; do
  j=amazoncorretto:$v; [ $v = 28 ] && j=openjdk:28-ea
  step 01-build-storescp$v docker build --build-arg JDK=$j -t xc-storescp:$v -f $E/v0.4-pq-refusal-confirm/scripts/storescp.Dockerfile $H
  [ $v = 28 ] || step 01-build-arc$v docker build --build-arg JDK=$j -t xc-arc:$v -f $E/v0.4-pq-refusal-confirm/scripts/dcm4chee.Dockerfile $H
done
for i in orthancteam/orthanc:26.11.1@sha256:25738bcd515926ac8d33cacf09729a410a32c0a65d6cb8e61bd86fce81a4cd30 \
  nicolaka/netshoot@sha256:7c6d613e96cbd29bc74f2d1d35035eeb2ec5e7b1cfbbc3277bd697bc3db7b40a \
  dcm4che/dcm4che-tools:5.35.1@sha256:b5a622b6e2050ca24c38788b5defa71347bfc9f76e3aa467266d4d8cc9bbd6ce; do docker pull -q $i; done

identity() {
  docker image inspect -f '{{.Id}} {{.RepoTags}} {{.Size}}' $RC $OLD dvt-xc:old libre/dcm:dvt-0.4-rc3 rws-e2e-dcmtk $TK dvt-xc-dcmtk
  docker run --rm $RC version; docker run --rm $OLD version
  docker run --rm --entrypoint sh $RC -c 'openssl version; dpkg-query -W openssl libssl3t64 openssl-provider-legacy; python3 -c "import importlib.metadata as m; print(sorted((d.name, d.version) for d in m.distributions()))"; sha256sum /usr/local/bin/libredvt /opt/libredvt/worker/libredvt_worker.py'
  docker run --rm $RC version | grep -qx 'LibreDVT 0.4.0-rc.3' || return 1
  cmp <(docker run --rm --entrypoint cat $RC /opt/libredvt/worker/libredvt_worker.py) "$T/src/modules/dvt/worker/libredvt_worker.py" || return 1
  # findings of rc.1: no pip, fixed glibc, no CP1255 locale (cybersecurity.md)
  docker run --rm --entrypoint sh $RC -c '! python3 -c "import pip" 2>/dev/null && ! command -v pip && [ ! -e /usr/local/lib/python3.12/ensurepip ] && dpkg-query -W libc6 libc-bin' | tee "$O/libc.txt" || return 1
  [ "$(grep -c '2.41-12+deb13u6' "$O/libc.txt")" = 2 ] || return 1
  docker run --rm -v "$PWD/$E/v0.4-rc/findings/locale-check.py":/l.py:ro --entrypoint python3 $RC /l.py | tee "$O/locale.txt"
  grep -q "'he_IL.CP1255' -> None" "$O/locale.txt" || return 1
  # works without a network, and names itself on the DICOM network
  docker run --rm --network none $RC validate /opt/libredvt/plans/fixtures/ct_explicit_le.dcm || return 1
  docker network create dvt-id >/dev/null; docker run -d --name dvt-id-scp --network dvt-id --network-alias scp --entrypoint storescp $TK -d -od /tmp 11112 >/dev/null; sleep 2
  mkdir -p "$O/identity"; printf 'targets:\n  - {name: s, class: lab, protocol: dimse, host: scp, port: 11112, called_aet: SCP, calling_aet: LIBREDVT}\n' > "$O/identity/t.yaml"
  printf 'name: identity\ntarget: s\nsteps:\n  - {id: e, type: echo}\n' > "$O/identity/p.yaml"
  docker run --rm --network dvt-id -v "$O/identity":/x:ro $RC run -targets /x/t.yaml -target s /x/p.yaml; local rc=$?
  docker logs dvt-id-scp 2>&1 | grep -i 'Implementation' | sort -u | tee "$O/identity/scp.txt"
  docker rm -f dvt-id-scp >/dev/null; docker network rm dvt-id >/dev/null
  [ $rc = 0 ] && grep -q 'LIBREDVT_0_4' "$O/identity/scp.txt"
}
step 02-identity identity

compare() {
  sed -e "s#^OUT=.*#OUT=$O/compare-run#" -e 's#"$PWD/$OUT":/out#"$OUT":/out#' $E/v0.4-mwl/scripts/system-compare.sh > "$T/compare.sh"
  IMG_A=$OLD IMG_B=$RC DCM_IMG=libre/dcm:dvt-0.4-rc3 bash "$T/compare.sh"
}
step 03-compare-0.3.0 compare

pqwire() {
  sed -e "s#^OUT=.*#OUT=$O/pq-wire#" -e 's#"$PWD/$OUT":/out#"$OUT":/out#' -e "s#\$E/scripts/crosscheck.py#$H/crosscheck.py#" $E/v0.3-rc/scripts/pq-crosscheck.sh > "$T/pqwire.sh"
  DVT_IMG=$RC bash "$T/pqwire.sh" | tee "$T/pqwire.log"
  [ "$(grep -c '^E1 .* crosscheck exit 0 ' "$T/pqwire.log")" = 3 ] && grep -q '^E5 .*: exit 1 (must be 1)' "$T/pqwire.log" && grep -q '^echoscu exit 0 ' "$T/pqwire.log" &&
    [ "$(grep -c 'planted: exit 1 (must be 1)' "$T/pqwire.log")" = 2 ] && grep -q ', 0 leaks' "$T/pqwire.log"
}
step 04-pq-wire pqwire
export DVT=$RC TK
step 05-mwl bash $E/v0.4-mwl/scripts/cross-check.sh "$O/mwl"
step 06-mwl-wire bash $E/v0.4-mwl/scripts/wire-check.sh "$O/mwl-wire"
step 07-mwl-rad5 bash $E/v0.4-mwl-rad5/scripts/cross-check-rad5.sh "$O/mwl-rad5"
step 08-mpps bash $E/v0.4-mpps/scripts/cross-check-mpps.sh "$O/mpps"
step 09-client-certificates python3 $E/v0.4-tls-client-auth-thirdparty/scripts/cross-check.py "$O/client-certificates"
step 10-pq-servers python3 $E/v0.4-pq-classical-groups/scripts/check.py full "$O/pq-servers"

risks() {
  docker run --rm $RC risks -check || return 1
  cmp <(docker run --rm --entrypoint cat $RC /opt/libredvt/KNOWN-RISKS.md) "$T/src/modules/dvt/KNOWN-RISKS.md" || return 1
  local pw='correct horse battery' ok=0; mkdir -p "$O/browser" "$T/pw"   # test password of browser.js
  docker run -d --name dvt-risks -p 127.0.0.1:18095:8095 -e LIBRE_DVT_ADMIN_PASSWORD="$pw" $RC >/dev/null
  for _ in $(seq 30); do curl -fs http://127.0.0.1:18095/healthz >/dev/null && ok=1 && break; sleep 1; done
  if [ $ok = 1 ]; then
    cp $E/v0.4-known-risks/scripts/browser.js "$T/pw/" &&
      (cd "$T/pw" && npm init -y && npm install --no-fund --no-audit playwright@1.63.0 && npx playwright install --with-deps chromium) >/dev/null 2>&1 &&
      (cd "$T/pw" && timeout 120 node browser.js "$O/browser") > "$O/browser/browser.log" 2>&1
    cat "$O/browser/browser.log"
    # the same answers as in the approved evidence of the warning
    diff $E/v0.4-known-risks/browser.log "$O/browser/browser.log" && ok=2
  fi
  docker logs dvt-risks 2>&1 | tail -5; docker rm -f dvt-risks >/dev/null
  [ $ok = 2 ]
}
step 12-known-risks risks
step 13-fast-refusal docker run --rm --network none -v "$PWD/$E/v0.4-rc3/scripts":/s:ro --entrypoint python3 $RC /s/fast-refusal-load.py

TRIVY=aquasec/trivy@sha256:8f6bb947dbc528902e11f2f5be52f7b519f6a39d5d148f41166f2040499768fb
trivy() { docker run --rm -v /var/run/docker.sock:/var/run/docker.sock -v "$T/src":/repo:ro -v "$O":/o -w /repo $TRIVY image --quiet "$@" $RC; }
step 11-trivy-blocking trivy --pkg-types os --severity HIGH,CRITICAL --ignore-unfixed --ignorefile .trivyignore.yaml --exit-code 1
step 11-trivy-full trivy --ignorefile .trivyignore.yaml
step 11-sbom trivy --format cyclonedx --output /o/libredvt-0.4.0-rc.3-image-sbom.cdx.json
cat "$O/summary.txt"
exit $bad
