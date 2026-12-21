#!/bin/bash
# LibreDVT 0.3.0-rc.1 (issue #91, card L4g): cross-checks of the post-quantum
# evidence against third-party TLS stacks on OpenSSL 3.5, read independently
# from the wire.
#
# Peers (all with a synthetic P-384 PKI unless noted):
#   dcmtk35  DCMTK storescp from Debian trixie (OpenSSL 3.5), built from
#            scripts/dcmtk-trixie.Dockerfile
#   dcmtk30  DCMTK 3.6.7 storescp on bookworm (OpenSSL 3.0, rws-e2e-dcmtk),
#            RSA-2048 certificate: the classical contrast
#   orthanc  Orthanc 26.11.1 HTTPS (OpenSSL 3.5.9 linked into the binary)
# LibreDVT runs the bundled PQC readiness audit plans (DIMSE, DICOMweb)
# unchanged. tcpdump runs in each server's network namespace; Wireshark's
# tshark decodes the handshakes; scripts/crosscheck.py compares every probe
# LibreDVT reports with the wire. DCMTK's own echoscu (trixie, OpenSSL 3.5)
# connects to dcmtk35 over TLS as a second, independent client.
#
# Expectations, written before the first run:
#   E1  every probe LibreDVT reports for dcmtk35, dcmtk30 and orthanc matches
#       the captured handshakes with the same offer (crosscheck exit 0);
#   E2  dcmtk30 (OpenSSL 3.0, no ML-KEM, RSA-2048): verdict fail;
#   E3  dcmtk35 and orthanc: verdict recorded, not predicted (it depends on
#       the groups each product configures); it must agree with E1's wire
#       facts under DVT-SRS-168 (pq-preferred passes only if the default
#       offer negotiated a pq-hybrid or pq group);
#   E4  DCMTK echoscu over TLS to dcmtk35: exit 0;
#   E5  negative control: crosscheck.py on a copy of a run.json whose
#       reported default-probe group was changed must exit 1.
#
#   bash docs/dhf/libredvt/evidence/v0.3-rc/scripts/pq-crosscheck.sh   # from the repository root
set -u
E=docs/dhf/libredvt/evidence/v0.3-rc
OUT=$E/crosscheck
DVT_IMG=${DVT_IMG:-libre/dvt:0.3.0-rc.1}
D30_IMG=${D30_IMG:-rws-e2e-dcmtk}
D35_IMG=dvt-rc-dcmtk-trixie
ORTHANC_IMG=orthancteam/orthanc:26.11.1@sha256:25738bcd515926ac8d33cacf09729a410a32c0a65d6cb8e61bd86fce81a4cd30
SHOOT=nicolaka/netshoot@sha256:7c6d613e96cbd29bc74f2d1d35035eeb2ec5e7b1cfbbc3277bd697bc3db7b40a
NET=dvt-rc-xc
PKI=$(mktemp -d "${TMPDIR:-/tmp}/dvt-rc-pki.XXXXXX")
CAP=$(mktemp -d "${TMPDIR:-/tmp}/dvt-rc-cap.XXXXXX")
mkdir -p "$OUT"; chmod 777 "$OUT" "$CAP"
echo "commit $(git rev-parse --short HEAD), $(date -u +%Y-%m-%dT%H:%M:%SZ)"

