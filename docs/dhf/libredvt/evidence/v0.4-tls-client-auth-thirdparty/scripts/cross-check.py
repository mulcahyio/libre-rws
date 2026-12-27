"""Carries out ../test-plan.md: tls_pq against DCMTK, Orthanc and dcm4che
servers that require a client certificate. Exit 0 only when C1 to C9 hold.

Images: dvt-xc:new and dvt-xc:old (scripts/dvt.Dockerfile, the build under
test and 742ddf2), dvt-xc-dcmtk (scripts/dcmtk.Dockerfile).

Usage (repository root): python3 cross-check.py OUTDIR
TEST certificates and keys are made in a temporary folder and deleted.
"""
import collections, concurrent.futures, datetime, glob, json, os, re, shutil, subprocess, sys, tempfile, time

ORTHANC = "orthancteam/orthanc:26.11.1@sha256:25738bcd515926ac8d33cacf09729a410a32c0a65d6cb8e61bd86fce81a4cd30"
DCM4CHE = "dcm4che/dcm4che-tools:5.35.1@sha256:b5a622b6e2050ca24c38788b5defa71347bfc9f76e3aa467266d4d8cc9bbd6ce"
CURL = "nicolaka/netshoot@sha256:7c6d613e96cbd29bc74f2d1d35035eeb2ec5e7b1cfbbc3277bd697bc3db7b40a"
DCMTK, NET, RUNS = "dvt-xc-dcmtk", "dvt-mtls-xc", 10
CERTS = ["trusted", "untrusted", "expired", "none"]
REQUIRE, OPEN = ["dcmtk", "orthanc", "orthanc-web", "dcm4che"], ["dcmtk-open", "dcm4che-open"]
PORT = {"orthanc": 4242, "orthanc-web": 8042}
REJECT_LOG = re.compile(r"(?i)peer did not return a certificate|certificate.{0,40}(verify failed|expired|unknown|required)|empty client certificate|bad_certificate|PKIX|"
                        r"certificate_unknown|CertificateExpired|no certificate|unable to get local issuer")

out = os.path.abspath(sys.argv[1])
os.makedirs(out)
os.chmod(out, 0o777)
pki = tempfile.mkdtemp()
os.chmod(pki, 0o755)
names = []


def sh(*a, check=True, **kw):
    r = subprocess.run(a, capture_output=True, text=True, **kw)
    if check and r.returncode:
        raise SystemExit(f"{a[:6]}: {r.stdout}{r.stderr}")
    return r


def start(name, *a):
    names.append("xc-" + name)
    sh("docker", "run", "-d", "--name", "xc-" + name, "--network", NET, "--network-alias", name + ".test", "-v", pki + ":/pki:ro", *a)


def cleanup():
    for n in names + ["xc-new", "xc-old", "xc-ref", "xc-curl"]:
        sh("docker", "rm", "-f", n, check=False)
    sh("docker", "network", "rm", NET, check=False)
    shutil.rmtree(pki, ignore_errors=True)


