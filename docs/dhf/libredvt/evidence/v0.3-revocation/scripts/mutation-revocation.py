#!/usr/bin/env python3
"""Mutation check of certificate revocation (issue #67, card L4e).

Each mutant changes one place that decides a revocation result
(DVT-SRS-180, -181, -182; DVT-HAZ-012: a revoked certificate reported as
valid, or an unknown status reported as good). The named tests must fail
for every one. A mutant whose text is not found, or that does not compile,
is INVALID, never killed. Files are restored byte-identical (checked
against a copy taken before the run).

Runs on a SNAPSHOT of the tree, never on the live work tree:
  python3 mutation-revocation.py <snapshot-root>
Go mutants: the revocation unit tests (rws-go). Worker mutants: the
engines tests TestRealRevocation* in the dev test image
`libre/dvt-devtest:pq`, with the snapshot's sources and the mutated worker
mounted.
"""
import hashlib
import os
import subprocess
import sys

ROOT = os.path.abspath(sys.argv[1])
W = "modules/dvt/worker/libredvt_worker.py"
E = "modules/dvt/internal/engine/revocation.go"
R = "modules/dvt/internal/runner/revocation.go"
RR = "modules/dvt/internal/runner/runner.go"
RA = "modules/dvt/internal/runner/assoc.go"
GO_TESTS = "Revocation|DecodeProbe"

