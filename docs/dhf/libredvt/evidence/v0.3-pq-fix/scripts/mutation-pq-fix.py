#!/usr/bin/env python3
"""Mutation check of the post-quantum gap-analysis fixes (issue #73, card L4c-fix).

Each mutant undoes one control of DVT-SRS-186 (`cnsa` needs a CNSA 2.0 group
and AES-256), -187 (ML-DSA recognised by exact OID only) or -188
(authentication class, information only); DVT-HAZ-011 (false post-quantum
claim). The tests must fail for every one. A mutant whose text is not found,
or that does not compile, is INVALID, never killed. Files are restored
byte-identical (checked against hashes taken before the run).

Runs on a SNAPSHOT of the tree, never on the live work tree:
  python3 mutation-pq-fix.py <snapshot-root>
"go" mutants: the unit tests (rws-go). "real" mutants: the engines tests
TestPQCNSAPeers and TestPQMLDSAPeers in the dev test image
`libre/dvt-devtest:pqfix` (real worker, real openssl, Go and s_server
peers), with the snapshot's sources and the mutated worker mounted.
"""
import hashlib
import os
import subprocess
import sys

ROOT = os.path.abspath(sys.argv[1])
IMAGE = "libre/dvt-devtest:pqfix"
W = "modules/dvt/worker/libredvt_worker.py"
E = "modules/dvt/internal/engine/pq.go"
R = "modules/dvt/internal/runner/pq.go"
RE = "modules/dvt/internal/report/evidence.go"
GO_TESTS = "TLSPQ|CertAlgorithms|AuthSummary|GroupClass|PQProbeWorkerContract|ReportsShow"

MUTANTS = [
    # name, file, old, new, kind
    # --- cnsa level and offer (DVT-SRS-186)
    ("C01 cipher assertion always passes", R, "completed(c) && c.obs.Cipher == engine.CNSACipher, \"\")", "completed(c), \"\")", "go"),
    ("C02 only the hybrid group accepted", R, "ok := completed(c) && engine.CNSAGroup(c.obs.Group)", "ok := completed(c) && c.obs.Group == \"SecP384r1MLKEM1024\"", "go"),
    ("C03 any group counts as CNSA", E, "func CNSAGroup(name string) bool { return cnsaGroups[name] }", "func CNSAGroup(name string) bool { return name != \"\" }", "go"),
    ("C04 MLKEM1024 not offered", E, "OfferCNSA:      \"SecP384r1MLKEM1024:MLKEM1024\",", "OfferCNSA:      \"SecP384r1MLKEM1024\",", "go"),
    ("C05 cnsa suites not in the table", E, "\tOfferCNSA: CNSACipher,\n", "", "go"),
    ("C06 worker echo not checked", E, " || r.Ciphersuites != ciphers:", ":", "go"),
    ("C07 suites not passed to the worker", E, "\tif ciphers != \"\" {\n\t\targs = append(args, \"--ciphersuites\", ciphers)", "\tif false {\n\t\targs = append(args, \"--ciphersuites\", ciphers)", "real"),
    ("C08 worker drops -ciphersuites", W, "    if args.ciphersuites:\n        # TLS 1.3 suites only", "    if False:\n        # TLS 1.3 suites only", "real"),
    # --- ML-DSA recognition (DVT-SRS-187)
    ("M01 ML-DSA key not recognised", E, "if name, ok := mldsaKey(c); ok {", "if name, ok := mldsaKey(c); ok && false {", "real"),
    ("M02 ML-DSA signature not recognised", E, "if name, ok := mldsaSignature(c); ok {", "if name, ok := mldsaSignature(c); ok && false {", "go"),
    ("M03 parameters not checked", E, "if p := alg.Parameters; len(p.FullBytes) != 0 || len(p.Bytes) != 0 || p.Tag != 0 || p.Class != 0 {", "if p := alg.Parameters; false && p.Tag != 0 {", "go"),
    ("M04 ML-DSA-87 key not CNSA", E, "keyCNSA = name == \"ML-DSA-87\"", "keyCNSA = false", "go"),
    ("M05 any ML-DSA signature CNSA", E, "sigCNSA = name == \"ML-DSA-87\"", "sigCNSA = true", "go"),
    ("M06 SLH-DSA OID taken as ML-DSA", E, "\"2.16.840.1.101.3.4.3.19\": \"ML-DSA-87\",", "\"2.16.840.1.101.3.4.3.19\": \"ML-DSA-87\",\n\t\"2.16.840.1.101.3.4.3.20\": \"ML-DSA-87\",", "go"),
    # --- authentication class (DVT-SRS-188)
    ("A01 ML-DSA signature alone is post-quantum", E, "strings.HasPrefix(a.Key, \"ML-DSA-\") && strings.HasPrefix(a.Signature, \"ML-DSA-\")", "strings.HasPrefix(a.Signature, \"ML-DSA-\")", "go"),
    ("A02 unrecognised gets a class", E, "\t\tif a.Status != AlgUnrecognised {\n\t\t\ta.AuthClass = AuthClassical", "\t\tif true {\n\t\t\ta.AuthClass = AuthClassical", "go"),
    ("A03 classical does not win", E, "\t\tif c == AuthClassical {\n\t\t\treturn AuthClassical", "\t\tif c == \"x\" {\n\t\t\treturn AuthClassical", "go"),
    ("A04 no certificate counts as post-quantum", E, "\tif len(certClasses) == 0 {\n\t\treturn \"\"", "\tif false {\n\t\treturn \"\"", "go"),
    ("A05 signature types all classical", E, "\tif strings.HasPrefix(name, \"mldsa\") {\n\t\treturn AuthPQ", "\tif false {\n\t\treturn AuthPQ", "go"),
    ("A06 note dropped from certificates", RE, "\tif c.AuthClass != \"\" {\n\t\ts += \"; \" + AuthText(c.AuthClass)", "\tif false {\n\t\ts += \"; \" + AuthText(c.AuthClass)", "go"),
    ("A07 note dropped from the class text", RE, "\t\treturn \"classical (\" + result.AuthNote + \")\"", "\t\treturn \"classical\"", "go"),
    ("A08 identity line without authentication", RE, "ip.Started.UTC().Format(time.RFC3339), AuthText(p.Authentication))", "ip.Started.UTC().Format(time.RFC3339), \"\")", "go"),
]


def sha(p):
    return hashlib.sha256(open(p, "rb").read()).hexdigest()


def run_go():
    r = subprocess.run(["rws-go", "test", "-count=1", "-run", GO_TESTS,
                        "./modules/dvt/internal/engine/", "./modules/dvt/internal/runner/",
                        "./modules/dvt/internal/report/"],
                       cwd=ROOT, capture_output=True, text=True)
    return r.returncode, r.stdout + r.stderr


def run_real():
    r = subprocess.run(["docker", "run", "--rm", "--network", "none",
                        "-v", f"{ROOT}:/src:ro",
                        "-v", f"{ROOT}/{W}:/opt/libredvt/worker/libredvt_worker.py:ro",
                        IMAGE, "go", "test", "-count=1", "-tags", "engines",
                        "-run", "TestPQCNSAPeers|TestPQMLDSAPeers", "./modules/dvt/internal/runner/"],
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