def make_pki():
    now = datetime.datetime.now(datetime.timezone.utc)
    day = lambda n: (now + datetime.timedelta(days=n)).strftime("%Y%m%d%H%M%SZ")
    s = ["set -e; cd /w"]
    new = "openssl req -newkey ec -pkeyopt ec_paramgen_curve:P-384 -nodes -sha384"
    for ca in "ab":
        s.append(f"{new} -x509 -keyout ca-{ca}.key -out ca-{ca}.crt -days 30 -subj '/O=LibreDVT TEST/CN=TEST CA {ca.upper()}' -addext keyUsage=critical,keyCertSign,cRLSign")
    leaves = [(n, "a", f"DNS:{n}.test", "serverAuth", -1, 5) for n in REQUIRE + OPEN]
    leaves += [("trusted", "a", "DNS:client.test", "clientAuth", -1, 5), ("untrusted", "b", "DNS:client.test", "clientAuth", -1, 5), ("expired", "a", "DNS:client.test", "clientAuth", -9, -2)]
    for n, ca, san, eku, frm, to in leaves:
        s.append(f"{new} -keyout {n}.key -out {n}.csr -subj '/O=LibreDVT TEST/CN=TEST {n}'")
        s.append(f"printf 'subjectAltName={san}\\nextendedKeyUsage={eku}\\nbasicConstraints=CA:FALSE\\nkeyUsage=digitalSignature\\n' > ext")
        s.append(f"openssl x509 -req -in {n}.csr -CA ca-{ca}.crt -CAkey ca-{ca}.key -CAcreateserial -sha384 -not_before {day(frm)} -not_after {day(to)} -extfile ext -out {n}.crt")
    s.append("cat orthanc-web.crt orthanc-web.key > orthanc-web.pem")
    for n in ("dcm4che", "dcm4che-open"):
        s.append(f"openssl pkcs12 -export -in {n}.crt -inkey {n}.key -out {n}.p12 -passout pass:secret")
    s.append("rm -f *.csr ext *.srl; chmod 644 *")
    sh("docker", "run", "--rm", "-v", pki + ":/w", DCMTK, "sh", "-c", "\n".join(s))
    # Java reads trust anchors only from a store made by keytool
    sh("docker", "run", "--rm", "-u", "0", "-v", pki + ":/w", "--entrypoint", "keytool", DCM4CHE, "-importcert", "-noprompt", "-alias", "ca", "-file", "/w/ca-a.crt",
       "-keystore", "/w/trust.p12", "-storetype", "PKCS12", "-storepass", "secret")
    sh("docker", "run", "--rm", "-v", pki + ":/w", DCMTK, "chmod", "644", "/w/trust.p12")


def start_servers():
    for n in ("dcmtk", "dcmtk-open"):
        start(n, DCMTK, "storescp", "-d", "+tls", f"/pki/{n}.key", f"/pki/{n}.crt", "+cf", "/pki/ca-a.crt", "-rc" if n == "dcmtk" else "-ic", "--ignore", "-aet", "SERVER", "11112")
    conf = {"Name": "xc", "DicomAet": "SERVER", "DicomPort": 4242, "DicomAlwaysAllowEcho": True, "AuthenticationEnabled": False, "DicomTlsEnabled": True, "DicomTlsCertificate": "/pki/orthanc.crt",
            "DicomTlsPrivateKey": "/pki/orthanc.key", "DicomTlsTrustedCertificates": "/pki/ca-a.crt", "DicomTlsRemoteCertificateRequired": True}
    web = {"Name": "xc-web", "RemoteAccessAllowed": True, "AuthenticationEnabled": False, "SslEnabled": True, "SslCertificate": "/pki/orthanc-web.pem", "SslVerifyPeers": True,
           "SslTrustedClientCertificates": "/pki/ca-a.crt", "SslMinimumProtocolVersion": 4, "DicomWeb": {"Enable": True, "Ssl": True}}
    for n, c in (("orthanc", conf), ("orthanc-web", web)):
        with open(f"{pki}/{n}.json", "w") as f:
            json.dump(c, f)
        os.chmod(f"{pki}/{n}.json", 0o644)
        start(n, "-e", "DICOM_WEB_PLUGIN_ENABLED=true", "-v", f"{pki}/{n}.json:/etc/orthanc/orthanc.json:ro", "-e", "VERBOSE_ENABLED=true", ORTHANC)
    for n in ("dcm4che", "dcm4che-open"):
        a = ["--ignore", "-b", "SERVER:11112", "--tls-protocol", "TLSv1.3", "--tls-protocol", "TLSv1.2", "--tls-cipher", "TLS_AES_256_GCM_SHA384", "--tls-cipher",
             "TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384", "--key-store", f"/pki/{n}.p12", "--trust-store", "/pki/trust.p12"]
        start(n, "--entrypoint", "/opt/dcm4che/bin/storescp", DCM4CHE, *a, *(["--tls-noauth"] if n.endswith("open") else []))
    for b in ("new", "old"):
        sh("docker", "run", "-d", "--name", "xc-" + b, "--network", NET, "-v", pki + ":/pki:ro", "-v", out + ":/out", "--entrypoint", "sleep", "dvt-xc:" + b, "3600")
    sh("docker", "run", "-d", "--name", "xc-ref", "--network", NET, "-v", pki + ":/pki:ro", DCMTK, "sleep", "3600")
    sh("docker", "run", "-d", "--name", "xc-curl", "--network", NET, "-v", pki + ":/pki:ro", "--entrypoint", "sleep", CURL, "3600")


