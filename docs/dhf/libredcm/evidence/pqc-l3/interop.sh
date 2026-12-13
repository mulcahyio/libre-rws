#!/bin/bash
# DCM-SRS-103 interoperability (issue #56): certificates written by the real
# `libredcm -gen-cert` (P-384 default, RSA-3072 option) serve DICOM TLS to
# DCMTK 3.6.7 (rws-e2e-dcmtk, OpenSSL 3.0). echoscu trusts only the
# LibreDCM certificate (+cf). Negative control: trusting the other
# certificate must fail. Also: an unknown key type writes nothing.
# Run from the repository root.
IMG=${DCM_IMG:-libre/dcm:l3}; DCMTK=${DCMTK_IMG:-rws-e2e-dcmtk}; NET=l3-net
D=$(mktemp -d "${TMPDIR:-/tmp}/l3.XXXXXX"); chmod 777 "$D"
cleanup() { docker rm -f l3-p384 l3-rsa >/dev/null 2>&1; docker network rm $NET >/dev/null 2>&1; docker run --rm --user 0 -v "$D":/x --entrypoint sh "$DCMTK" -c "rm -rf /x/*" >/dev/null 2>&1; rm -rf "$D"; }
cleanup; mkdir -p "$D"; chmod 777 "$D"; trap cleanup EXIT
echo "image $IMG $(docker inspect -f '{{.Id}}' $IMG); dcmtk $DCMTK $(docker inspect -f '{{.Id}}' $DCMTK); $(date '+%F %H:%M %Z')"
docker network create $NET >/dev/null
for k in p384 rsa3072; do docker run --rm -v "$D":/out "$IMG" -gen-cert /out/$k -gen-cert-key $k -gen-cert-hosts libredcm-$k 2>&1; done
# the files are owned by the container user (key 0600): make them readable for the checks below (test PKI only)
docker run --rm --user 0 -v "$D":/x --entrypoint chmod "$DCMTK" -R a+rX /x
docker run --rm -v "$D":/out "$IMG" -gen-cert /out/p256 -gen-cert-key p256 >/dev/null 2>&1; echo "unknown key type p256: exit $? ; directory created: $([ -e "$D/p256" ] && echo YES || echo no)"
for k in p384 rsa3072; do echo "$k: $(openssl x509 -in $D/$k/tls.crt -noout -text | grep -E 'Public Key Algorithm|Public-Key|NIST CURVE|Signature Algorithm' | sort -u | sed 's/^ *//' | paste -sd';' -)"; done
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-384 -nodes -keyout $D/client.key -out $D/client.crt -days 1 -subj /CN=l3-client 2>/dev/null; chmod 644 $D/*.key 2>/dev/null
docker run -d --name l3-p384 --network $NET --network-alias libredcm-p384 -v "$D":/pki:ro -e LIBRE_DCM_TLS_CERT=/pki/p384/tls.crt -e LIBRE_DCM_TLS_KEY=/pki/p384/tls.key "$IMG" >/dev/null
docker run -d --name l3-rsa --network $NET --network-alias libredcm-rsa3072 -v "$D":/pki:ro -e LIBRE_DCM_TLS_CERT=/pki/rsa3072/tls.crt -e LIBRE_DCM_TLS_KEY=/pki/rsa3072/tls.key "$IMG" >/dev/null
for c in l3-p384 l3-rsa; do for _ in $(seq 1 40); do [ "$(docker inspect -f '{{.State.Health.Status}}' $c 2>/dev/null)" = healthy ] && break; sleep 1; done; echo "$c health: $(docker inspect -f '{{.State.Health.Status}}' $c)"; done
echo_() { # label host trust
  docker run --rm --network $NET -v "$D":/pki:ro --entrypoint echoscu "$DCMTK" -v +tls /pki/client.key /pki/client.crt +cf /pki/$3/tls.crt -aec LIBREDCM $2 11112 > "$D/echo-$1.log" 2>&1
  local rc=$?; echo "echoscu $1 (host $2, trusts $3): exit $rc :: $(grep -E 'Received Echo Response|Success|TLS|Error|failed' "$D/echo-$1.log" | head -2 | sed 's/^[IEW]: //' | paste -sd'|' -)"
}
echo_ p384 libredcm-p384 p384
echo_ rsa3072 libredcm-rsa3072 rsa3072
echo_ p384-trusts-rsa-cert libredcm-p384 rsa3072
echo_ rsa-trusts-p384-cert libredcm-rsa3072 p384
