#!/bin/bash
# LibreDVT 0.3 card L4f (issue #75): the bundled PQC readiness audit plan
# against real systems, and the anonymised sample reports with the gateway
# two-target example (DVT-SRS-185, -189; decision log entry 43).
#
#   1. legacy-modality: DCMTK 3.6.7 storescp with TLS on OpenSSL 3.0 (the
#      rws-e2e-dcmtk image), RSA-2048 certificate: a deliberately classical
#      target. Expected: fail (default offer classical, flagged certificate
#      and signature type) with both classical-acceptance findings.
#   2. modality-via-gateway: the same kind of DCMTK storescp, plain, on an
#      internal network only, behind a TLS gateway (stunnel on Debian trixie,
#      OpenSSL 3.5) configured as DICOM PS3.15 B.13 asks (TLS 1.2 and 1.3)
#      with post-quantum hybrid groups first and a P-384 certificate.
#      Expected: pass with warnings (classical still accepted on TLS 1.3 and
#      TLS 1.2, because OpenSSL shares one group list across versions).
#   3. The same two targets with the plan copied to `pq-required`, to show
#      what the stricter level says.
#
# Anonymised by set-up, not by editing: the names are the names the systems
# used in the run (*.lab.example, AE titles LEGACYMOD and GATEWAY, CA
# "Example Clinic Lab CA", calling AE AUDITOR). Certificates come from the
# openssl command line on the host (synthetic, valid two days).
#
#   bash docs/dhf/libredvt/evidence/v0.3-pq-audit/scripts/pq-audit-system.sh   # from the repository root
set -u
E=docs/dhf/libredvt/evidence/v0.3-pq-audit
OUT=$E/system-run
DVT_IMG=${DVT_IMG:-libre/dvt:0.3.0-dev-pqaudit}
DCMTK_IMG=${DCMTK_IMG:-rws-e2e-dcmtk}
BASE=python:3.12-slim-trixie@sha256:5b5fe805d367f8f5a359ded6ab2652b7f9a206453ee6ee789c0045ba6ec15016
GW_IMG=dvt-l4f-gateway
NET=dvt-l4f-net
INNER=dvt-l4f-inner
PKI=$(mktemp -d "${TMPDIR:-/tmp}/dvt-l4f-pki.XXXXXX")
mkdir -p "$OUT"; chmod 777 "$OUT"
echo "commit $(git rev-parse --short HEAD), $(date -u +%Y-%m-%dT%H:%M:%SZ)"