def reference(server, cert):
    """C5, reference 1: a client that shares no code with LibreDVT."""
    if server == "orthanc-web":
        c = ["--cert", f"/pki/{cert}.crt", "--key", f"/pki/{cert}.key"] if cert != "none" else []
        r = sh("docker", "exec", "xc-curl", "curl", "-sS", "-m", "15", "--cacert", "/pki/ca-a.crt", *c, "-o", "/dev/null", "-w", "%{http_code}", "https://orthanc-web.test:8042/dicom-web/studies", check=False)
        return r.returncode == 0 and r.stdout == "200", (r.stdout + " " + r.stderr).strip()
    c = ["+tls", f"/pki/{cert}.key", f"/pki/{cert}.crt"] if cert != "none" else ["+tla"]
    r = sh("docker", "exec", "xc-ref", "echoscu", "-v", "-to", "15", *c, "+cf", "/pki/ca-a.crt", "-aec", "SERVER", server + ".test", str(PORT.get(server, 11112)), check=False)
    t = r.stdout + r.stderr
    return r.returncode == 0 and "Received Echo Response (Success)" in t, " | ".join(l for l in t.splitlines() if re.search(r"E:|F:|Echo Response", l))


def write_inputs():
    t = ["targets:"]
    for s in REQUIRE + OPEN:
        for c in CERTS:
            tls = "ca_file: /pki/ca-a.crt" + (f", client_cert_file: /pki/{c}.crt, client_key_file: /pki/{c}.key" if c != "none" else "")
            addr = f"protocol: dicomweb, base_url: 'https://{s}.test:8042/dicom-web'" if s == "orthanc-web" else f"protocol: dimse, host: {s}.test, port: {PORT.get(s, 11112)}, called_aet: SERVER, calling_aet: LIBREDVT"
            t.append(f"  - {{name: {s}-{c}, class: lab, {addr}, tls: {{{tls}}}}}")
    for n, text in (("targets.yaml", "\n".join(t)),
                    ("plan-dimse.yaml", "name: client certificate, DIMSE\ntarget: x\ntimeout: 15s\nsteps:\n  - {id: pq, type: tls_pq, level: compatible}\n  - {id: use, type: echo}"),
                    ("plan-web.yaml", "name: client certificate, DICOMweb\ntarget: x\ntimeout: 15s\nsteps:\n  - {id: pq, type: tls_pq, level: compatible}\n"
                                      "  - {id: use, type: qido, level: studies, query: {PatientID: NOBODY-LIBREDVT}, expect_none: true}")):
        with open(f"{out}/{n}", "w") as f:
            f.write(text + "\n")


def one(build, server, cert, i):
    d = f"{build}/{server}-{cert}"
    f = f"/out/{d}/{i:02}"
    r = sh("docker", "exec", "xc-" + build, "libredvt", "run", "-targets", "/out/targets.yaml", "-target", f"{server}-{cert}", "-json", f + ".json", "-html", f + ".html", "-junit", f + ".xml",
           f"/out/plan-{'web' if server == 'orthanc-web' else 'dimse'}.yaml", check=False)
    try:
        doc = json.load(open(f"{out}/{d}/{i:02}.json"))
    except OSError:
        return {"error": (r.stdout + r.stderr)[-400:]}
    pq, use = doc["steps"][0], doc["steps"][1]
    ev = pq.get("evidence") or {}
    probes = {x["probe"]["offer"]: x["probe"] for x in ev.get("exchanges") or [] if x.get("probe")}
    return {"pq": pq["verdict"], "use": use.get("verdict") or use["status"],
            "answers": {o: p["outcome"] + (":" + p["client_auth"] if p.get("client_auth") else "") for o, p in probes.items()},
            "alerts": {o: p.get("alert", 0) for o, p in probes.items() if p.get("client_auth") == "rejected"},
            "groups": {o: p["group"] for o, p in probes.items() if p.get("group") and p.get("version") == "TLSv1.3"},
            "failed": sorted({a["id"] for a in ev.get("assertions") or [] if a["outcome"] == "fail"}),
            "problems": [p["kind"] + ": " + p["message"] for p in ev.get("errors") or []]}


