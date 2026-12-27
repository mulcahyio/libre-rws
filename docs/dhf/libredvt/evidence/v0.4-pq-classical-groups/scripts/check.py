"""The check of ../../v0.4-pq-refusal-confirm/ (criteria D1 to D6 of its
test-plan.md), for the wider offers: ten probes, and a brainpool server.
Exit 0 only when all hold.

Usage (repository root): python3 check.py full OUTDIR
Images: dvt-xc:base (master 82929fb), dvt-xc:new (under test), dvt-xc-dcmtk
(all from ../v0.4-tls-client-auth-thirdparty/scripts), xc-storescp:VERSION and
xc-arc:VERSION (storescp.Dockerfile, dcm4chee.Dockerfile)."""
import collections, concurrent.futures, datetime, json, os, shutil, subprocess, sys, tempfile, time

MODE, out = sys.argv[1], os.path.abspath(sys.argv[2])
HERE = os.path.join(os.path.dirname(os.path.abspath(__file__)), "../../v0.4-pq-refusal-confirm/scripts")
BUILD = "base" if MODE == "reproduce" else "new"
NET, DCMTK = "dvt-xc-java", "dvt-xc-dcmtk"
RUNS = 2
PQ = "X25519MLKEM768,SecP256r1MLKEM768,SecP384r1MLKEM1024"
GROUPS = {"normal": "", "pq-only": PQ, "cnsa-only": "SecP384r1MLKEM1024"}
LEVELS = ["compatible", "pq-preferred", "pq-required", "cnsa"]
STRICT = LEVELS[2:]
WANT = {"normal": "1100", "pq-only": "1111", "cnsa-only": "0001"}
LDAP, DB = "dcm4che/slapd-dcm4chee:2.6.15-36.0", "dcm4che/postgres-dcm4chee:18.6-36"
os.makedirs(out)
os.chmod(out, 0o777)
pki = tempfile.mkdtemp()
os.chmod(pki, 0o755)
up = []


def sh(*a, check=True):
    r = subprocess.run(a, capture_output=True, text=True)
    if check and r.returncode:
        raise SystemExit(f"{a[:8]}: {r.stdout}{r.stderr}")
    return r


def start(name, *a):
    up.append(name)
    sh("docker", "run", "-d", "--rm", "--name", "xj-" + name, "--network", NET, "--network-alias", name + ".test", "-v", pki + ":/pki:ro", *a)


def stop(names):
    with concurrent.futures.ThreadPoolExecutor(8) as ex:
        list(ex.map(lambda n: sh("docker", "stop", "-t", "1", "xj-" + n, check=False), names))
    for n in names:
        up.remove(n)


def log(name):
    r = sh("docker", "logs", "xj-" + name, check=False)
    return r.stdout + r.stderr


def make_pki():
    sh("docker", "run", "--rm", "-v", pki + ":/w", DCMTK, "sh", "-c", """set -e; cd /w
new='openssl req -newkey ec -pkeyopt ec_paramgen_curve:P-384 -nodes -sha384'
$new -x509 -keyout ca.key -out ca.crt -days 5 -subj '/O=LibreDVT TEST/CN=TEST CA' -addext keyUsage=critical,keyCertSign,cRLSign
$new -keyout s.key -out s.csr -subj '/O=LibreDVT TEST/CN=TEST server'
printf 'subjectAltName=DNS:server.test\\nextendedKeyUsage=serverAuth\\nbasicConstraints=CA:FALSE\\nkeyUsage=digitalSignature\\n' > ext
openssl x509 -req -in s.csr -CA ca.crt -CAkey ca.key -CAcreateserial -sha384 -days 4 -extfile ext -out s.crt
openssl pkcs12 -export -in s.crt -inkey s.key -out s.p12 -passout pass:secret; chmod 644 *""")


def echo(name, port, *opt):
    r = sh("docker", "exec", "xj-ref", "echoscu", "-v", "-to", "10", "-aec", "DCM4CHEE", *opt, name + ".test", str(port), check=False)
    return "Received Echo Response (Success)" in r.stdout + r.stderr


