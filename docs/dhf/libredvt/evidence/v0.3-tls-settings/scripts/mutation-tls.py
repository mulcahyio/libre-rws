#!/usr/bin/env python3
"""Mutation check of the per-target TLS settings (issue #65, card L4d).

Each mutant changes one place that decides a per-target TLS setting
(DVT-SRS-175, -176, -177; DVT-HAZ-006: a weak connection must never look
clean, and a disabled probe must never look like a shown refusal). The named tests must fail for every one. A
mutant whose text is not found, or that does not compile, is INVALID, never
killed. Files are restored byte-identical (checked against a copy taken
before the run).

Runs on a SNAPSHOT of the tree, never on the live work tree:
  python3 mutation-reject.py <snapshot-root>
Go mutants: unit tests of the named package (rws-go). Worker mutants: the
engines test TestRealLegacyCiphers in the dev test image
`libre/dvt-devtest:pq`, with the snapshot's sources and the mutated worker
mounted.
"""
import hashlib
import os
import subprocess
import sys

ROOT = os.path.abspath(sys.argv[1])
W = "modules/dvt/worker/libredvt_worker.py"
TS = "modules/dvt/internal/runner/tlssettings.go"
RN = "modules/dvt/internal/runner/runner.go"
AS = "modules/dvt/internal/runner/assoc.go"
EN = "modules/dvt/internal/engine/assoc.go"
RE = "modules/dvt/internal/result/evidence.go"
RP = "modules/dvt/internal/report/report.go"
TM = "modules/dvt/internal/report/report.html.tmpl"
ST = "modules/dvt/internal/store/target.go"
PKG = {"runner": "./modules/dvt/internal/runner/", "engine": "./modules/dvt/internal/engine/",
       "store": "./modules/dvt/internal/store/"}

MUTANTS = [
    # name, file, old, new, kind (worker, or the Go package whose unit tests must kill it)
    ("M01 no suite counted as legacy", TS,
     '\treturn !strings.HasPrefix(cipher, "ECDHE-") && !strings.HasPrefix(cipher, "DHE-")', "\treturn false", "runner"),
    ("M02 DHE suites counted as legacy", TS,
     '\treturn !strings.HasPrefix(cipher, "ECDHE-") && !strings.HasPrefix(cipher, "DHE-")',
     '\treturn !strings.HasPrefix(cipher, "ECDHE-")', "runner"),
    ("M03 TLS 1.3 suites classified as TLS 1.2", TS,
     '\tif version != "TLSv1.2" || cipher == "" {', '\tif cipher == "" {', "runner"),
    ("M04 refuse treated as allow (v0.1)", TS,
     "\tif !legacyAllowed(t) {\n\t\ts.Failf(", "\tif false {\n\t\ts.Failf(", "runner"),
    ("M05 v0.1 warning does not change the verdict", TS,
     "\t\t\ts.Verdict = result.PassWithWarnings\n", "", "runner"),
    ("M06 tls_reject probe connections checked", TS,
     "\tcase plan.Associate, plan.Qido, plan.Wado, plan.Stow:\n\t\treturn true",
     "\tcase plan.Associate, plan.Qido, plan.Wado, plan.Stow, plan.TLSReject:\n\t\treturn true", "runner"),
    ("M07 v0.2 legacy warning recorded as pass", TS,
     "\t\t\tActual: x.TLS.Cipher, Outcome: result.AssertWarn,", "\t\t\tActual: x.TLS.Cipher, Outcome: result.AssertPass,", "runner"),
    ("M08 refuse: legacy suite on a v0.2 step ignored", TS,
     "\t\tif !legacyAllowed(t) {\n\t\t\ts.AmendEvidence(nil,", "\t\tif !legacyAllowed(t) {\n\t\t\tcontinue\n\t\t\ts.AmendEvidence(nil,", "runner"),
    ("M09 old_version_probes ignored", RN,
     "\t\tif ps.Mode == \"tls_version\" && t.TLS != nil && t.TLS.OldVersionProbes == store.ProbesRefused {",
     "\t\tif false && ps.Mode == \"tls_version\" && t.TLS != nil && t.TLS.OldVersionProbes == store.ProbesRefused {", "runner"),
    ("M10 old_version_probes stops every tls_reject mode", RN,
     "\t\tif ps.Mode == \"tls_version\" && t.TLS != nil && t.TLS.OldVersionProbes == store.ProbesRefused {",
     "\t\tif t.TLS != nil && t.TLS.OldVersionProbes == store.ProbesRefused {", "runner"),
    ("M11 probe refusals listed as failed handshakes", TS,
     "\t\tif !ownConnections(s.Type) {\n\t\t\tcontinue\n\t\t}\n\t\tfor _, x := range s.Evidence.Exchanges {\n\t\t\tif x.Operation != engine.OpTLS",
     "\t\tfor _, x := range s.Evidence.Exchanges {\n\t\t\tif x.Operation != engine.OpTLS", "runner"),
    ("M12 v0.1 handshake failures not listed", TS,
     '\t\t\t\tif why, ok := strings.CutPrefix(m, "TLS error: "); ok {', '\t\t\t\tif why, ok := strings.CutPrefix(m, "TLS error: "); ok && false {', "runner"),
    ("M13 offer always reported as forward-secret only", TS,
     "\tif c.LegacyCiphers == store.LegacyAllow {\n\t\tsuites =", "\tif false {\n\t\tsuites =", "runner"),
    ("M14 allow setting not passed to the engine", AS,
     "\t\tLegacyCiphers: c.LegacyCiphers == store.LegacyAllow}", "\t\tLegacyCiphers: false}", "runner"),
    ("M15 worker flag not on connection arguments", EN,
     "\ta := append([]string{\"--tls\"}, t.offerArgs()...)", "\ta := append([]string{\"--tls\"}, t.trustArgs()...)", "engine"),
    ("M16 worker ignores --legacy-ciphers", W,
     "    if getattr(args, \"legacy_ciphers\", False):\n        ctx.set_ciphers(LEGACY_CIPHERS)",
     "    if False:\n        ctx.set_ciphers(LEGACY_CIPHERS)", "worker"),
    ("M17 stale verdict line kept after an amendment", RE,
     "\t\tif m == old {", "\t\tif false && m == old {", "runner"),
    ("M18 HTML without the failed-handshake table", TM,
     "{{range $r.HandshakeFailures}}<tr>", "{{range $r.Steps}}<tr>", "runner"),
    ("M19 JUnit without the TLS properties", RP,
     "\t\ts.Properties = append(s.Properties, junitTLS(r)...)", "", "runner"),
    ("M20 legacy suites allowed by default", ST,
     "\tcase \"\":\n\t\tc.LegacyCiphers = LegacyRefuse", "\tcase \"\":\n\t\tc.LegacyCiphers = LegacyAllow", "store"),
]


