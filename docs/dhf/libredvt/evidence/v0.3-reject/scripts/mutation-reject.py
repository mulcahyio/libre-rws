#!/usr/bin/env python3
"""Mutation check of the v0.1 reject step on LibreDVT's own engine (issue #61).

Each mutant changes one place that decides whether a reject step passes
(DVT-SRS-027, DVT-HAZ-001: a false pass would hide a target that accepts
associations it should refuse). The named tests must fail for every one. A
mutant whose text is not found, or that does not compile, is INVALID, never
killed. Files are restored byte-identical (checked against a copy taken
before the run).

Runs on a SNAPSHOT of the tree, never on the live work tree:
  python3 mutation-reject.py <snapshot-root>
Go mutants: unit tests (rws-go). Worker mutants: the engines test
TestRealV01RejectReadsTheRJ in the dev test image `libre/dvt-devtest:pq`,
with the snapshot's sources and the mutated worker mounted.
"""
import hashlib
import os
import subprocess
import sys

ROOT = os.path.abspath(sys.argv[1])
W = "modules/dvt/worker/libredvt_worker.py"
R = "modules/dvt/internal/runner/runner.go"

MUTANTS = [
    # name, file, old, new, kind
    ("W1 A-ABORT counted as a rejection", W,
     '''            out({"associated": False, "rejected": False, "aborted": True,''',
     '''            out({"associated": False, "rejected": True, "aborted": True, "reject": {"result": 1, "source": 1, "reason": 7},''', "worker"),
    ("W2 close without an answer counted as a rejection", W,
     '''        if got is None:
            out({"associated": False, "rejected": False, "aborted": False,''',
     '''        if got is None:
            out({"associated": False, "rejected": True, "aborted": False, "reject": {"result": 1, "source": 1, "reason": 7},''', "worker"),
    ("W3 A-ASSOCIATE-AC counted as a rejection", W,
     '''            out({"associated": True, "rejected": False, "released": info["released"]})''',
     '''            out({"associated": False, "rejected": True, "reject": {"result": 1, "source": 1, "reason": 7}})''', "worker"),
    ("W4 RJ fields not reported", W,
     '''            out({"associated": False, "rejected": True, "aborted": False, "error": "",
                 "reject": {"result": body[1], "source": body[2], "reason": body[3]}})''',
     '''            out({"associated": False, "rejected": True, "aborted": False, "error": ""})''', "worker"),
    ("W5 RJ source and reason swapped", W,
     '''"reject": {"result": body[1], "source": body[2], "reason": body[3]}})''',
     '''"reject": {"result": body[1], "source": body[3], "reason": body[2]}})''', "worker"),
    ("W6 garbage answer counted as a rejection", W,
     '''        _send_abort(sock)
        out({"associated": False, "rejected": False, "aborted": False,
             "error": f"no association rejection received: unexpected''',
     '''        _send_abort(sock)
        out({"associated": False, "rejected": True, "aborted": False, "reject": {"result": 1, "source": 1, "reason": 7},
             "error": f"no association rejection received: unexpected''', "worker"),
    ("G1 runner: no-rejection check removed", R,
     "\t\tcase !res.Rejected:\n", "\t\tcase false:\n", "go"),
    ("G2 runner: missing RJ fields accepted", R,
     "\t\tcase res.Reject == nil:\n", "\t\tcase false:\n", "go"),
    ("G3 runner: accepted association not failed", R,
     "\t\tcase res.Associated:\n\t\t\ts.Failf(fmt.Sprintf(\"association with calling AE %q, called AE %q was accepted; expected a rejection\"",
     "\t\tcase false:\n\t\t\ts.Failf(fmt.Sprintf(\"association with calling AE %q, called AE %q was accepted; expected a rejection\"", "go"),
]


def sha(p):
    return hashlib.sha256(open(p, "rb").read()).hexdigest()


def run_go():
    r = subprocess.run(["rws-go", "test", "-count=1", "./modules/dvt/internal/runner/"], cwd=ROOT,
                       capture_output=True, text=True)
    return r.returncode, r.stdout + r.stderr


def run_worker():
    r = subprocess.run(["docker", "run", "--rm",
                        "-v", f"{ROOT}/modules:/src/modules:ro",
                        "-v", f"{ROOT}/{W}:/opt/libredvt/worker/libredvt_worker.py:ro",
                        "libre/dvt-devtest:pq", "go", "test", "-count=1", "-tags", "engines",
                        "-run", "TestRealV01RejectReadsTheRJ$", "./modules/dvt/internal/runner/"],
                       capture_output=True, text=True)
    return r.returncode, r.stdout + r.stderr


def main():
    files = sorted({m[1] for m in MUTANTS})
    before = {f: sha(os.path.join(ROOT, f)) for f in files}
    orig = {f: open(os.path.join(ROOT, f)).read() for f in files}
    killed = survived = invalid = 0
    # Baseline: the tests pass unmutated.
    for kind, fn in (("go", run_go), ("worker", run_worker)):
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
                rc, outp = run_go()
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
