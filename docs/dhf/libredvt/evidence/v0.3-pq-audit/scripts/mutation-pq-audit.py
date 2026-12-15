#!/usr/bin/env python3
"""Mutation check of card L4f (issue #75): the tls12 probe, the classical-
acceptance findings and the bundled PQC readiness audit plans.

Each mutant undoes one control of DVT-SRS-189 (tls12 probe, its refusal at
pq-required/cnsa, the named findings) or DVT-SRS-185 (the bundled plans);
DVT-HAZ-011 (false post-quantum claim). The tests must fail for every one.
A mutant whose text is not found, or that does not compile, is INVALID,
never killed. Files are restored byte-identical (checked against hashes
taken before the run).

Runs on a SNAPSHOT of the tree, never on the live work tree:
  python3 mutation-pq-audit.py <snapshot-root>
"go" mutants: the unit tests (rws-go). "real" mutants: the engines tests
TestPQ* (real worker, real openssl, Go and s_server peers, the bundled
plans) in the dev test image, with the snapshot's sources and the mutated
worker mounted.
"""
import hashlib
import os
import subprocess
import sys

ROOT = os.path.abspath(sys.argv[1])
IMAGE = os.environ.get("DEVTEST_IMAGE", "libre/dvt-devtest:pqaudit")
W = "modules/dvt/worker/libredvt_worker.py"
E = "modules/dvt/internal/engine/pq.go"
R = "modules/dvt/internal/runner/pq.go"
PD = "modules/dvt/plans/pqc-readiness-audit-dimse.yaml"
PW = "modules/dvt/plans/pqc-readiness-audit-dicomweb.yaml"
GO_TESTS = "TLSPQ|ParseSClient|PQProbeWorkerContract|GroupClass|CheckOpenSSL|Bundled|PlansPage"

MUTANTS = [
    # name, file, old, new, kind
    # --- tls12 probe (DVT-SRS-189)
    ("E01 tls12 not probed", E, "OfferPQ, OfferCNSA, OfferTLS12}", "OfferPQ, OfferCNSA}", "go"),
    ("E02 tls12 offer not limited to TLS 1.2", E, "\tOfferTLS12: \"1.2\",\n", "", "go"),
    ("E03 tls12 limit echo not checked", E, " || r.TLSMax != maxV:", ":", "go"),
    ("E04 alert 70 a refusal for every offer", E, "case o.Alert == 70 && r.TLSMax == \"1.2\" && connected", "case o.Alert == 70 && connected", "go"),
    ("E05 alert 70 a refusal after a group was seen", E, "&& noSession && !hasNeg && tempGroup == \"\":\n\t\t// A TLS 1.3-only", "&& noSession && !hasNeg:\n\t\t// A TLS 1.3-only", "go"),
    ("E06 --tls-max not passed to the worker", E, "\tif maxV != \"\" {\n\t\targs = append(args, \"--tls-max\", maxV)", "\tif false {\n\t\targs = append(args, \"--tls-max\", maxV)", "go"),
    ("W01 worker ignores --tls-max", W, "    if args.tls_max:\n        # the tls12 offer", "    if False:\n        # the tls12 offer", "real"),
    ("W02 tls12 probe follows the target minimum", W, "if args.tls_min == \"1.3\" and not args.tls_max else", "if args.tls_min == \"1.3\" else", "real"),
    # --- levels and findings (DVT-SRS-168, -189)
    ("R01 tls12 refusal not required", R, "ev.AssertIf(\"tls_pq.tls12_refused\", \"tls12 offer\", \"refused, after a completed pq or cnsa probe\", actual, refused && credit, \"\")", "ev.AssertIf(\"tls_pq.tls12_refused\", \"tls12 offer\", \"refused, after a completed pq or cnsa probe\", actual, true, \"\")", "go"),
    ("R02 tls12 refusal credited without a pq probe", R, "\tt12 := probes[engine.OfferTLS12]\n\trefused = t12 != nil && t12.obs.Outcome == engine.ProbeRefused\n\tactual = versionGroupText(t12)\n\tif refused && !credit {", "\tt12 := probes[engine.OfferTLS12]\n\trefused = t12 != nil && t12.obs.Outcome == engine.ProbeRefused\n\tactual = versionGroupText(t12)\n\tcredit = true\n\tif refused && !credit {", "go"),
    ("R03 no findings at pq-preferred", R, "\t\tif level == plan.LevelPQPreferred {\n\t\t\tclassicalFindings(ev, probes)", "\t\tif level == plan.LevelPQPreferred {\n\t\t\t_ = classicalFindings", "go"),
    ("R04 no findings at compatible", R, "completed(def), \"\")\n\t\tclassicalFindings(ev, probes)", "completed(def), \"\")\n\t\t_ = classicalFindings", "go"),
    ("R05 TLS version of a finding swapped", R, "if p.obs.Version == \"TLSv1.3\" {", "if p.obs.Version != \"TLSv1.3\" {", "go"),
    ("R06 only the classical probe gives findings", R, "range []string{engine.OfferClassical, engine.OfferTLS12}", "range []string{engine.OfferClassical}", "go"),
    ("R07 duplicate findings", R, "\t\tif seen[id] {\n\t\t\tcontinue\n\t\t}", "\t\tif seen[id] && false {\n\t\t\tcontinue\n\t\t}", "go"),
    ("R08 B.12/B.13 reason dropped", R, "TLS 1.2, which cannot carry ML-KEM; DICOM PS3.15 B.12/B.13 servers must support TLS 1.2", "TLS 1.2", "go"),
    ("R09 findings as failures", R, "\t\tev.Warn(id, off+\" offer\", \"refused\", versionGroupText(p), msg)", "\t\tev.AssertIf(id, off+\" offer\", \"refused\", versionGroupText(p), false, msg)", "go"),
    ("R10 report hides the TLS 1.2 limit", R, "\t\ts += \" on TLS \" + p.TLSMax + \" only\"", "\t\ts += \"\"", "go"),
    # --- bundled plans (DVT-SRS-185)
    ("P01 DIMSE plan at pq-required", PD, "    level: pq-preferred", "    level: pq-required", "go"),
    ("P02 DICOMweb plan accepts any certificate", PW, "    certificates: no-flagged", "    certificates: any", "go"),
    ("P03 DIMSE plan without the TLS 1.0 check", PD, "  - id: tls10-refused\n    type: tls_reject\n    mode: tls_version\n    tls_version: \"1.0\"\n\n", "", "go"),
    ("P04 DICOMweb plan stores data", PW, "  - id: pqc-readiness\n", "  - id: stow\n    type: stow\n    files: [fixtures/*.dcm]\n\n  - id: pqc-readiness\n", "go"),
]