docker build -q -t $D35_IMG -f $E/scripts/dcmtk-trixie.Dockerfile $E/scripts >/dev/null || { echo "dcmtk-trixie build failed"; exit 1; }
for i in "$DVT_IMG" "$D30_IMG" "$D35_IMG" "$ORTHANC_IMG" "$SHOOT"; do echo "image $i $(docker inspect -f '{{.Id}}' "$i")"; done
echo "libredvt: $(docker run --rm "$DVT_IMG" version 2>&1 | head -3 | paste -sd' ' -)"
echo "dcmtk35: $(docker run --rm --entrypoint storescp $D35_IMG --version 2>&1 | head -1), $(docker run --rm --entrypoint dpkg-query $D35_IMG -W libssl3t64 dcmtk | paste -sd' ' -)"
echo "dcmtk30: $(docker run --rm --entrypoint storescp "$D30_IMG" --version 2>&1 | head -1), $(docker run --rm --entrypoint dpkg-query "$D30_IMG" -W libssl3 | paste -sd' ' -)"
echo "orthanc: $(docker run --rm --entrypoint sh "$ORTHANC_IMG" -c 'grep -aoE "OpenSSL [0-9]+\.[0-9]+\.[0-9]+ +[0-9]+ [A-Z][a-z]+ [0-9]{4}" /usr/local/bin/Orthanc | sort -u | head -1')"
echo "capture: $(docker run --rm --entrypoint sh $SHOOT -c 'tcpdump --version 2>&1 | head -1; tshark --version | head -1' | paste -sd' ' -)"

echo "== synthetic PKI (openssl $(openssl version | cut -d' ' -f2))"
cd "$PKI" || exit 1
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-384 -nodes -keyout ca.key -out ca.crt -days 3 -sha384 \
  -subj "/O=LibreDVT RC cross-check/CN=RC cross-check CA" \
  -addext "basicConstraints=critical,CA:TRUE" -addext "keyUsage=critical,keyCertSign,cRLSign" 2>/dev/null
