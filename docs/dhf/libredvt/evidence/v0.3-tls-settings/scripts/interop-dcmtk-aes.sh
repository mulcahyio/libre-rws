#!/bin/bash
# Per-target TLS settings against a real legacy peer (issue #65, DVT-SRS-175..177):
# DCMTK storescp with its retired "AES" profile (+pa: TLS_RSA_WITH_AES_128_CBC_SHA only,
# TLS 1.0-1.2), audited with the bundled generic DICOM TLS audit plan under three target
# records that differ only in their tls settings.
#   bash docs/dhf/libredvt/evidence/v0.3-tls-settings/scripts/interop-dcmtk-aes.sh   # repo root
cd "$(git rev-parse --show-toplevel)" || exit 1
E=docs/dhf/libredvt/evidence/v0.3-tls-settings
OUT=$E/interop-dcmtk-aes
IMG=${IMG:-libre/dvt:0.3.0-dev-tls}
DCMTK_IMG=${DCMTK_IMG:-rws-e2e-dcmtk}
NET=l4d-net
PKI=$(mktemp -d "${TMPDIR:-/tmp}/l4d-pki.XXXXXX")
rm -rf "$OUT"; mkdir -p "$OUT"; chmod 777 "$OUT"
echo "commit $(git rev-parse --short HEAD), $(date -u +%Y-%m-%dT%H:%M:%SZ)"
for i in "$IMG" "$DCMTK_IMG"; do echo "image $i $(docker inspect -f '{{.Id}}' "$i")"; done
echo "storescp: $(docker run --rm --entrypoint storescp "$DCMTK_IMG" --version 2>&1 | head -1)"
cd "$PKI" || exit 1
openssl req -x509 -newkey rsa:3072 -nodes -keyout ca.key -out ca.crt -days 3 -subj "/O=LibreDVT L4d verification/CN=l4d-test-ca" \
  -addext "basicConstraints=critical,CA:TRUE" -addext "keyUsage=critical,keyCertSign,cRLSign" 2>/dev/null
openssl req -newkey rsa:3072 -nodes -keyout peer.key -out peer.csr -subj "/O=LibreDVT L4d verification/CN=dcmtk-aes" 2>/dev/null
printf 'subjectAltName=DNS:dcmtk-aes\nextendedKeyUsage=serverAuth,clientAuth\nbasicConstraints=CA:FALSE\n' > peer.ext
openssl x509 -req -in peer.csr -CA ca.crt -CAkey ca.key -CAcreateserial -days 2 -extfile peer.ext -out peer.crt 2>/dev/null
rm -f ./*.csr ./*.ext ./*.srl; chmod 755 "$PKI"; chmod 644 "$PKI"/*
cd - >/dev/null || exit 1
docker rm -f l4d-dcmtk-aes >/dev/null 2>&1; docker network rm $NET >/dev/null 2>&1; docker network create $NET >/dev/null
docker run -d --name l4d-dcmtk-aes --network $NET --network-alias dcmtk-aes -v "$PKI":/pki:ro --entrypoint storescp "$DCMTK_IMG" \
  -d +tls /pki/peer.key /pki/peer.crt +cf /pki/ca.crt -ic +pa -od /tmp 11112 >/dev/null
sleep 2
cat > "$OUT/targets.yaml" <<T
targets:
  - {name: dcmtk-aes-default, class: lab, protocol: dimse, host: dcmtk-aes, port: 11112, called_aet: STORESCP, calling_aet: LIBREDVT, tls: {ca_file: /pki/ca.crt}}
  - {name: dcmtk-aes-legacy-allowed, class: lab, protocol: dimse, host: dcmtk-aes, port: 11112, called_aet: STORESCP, calling_aet: LIBREDVT, tls: {ca_file: /pki/ca.crt, legacy_ciphers: allow}}
  - {name: dcmtk-aes-no-old-probes, class: lab, protocol: dimse, host: dcmtk-aes, port: 11112, called_aet: STORESCP, calling_aet: LIBREDVT, tls: {ca_file: /pki/ca.crt, legacy_ciphers: allow, old_version_probes: refused}}
T
chmod 644 "$OUT/targets.yaml"
for tg in dcmtk-aes-default dcmtk-aes-legacy-allowed dcmtk-aes-no-old-probes; do
  docker run --rm --name dvt-runner --network $NET -v "$PKI":/pki:ro -v "$PWD/$OUT":/out "$IMG" run -targets /out/targets.yaml -target $tg \
    -junit "/out/$tg-junit.xml" -html "/out/$tg-report.html" -json "/out/$tg-run.json" /opt/libredvt/plans/generic-dicom-tls-audit.yaml > "$OUT/$tg.log" 2>&1
  echo "== $tg: exit $?"
  grep -E "^(passed|failed|not run) |^tls settings|^failed TLS handshake|^verdict" "$OUT/$tg.log" | cut -c1-260
done
docker logs l4d-dcmtk-aes > "$OUT/storescp.log" 2>&1
docker rm -f l4d-dcmtk-aes >/dev/null; docker network rm $NET >/dev/null; rm -rf "$PKI"