def wait(what, ready, seconds=150):
    for _ in range(seconds):
        if ready():
            return
        time.sleep(1)
    raise SystemExit(f"{what} did not start: {log(what)[-1500:]}")


def start_ldap():
    start("ldap", LDAP)
    ldif = """dn: cn=dicom-tls,dicomDeviceName=dcm4chee-arc,cn=Devices,cn=DICOM Configuration,dc=dcm4che,dc=org
changetype: modify
replace: dicomTLSCipherSuite
dicomTLSCipherSuite: TLS_AES_256_GCM_SHA384
dicomTLSCipherSuite: TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384
-
replace: dcmTLSProtocol
dcmTLSProtocol: TLSv1.3
dcmTLSProtocol: TLSv1.2
-
replace: dcmTLSNeedClientAuth
dcmTLSNeedClientAuth: FALSE
"""
    with open(pki + "/tls.ldif", "w") as f:
        f.write(ldif)
    os.chmod(pki + "/tls.ldif", 0o644)
    last = [None]

    def modify():
        last[0] = sh("docker", "exec", "xj-ldap", "ldapmodify", "-x", "-H", "ldap://localhost", "-D", "cn=admin,dc=dcm4che,dc=org", "-w", "secret", "-f", "/pki/tls.ldif", check=False)
        return last[0].returncode == 0
    try:
        wait("ldap", modify, 40)
    except SystemExit as e:
        raise SystemExit(f"{last[0].stderr} {e}")


def java(kind, ver, setting):
    """Starts one Java server; returns its name and port."""
    name = f"{kind}{ver}-{setting}"
    opt = ["-e", "JDK_JAVA_OPTIONS=-Djdk.tls.namedGroups=" + GROUPS[setting]] if GROUPS[setting] else []
    if kind == "storescp":
        start(name, *opt, "--entrypoint", "/opt/dcm4che/bin/storescp", f"xc-storescp:{ver}", "--ignore", "-b", "DCM4CHEE:11112", "--tls-noauth", "--tls-protocol", "TLSv1.3", "--tls-protocol",
              "TLSv1.2", "--tls-cipher", "TLS_AES_256_GCM_SHA384", "--tls-cipher", "TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384", "--key-store", "/pki/s.p12", "--trust-store", "/pki/s.p12")
        return name, 11112
    db = "db-" + name
    env = ["-e", "POSTGRES_DB=pacsdb", "-e", "POSTGRES_USER=pacs", "-e", "POSTGRES_PASSWORD=pacs"]
    start(db, *env, DB)
    start(name, *opt, *env, "-e", f"POSTGRES_HOST={db}.test", "-e", "LDAP_URL=ldap://ldap.test:389", "-e", "KEYSTORE=/pki/s.p12", "-e", f"WILDFLY_WAIT_FOR=ldap.test:389 {db}.test:5432",
          "-e", "WILDFLY_CHOWN=/opt/wildfly/standalone", f"xc-arc:{ver}")
    return name, 2762


def references(name, port):
    """Which classical-only clients the server accepts (section 5)."""
    ok = []
    cl = ["X25519", "P-256", "P-384", "P-521", "X448", "brainpoolP256r1tls13"]
    for g in cl:
        order = ":".join([g] + [x for x in cl if x != g])
        r = sh("docker", "exec", "xj-ref", "sh", "-c", f"echo | timeout 10 openssl s_client -connect {name}.test:{port} -servername server.test -CAfile /pki/ca.crt -tls1_3 -groups {order} 2>&1", check=False)
        if "Verify return code: 0 (ok)" in r.stdout and "Peer Temp Key" in r.stdout:
            ok.append(g + " first")
    r = sh("docker", "exec", "xj-ref", "sh", "-c", f"echo | timeout 10 openssl s_client -connect {name}.test:{port} -servername server.test -CAfile /pki/ca.crt -tls1_2 2>&1", check=False)
    if "Peer Temp Key" in r.stdout:
        ok.append("TLS 1.2")
    if name[0] in "sa" and echo(name, port, "-ic", "+tla"):
        ok.append("echoscu")
    return ok


