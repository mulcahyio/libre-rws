# Records the TLS 1.2 RSA / CBC s_client fixtures (issue #58). Needs rc.pem/rk.pem from record-sclient.sh in /w.
cd /w
(sleep 12 | openssl s_server -accept 5401 -cert rc.pem -key rk.pem -tls1_2 -cipher 'AES128-SHA' -quiet >/dev/null 2>&1 &)
(sleep 12 | openssl s_server -accept 5402 -cert rc.pem -key rk.pem -tls1_2 -cipher 'ECDHE-RSA-AES128-SHA' -quiet >/dev/null 2>&1 &)
sleep 3
openssl s_client -connect 127.0.0.1:5401 -servername peer.test -verify_hostname peer.test -CAfile rc.pem -verify_return_error -no-interactive -no_ticket -showcerts -min_protocol TLSv1.2 -groups '*X25519MLKEM768/*x25519:secp256r1/x448:secp384r1:secp521r1/ffdhe2048:ffdhe3072' </dev/null > rsa-kx.out 2> rsa-kx.err; echo $? > rsa-kx.exit
openssl s_client -connect 127.0.0.1:5402 -servername peer.test -verify_hostname peer.test -CAfile rc.pem -verify_return_error -no-interactive -no_ticket -showcerts -min_protocol TLSv1.2 -groups '*X25519MLKEM768/*x25519:secp256r1/x448:secp384r1:secp521r1/ffdhe2048:ffdhe3072' </dev/null > ecdhe-cbc.out 2> ecdhe-cbc.err; echo $? > ecdhe-cbc.exit