echo "== gateway image (stunnel on Debian trixie, the LibreDVT base image)"
docker build -q -t $GW_IMG - <<EOF
FROM $BASE
RUN apt-get update && apt-get install -y --no-install-recommends stunnel4 && rm -rf /var/lib/apt/lists/*
EOF
for i in "$DVT_IMG" "$DCMTK_IMG" "$GW_IMG"; do echo "image $i $(docker inspect -f '{{.Id}}' "$i")"; done
echo "libredvt version: $(docker run --rm "$DVT_IMG" version 2>&1 | head -3 | paste -sd' ' -)"
echo "gateway: $(docker run --rm --entrypoint stunnel $GW_IMG -version 2>&1 | grep -E '^stunnel|OpenSSL' | paste -sd' ' -)"
echo "legacy modality: $(docker run --rm --entrypoint storescp "$DCMTK_IMG" --version 2>&1 | head -1), $(docker run --rm --entrypoint sh "$DCMTK_IMG" -c 'ls /usr/lib/x86_64-linux-gnu/libssl.so.* | head -1')"

echo "== synthetic PKI (openssl $(openssl version | cut -d' ' -f2))"
cd "$PKI" || exit 1
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-384 -nodes -keyout ca.key -out ca.crt -days 3 -sha384 \
  -subj "/O=Example Clinic Lab/CN=Example Clinic Lab CA" \
  -addext "basicConstraints=critical,CA:TRUE" -addext "keyUsage=critical,keyCertSign,cRLSign" 2>/dev/null
leaf() { # name CN keyspec...
  local n=$1 cn=$2; shift 2
  openssl req -newkey "$@" -nodes -keyout "$n.key" -out "$n.csr" -subj "/O=Example Clinic Lab/CN=$cn" 2>/dev/null
  printf 'subjectAltName=DNS:%s\nextendedKeyUsage=serverAuth\nbasicConstraints=CA:FALSE\n' "$cn" > "$n.ext"
  openssl x509 -req -in "$n.csr" -CA ca.crt -CAkey ca.key -CAcreateserial -days 2 -sha384 -extfile "$n.ext" -out "$n.crt" 2>/dev/null
}
leaf legacy modality.lab.example rsa:2048
leaf gateway gateway.lab.example ec -pkeyopt ec_paramgen_curve:P-384
cat > stunnel.conf <<'EOF'
foreground = yes
pid =
[dicom]
accept = 11112
connect = modality-internal.lab.example:11112
cert = /pki/gateway.crt
key = /pki/gateway.key
sslVersionMin = TLSv1.2
curves = X25519MLKEM768:SecP384r1MLKEM1024:secp384r1
EOF
rm -f ./*.csr ./*.ext ./*.srl ca.key
chmod 755 "$PKI"; chmod 644 "$PKI"/*
for f in legacy gateway; do echo "$f: $(openssl x509 -in $f.crt -noout -subject -ext subjectAltName | tr '\n' ' ') key $(openssl x509 -in $f.crt -noout -text | grep -m1 -E 'Public-Key|NIST CURVE' | xargs)"; done
cd - >/dev/null || exit 1

cleanup() {
  docker rm -f dvt-l4f-legacy dvt-l4f-internal dvt-l4f-gateway >/dev/null 2>&1
  docker network rm $NET $INNER >/dev/null 2>&1
  rm -rf "$PKI"
}
trap cleanup EXIT
docker network create $NET >/dev/null
docker network create --internal $INNER >/dev/null
docker run -d --name dvt-l4f-legacy --network $NET --network-alias modality.lab.example -v "$PKI":/pki:ro --entrypoint storescp "$DCMTK_IMG" \
  -d +tls /pki/legacy.key /pki/legacy.crt -ic -aet LEGACYMOD -od /tmp 11112 >/dev/null
# the device behind the gateway: plain DICOM on an internal network only
docker run -d --name dvt-l4f-internal --network $INNER --network-alias modality-internal.lab.example --entrypoint storescp "$DCMTK_IMG" \
  -d -aet GATEWAY -od /tmp 11112 >/dev/null
docker run -d --name dvt-l4f-gateway --network $NET --network-alias gateway.lab.example -v "$PKI":/pki:ro --entrypoint stunnel $GW_IMG /pki/stunnel.conf >/dev/null
docker network connect $INNER dvt-l4f-gateway
sleep 3

cat > "$OUT/targets.yaml" <<'EOF'
targets:
  - {name: example-clinic-modality-direct, class: production, protocol: dimse, host: modality.lab.example, port: 11112, called_aet: LEGACYMOD, calling_aet: AUDITOR, tls: {ca_file: /pki/ca.crt}}
  - {name: example-clinic-modality-via-gateway, class: production, protocol: dimse, host: gateway.lab.example, port: 11112, called_aet: GATEWAY, calling_aet: AUDITOR, tls: {ca_file: /pki/ca.crt}}
EOF
chmod 644 "$OUT/targets.yaml"
sed 's/level: pq-preferred/level: pq-required/' modules/dvt/plans/pqc-readiness-audit-dimse.yaml > "$OUT/pqc-readiness-audit-dimse-pq-required.yaml"
chmod 644 "$OUT/pqc-readiness-audit-dimse-pq-required.yaml"
echo "pq-required copy differs from the bundled plan only in: $(diff modules/dvt/plans/pqc-readiness-audit-dimse.yaml "$OUT/pqc-readiness-audit-dimse-pq-required.yaml" | grep '^[<>]' | paste -sd' ' -)"

run() { # label target plan-path
  docker run --rm --name dvt-l4f-runner --network $NET -v "$PKI":/pki:ro -v "$PWD/$OUT":/out "$DVT_IMG" run -targets /out/targets.yaml -target "$2" \
    -junit "/out/$1-junit.xml" -html "/out/$1-report.html" -json "/out/$1-run.json" "$3" > "$OUT/$1.log" 2>&1
  echo "$1 (target $2, plan $(basename "$3")): exit $? :: $(tail -1 "$OUT/$1.log")"
}
echo "== 1-2. PQC readiness audit (bundled plan, pq-preferred)"
run sample-pqc-modality-direct example-clinic-modality-direct /opt/libredvt/plans/pqc-readiness-audit-dimse.yaml
run sample-pqc-modality-via-gateway example-clinic-modality-via-gateway /opt/libredvt/plans/pqc-readiness-audit-dimse.yaml
echo "== 3. the same at pq-required"
run pq-required-modality-direct example-clinic-modality-direct /out/pqc-readiness-audit-dimse-pq-required.yaml
run pq-required-modality-via-gateway example-clinic-modality-via-gateway /out/pqc-readiness-audit-dimse-pq-required.yaml
echo "== independent check: plain openssl s_client in a throw-away LibreDVT-image container on the same network (not through the worker)"
for h in modality.lab.example gateway.lab.example; do
  for args in "-groups X25519MLKEM768" "-groups secp384r1 -tls1_3" "-groups secp384r1 -tls1_2"; do
    r=$(docker run --rm --network $NET --entrypoint sh "$DVT_IMG" -c "openssl s_client -connect $h:11112 $args </dev/null 2>&1" | grep -E '^(Negotiated TLS1.3 group|Peer Temp Key|Protocol|New,)|alert' | paste -sd';' -)
    echo "$h $args :: $r"
  done
done
echo "== server logs"
for c in dvt-l4f-legacy dvt-l4f-internal dvt-l4f-gateway; do docker logs "$c" > "$OUT/server-${c#dvt-l4f-}.log" 2>&1; done
grep -c "Association Received" "$OUT"/server-*.log
python3 docs/dhf/libredvt/evidence/v0.3-pq-audit/scripts/secret-check.py "$OUT" "$PKI"
echo "secret check exit $?"
