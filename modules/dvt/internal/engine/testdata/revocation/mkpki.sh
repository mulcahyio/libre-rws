#!/bin/sh
# Synthetic PKI for revocation fixtures: root -> intermediate -> leaves (good, revoked); CRLs; OCSP responses.
set -e
cd /w; rm -rf pki; mkdir pki; cd pki
cat > ca.cnf <<C
[ca]
default_ca=ca
[ca]
dir=.
database=index.txt
new_certs_dir=.
serial=serial
default_md=sha384
policy=p
default_crl_days=2
crl_extensions=crlx
copy_extensions=copy
[p]
commonName=supplied
[crlx]
authorityKeyIdentifier=keyid
[v3_ca]
basicConstraints=critical,CA:TRUE
keyUsage=critical,keyCertSign,cRLSign
subjectKeyIdentifier=hash
authorityKeyIdentifier=keyid
[leaf]
basicConstraints=CA:FALSE
keyUsage=critical,digitalSignature
extendedKeyUsage=serverAuth
subjectAltName=DNS:peer.test,IP:127.0.0.1
crlDistributionPoints=URI:http://crl.test/inter.crl
authorityInfoAccess=OCSP;URI:http://ocsp.test/
subjectKeyIdentifier=hash
authorityKeyIdentifier=keyid
[ocsp]
basicConstraints=CA:FALSE
keyUsage=critical,digitalSignature
extendedKeyUsage=OCSPSigning
C
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-384 -nodes -keyout root.key -out root.crt -days 3 -subj "/CN=rev-root" -addext basicConstraints=critical,CA:TRUE -addext keyUsage=critical,keyCertSign,cRLSign 2>/dev/null
mk() { # name subject ext issuer
  openssl req -newkey ec -pkeyopt ec_paramgen_curve:P-384 -nodes -keyout $1.key -out $1.csr -subj "$2" 2>/dev/null
  openssl x509 -req -in $1.csr -CA $4.crt -CAkey $4.key -CAcreateserial -days 2 -sha384 -extfile ca.cnf -extensions $3 -out $1.crt 2>/dev/null
}
mk inter "/CN=rev-inter" v3_ca root
mk good "/CN=peer-good" leaf inter
mk revoked "/CN=peer-revoked" leaf inter
mk responder "/CN=rev-ocsp" ocsp inter
: > index.txt; echo 1000 > serial
# CA database with good valid and revoked revoked
for c in good revoked; do
  s=$(openssl x509 -in $c.crt -noout -serial | cut -d= -f2); e=$(openssl x509 -in $c.crt -noout -enddate -dateopt iso_8601 | cut -d= -f2 | tr -d ' :-' | sed 's/Z$//' | cut -c3-14)Z
  if [ $c = revoked ]; then printf 'R\t%s\t%s\t%s\tunknown\t/CN=peer-revoked\n' "$e" "$(date -u +%y%m%d%H%M%SZ)" "$s" >> index.txt
  else printf 'V\t%s\t\t%s\tunknown\t/CN=peer-good\n' "$e" "$s" >> index.txt; fi
done
openssl ca -config ca.cnf -gencrl -keyfile inter.key -cert inter.crt -out inter.crl -batch 2>/dev/null
cat inter.crt root.crt > chain.pem
for c in good revoked; do
  openssl ocsp -issuer inter.crt -cert $c.crt -reqout $c.req -no_nonce >/dev/null 2>&1
  openssl ocsp -index index.txt -rsigner responder.crt -rkey responder.key -CA inter.crt -reqin $c.req -respout $c.ocsp.der -ndays 1 >/dev/null 2>&1
  openssl ocsp -respin $c.ocsp.der -resp_text -noverify 2>/dev/null | grep -E "Cert Status|This Update|Next Update" | tr -s ' '
done
ls
