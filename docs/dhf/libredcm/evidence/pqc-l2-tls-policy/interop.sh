#!/bin/bash
# DCM-SRS-104, -106, -107, -108 interoperability (issue #81, PQC card L2).
# Real LibreDCM image (libre/dcm:l2, built from a snapshot of the work tree)
# at each TLS policy level, probed by two independent clients:
#   - DCMTK 3.6.7 echoscu on OpenSSL 3.0 (rws-e2e-dcmtk): classical only,
#     a real DICOM C-ECHO over TLS;
#   - OpenSSL 3.5 s_client (LibreDVT 0.3 image): one handshake per offer,
#     reporting the negotiated group/cipher itself.
# LibreDCM's own log line for each connection is printed next to the client's
# view. Run from the repository root.
IMG=${DCM_IMG:-libre/dcm:l2}; DCMTK=${DCMTK_IMG:-rws-e2e-dcmtk}; OSSL=${OSSL_IMG:-libre/dvt:0.3.0-dev-pqaudit}; NET=l2-net
D=$(mktemp -d "${TMPDIR:-/tmp}/l2.XXXXXX"); chmod 777 "$D"
cleanup() { docker rm -f l2-dcm >/dev/null 2>&1; docker network rm $NET >/dev/null 2>&1; docker run --rm --user 0 -v "$D":/x --entrypoint sh "$DCMTK" -c "rm -rf /x/*" >/dev/null 2>&1; rm -rf "$D"; }
cleanup; mkdir -p "$D"; chmod 777 "$D"; trap cleanup EXIT
echo "# $(date '+%F %H:%M %Z')"
echo "# libredcm $IMG $(docker inspect -f '{{.Id}}' $IMG)"
echo "# dcmtk    $DCMTK $(docker inspect -f '{{.Id}}' $DCMTK) ($(docker run --rm --entrypoint sh $DCMTK -c 'openssl version 2>/dev/null || echo openssl-cli-absent; echoscu --version | head -1'| paste -sd' ' -))"
echo "# openssl  $OSSL $(docker inspect -f '{{.Id}}' $OSSL) ($(docker run --rm --entrypoint openssl $OSSL version))"
docker network create $NET >/dev/null
docker run --rm -v "$D":/out "$IMG" -gen-cert /out/pki -gen-cert-hosts libredcm >/dev/null 2>&1
docker run --rm --user 0 -v "$D":/x --entrypoint chmod "$DCMTK" -R a+rX /x
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-384 -nodes -keyout $D/client.key -out $D/client.crt -days 1 -subj /CN=l2-client 2>/dev/null; chmod 644 $D/client.*
printf 'dicom:\n  tls_policy_by_ae:\n    PQONLY: pq-required\n' > $D/byae.yaml
printf 'dicom:\n  tls_policy_by_ae:\n    OLDCT: compatible\n' > $D/byae2.yaml; chmod 644 $D/byae*.yaml

start() { # level [extra docker args...]
  docker rm -f l2-dcm >/dev/null 2>&1
  local lvl=$1; shift
  docker run -d --name l2-dcm --network $NET --network-alias libredcm -v "$D":/pki:ro \
    -e LIBRE_DCM_TLS_CERT=/pki/pki/tls.crt -e LIBRE_DCM_TLS_KEY=/pki/pki/tls.key -e LIBRE_DCM_TLS_POLICY="$lvl" -e LIBRE_DCM_LOG_FORMAT=text "$@" "$IMG" >/dev/null
  for _ in $(seq 1 40); do [ "$(docker inspect -f '{{.State.Health.Status}}' l2-dcm 2>/dev/null)" = healthy ] && break; sleep 1; done
  echo; echo "== LibreDCM tls_policy=${lvl:-<unset>}: health $(docker inspect -f '{{.State.Health.Status}}' l2-dcm); $(docker logs l2-dcm 2>&1 | grep -o 'msg="DICOM listener started".*' | grep -oE 'tls_policy=[^ ]+|tls_policy_by_ae="?\[[^]]*\]"?|tls_handshake_policy=[^ ]+' | paste -sd' ' -)"
}
mark() { MARK=$(docker logs l2-dcm 2>&1 | grep -cE 'DICOM TLS|association-rejected'); }
lastlog() { sleep 0.5; local new; new=$(docker logs l2-dcm 2>&1 | grep -E 'DICOM TLS|association-rejected' | tail -n +$((MARK+1)))
  [ -z "$new" ] && { echo "(no new TLS log line)"; return; }
  echo "$new" | tail -1 | grep -oE 'msg="[^"]+"|tls_group=[^ ]+|tls_version=[^ ]+|tls_cipher=[^ ]+|detail="[^"]+"|err="[^"]+"' | paste -sd' ' -; }
