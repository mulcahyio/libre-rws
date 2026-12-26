"""Mutation check for DVT-SRS-171 and -172 (issue #104): each rule is taken
out in turn and the tests must fail. Go mutants run with `go test -overlay`,
so the tree is not changed; worker mutants need the real openssl 3.5 and
LIBRE_DVT_TEST_ASSETS, and change only the assets copy.

Usage (repository root): python3 mutation-client-auth.py go|worker
"""
import json, os, subprocess, sys, tempfile
from concurrent.futures import ThreadPoolExecutor

ROOT = os.getcwd()
E, R = "modules/dvt/internal/engine/pq.go", "modules/dvt/internal/runner/pq.go"
V, W = "modules/dvt/internal/report/evidence.go", "modules/dvt/worker/libredvt_worker.py"
GO = [
    ("G01 certificate request not noticed", E, "certAsked = true //", "certAsked = false //"),
    ("G02 completed handshake with a later alert not recognised", E, "if *r.Exit == 0 || answered {", "if *r.Exit == 0 {"),
    ("G03 alert read as accepted", E, 'ClientAuthRejected, "the target ended the connection', 'ClientAuthAccepted, "the target ended the connection'),
    ("G04 ticket outranks an alert", E, "\tcase o.Alert != 0:\n\t\to.ClientAuth,", "\tcase o.Alert != 0 && !r.Ticket:\n\t\to.ClientAuth,"),
    ("G05 plain close not a rejection", E, 'ClientAuthRejected, "the target closed the connection after', 'ClientAuthAccepted, "the target closed the connection after'),
    ("G06 no wait accepted", E, " && r.WaitedMS >= ClientAuthWait.Milliseconds()", ""),
    ("G07 end of the connection not checked", E, 'r.EndedBy == "probe" && *r.Exit == 0', "*r.Exit == 0"),
    ("G08 exit status not checked", E, 'r.EndedBy == "probe" && *r.Exit == 0', 'r.EndedBy == "probe"'),
    ("G09 TLS 1.2 rejection not named", E, "\t\to.ClientAuth, o.ClientAuthDetail = ClientAuthRejected, o.Detail\n", ""),
    ("G10 every TLS 1.2 alert blamed on the certificate", E, "(clientCertAlerts[o.Alert] || o.Alert == 0)", "true"),
    ("G11 TLS 1.2 acceptance not recorded", E, 'if asked && o.Version == "TLSv1.2" {', "if false {"),
    ("G12 rejection not asserted", R, "\tassertClientAuth(ev, probes)\n", ""),
    ("G13 rejection only for the default probe", R, "\tfor _, off := range engine.Offers {\n\t\tp := probes[off]\n\t\tif p == nil ||", "\tfor _, off := range engine.Offers[:1] {\n\t\tp := probes[off]\n\t\tif p == nil ||"),
    ("G14 rejection passes", R, "p.obs.ClientAuth == engine.ClientAuthAccepted || p.obs.ClientAuth == engine.ClientAuthNotRejected, msg)", "true, msg)"),
    ("G15 assertion when no certificate was asked for", R, 'if p == nil || p.obs.ClientAuth == "" {', "if p == nil {"),
    ("G16 client certificate not in the evidence", R, "\t\t\tpr.info.ClientCertificate = client\n", ""),
    ("G17 unreadable client certificate ignored", R, "\tif err != nil {\n\t\treturn nil, fmt.Errorf(\"client certificate: %w\", err)\n\t}\n", "\tif err != nil {\n\t\treturn nil, nil\n\t}\n"),
    ("G18 key block parsed as the certificate", E, 'if bl.Type == "CERTIFICATE" {\n\t\t\treturn', "if true {\n\t\t\treturn"),
    ("G19 answer missing in JUnit", V, 'if pr.ClientAuth != "" {', "if false {"),
    ("G20 certificate missing in JUnit", V, "if pr.ClientCertificate != nil {", "if false {"),
]
WORKER = [
    ("W01 no wait for the answer (0.3.0 behaviour)", 'if PQ_CERT_ASKED_RE.search(bufs["out"]) and PQ_TLS13_RE.search(bufs["out"]):', "if False:"),
    ("W02 end always reported as the probe's", '"target" if open_streams[0] == 0 else "probe"', '"probe"'),
    ("W03 ticket never reported", 'doc["ticket"] = bool(PQ_TICKET_RE.search(bufs["out"]))', 'doc["ticket"] = False'),
    ("W04 ticket always reported", 'doc["ticket"] = bool(PQ_TICKET_RE.search(bufs["out"]))', 'doc["ticket"] = True'),
]


def mutate(path, old, new):
    s = open(os.path.join(ROOT, path)).read()
    assert s.count(old) == 1, (path, old, s.count(old))
    return s.replace(old, new)


def verdict(r):
    t = r.stdout + r.stderr
    return "KILLED" if "--- FAIL" in t else "NO BUILD" if "build failed" in t else "SURVIVED"


def go(m):
    name, f, old, new = m
    with tempfile.TemporaryDirectory() as d:
        g, o = os.path.join(d, "m.go"), os.path.join(d, "o.json")
        open(g, "w").write(mutate(f, old, new))
        json.dump({"Replace": {os.path.join(ROOT, f): g}}, open(o, "w"))
        r = subprocess.run(["go", "test", "-count=1", "-overlay", o, "-run", "ClientAuth|ClientCert|Probe|SClient|TLSPQ", "./modules/dvt/internal/engine",
                            "./modules/dvt/internal/runner", "./modules/dvt/internal/report"], capture_output=True, text=True)
    return name, verdict(r)


def worker(m):
    name, old, new = m
    f = os.path.join(os.environ["LIBRE_DVT_TEST_ASSETS"], "worker", "libredvt_worker.py")
    open(f, "w").write(mutate(W, old, new))
    r = subprocess.run(["go", "test", "-count=1", "-tags", "engines", "-run", "TestPQClientAuthStep", "./modules/dvt/internal/runner"], capture_output=True, text=True)
    open(f, "w").write(open(os.path.join(ROOT, W)).read())
    return name, verdict(r)


if sys.argv[1] == "go":
    with ThreadPoolExecutor(4) as ex:
        res = list(ex.map(go, GO))
else:
    res = [worker(m) for m in WORKER]
for r in res:
    print(*r, sep=": ")
print(sum(v == "KILLED" for _, v in res), "of", len(res), "killed")
sys.exit(any(v != "KILLED" for _, v in res))