def series(server):
    res = {}
    todo = [("new", c) for c in (CERTS if server in REQUIRE else ["untrusted", "none"])]
    todo += [("old", c) for c in CERTS[1:]] if server in REQUIRE else []
    for build, cert in todo:
        os.makedirs(f"{out}/{build}/{server}-{cert}")
        os.chmod(f"{out}/{build}/{server}-{cert}", 0o777)
        seen = len(log(server))
        rs = [one(build, server, cert, i) for i in range(1, RUNS + 1)]
        time.sleep(1)
        new = log(server)[seen:]
        hits = [l for l in new if REJECT_LOG.search(l)]
        served = sum("(http) GET /dicom-web/studies" in l and "elapsed" in l for l in new)
        res[build, server, cert] = {"runs": rs, "log": hits, "served": served, "ref": reference(server, cert) if build == "new" else None}
    return res


def log(server):
    r = sh("docker", "logs", "xc-" + server)
    return (r.stdout + "\n" + r.stderr).splitlines()


passed = lambda v: v in ("pass", "pass with warnings", "passed")
fails = collections.defaultdict(list)


def judge(res):
    groups = collections.defaultdict(dict)
    for (build, server, cert), r in res.items():
        k, rs = f"{server}/{cert}", r["runs"]
        if any("error" in x for x in rs):
            fails["run"].append(f"{build} {k}: {[x['error'] for x in rs if 'error' in x][0]}")
            continue
        if build == "old":
            continue
        good = server in OPEN or cert == "trusted"
        for x in rs:
            a = x["answers"]
            if len(a) != 5:
                fails["run"].append(f"{k}: {len(a)} probes")
            if server in OPEN:
                if not passed(x["pq"]) or any("rejected" in v for v in a.values()):
                    fails["C3"].append(f"{k}: {x['pq']} {a}")
            elif good:
                if not passed(x["pq"]) or any(v.endswith("rejected") and "not" not in v or v == "completed" for v in a.values()):
                    fails["C1"].append(f"{k}: {x['pq']} {a} {x['failed']} {x['problems']}")
            elif passed(x["pq"]) or a.get("default", "").split(":")[-1] != "rejected" or x["failed"] != ["tls_pq.client_certificate"] or x["problems"] or \
                    any(v == "completed" or v.endswith(("accepted", "not rejected")) for v in a.values()):
                fails["C2"].append(f"{k}: {x['pq']} {a} failed {x['failed']} problems {x['problems']}")
            if passed(x["use"]) != passed(x["pq"]):
                fails["C5"].append(f"{k}: tls_pq {x['pq']}, second step {x['use']}")
            if server in REQUIRE:
                groups[server].setdefault(json.dumps(x["groups"], sort_keys=True), set()).add(cert)
        if len({json.dumps([x["pq"], x["answers"]], sort_keys=True) for x in rs}) != 1:
            fails["C4"].append(f"{k}: {collections.Counter(json.dumps(x['answers'], sort_keys=True) for x in rs)}")
        if r["ref"][0] != good:
            fails["C5"].append(f"{k}: reference client {'succeeded' if r['ref'][0] else 'failed'}: {r['ref'][1][:300]}")
        if server == "orthanc-web":  # logs no TLS error at any level
            if (r["served"] < RUNS) if good else r["served"]:
                fails["C9"].append(f"{k}: the server's log shows {r['served']} request(s) served")
        elif bool(r["log"]) == good:
            fails["C9"].append(f"{k}: {len(r['log'])} rejection(s) in the server's log")
        for f in glob.glob(f"{out}/new/{server}-{cert}/*"):
            t = open(f).read()
            if (f"CN=TEST {cert}" in t) != (cert != "none"):
                fails["C7"].append(f"{os.path.relpath(f, out)}: configured certificate {'missing' if cert != 'none' else 'named though none is configured'}")
    for s, g in groups.items():
        if len(g) != 1:
            fails["C6"].append(f"{s}: {g}")
    keys = {l for f in glob.glob(pki + "/*.key") for l in open(f).read().splitlines() if "-----" not in l and len(l) > 20}
    for d, _, fs in os.walk(out):
        for f in fs:
            t = open(os.path.join(d, f), errors="replace").read()
            if any(l in t for l in keys):
                fails["C7"].append(f"{f}: private key material")
    old = {k: sum(passed(x.get("pq")) for x in r["runs"]) for k, r in res.items() if k[0] == "old"}
    if not any(old.values()):
        fails["C8"].append("the build before the fix failed every run too")