echoscu_() { # label calling-AE [tls-version-option]
  mark; docker run --rm --network $NET -v "$D":/pki:ro --entrypoint echoscu "$DCMTK" -v +tls /pki/client.key /pki/client.crt +cf /pki/pki/tls.crt $3 -aet "$2" -aec LIBREDCM libredcm 11112 > "$D/e.log" 2>&1
  local rc=$?
  echo "  echoscu $1 (aet $2): exit $rc :: $(grep -E 'Received Echo Response|Association Rejected|TLS|Error|failed|Reason' "$D/e.log" | grep -v '^I: Requesting' | head -2 | sed 's/^[IEW]: //' | paste -sd'|' -)"
  echo "      libredcm: $(lastlog)"
}
sclient() { # label groups [extra s_client args...]
  local lbl=$1 g=$2; shift 2
  mark; docker run --rm --network $NET -v "$D":/pki:ro --entrypoint sh "$OSSL" -c \
    "sleep 0.3 | openssl s_client -connect libredcm:11112 -servername libredcm -CAfile /pki/pki/tls.crt -verify_return_error -no_ticket -groups '$g' $* 2>&1" > "$D/s.log"
  echo "  s_client $lbl: $(grep -E '^(Negotiated TLS1.3 group|Peer Temp Key|Protocol|New,)|alert|Verify return code' "$D/s.log" | sed 's/^ *//' | sort -u | paste -sd'|' - | cut -c1-260)"
  echo "      libredcm: $(lastlog)"
}
matrix() {
  echoscu_ "default offer" ECHOSCU
  sclient "X25519MLKEM768" X25519MLKEM768
  sclient "SecP384r1MLKEM1024 + AES-256 only" SecP384r1MLKEM1024 -ciphersuites TLS_AES_256_GCM_SHA384
  sclient "SecP384r1MLKEM1024 + default ciphers" SecP384r1MLKEM1024
  sclient "secp384r1 TLS1.3" secp384r1
  sclient "secp384r1 TLS1.2" secp384r1 -max_protocol TLSv1.2
  sclient "x25519" x25519
  sclient "secp256r1" secp256r1
}
for lvl in compatible "" pq-required cnsa; do start "$lvl"; matrix; done

start compatible -e LIBRE_DCM_CONFIG=/pki/byae.yaml
echo "  (tls_policy_by_ae: PQONLY=pq-required via YAML)"
echoscu_ "classical, aet with a stricter level" PQONLY
echoscu_ "classical, other aet" ECHOSCU

start "" -e LIBRE_DCM_CONFIG=/pki/byae2.yaml
echo "  (tls_policy_by_ae: OLDCT=compatible via YAML; node pq-preferred)"
echoscu_ "aet with a looser level" OLDCT
echoscu_ "other aet: must still get secp384r1, not DCMTK's secp256r1 key share" ECHOSCU
sclient "x25519 (handshake for OLDCT's level; no AE yet)" x25519

echo; echo "== fail closed (DCM-SRS-107)"
for bad in "LIBRE_DCM_TLS_POLICY=quantum-safe" "LIBRE_DCM_ADMIN_TLS_POLICY=pq-prefered"; do
  docker rm -f l2-dcm >/dev/null 2>&1
  docker run -d --name l2-dcm -v "$D":/pki:ro -e LIBRE_DCM_TLS_CERT=/pki/pki/tls.crt -e LIBRE_DCM_TLS_KEY=/pki/pki/tls.key \
    -e LIBRE_DCM_ADMIN_TLS_CERT=/pki/pki/tls.crt -e LIBRE_DCM_ADMIN_TLS_KEY=/pki/pki/tls.key -e "$bad" "$IMG" >/dev/null
  sleep 4; echo "  $bad: running=$(docker inspect -f '{{.State.Running}}' l2-dcm) exit=$(docker inspect -f '{{.State.ExitCode}}' l2-dcm) :: $(docker logs l2-dcm 2>&1 | grep -oE 'tls_policy[^"]*"[^"]*"' | tail -1)"
done
