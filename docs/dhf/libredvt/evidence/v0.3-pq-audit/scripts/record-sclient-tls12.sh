# Records the tls12-offer s_client fixtures (issue #75, DVT-SRS-189) with the
# worker's exact arguments for that offer. Run in the LibreDVT image with a
# writable folder mounted at /w:
#   docker run --rm -u "$(id -u):$(id -g)" -v "$PWD":/w --entrypoint bash libre/dvt:0.3.0-dev-pqfix /w/record-sclient-tls12.sh
set -u
cd /w
openssl version
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-384 -nodes -keyout /tmp/k.pem -out c.pem -days 2 -subj /CN=peer.test -addext subjectAltName=DNS:peer.test 2>/dev/null
srv() { port=$1; shift; openssl s_server -accept $port -cert c.pem -key /tmp/k.pem -quiet "$@" >/dev/null 2>&1 & }
srv 5201                                           # default 3.5
srv 5202 -groups X25519MLKEM768:SecP384r1MLKEM1024 # hybrid only
srv 5203 -tls1_3                                   # TLS 1.3 only
srv 5204 -groups SecP384r1MLKEM1024:secp384r1      # cnsa + P-384 (gateway-like)
sleep 3
for p in 5201 5202 5203 5204; do
  openssl s_client -connect 127.0.0.1:$p -no-interactive -no_ticket -showcerts -verify_return_error \
    -min_protocol TLSv1.2 -groups x25519:secp256r1:secp384r1:secp521r1 -max_protocol TLSv1.2 \
    -servername peer.test -verify_hostname peer.test -CAfile c.pem </dev/null > tls12-$p.out 2> tls12-$p.err
  echo $? > tls12-$p.exit
done
rm -f c.pem
# The .out files were then cleaned with the worker's _pq_clean (SSL-Session block removed).
