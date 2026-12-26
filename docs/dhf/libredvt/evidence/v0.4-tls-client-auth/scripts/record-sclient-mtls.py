"""Records the client-certificate s_client fixtures (issue #104,
DVT-SRS-171) through the worker's own pq-probe command, so arguments, wait
and clean-up are exactly the worker's. The peers are s_server processes that
require a client certificate from TEST CA A. All keys are throw-away and stay
in a temporary folder.

Usage: python3 record-sclient-mtls.py WORKER.py OUTDIR [OPENSSL]
"""
import contextlib
import importlib.util
import io
import json
import os
import subprocess
import sys
import tempfile
import time

worker, outdir = sys.argv[1], os.path.abspath(sys.argv[2])
spec = importlib.util.spec_from_file_location("worker", worker)
w = importlib.util.module_from_spec(spec)
spec.loader.exec_module(w)
if len(sys.argv) > 3:
    w.OPENSSL_BIN = sys.argv[3]
O = w.OPENSSL_BIN
print(subprocess.run([O, "version"], capture_output=True, text=True).stdout.strip())
os.chdir(tempfile.mkdtemp())


def ssl_(*a):
    subprocess.run([O, *a], check=True, capture_output=True)


EC = ["-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:P-384", "-nodes"]
for ca in "ab":
    ssl_("req", "-x509", *EC, "-keyout", f"ca-{ca}.key", "-out", f"ca-{ca}.pem", "-days", "2", "-subj", f"/CN=TEST CA {ca.upper()}")
for name, ca in (("peer.test", "a"), ("trusted", "a"), ("untrusted", "b")):
    ssl_("req", *EC, "-keyout", name + ".key", "-out", name + ".csr", "-subj", "/CN=" + name)
    with open("ext", "w") as f:
        f.write(f"subjectAltName=DNS:{name}\n")
    ssl_("x509", "-req", "-in", name + ".csr", "-CA", f"ca-{ca}.pem", "-CAkey", f"ca-{ca}.key", "-CAcreateserial", "-days", "2",
         "-extfile", "ext", "-out", name + ".pem")

DEFAULT = "*X25519MLKEM768/*x25519:secp256r1/x448:secp384r1:secp521r1/ffdhe2048:ffdhe3072"
CLASSICAL = "x25519:secp256r1:secp384r1:secp521r1"
cases = [  # name, server arguments, offer, groups, client certificate
    ("mtls-accepted", [], "default", DEFAULT, "trusted"),
    ("mtls-accepted-no-ticket", ["-num_tickets", "0"], "default", DEFAULT, "trusted"),
    ("mtls-rejected-untrusted", [], "default", DEFAULT, "untrusted"),
    ("mtls-rejected-missing", [], "default", DEFAULT, None),
    ("mtls-tls12-accepted", [], "tls12", CLASSICAL, "trusted"),
    ("mtls-tls12-rejected-untrusted", [], "tls12", CLASSICAL, "untrusted"),
    ("mtls-tls12-rejected-missing", [], "tls12", CLASSICAL, None),
]
for port, (name, sargs, offer, groups, cert) in enumerate(cases, 5301):
    srv = subprocess.Popen([O, "s_server", "-accept", f"127.0.0.1:{port}", "-cert", "peer.test.pem", "-key", "peer.test.key", "-CAfile", "ca-a.pem",
                            "-Verify", "1", "-verify_return_error", "-quiet", *sargs], stdin=subprocess.PIPE, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    time.sleep(0.5)
    sys.argv = ["w", "pq-probe", "--host", "127.0.0.1", "--port", str(port), "--timeout", "10", "--offer", offer, "--groups", groups,
                "--client-auth-wait", "5", "--ca-file", "ca-a.pem", "--server-name", "peer.test"]
    if offer == "tls12":
        sys.argv += ["--tls-max", "1.2"]
    if cert:
        sys.argv += ["--client-cert", cert + ".pem", "--client-key", cert + ".key"]
    buf = io.StringIO()
    with contextlib.redirect_stdout(buf):
        w.main()
    srv.kill()
    d = json.loads(buf.getvalue())
    for ext, v in ((".out", d["stdout"]), (".err", d["stderr"]), (".exit", f"{d['exit']}\n"),
                   (".end", json.dumps({k: d[k] for k in ("ended_by", "waited_ms", "ticket", "client_cert_sent")}) + "\n")):
        with open(os.path.join(outdir, name + ext), "w") as f:
            f.write(v)
    print(name, d["exit"], d["ended_by"], d["waited_ms"], d["ticket"], [l for l in d["stderr"].splitlines() if "alert" in l])
