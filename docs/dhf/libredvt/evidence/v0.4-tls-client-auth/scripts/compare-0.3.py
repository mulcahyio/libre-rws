"""Before/after check for issue #104: probes an s_server that requires a
client certificate from TEST CA A, 50 times per case, with a given worker,
and counts what the worker's facts say. Works with the 0.3.0 worker (no
--client-auth-wait) and the fixed one. TEST keys only, in a temporary folder.

Usage: python3 compare-0.3.py WORKER.py [OPENSSL]
"""
import collections, concurrent.futures, json, os, re, runpy, subprocess, sys, tempfile, time

worker = os.path.abspath(sys.argv[1])
O = sys.argv[2] if len(sys.argv) > 2 else "/usr/bin/openssl"
src = open(worker).read()
new = "--client-auth-wait" in src
os.chdir(tempfile.mkdtemp())
open("w.py", "w").write(src.replace('OPENSSL_BIN = "/usr/bin/openssl"', f"OPENSSL_BIN = {O!r}"))
def ssl_(*a): subprocess.run([O, *a], check=True, capture_output=True)
EC = ["-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:P-384", "-nodes"]
for ca in "ab":
    ssl_("req", "-x509", *EC, "-keyout", f"ca-{ca}.key", "-out", f"ca-{ca}.pem", "-days", "2", "-subj", f"/CN=TEST CA {ca.upper()}")
for name, ca in (("peer.test", "a"), ("trusted", "a"), ("untrusted", "b")):
    ssl_("req", *EC, "-keyout", name + ".key", "-out", name + ".csr", "-subj", "/CN=" + name)
    open("ext", "w").write(f"subjectAltName=DNS:{name}\n")
    ssl_("x509", "-req", "-in", name + ".csr", "-CA", f"ca-{ca}.pem", "-CAkey", f"ca-{ca}.key", "-CAcreateserial", "-days", "2", "-extfile", "ext", "-out", name + ".pem")
srv = subprocess.Popen([O, "s_server", "-accept", "127.0.0.1:5399", "-cert", "peer.test.pem", "-key", "peer.test.key", "-CAfile", "ca-a.pem", "-tls1_3",
                        "-Verify", "1", "-verify_return_error", "-quiet"], stdin=subprocess.PIPE, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
time.sleep(0.5)
print(subprocess.run([O, "version"], capture_output=True, text=True).stdout.strip(), "| worker:", "fixed" if new else "0.3.0")
def probe(cert):
    a = [sys.executable, "w.py", "pq-probe", "--host", "127.0.0.1", "--port", "5399", "--timeout", "10", "--offer", "default", "--groups",
         "*X25519MLKEM768/*x25519:secp256r1/x448:secp384r1:secp521r1/ffdhe2048:ffdhe3072", "--ca-file", "ca-a.pem", "--server-name", "peer.test"]
    if new: a += ["--client-auth-wait", "5"]
    if cert: a += ["--client-cert", cert + ".pem", "--client-key", cert + ".key"]
    d = json.loads(subprocess.run(a, capture_output=True, text=True, check=True).stdout)
    m = re.search(r"SSL alert number (\d+)", d["stderr"])
    return f"exit {d['exit']}, " + (f"alert {m[1]}" if m else "no alert") + (f", ticket {d['ticket']}, ended by {d['ended_by']}" if new else "")
for cert in ("trusted", "untrusted", None):
    print(f"{cert or 'none configured':16}", dict(collections.Counter(probe(cert) for _ in range(50))))
srv.kill()