def write_plans(servers):
    with open(out + "/targets.yaml", "w") as f:
        f.write("targets:\n" + "".join(f"  - {{name: {n}, class: lab, protocol: dimse, host: {n}.test, port: {p}, called_aet: DCM4CHEE, calling_aet: LIBREDVT, tls: {{ca_file: /pki/ca.crt, server_name: server.test}}}}\n" for n, p in servers))
    for lv in LEVELS:  # the made-up servers speak no DICOM: no echo step for them
        for f, use in ((lv, "  - {id: use, type: echo}\n"), ("made-up-" + lv, "")):
            with open(f"{out}/{f}.yaml", "w") as h:
                h.write(f"name: {lv}\ntarget: x\ntimeout: 15s\nsteps:\n{use}  - {{id: pq, type: tls_pq, level: {lv}}}\n")


def one(name, lv, i):
    f = f"{name}-{lv}-{i}"
    r = sh("docker", "exec", "xj-dvt", "libredvt", "run", "-targets", "/out/targets.yaml", "-target", name, "-json", f"/out/{f}.json", f"/out/{lv if name[0] in 'sa' else 'made-up-' + lv}.yaml", check=False)
    try:
        *use, pq = json.load(open(f"{out}/{f}.json"))["steps"]
    except (OSError, ValueError) as e:
        return {"verdict": "ERROR", "problems": [str(e), r.stdout + r.stderr], "answers": [], "failed": [], "echo": "?"}
    ev = pq["evidence"]
    pr = [x["probe"] for x in ev["exchanges"] if x.get("probe")]
    return {"verdict": pq["verdict"], "echo": use[0]["status"] if use else "none", "answers": [[p["offer"], p["outcome"], p.get("group", ""), p.get("alert", 0)] for p in pr],
            "problems": [e["message"] for e in ev.get("errors") or []], "failed": [a["id"] + ": " + a["actual"] for a in ev.get("assertions") or [] if a["outcome"] == "fail"]}


fails = collections.defaultdict(list)
total = 0


def test(name, port, setting, levels):
    global total
    refs = references(name, port)
    print(f"\n{name}: classical reference clients accepted: {', '.join(refs) or 'none'}")
    if setting in ("normal", "faulty", "x448", "brainpool") and not refs:
        fails["D4"].append(f"{name}: no reference client accepted")
    ver = "".join(c for c in name.split("-")[0] if c.isdigit())
    for lv in levels:
        rs = [one(name, lv, i) for i in range(1, RUNS + 1)]
        total += RUNS
        seen = {json.dumps([r["verdict"], r["answers"]]) for r in rs}
        r, key = rs[0], f"{name} {lv}"
        passed = [x["verdict"].startswith("pass") for x in rs]
        want = setting in WANT and WANT[setting][LEVELS.index(lv)] == "1" and not (setting == "normal" and ver == "21" and lv != "compatible")
        print(f"  {lv}: {dict(collections.Counter(x['verdict'] for x in rs))}, echo {r['echo']}; " + ", ".join(f"{o} {c}{' ' + g if g else ''}{f' ({a})' if a else ''}" for o, c, g, a in r["answers"]))
        for t in r["failed"] + r["problems"]:
            print("      ", t[:230])
        if MODE == "reproduce":
            wrong = setting == "pq-only" and any(passed) or name == "faulty-40" and lv == "pq-required" and not all(passed)
            if wrong:
                fails["D7"].append(f"{key}: defect not reproduced")
            continue
        if any(p != want for p in passed):
            fails["D1"].append(f"{key}: passed {passed}, expected {want}")
        if setting in WANT and any(x["problems"] for x in rs):
            fails["D2"].append(f"{key}: {[x['problems'] for x in rs if x['problems']][0]}")
        if len(seen) != 1:
            fails["D3"].append(f"{key}: {seen}")
        if lv in STRICT and any(passed) and refs:
            fails["D4"].append(f"{key}: passed although {refs} were accepted")
        for x in rs:
            offers = [a[0] for a in x["answers"]]
            confirmed = [a[1] for a in x["answers"] if a[0].startswith("classical-keys")] == ["refused"] * 4 and x["answers"][-1][:2] in (["pq", "completed"], ["cnsa", "completed"]) and len(offers) == 10
            if x["verdict"].startswith("pass") and lv in STRICT and not confirmed:
                fails["D5"].append(f"{key}: pass without confirmation: {offers}")
            if lv not in STRICT and len(offers) != 5:
                fails["D5"].append(f"{key}: {offers}")
            if setting in ("normal", "pq-only") and x["echo"] != "passed":
                fails["D6"].append(f"{key}: echo {x['echo']}")