leaf() { # name dns keyspec...
  local n=$1 dns=$2; shift 2
  openssl req -newkey "$@" -nodes -keyout "$n.key" -out "$n.csr" -subj "/O=LibreDVT RC cross-check/CN=$dns" 2>/dev/null
  printf 'subjectAltName=DNS:%s\nextendedKeyUsage=serverAuth,clientAuth\nbasicConstraints=CA:FALSE\n' "$dns" > "$n.ext"
  openssl x509 -req -in "$n.csr" -CA ca.crt -CAkey ca.key -CAcreateserial -days 2 -sha384 -extfile "$n.ext" -out "$n.crt" 2>/dev/null
}
leaf dcmtk35 dcmtk35.lab.example ec -pkeyopt ec_paramgen_curve:P-384
leaf dcmtk30 dcmtk30.lab.example rsa:2048
leaf orthanc orthanc.lab.example ec -pkeyopt ec_paramgen_curve:P-384
cat orthanc.crt orthanc.key > orthanc.pem
rm -f ./*.csr ./*.ext ./*.srl ca.key
chmod 755 "$PKI"; chmod 644 "$PKI"/*
for f in dcmtk35 dcmtk30 orthanc; do echo "$f: $(openssl x509 -in $f.crt -noout -subject | tr '\n' ' ') key $(openssl x509 -in $f.crt -noout -text | grep -m1 -E 'Public-Key' | xargs)"; done
cd - >/dev/null || exit 1

cleanup() {
  docker rm -f dvt-rc-dcmtk35 dvt-rc-dcmtk30 dvt-rc-orthanc dvt-rc-cap-dcmtk35 dvt-rc-cap-dcmtk30 dvt-rc-cap-orthanc >/dev/null 2>&1
  docker network rm $NET >/dev/null 2>&1
  rm -rf "$PKI" "$CAP"
}
trap cleanup EXIT
docker network create $NET >/dev/null
docker run -d --name dvt-rc-dcmtk35 --network $NET --network-alias dcmtk35.lab.example -v "$PKI":/pki:ro --entrypoint storescp $D35_IMG \
  -d +tls /pki/dcmtk35.key /pki/dcmtk35.crt +cf /pki/ca.crt -ic -aet STORESCP -od /tmp 11112 >/dev/null
docker run -d --name dvt-rc-dcmtk30 --network $NET --network-alias dcmtk30.lab.example -v "$PKI":/pki:ro --entrypoint storescp "$D30_IMG" \
  -d +tls /pki/dcmtk30.key /pki/dcmtk30.crt +cf /pki/ca.crt -ic -aet STORESCP -od /tmp 11112 >/dev/null
docker run -d --name dvt-rc-orthanc --network $NET --network-alias orthanc.lab.example -v "$PKI":/pki:ro \
  -e DICOM_WEB_PLUGIN_ENABLED=true -e ORTHANC__AUTHENTICATION_ENABLED=false -e ORTHANC__NAME=orthanc-rc \
  -e ORTHANC__SSL_ENABLED=true -e ORTHANC__SSL_CERTIFICATE=/pki/orthanc.pem -e ORTHANC__SSL_MINIMUM_PROTOCOL_VERSION=4 -e ORTHANC__DICOM_WEB__SSL=true \
  "$ORTHANC_IMG" >/dev/null
for _ in $(seq 1 60); do docker logs dvt-rc-orthanc 2>&1 | grep -q "Orthanc has started" && break; sleep 1; done
for s in dcmtk35:11112 dcmtk30:11112 orthanc:8042; do
  n=${s%%:*}; p=${s##*:}
  docker run -d --name dvt-rc-cap-$n --net container:dvt-rc-$n --cap-add NET_RAW --cap-add NET_ADMIN -v "$CAP":/cap \
    --entrypoint tcpdump $SHOOT -i any -U -s 0 -w /cap/$n.pcap tcp port $p >/dev/null
done
sleep 3

cat > "$OUT/targets.yaml" <<'EOF'
targets:
  - {name: dcmtk35, class: lab, protocol: dimse, host: dcmtk35.lab.example, port: 11112, called_aet: STORESCP, calling_aet: LIBREDVT, tls: {ca_file: /pki/ca.crt}}
  - {name: dcmtk30, class: lab, protocol: dimse, host: dcmtk30.lab.example, port: 11112, called_aet: STORESCP, calling_aet: LIBREDVT, tls: {ca_file: /pki/ca.crt}}
  - name: orthanc
    class: lab
    protocol: dicomweb
    base_url: https://orthanc.lab.example:8042/dicom-web
    tls: {ca_file: /pki/ca.crt}
EOF
chmod 644 "$OUT/targets.yaml"

run() { # label target plan
  docker run --rm --name dvt-rc-runner --network $NET -v "$PKI":/pki:ro -v "$PWD/$OUT":/out "$DVT_IMG" run -targets /out/targets.yaml -target "$2" \
    -junit "/out/$1-junit.xml" -html "/out/$1-report.html" -json "/out/$1-run.json" "/opt/libredvt/plans/$3" > "$OUT/$1.log" 2>&1
  echo "$1 (target $2, plan $3): exit $? :: $(tail -1 "$OUT/$1.log")"
}
echo "== PQC readiness audit, bundled plans unchanged"
run xc-dcmtk35 dcmtk35 pqc-readiness-audit-dimse.yaml
run xc-dcmtk30 dcmtk30 pqc-readiness-audit-dimse.yaml
run xc-orthanc orthanc pqc-readiness-audit-dicomweb.yaml
echo "== DCMTK echoscu (trixie, OpenSSL 3.5) over TLS to dcmtk35"
docker run --rm --network $NET -v "$PKI":/pki:ro --entrypoint echoscu $D35_IMG -v +tls /pki/dcmtk35.key /pki/dcmtk35.crt +cf /pki/ca.crt \
  -aec STORESCP dcmtk35.lab.example 11112 > "$OUT/echoscu-dcmtk35.log" 2>&1
echo "echoscu exit $? :: $(grep -E 'Received Echo Response|Association Accepted|E: ' "$OUT/echoscu-dcmtk35.log" | paste -sd';' -)"
sleep 2
docker stop -t 5 dvt-rc-cap-dcmtk35 dvt-rc-cap-dcmtk30 dvt-rc-cap-orthanc >/dev/null

echo "== decode (tshark) and compare (crosscheck.py)"
for s in dcmtk35:11112 dcmtk30:11112 orthanc:8042; do
  n=${s%%:*}; p=${s##*:}
  docker run --rm -v "$CAP":/cap:ro --entrypoint tshark $SHOOT -r /cap/$n.pcap -d tcp.port==$p,tls -Y "tls.handshake.type or tls.alert_message" \
    -T fields -E separator=/t -E aggregator=, -e frame.number -e tcp.stream -e tcp.srcport -e tcp.dstport -e tls.handshake.type \
    -e tls.handshake.extensions_supported_group -e tls.handshake.extensions.supported_version -e tls.handshake.extensions_key_share_group \
    -e tls.handshake.extensions_key_share_selected_group -e tls.handshake.server_named_curve -e tls.handshake.version -e tls.handshake.p_len \
    -e tls.alert_message.desc > "$OUT/$n-handshakes.tsv" 2> "$OUT/$n-tshark.err"
  echo "$n: $(docker run --rm -v "$CAP":/cap:ro --entrypoint capinfos $SHOOT -c /cap/$n.pcap 2>/dev/null | grep -i 'packets' | xargs), $(wc -l < "$OUT/$n-handshakes.tsv") handshake/alert frames"
  python3 $E/scripts/crosscheck.py "$OUT/$n-handshakes.tsv" $p "$OUT/xc-$n-run.json" > "$OUT/$n-crosscheck.log" 2>&1
  echo "E1 $n crosscheck exit $? :: $(tail -1 "$OUT/$n-crosscheck.log")"
done

echo "== E5 negative control: one reported group changed"
python3 - "$OUT/xc-orthanc-run.json" "$CAP/tampered-run.json" <<'PY'
import json, sys
d = json.load(open(sys.argv[1]))
for s in d["steps"]:
    if s["type"] == "tls_pq":
        for i, m in enumerate(s["messages"]):
            if m.startswith("probe default") and ", group " in m:
                old = m.split(", group ")[1].split(" ")[0]
                s["messages"][i] = m.replace(f", group {old} ", ", group secp384r1 " if old != "secp384r1" else ", group x25519 ")
                print(f"changed default probe group {old}")
                break
json.dump(d, open(sys.argv[2], "w"))
PY
python3 $E/scripts/crosscheck.py "$OUT/orthanc-handshakes.tsv" 8042 "$CAP/tampered-run.json" > "$OUT/negative-control.log" 2>&1
echo "E5 crosscheck on the tampered copy: exit $? (must be 1) :: $(grep -c MISMATCH "$OUT/negative-control.log") mismatch line(s)"

echo "== verdicts"
for n in dcmtk35 dcmtk30 orthanc; do
  python3 -c "import json,sys; d=json.load(open(sys.argv[1])); print(sys.argv[2], d['verdict'], [(s['id'], s['status']) for s in d['steps']])" "$OUT/xc-$n-run.json" $n
done
python3 $E/scripts/secret-check.py "$OUT" "$PKI" 2>&1 | tail -4
echo "== secret-check negative controls (a copy of one artefact with a real private-key line, then with the private scalar)"
NC=$(mktemp -d "${TMPDIR:-/tmp}/dvt-rc-nc.XXXXXX")
cp "$OUT/xc-orthanc-run.json" "$NC/a.json"; sed -n 2p "$PKI/orthanc.key" >> "$NC/a.json"
python3 $E/scripts/secret-check.py "$NC" "$PKI" > "$NC/r1" 2>&1; echo "key line 2 (holds private-scalar bytes) planted: exit $? (must be 1) :: $(grep -c LEAK "$NC/r1") leak line(s)"
cp "$OUT/xc-orthanc-run.json" "$NC/a.json"; openssl pkey -in "$PKI/orthanc.key" -noout -text | sed -n '/priv:/,/pub:/p' | grep -v -e priv: -e pub: | tr -d ' :\n' >> "$NC/a.json"
python3 $E/scripts/secret-check.py "$NC" "$PKI" > "$NC/r2" 2>&1; echo "scalar hex planted: exit $? (must be 1) :: $(grep -c LEAK "$NC/r2") leak line(s)"
rm -rf "$NC"
echo "done $(date -u +%Y-%m-%dT%H:%M:%SZ)"