def sha(p):
    return hashlib.sha256(open(p, "rb").read()).hexdigest()


def run_go(pkg="runner"):
    r = subprocess.run(["rws-go", "test", "-count=1", PKG[pkg]], cwd=ROOT, capture_output=True, text=True)
    return r.returncode, r.stdout + r.stderr


def run_worker():
    r = subprocess.run(["docker", "run", "--rm",
                        "-v", f"{ROOT}/modules:/src/modules:ro",
                        "-v", f"{ROOT}/{W}:/opt/libredvt/worker/libredvt_worker.py:ro",
                        "libre/dvt-devtest:pq", "go", "test", "-count=1", "-tags", "engines",
                        "-run", "TestRealLegacyCiphers$", "./modules/dvt/internal/runner/"],
                       capture_output=True, text=True)
    return r.returncode, r.stdout + r.stderr


def main():
    files = sorted({m[1] for m in MUTANTS})
    before = {f: sha(os.path.join(ROOT, f)) for f in files}
    orig = {f: open(os.path.join(ROOT, f)).read() for f in files}
    killed = survived = invalid = 0
    # Baseline: the tests pass unmutated.
    for kind, fn in [(p, lambda p=p: run_go(p)) for p in PKG] + [("worker", run_worker)]:
        rc, outp = fn()
        print(f"baseline {kind}: {'pass' if rc == 0 else 'FAIL'}")
        if rc != 0:
            print(outp[-2000:])
            sys.exit(2)
    try:
        for name, path, old, new, kind in MUTANTS:
            src = orig[path]
            if src.count(old) != 1:
                print(f"{name}: INVALID (text found {src.count(old)} times)")
                invalid += 1
                continue
            open(os.path.join(ROOT, path), "w").write(src.replace(old, new))
            if kind == "worker":
                c = subprocess.run(["python3", "-m", "py_compile", os.path.join(ROOT, path)], capture_output=True)
                if c.returncode != 0:
                    print(f"{name}: INVALID (does not compile)")
                    invalid += 1
                    open(os.path.join(ROOT, path), "w").write(src)
                    continue
                rc, outp = run_worker()
            else:
                rc, outp = run_go(kind)
                if "build failed" in outp or "[setup failed]" in outp:
                    print(f"{name}: INVALID (does not compile)")
                    invalid += 1
                    open(os.path.join(ROOT, path), "w").write(src)
                    continue
            open(os.path.join(ROOT, path), "w").write(src)
            fail = [l.strip() for l in outp.splitlines() if l.strip().startswith("--- FAIL")]
            if rc != 0 and fail:
                killed += 1
                print(f"{name}: killed :: {fail[0]}")
            elif rc != 0:
                invalid += 1
                print(f"{name}: INVALID (tests did not run): {outp.strip().splitlines()[-1] if outp.strip() else rc}")
            else:
                survived += 1
                print(f"{name}: SURVIVED")
    finally:
        for f in files:
            open(os.path.join(ROOT, f), "w").write(orig[f])
    same = all(sha(os.path.join(ROOT, f)) == before[f] for f in files)
    print(f"total {len(MUTANTS)}: killed {killed}, survived {survived}, invalid {invalid}; "
          f"files restored byte-identical: {'yes' if same else 'NO'}")
    sys.exit(0 if survived == 0 and invalid == 0 and same else 1)


if __name__ == "__main__":
    main()
