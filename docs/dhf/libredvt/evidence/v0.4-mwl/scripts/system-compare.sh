#!/bin/bash
# LibreDVT 0.4 card W1 (issue #107): DVT-SRS-195 comparison run. Copied from
# v0.3-rc/scripts. Changes: image A is the released libre/dvt:0.3.0 and image
# B the build with the mwl step; the two PQC readiness audit plans are run
# too, so every plan bundled with 0.3.0 is compared (the script stops when
# the released image holds a plan that is not in the list); the exit status
# is 1 when the comparison or the secret check fails (before: always 0); paths.
# --- L4g description:
# LibreDVT 0.3.0-rc.1 (issue #91, card L4g): the same comparison run with image B =
# the release candidate and LibreDCM built from the same commit; secret check
# from v0.3-rc/scripts (reports the needle name; public-key-only key lines
# not used). Only these lines changed from the L4f copy.
# --- L4f description:
# LibreDVT 0.3 card L4f (issue #75): the same comparison run with image B =
# the build with the tls12 probe and the PQC readiness audit plans. The 0.2
# plans have no tls_pq step, so they must keep every verdict and assertion
# (the identity probe stays one default-offer probe). Only the paths and
# image B changed from the L4c-fix copy.
# --- L4e description:
# LibreDVT 0.3 card L4e (issue #67): the same comparison run with image B =
# the build with certificate revocation checking (default `check`, no CRL
# files, no lookups: decision 33 says 0.2 plans keep their verdicts). Only
# the paths and image B changed.
# --- earlier description:
# LibreDVT 0.3 card L4c (issue #58): DVT-SRS-161 / -170 comparison run, copied
# from evidence/v0.3-trixie/scripts (card L4b) with only the paths and image B
# changed: B is now the build with the post-quantum checks and the Endpoint
# identity probe, so this shows that adding them changed no verdict.
# --- L4b description:
# LibreDVT 0.3 card L4b (issue #54): DVT-SRS-161 comparison run.
# Derived from docs/dhf/libredvt/evidence/v0.2-rc/scripts/system-run.sh (the
# validated v0.2 system run). Changes: both LibreDVT images (A = released
# libre/dvt:0.2.0 on bookworm / OpenSSL 3.0, B = the 0.3 trixie / OpenSSL 3.5
# build) run every plan in ONE invocation against the SAME peers and the SAME
# synthetic PKI; outputs are prefixed a- and b-; scripts/compare.py then
# compares step statuses, assertion outcomes and run verdicts.
# Original description of the v0.2 run follows.
#   1. The release-candidate image (libre/dvt:0.2.0-rc.1) runs the bundled
#      plans from the command line against real systems: LibreDCM in TLS mode
#      (LibreDCM smoke, Generic DICOM TLS audit), LibreDCM in plain mode (the
#      v0.1 LibreDCM conformance plan, unchanged) and Orthanc + DICOMweb over
#      HTTPS with a bearer token (Generic DICOMweb audit).
#   2. Cross-check of the Generic DICOM TLS audit against DCMTK 3.6.7
#      (DVT-SRS-156): the plan runs against DCMTK storescp in four set-ups
#      (+tls, plain, retired AES profile that still accepts TLS 1.0/1.1, a
#      certificate for another host), and DCMTK's own echoscu and server
#      logs state the same facts independently.
#   3. The anonymised sample audit report: the Generic DICOM TLS audit
#      against a LibreDCM lab container that answers as "pacs.lab.example"
#      with AE title LABPACS (no client, host or person names).
# Certificates come from the openssl command line on the host (synthetic
# CAs), so neither Go's nor Python's TLS code made them.
#
#   bash docs/dhf/libredvt/evidence/v0.4-mwl/scripts/system-compare.sh   # from the repository root
cd "$(git rev-parse --show-toplevel)" || exit 1
E=docs/dhf/libredvt/evidence/v0.4-mwl
OUT=$E/compare-run
IMG_A=${IMG_A:-libre/dvt:0.3.0}
IMG_B=${IMG_B:-libre/dvt:w1-mwl}
DCM_IMG=${DCM_IMG:-libre/dcm:dvt-0.3-rc}
DCMTK_IMG=${DCMTK_IMG:-rws-e2e-dcmtk}
ORTHANC_IMG=orthancteam/orthanc:26.11.1@sha256:25738bcd515926ac8d33cacf09729a410a32c0a65d6cb8e61bd86fce81a4cd30
NET=dvt06-net
PKI=$(mktemp -d "${TMPDIR:-/tmp}/dvt06-pki.XXXXXX")
mkdir -p "$OUT"; chmod 777 "$OUT"
echo "commit $(git rev-parse --short HEAD), $(date -u +%Y-%m-%dT%H:%M:%SZ)"
for i in "$IMG_A" "$IMG_B" "$DCM_IMG" "$DCMTK_IMG" "$ORTHANC_IMG"; do echo "image $i $(docker inspect -f '{{.Id}}' "$i")"; done
for i in "$IMG_A" "$IMG_B"; do echo "libredvt version ($i): $(docker run --rm "$i" version 2>&1 | head -3 | paste -sd" " -)"; done

