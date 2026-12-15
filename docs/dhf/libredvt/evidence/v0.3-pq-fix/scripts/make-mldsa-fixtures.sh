#!/bin/sh
# Make the ML-DSA test certificates of modules/dvt/internal/engine/testdata/mldsa
# (issue #73, DVT-SRS-187). Runs the LibreDVT image's own OpenSSL 3.5 so the
# fixtures come from the SOUP the worker uses. Everything is a TEST
# certificate; the private keys are made in a temporary directory and deleted.
# Usage: make-mldsa-fixtures.sh IMAGE OUTDIR
set -eu
IMAGE=$1; OUT=$(cd "$2" && pwd)
docker run --rm --network none -u "$(id -u):$(id -g)" -v "$OUT":/out --entrypoint sh "$IMAGE" -c '
set -eu
cd "$(mktemp -d)"
ext=$(mktemp); printf "subjectAltName=DNS:peer.test\nbasicConstraints=critical,CA:false\n" > "$ext"
ca() { openssl req -x509 -newkey "$1" -keyout "$2.key" -out "$2.pem" -nodes -days 3650 \
       -subj "/O=TEST LibreDVT/CN=TEST $2" -addext basicConstraints=critical,CA:true -addext keyUsage=critical,keyCertSign,cRLSign 2>/dev/null; }
leaf() { # alg name ca
  if [ "$1" = p384 ]; then openssl req -newkey ec -pkeyopt ec_paramgen_curve:P-384 -keyout "$2.key" -out "$2.csr" -nodes -subj "/O=TEST LibreDVT/CN=peer.test" 2>/dev/null
  else openssl req -newkey "$1" -keyout "$2.key" -out "$2.csr" -nodes -subj "/O=TEST LibreDVT/CN=peer.test" 2>/dev/null; fi
  openssl x509 -req -in "$2.csr" -CA "$3.pem" -CAkey "$3.key" -set_serial 0x$(openssl rand -hex 8) -days 3650 -extfile "$ext" -out "$2.pem" 2>/dev/null; }
ca mldsa65 ca-mldsa65; ca mldsa87 ca-mldsa87; ca slh-dsa-sha2-128s ca-slhdsa
leaf mldsa87 leaf-mldsa87-by-mldsa65 ca-mldsa65
leaf mldsa87 leaf-mldsa87-by-mldsa87 ca-mldsa87
leaf mldsa44 leaf-mldsa44-by-mldsa87 ca-mldsa87
leaf p384 leaf-p384-by-mldsa87 ca-mldsa87
cp ca-mldsa65.pem ca-mldsa87.pem ca-slhdsa.pem leaf-*.pem /out/
openssl version > /out/OPENSSL_VERSION
'