try:
    sh("docker", "network", "create", NET)
    make_pki()
    print("commit", sh("git", "rev-parse", "HEAD").stdout.strip(), datetime.datetime.now(datetime.timezone.utc).isoformat(timespec="seconds"), "| LibreDVT:", sh("docker", "run", "--rm", "dvt-xc:" + BUILD, "version").stdout.strip())
    start("ref", DCMTK, "sleep", "7200")
    start("dvt", "-v", out + ":/out", "--entrypoint", "sleep", "dvt-xc:" + BUILD, "7200")
    vers = [("storescp", v) for v in ((25, 27) if MODE == "reproduce" else (21, 25, 27, 28))] + [("arc", v) for v in ((25, 27) if MODE == "reproduce" else (21, 25, 27))]
    plan = [(k, v, [s for s in GROUPS if v != 21 or s == "normal"]) for k, v in vers]
    made = {"faulty-40": "faulty", "faulty-71": "faulty", "faulty-10": "faulty", "x448": "x448", "brainpool": "brainpool"}
    write_plans([(f"{k}{v}-{s}", 11112 if k == "storescp" else 2762) for k, v, ss in plan for s in ss] + [(n, 11112) for n in made])
    start_ldap()
    for n, kind in made.items():
        if kind == "faulty":
            start(n, "-v", HERE + ":/s:ro", "--entrypoint", "python3", "dvt-xc:" + BUILD, "/s/faulty.py", n[7:], "/pki/s.crt", "/pki/s.key")
        else:
            start(n, "--entrypoint", "openssl", "dvt-xc:" + BUILD, "s_server", "-accept", "11112", "-cert", "/pki/s.crt", "-key", "/pki/s.key", "-groups", "X25519MLKEM768:" + {"x448": "X448", "brainpool": "brainpoolP256r1tls13"}[kind], "-quiet", "-tls1_3")
    time.sleep(3)
    for n, kind in made.items():
        test(n, 11112, kind, STRICT)
    for k, v, ss in plan:
        run = [(*java(k, v, s), s) for s in ss]
        for n, p, s in run:
            if k == "arc":  # the plain DICOM port answers when the archive is deployed
                wait(n, lambda: echo(n, 11112))
            else:
                wait(n, lambda: "Start TCP Listener" in log(n))
        print(f"\n== {k}, Java {sh('docker', 'exec', 'xj-' + run[0][0], '/opt/jdk/bin/java', '-XshowSettings:properties', '-version').stderr.split('java.runtime.version = ')[1].split()[0]}")
        for n, p, s in run:
            test(n, p, s, STRICT if MODE == "reproduce" else LEVELS)
        for n, p, s in run:
            with open(f"{out}/server-{n}.log", "w") as f:
                f.write(log(n))
        stop([n for n in up if any(n.endswith(r[0]) for r in run)])
    print("\n== criteria")
    for c in ["D7"] if MODE == "reproduce" else [f"D{i}" for i in range(1, 7)]:
        print(f"{c}: {'not met, ' + str(len(fails[c])) + ' finding(s)' if fails[c] else 'met'}")
        for x in fails[c][:8]:
            print("   ", x[:500])
    print(f"{total} runs; {'FAILED' if any(fails.values()) else 'PASSED'}")
finally:
    stop(list(up))
    sh("docker", "network", "rm", NET, check=False)
    shutil.rmtree(pki, ignore_errors=True)
sys.exit(1 if any(fails.values()) else 0)
