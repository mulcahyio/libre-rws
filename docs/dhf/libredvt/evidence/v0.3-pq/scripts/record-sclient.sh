# Records the s_client fixtures of modules/dvt/internal/engine/testdata/sclient (issue #58).
# Run in libre/dvt:0.3.0-dev with a writable folder mounted at /w:
#   docker run --rm -v "$PWD":/w --entrypoint bash libre/dvt:0.3.0-dev /w/record-sclient.sh
# Part 2 (from "cd /w" again) records the -no-interactive cases.
set -u
cd /w
openssl version; openssl list -tls-groups
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-384 -nodes -keyout k.pem -out c.pem -days 2 -subj /CN=peer.test -addext subjectAltName=DNS:peer.test 2>/dev/null
openssl req -x509 -newkey rsa:2048 -nodes -keyout rk.pem -out rc.pem -days 2 -subj /CN=peer.test -addext subjectAltName=DNS:peer.test 2>/dev/null
srv() { port=$1; shift; openssl s_server -accept $port -cert c.pem -key k.pem -quiet "$@" >/dev/null 2>&1 & }
srv 5001                                     # default 3.5
srv 5002 -groups X25519MLKEM768:SecP384r1MLKEM1024   # hybrid only
srv 5003 -groups X25519:P-256                # classical only
srv 5004 -groups SecP384r1MLKEM1024          # cnsa
srv 5005 -tls1_2                             # TLS 1.2 only
srv 5006 -groups ffdhe2048 -tls1_3           # ffdhe only
srv 5007 -groups P-384                       # P-384 only
srv 5008 -groups MLKEM768                    # pure ML-KEM
openssl s_server -accept 5009 -cert rc.pem -key rk.pem -quiet >/dev/null 2>&1 &  # RSA-2048 cert
sleep 3
DEF='X25519MLKEM768:X25519:P-256:X448:P-384:P-521:ffdhe2048:ffdhe3072'
for p in 5001 5002 5003 5004 5005 5006 5007 5008 5009; do
 for o in default classical pq cnsa; do
  case $o in default) g='*X25519MLKEM768/*X25519:secp256r1/X448:secp384r1:secp521r1/ffdhe2048:ffdhe3072';; classical) g='X25519:P-256:P-384:P-521';; pq) g='X25519MLKEM768:SecP256r1MLKEM768:SecP384r1MLKEM1024';; cnsa) g='SecP384r1MLKEM1024';; esac
  timeout 10 openssl s_client -connect 127.0.0.1:$p -servername peer.test -verify_hostname peer.test -CAfile c.pem -verify_return_error -groups "$g" -showcerts </dev/null > out-$p-$o.txt 2> err-$p-$o.txt; echo "rc=$?" >> err-$p-$o.txt
 done
done
cd /w
openssl s_server -accept 5101 -cert c.pem -key k.pem -quiet >/dev/null 2>&1 &
openssl s_server -accept 5102 -cert c.pem -key k.pem -quiet -groups X25519:P-256 >/dev/null 2>&1 &
sleep 3
openssl s_client -connect 127.0.0.1:5101 -servername peer.test -verify_hostname peer.test -CAfile c.pem -verify_return_error -no-interactive -no_ticket -min_protocol TLSv1.2 -groups '*X25519MLKEM768/*x25519:secp256r1/x448:secp384r1:secp521r1/ffdhe2048:ffdhe3072' -showcerts </dev/null > ni-ok.txt 2> ni-ok.err; echo rc=$? >> ni-ok.err
openssl s_client -connect 127.0.0.1:5102 -servername peer.test -verify_hostname peer.test -CAfile c.pem -verify_return_error -no-interactive -no_ticket -min_protocol TLSv1.2 -groups 'X25519MLKEM768:SecP256r1MLKEM768:SecP384r1MLKEM1024' -showcerts </dev/null > ni-ref.txt 2> ni-ref.err; echo rc=$? >> ni-ref.err
openssl s_client -connect 127.0.0.1:5199 -no-interactive </dev/null > ni-conn.txt 2> ni-conn.err; echo rc=$? >> ni-conn.err
openssl s_client -connect 127.0.0.1:5101 -servername wrong.test -verify_hostname wrong.test -CAfile c.pem -verify_return_error -no-interactive -no_ticket </dev/null > ni-host.txt 2> ni-host.err; echo rc=$? >> ni-host.err
