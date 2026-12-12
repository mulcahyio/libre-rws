apt-get update -qq >/dev/null && apt-get install -y -qq openssl >/dev/null 2>&1
openssl s_server -accept 4433 -cert c.pem -key k.pem -quiet >/dev/null 2>&1 &
sleep 3
for g in X25519 X25519MLKEM768:X25519; do echo "-- offer $g"; echo | timeout 5 openssl s_client -connect localhost:4433 -groups $g 2>&1 | grep -iE "Negotiated|Temp Key|alert|Protocol  *:|^Protocol" | head -3; done
echo "-- TLS1.2 classical"; echo | timeout 5 openssl s_client -connect localhost:4433 -tls1_2 2>&1 | grep -iE "Negotiated|Temp Key|Protocol" | head -3
