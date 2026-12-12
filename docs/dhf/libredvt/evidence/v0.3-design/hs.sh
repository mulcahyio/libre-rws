
apt-get update -qq >/dev/null && apt-get install -y -qq openssl >/dev/null 2>&1
openssl version
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-384 -nodes -keyout k.pem -out c.pem -days 2 -subj /CN=localhost -addext subjectAltName=DNS:localhost 2>/dev/null
cat > cli.py <<'P'
import ssl, socket, sys
v = sys.argv[1]; port = int(sys.argv[2])
ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT); ctx.load_verify_locations("c.pem")
if v != "default":
    ctx.set_ciphers("DEFAULT:@SECLEVEL=0")
    ctx.minimum_version = ctx.maximum_version = getattr(ssl.TLSVersion, v)
import warnings; warnings.simplefilter("ignore")
try:
    with socket.create_connection(("localhost", port), 5) as s, ctx.wrap_socket(s, server_hostname="localhost") as t:
        print(v, "HANDSHAKE OK", t.version(), t.cipher()[0])
except Exception as e:
    print(v, "HANDSHAKE FAIL", type(e).__name__, str(e)[:120])
P
# old-version servers at seclevel 0
openssl s_server -accept 4431 -cert c.pem -key k.pem -tls1 -cipher 'DEFAULT:@SECLEVEL=0' -quiet -naccept 1 >/dev/null 2>&1 &
openssl s_server -accept 4432 -cert c.pem -key k.pem -tls1_1 -cipher 'DEFAULT:@SECLEVEL=0' -quiet -naccept 1 >/dev/null 2>&1 &
sleep 1
python3 cli.py TLSv1 4431; python3 cli.py TLSv1_1 4432
# group reporting: PQ-capable server, then classical-only server
openssl s_server -accept 4433 -cert c.pem -key k.pem -quiet -naccept 3 >/dev/null 2>&1 &
openssl s_server -accept 4434 -cert c.pem -key k.pem -groups X25519:P-256 -quiet -naccept 2 >/dev/null 2>&1 &
sleep 1
echo "-- s_client default offer -> PQ server";  echo | openssl s_client -connect localhost:4433 -servername localhost 2>/dev/null | grep -iE "Negotiated TLS1.3 group|Peer signature type|Server Temp Key|Protocol" | head -4
echo "-- s_client classical-only offer -> PQ server"; echo | openssl s_client -connect localhost:4433 -groups X25519 2>/dev/null | grep -iE "Negotiated TLS1.3 group" 
echo "-- s_client default offer -> classical server"; echo | openssl s_client -connect localhost:4434 2>/dev/null | grep -iE "Negotiated|Temp Key|Protocol" | head -3
echo "-- s_client PQ-only offer -> classical server (refusal expected)"; echo | timeout 5 openssl s_client -connect localhost:4434 -groups X25519MLKEM768:SecP384r1MLKEM1024 2>&1 | grep -iE "alert|Negotiated|error" | head -2
python3 cli.py default 4433