echo "== synthetic PKI (openssl $(openssl version | cut -d' ' -f2))"
cd "$PKI" || exit 1
ca() { # name subject
  openssl req -x509 -newkey rsa:2048 -nodes -keyout "$1.key" -out "$1.crt" -days 3 -subj "$2" \
    -addext "basicConstraints=critical,CA:TRUE" -addext "keyUsage=critical,keyCertSign,cRLSign" 2>/dev/null
}
leaf() { # name subject SAN eku ca
  openssl req -newkey rsa:2048 -nodes -keyout "$1.key" -out "$1.csr" -subj "$2" 2>/dev/null
  printf 'subjectAltName=%s\nextendedKeyUsage=%s\nbasicConstraints=CA:FALSE\n' "$3" "$4" > "$1.ext"
  openssl x509 -req -in "$1.csr" -CA "$5.crt" -CAkey "$5.key" -CAcreateserial -days 2 -extfile "$1.ext" -out "$1.crt" 2>/dev/null
}
ca ca "/O=LibreDVT RC verification/CN=dvt06-test-ca"
ca sample-ca "/O=Example Clinic Lab/CN=Example Clinic Lab CA"
leaf libredcm "/O=LibreDVT RC verification/CN=libredcm" "DNS:libredcm" serverAuth ca
leaf dcmtk-peer "/O=LibreDVT RC verification/CN=dcmtk-peer" "DNS:dcmtk-tls,DNS:dcmtk-aes" serverAuth,clientAuth ca
leaf wrong-host "/O=LibreDVT RC verification/CN=other" "DNS:other.test" serverAuth ca
leaf orthanc "/O=LibreDVT RC verification/CN=orthanc-https" "DNS:orthanc-https" serverAuth ca
leaf sample-pacs "/O=Example Clinic Lab/CN=pacs.lab.example" "DNS:pacs.lab.example" serverAuth sample-ca
cat orthanc.crt orthanc.key > orthanc.pem
printf 'dvt06-synthetic-token-%s\n' "$(openssl rand -hex 16)" > token
rm -f ./*.csr ./*.ext ./*.srl
chmod 755 "$PKI"; chmod 644 "$PKI"/*
for f in libredcm dcmtk-peer wrong-host orthanc sample-pacs; do echo "$f: $(openssl x509 -in $f.crt -noout -subject -ext subjectAltName | tr '\n' ' ')"; done
cd - >/dev/null || exit 1

cleanup() {
  docker rm -f dvt06-libredcm-tls dvt06-libredcm-plain dvt06-sample-pacs dvt06-dcmtk-tls dvt06-dcmtk-plain dvt06-dcmtk-aes \
    dvt06-dcmtk-wrong dvt06-orthanc >/dev/null 2>&1
  docker network rm $NET >/dev/null 2>&1
}
trap cleanup EXIT
start_peers() { # fresh peers for each pass, so stored data of pass A cannot change pass B
  cleanup
  docker network create $NET >/dev/null
  dcm() { # name alias extra-env...
    local n=$1 a=$2; shift 2
    docker run -d --name "$n" --network $NET --network-alias "$a" -v "$PKI":/pki:ro -e LIBRE_DCM_LOG_FORMAT=text "$@" "$DCM_IMG" >/dev/null
  }
  dcm dvt06-libredcm-tls libredcm -e LIBRE_DCM_TLS_CERT=/pki/libredcm.crt -e LIBRE_DCM_TLS_KEY=/pki/libredcm.key
  dcm dvt06-libredcm-plain libredcm-plain -e LIBRE_DCM_REMOTE_AES=LIBREDVT=dvt-runner:11115
  dcm dvt06-sample-pacs pacs.lab.example -e LIBRE_DCM_TLS_CERT=/pki/sample-pacs.crt -e LIBRE_DCM_TLS_KEY=/pki/sample-pacs.key -e LIBRE_DCM_AE_TITLE=LABPACS
  scp() { # name alias args...
    local n=$1 a=$2; shift 2
    docker run -d --name "$n" --network $NET --network-alias "$a" -v "$PKI":/pki:ro --entrypoint storescp "$DCMTK_IMG" -d "$@" -od /tmp 11112 >/dev/null
  }
  scp dvt06-dcmtk-tls dcmtk-tls +tls /pki/dcmtk-peer.key /pki/dcmtk-peer.crt +cf /pki/ca.crt -ic
  scp dvt06-dcmtk-plain dcmtk-plain
  scp dvt06-dcmtk-aes dcmtk-aes +tls /pki/dcmtk-peer.key /pki/dcmtk-peer.crt +cf /pki/ca.crt -ic +pa
  scp dvt06-dcmtk-wrong dcmtk-wrong +tls /pki/wrong-host.key /pki/wrong-host.crt +cf /pki/ca.crt -ic
  docker run -d --name dvt06-orthanc --network $NET --network-alias orthanc-https -v "$PKI":/pki:ro \
    -e DICOM_WEB_PLUGIN_ENABLED=true -e ORTHANC__AUTHENTICATION_ENABLED=false -e ORTHANC__NAME=orthanc-https \
    -e ORTHANC__SSL_ENABLED=true -e ORTHANC__SSL_CERTIFICATE=/pki/orthanc.pem -e ORTHANC__SSL_MINIMUM_PROTOCOL_VERSION=4 -e ORTHANC__DICOM_WEB__SSL=true \
    "$ORTHANC_IMG" >/dev/null
  for _ in $(seq 1 60); do docker logs dvt06-orthanc 2>&1 | grep -q "Orthanc has started" && break; sleep 1; done
  for c in dvt06-libredcm-tls dvt06-libredcm-plain dvt06-sample-pacs; do
    for _ in $(seq 1 40); do [ "$(docker inspect -f '{{.State.Health.Status}}' $c 2>/dev/null)" = healthy ] && break; sleep 1; done
    echo "$c health: $(docker inspect -f '{{.State.Health.Status}}' $c)"
  done
  echo "orthanc: $(docker logs dvt06-orthanc 2>&1 | grep -c 'Orthanc has started') start line(s)"
  sleep 1
}
cat > "$OUT/targets.yaml" <<'EOF'
targets:
  - {name: libredcm-tls-lab, class: lab, protocol: dimse, host: libredcm, port: 11112, called_aet: LIBREDCM, calling_aet: LIBREDVT, tls: {ca_file: /pki/ca.crt}}
  - {name: libredcm-lab, class: lab, protocol: dimse, host: libredcm-plain, port: 11112, called_aet: LIBREDCM, calling_aet: LIBREDVT}
  - {name: dcmtk-tls, class: lab, protocol: dimse, host: dcmtk-tls, port: 11112, called_aet: STORESCP, tls: {ca_file: /pki/ca.crt}}
  - {name: dcmtk-plain, class: lab, protocol: dimse, host: dcmtk-plain, port: 11112, called_aet: STORESCP, tls: {ca_file: /pki/ca.crt}}
  - {name: dcmtk-aes, class: lab, protocol: dimse, host: dcmtk-aes, port: 11112, called_aet: STORESCP, tls: {ca_file: /pki/ca.crt}}
  - {name: dcmtk-wrong-host, class: lab, protocol: dimse, host: dcmtk-wrong, port: 11112, called_aet: STORESCP, tls: {ca_file: /pki/ca.crt}}
  - name: dicomweb-lab
    class: lab
    protocol: dicomweb
    base_url: https://orthanc-https:8042/dicom-web
    auth: {type: bearer, token_file: /pki/token}
    tls: {ca_file: /pki/ca.crt}
  - name: example-clinic-lab-pacs
    class: lab
    protocol: dimse
    host: pacs.lab.example
    port: 11112
    called_aet: LABPACS
    calling_aet: AUDITOR
    tls: {ca_file: /pki/sample-ca.crt}
EOF
chmod 644 "$OUT/targets.yaml"

P=/opt/libredvt/plans
for p in $(docker run --rm --entrypoint sh "$IMG_A" -c "cd $P && ls *.yaml"); do
  grep -q "^  run .* $p\$" "$0" || { echo "bundled plan $p is not in the comparison"; exit 1; }
  a=$(docker run --rm --entrypoint sha256sum "$IMG_A" "$P/$p" | cut -d' ' -f1)
  b=$(docker run --rm --entrypoint sha256sum "$IMG_B" "$P/$p" | cut -d' ' -f1)
  echo "plan $p: $([ "$a" = "$b" ] && echo same || echo DIFFERENT) file in both images"
done
run() { # label target plan   (uses $DVT_IMG and $PFX of the current pass)
  set -- "$PFX$1" "$2" "$3"
  docker run --rm --name dvt-runner --network $NET -v "$PKI":/pki:ro -v "$PWD/$OUT":/out "$DVT_IMG" run -targets /out/targets.yaml -target "$2" \
    -junit "/out/$1-junit.xml" -html "/out/$1-report.html" -json "/out/$1-run.json" "$P/$3" > "$OUT/$1.log" 2>&1
  local rc=$?
  echo "$1 (target $2, plan $3): exit $rc :: $(tail -1 "$OUT/$1.log")"
}
for pass in "a-:$IMG_A" "b-:$IMG_B"; do
  PFX=${pass%%:*}; DVT_IMG=${pass#*:}
  echo "=== pass $PFX image $DVT_IMG"
  start_peers
  echo "== 1. release candidate against real systems"
  run rc-libredcm-smoke libredcm-tls-lab libredcm-smoke-tls.yaml
  run rc-dicom-tls-audit-libredcm libredcm-tls-lab generic-dicom-tls-audit.yaml
  run rc-libredcm-conformance-v01 libredcm-lab libredcm-conformance.yaml
  run rc-dicomweb-audit dicomweb-lab generic-dicomweb-audit.yaml

  echo "== 2. Generic DICOM TLS audit against DCMTK storescp"
  run xc-audit-dcmtk-tls dcmtk-tls generic-dicom-tls-audit.yaml
  run xc-audit-dcmtk-plain dcmtk-plain generic-dicom-tls-audit.yaml
  run xc-audit-dcmtk-aes dcmtk-aes generic-dicom-tls-audit.yaml
  run xc-audit-dcmtk-wrong-host dcmtk-wrong-host generic-dicom-tls-audit.yaml
  echo "== 3. anonymised sample audit"
  run sample-dicom-tls-audit example-clinic-lab-pacs generic-dicom-tls-audit.yaml
  echo "== 4. PQC readiness audits"
  run pqc-dimse-libredcm libredcm-tls-lab pqc-readiness-audit-dimse.yaml
  run pqc-dimse-dcmtk-tls dcmtk-tls pqc-readiness-audit-dimse.yaml
  run pqc-dicomweb-orthanc dicomweb-lab pqc-readiness-audit-dicomweb.yaml
  echo "== server logs"
  for c in dvt06-libredcm-tls dvt06-libredcm-plain dvt06-sample-pacs dvt06-dcmtk-tls dvt06-dcmtk-plain dvt06-dcmtk-aes dvt06-dcmtk-wrong dvt06-orthanc; do
    docker logs "$c" > "$OUT/server-${c#dvt06-}.log" 2>&1
  done
  for f in "$OUT"/server-*.log; do [ -e "$f" ] && mv "$f" "$OUT/${PFX}$(basename "$f")"; done
done
echo "-- DCMTK echoscu against the same servers (DCMTK does not check host names)"
echoscu() { # label args...
  local l=$1; shift
  docker run --rm --network $NET -v "$PKI":/pki:ro --entrypoint echoscu "$DCMTK_IMG" -v "$@" > "$OUT/dcmtk-echoscu-$l.log" 2>&1
  local rc=$?
  echo "exit $rc" >> "$OUT/dcmtk-echoscu-$l.log"
  echo "echoscu $l: exit $rc"
}
for s in libredcm dcmtk-tls dcmtk-plain dcmtk-aes dcmtk-wrong; do
  aec=STORESCP; [ $s = libredcm ] && aec=LIBREDCM
  echoscu "$s-tls" +tls /pki/dcmtk-peer.key /pki/dcmtk-peer.crt +cf /pki/ca.crt -aec $aec $s 11112
  echoscu "$s-plain" -aec $aec $s 11112
done
echoscu dcmtk-aes-tls-aes-profile +tls /pki/dcmtk-peer.key /pki/dcmtk-peer.crt +cf /pki/ca.crt +pa -aec STORESCP dcmtk-aes 11112

echo "== TLS versions and suites each DCMTK server recorded (its own log, independent of LibreDVT)"
for c in dcmtk-tls dcmtk-plain dcmtk-aes dcmtk-wrong; do
  echo "$c: $(grep -hE 'Protocol *:|Ciphersuite *:|TLS error|Association Received|Refusing|Aborted|Association Request Failed|PDU' "$OUT"/b-server-$c.log | sed -E 's/^[DEIW]: *//; s/ +/ /g; s/0x[0-9a-f]+//g' | sort | uniq -c | sed 's/^ *//' | paste -sd';' -)"
done
echo "orthanc stored instances (REST): $(docker exec dvt06-orthanc curl -sk https://localhost:8042/statistics 2>/dev/null | tr -d '\n ' )"
python3 $E/scripts/compare.py "$OUT"
rc1=$?; echo "compare exit $rc1"
python3 $E/scripts/secret-check.py "$OUT" "$PKI"
rc2=$?; echo "secret check exit $rc2"
[ $rc1 = 0 ] && [ $rc2 = 0 ]