def sha(p):
    return hashlib.sha256(open(p, "rb").read()).hexdigest()


def run_go():
    r = subprocess.run(["rws-go", "test", "-count=1", "-run", GO_TESTS,
                        "./modules/dvt/internal/engine/", "./modules/dvt/internal/runner/",
                        "./modules/dvt/internal/plan/", "./modules/dvt/internal/web/"],
                       cwd=ROOT, capture_output=True, text=True)
    return r.returncode, r.stdout + r.stderr


def run_real():
    r = subprocess.run(["docker", "run", "--rm", "--network", "none",
                        "-v", f"{ROOT}:/src:ro",
                        "-v", f"{ROOT}/{W}:/opt/libredvt/worker/libredvt_worker.py:ro",
                        IMAGE, "go", "test", "-count=1", "-tags", "engines",
                        "-run", "TestPQ", "./modules/dvt/internal/runner/"],
                       capture_output=True, text=True)
    return r.returncode, r.stdout + r.stderr


def main():
    files = sorted({m[1] for m in MUTANTS})
    before = {f: sha(os.path.join(ROOT, f)) for f in files}
    orig = {f: open(os.path.join(ROOT, f)).read() for f in files}
    killed = survived = invalid = 0
    for kind, fn in (("go", run_go), ("real", run_real)):
        rc, outp = fn()
        print(f"baseline {kind}: {'pass' if rc == 0 else 'FAIL'}", flush=True)
        if rc != 0:
            print(outp[-3000:])
            sys.exit(2)
    try:
        for name, path, old, new, kind in MUTANTS:
            src = orig[path]
            if src.count(old) != 1:
                print(f"{name}: INVALID (text found {src.count(old)} times)", flush=True)
                invalid += 1
                continue
            open(os.path.join(ROOT, path), "w").write(src.replace(old, new))
            if path == W:
                c = subprocess.run(["python3", "-m", "py_compile", os.path.join(ROOT, path)], capture_output=True)
                if c.returncode != 0:
                    print(f"{name}: INVALID (does not compile)", flush=True)
                    invalid += 1
                    open(os.path.join(ROOT, path), "w").write(src)
                    continue
            rc, outp = run_real() if kind == "real" else run_go()
            open(os.path.join(ROOT, path), "w").write(src)
            if "build failed" in outp or "[setup failed]" in outp:
                print(f"{name}: INVALID (does not compile)", flush=True)
                invalid += 1
                continue
            fail = [l.strip() for l in outp.splitlines() if l.strip().startswith("--- FAIL")]
            if rc != 0 and fail:
                killed += 1
                print(f"{name}: killed :: {fail[-1]}", flush=True)
            elif rc != 0:
                invalid += 1
                last = outp.strip().splitlines()[-1] if outp.strip() else rc
                print(f"{name}: INVALID (tests did not run): {last}", flush=True)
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