MUTANTS = [
    # name, file, old, new, kind
    # --- decoding the probe (DVT-SRS-182)
    ("E01 failed verification accepted", E, '\tcase r.Verify != "0 (ok)":\n', "\tcase false:\n", "go"),
    ("E02 staple/summary contradiction accepted", E, '\tcase r.OCSPLine == "present" && pc.Staple == nil:\n', "\tcase false:\n", "go"),
    ("E03 printed length not checked", E, "if err != nil || int(n) != len(b) || len(b) < 4 {", "if err != nil || int(n) < 0 || len(b) < 4 {", "go"),
    ("E04 handshake length not checked", E, "if b[0] != typ || u24(b[1:4]) != len(b)-4 {", "if b[0] != typ {", "go"),
    ("E05 left-over bytes accepted", E, "\tif r.err == nil && len(r.b) != 0 {\n", "\tif false {\n", "go"),
    ("E06 status type not checked", E, "t[0] != statusTypeOCSP {", "t[0] > 200 {", "go"),
    ("E07 two Certificate messages accepted", E, '\t\t\tif cert != nil {\n\t\t\t\treturn pc, errRev("two Certificate messages")', '\t\t\tif false {\n\t\t\t\treturn pc, errRev("two Certificate messages")', "go"),
    # --- deciding (DVT-SRS-180)
    ("E08 revocation does not win", E, "\t\tcase RevRevoked:\n\t\t\treturn RevRevoked\n", "\t\tcase RevRevoked:\n\t\t\tgood = good\n", "go"),
    ("E09 undetermined counted as good", E, "\treturn RevUndetermined\n}\n\nfunc findIssuer", "\treturn RevGood\n}\n\nfunc findIssuer", "go"),
    ("E10 chain takes the best, not the worst", E, "\t\tif revRank[c.Status] > revRank[st] {", "\t\tif revRank[c.Status] < revRank[st] {", "go"),
    ("E11 intermediates skipped", E, "\tfor i, c := range in.Chain {", "\tfor i, c := range in.Chain[:1] {", "go"),
    ("E12 trust anchors checked too", E, "if i > 0 && bytes.Equal(c.RawIssuer, c.RawSubject) && c.CheckSignatureFrom(c) == nil {", "if false {", "go"),
    ("E13 CRL signature not checked", E, "\tif err := rl.CheckSignatureFrom(issuer); err != nil {", "\tif err := rl.CheckSignatureFrom(issuer); err != nil && false {", "go"),
    ("E14 expired CRL accepted", E, '\tcase !now.Before(rl.NextUpdate):\n\t\ts.Detail = "CRL expired', '\tcase false:\n\t\ts.Detail = "CRL expired', "go"),
    ("E15 CRL of another issuer applied", E, "if f.err == nil && !bytes.Equal(f.issuer, c.RawIssuer) {", "if false {", "go"),
    ("E16 unreadable CRL file ignored", E, "if f.err == nil && !bytes.Equal(f.issuer, c.RawIssuer) {", "if f.err != nil || !bytes.Equal(f.issuer, c.RawIssuer) {", "go"),
    ("E17 OCSP revoked ignored", E, "\tif resp.Status == ocsp.Revoked {", "\tif false {", "go"),
    ("E18 OCSP unknown counted as good", E, "\tcase resp.Status != ocsp.Good:", "\tcase false:", "go"),
    ("E19 expired OCSP response accepted", E, "\tcase !now.Before(resp.NextUpdate):", "\tcase false:", "go"),
    ("E20 future OCSP response accepted", E, "\tcase resp.ThisUpdate.After(now.Add(clockSkew)):", "\tcase false:", "go"),
    ("E21 OCSP without nextUpdate accepted", E, "\tcase resp.NextUpdate.IsZero():", "\tcase false:", "go"),
    ("E22 responder EKU not checked", E, "\tif resp.Certificate != nil && !hasOCSPSigning(resp.Certificate) {", "\tif false {", "go"),
    # --- lookups (DVT-SRS-181)
    ("E23 non-HTTP CRL URL used", E, "\tfor _, u := range c.CRLDistributionPoints {\n\t\tif !lookupURL(u) {", "\tfor _, u := range c.CRLDistributionPoints {\n\t\tif false {", "go"),
    ("E24 lookup error ignored", E, '\tcase r.Error != "":\n', "\tcase false:\n", "go"),
    ("E25 body size not checked", E, "\tif err != nil || int64(len(b)) != r.Size {", "\tif err != nil {", "go"),
    # --- applying to steps (decisions 33, 35)
    ("R01 another leaf accepted", R, "\tif rv.LeafSHA256 != \"\" && leaf != rv.LeafSHA256 {\n\t\tstatus, detail", "\tif false {\n\t\tstatus, detail", "go"),
    ("R02 no source passes under require", R, "\tif status == engine.RevNoSource && rv.Policy != store.RevRequire {", "\tif status == engine.RevNoSource {", "go"),
    ("R03 no source warns under check", R, "\tif status == engine.RevNoSource && rv.Policy != store.RevRequire {", "\tif false {", "go"),
    ("R04 undetermined passes under check", R, '\treturn result.AssertWarn, "status could not be determined: " + detail', '\treturn result.AssertPass, "status could not be determined: " + detail', "go"),
    ("R05 undetermined only warns under require", R, '\tif rv.Policy == store.RevRequire {\n\t\treturn result.AssertFail, "status could not be determined', '\tif false {\n\t\treturn result.AssertFail, "status could not be determined', "go"),
    ("R06 revoked only warns", R, '\t\treturn result.AssertFail, "certificate revoked: " + detail', '\t\treturn result.AssertWarn, "certificate revoked: " + detail', "go"),
    ("R07 engine error dropped", R, "\tcase revEngineError:\n\t\treturn result.AssertFail, detail", "\tcase revEngineError:\n\t\treturn \"\", \"\"", "go"),
    ("R08 failed probe handshake counted as good", R, "\t\trv.Status, rv.Detail = engine.RevUndetermined, err.Error()\n\t\treturn rv\n\tcase err != nil:", "\t\trv.Status, rv.Detail = engine.RevGood, err.Error()\n\t\treturn rv\n\tcase err != nil:", "go"),
    ("R09 lookups made although off", R, "\tif rv.Lookups {", "\tif true {", "go"),
    ("R10 v0.1 failure not applied", R, '\t\tcase result.AssertFail:\n\t\t\ts.Failf("revocation: " + why)', '\t\tcase "x":\n\t\t\ts.Failf("revocation: " + why)', "go"),
    ("R11 off still probes", R, "\tif c.Revocation == store.RevOff {", "\tif false {", "go"),
    ("R12 result never applied", RR, "\t\tapplyRevocation(r, r.Revocation)", "\t\t_ = r.Revocation", "go"),
    ("R13 v0.1 leaf not recorded", RA, "\t\ts.PeerLeaf = info.Peer.SHA256", "\t\t_ = info.Peer.SHA256", "go"),
    # --- worker (real engines)
    ("W1 redirects followed", W, "urllib.request.ProxyHandler({}), _NoRedirect(),", "urllib.request.ProxyHandler({}),", "worker"),
    ("W2 size limit not enforced", W, "    if len(body) > args.max_bytes:\n", "    if False:\n", "worker"),
    ("W3 non-HTTP URL fetched", W, '    if not (args.url.startswith("http://") or args.url.startswith("https://")):', "    if False:", "worker"),
    ("W4 no OCSP status requested", W, '"-no-interactive", "-no_ticket", "-status", "-msg",', '"-no-interactive", "-no_ticket", "-msg",', "worker"),
    ("W5 Authorization header sent", W, '    req.add_header("Accept", args.accept)', '    req.add_header("Accept", args.accept)\n    req.add_header("Authorization", "Bearer x")', "worker"),
]


