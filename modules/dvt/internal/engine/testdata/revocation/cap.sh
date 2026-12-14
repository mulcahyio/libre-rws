#!/bin/sh
# s_server stapling an OCSP response; s_client capture as the revocation probe would run it.
cd /w/pki
cap() { # name leaf staple tls-flag
  port=$((4433 + $5))
  if [ -n "$3" ]; then st="-status_file $3"; else st=""; fi
  (sleep 6 | openssl s_server -accept $port -cert $2.crt -key $2.key -cert_chain inter.crt $st $4 -naccept 1 -quiet >/dev/null 2>&1) &
  sleep 1
  openssl s_client -connect 127.0.0.1:$port -servername peer.test -CAfile root.crt -showcerts -status -msg -no-interactive $4 \
    > /w/out/$1.out 2> /w/out/$1.err < /dev/null; echo $? > /w/out/$1.exit
  wait
}
mkdir -p /w/out
cap tls13-staple-good good good.ocsp.der "" 0
cap tls13-staple-revoked revoked revoked.ocsp.der "" 1
cap tls13-no-staple good "" "" 2
cap tls12-staple-good good good.ocsp.der "-tls1_2" 3
cap tls12-no-staple good "" "-tls1_2" 4