def report(res):
    for (build, server, cert), r in sorted(res.items(), key=lambda kv: (kv[0][0] != "new", kv[0][1])):
        print(f"\n{build} {server} / {cert}: tls_pq {dict(collections.Counter(x.get('pq', 'ERROR') for x in r['runs']))}, second step {dict(collections.Counter(x.get('use', 'ERROR') for x in r['runs']))}")
        for a, n in collections.Counter(json.dumps([x.get("answers"), x.get("alerts")]) for x in r["runs"]).items():
            print(f"  {n:2} x {a}")
        if r["ref"]:
            print(f"  reference client: {'success' if r['ref'][0] else 'refused'}  {r['ref'][1][:200]}")
        if server == "orthanc-web":
            print(f"  server log: {r['served']} request(s) served")
        if r["log"]:
            print(f"  server log, {len(r['log'])} line(s), first: {r['log'][0].strip()[:220]}")


try:
    sh("docker", "network", "rm", NET, check=False)
    print("commit", sh("git", "rev-parse", "HEAD").stdout.strip(), datetime.datetime.now(datetime.timezone.utc).isoformat(timespec="seconds"))
    print("under test:", sh("docker", "run", "--rm", "dvt-xc:new", "version").stdout.strip(), "| before the fix:", sh("docker", "run", "--rm", "dvt-xc:old", "version").stdout.strip())
    sh("docker", "network", "create", NET)
    make_pki()
    write_inputs()
    start_servers()
    for s in REQUIRE + OPEN:  # ready when the TCP port answers
        for _ in range(60):
            if sh("docker", "exec", "xc-new", "python3", "-c", f"import socket; socket.create_connection(('{s}.test', {PORT.get(s, 11112)}), 2)", check=False).returncode == 0:
                break
            time.sleep(1)
        else:
            raise SystemExit(f"{s} did not start: " + "\n".join(log(s)[-15:]))
    res = {}
    with concurrent.futures.ThreadPoolExecutor(6) as ex:
        for r in ex.map(series, REQUIRE + OPEN):
            res.update(r)
    judge(res)
    report(res)
    for s in REQUIRE + OPEN:
        with open(f"{out}/server-{s}.log", "w") as f:
            f.write("\n".join(log(s)))
    print("\n== criteria")
    for c in ["run"] + [f"C{i}" for i in range(1, 10)]:
        print(f"{c}: {'not met, ' + str(len(fails[c])) + ' finding(s)' if fails[c] else 'met'}")
        for x in fails[c][:6]:
            print("   ", x[:700])
    n = sum(len(r["runs"]) for r in res.values())
    print(f"{n} runs; attempt {'FAILED' if any(fails.values()) else 'PASSED'}")
finally:
    cleanup()
sys.exit(1 if any(fails.values()) else 0)