def sha(p):
    return hashlib.sha256(open(p, "rb").read()).hexdigest()


def run_go():
    r = subprocess.run(["rws-go", "test", "-count=1", "-run", GO_TESTS,
                        "./modules/dvt/internal/engine/", "./modules/dvt/internal/runner/"],
                       cwd=ROOT, capture_output=True, text=True)
    return r.returncode, r.stdout + r.stderr


def run_worker():
    r = subprocess.run(["docker", "run", "--rm", "--network", "none",
                        "-v", f"{ROOT}:/src:ro",
                        "-v", f"{ROOT}/{W}:/opt/libredvt/worker/libredvt_worker.py:ro",
                        "libre/dvt-devtest:pq", "go", "test", "-count=1", "-tags", "engines",
                        "-run", "TestRealRevocation", "./modules/dvt/internal/runner/"],
                       capture_output=True, text=True)
    return r.returncode, r.stdout + r.stderr


def main():
    files = sorted({m[1] for m in MUTANTS})
    before = {f: sha(os.path.join(ROOT, f)) for f in files}
    orig = {f: open(os.path.join(ROOT, f)).read() for f in files}
    killed = survived = invalid = 0
    for kind, fn in (("go", run_go), ("worker", run_worker)):
        rc, outp = fn()
        print(f"baseline {kind}: {'pass' if rc == 0 else 'FAIL'}", flush=True)
        if rc != 0:
            print(outp[-2000:])
            sys.exit(2)
    try:
        for name, path, old, new, kind in MUTANTS:
            src = orig[path]
            if src.count(old) != 1:
                print(f"{name}: INVALID (text found {src.count(old)} times)", flush=True)
                invalid += 1
                continue
            open(os.path.join(ROOT, path), "w").write(src.replace(old, new))
            if kind == "worker":
                c = subprocess.run(["python3", "-m", "py_compile", os.path.join(ROOT, path)], capture_output=True)
                if c.returncode != 0:
                    print(f"{name}: INVALID (does not compile)", flush=True)
                    invalid += 1
                    open(os.path.join(ROOT, path), "w").write(src)
                    continue
                rc, outp = run_worker()
            else:
                rc, outp = run_go()
                if "build failed" in outp or "[setup failed]" in outp:
                    print(f"{name}: INVALID (does not compile)", flush=True)
                    invalid += 1
                    open(os.path.join(ROOT, path), "w").write(src)
                    continue
            open(os.path.join(ROOT, path), "w").write(src)
            fail = [l.strip() for l in outp.splitlines() if l.strip().startswith("--- FAIL")]
            if rc != 0 and fail:
                killed += 1
                print(f"{name}: killed :: {fail[0]}", flush=True)
            elif rc != 0:
                invalid += 1
                print(f"{name}: INVALID (tests did not run): {outp.strip().splitlines()[-1] if outp.strip() else rc}", flush=True)
            else:
                survived += 1
                print(f"{name}: SURVIVED", flush=True)
    finally:
        for f in files:
            open(os.path.join(ROOT, f), "w").write(orig[f])
    same = all(sha(os.path.join(ROOT, f)) == before[f] for f in files)
    print(f"total {len(MUTANTS)}: killed {killed}, survived {survived}, invalid {invalid}; "
          f"files restored byte-identical: {'yes' if same else 'NO'}")
    sys.exit(0 if survived == 0 and invalid == 0 and same else 1)


if __name__ == "__main__":
    main()
