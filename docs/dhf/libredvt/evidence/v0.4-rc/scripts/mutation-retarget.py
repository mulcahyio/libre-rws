#!/usr/bin/env python3
"""LibreDVT 0.4.0-rc.1: old mutants whose text left the code with a 0.4 change,
each aimed again as the same fault at the line as it reads now. Copied from
../../v0.3-rc/scripts/mutation-retarget.py; only the list changed. U9, W2, C06,
M20, M25 and G14 are still covered by that script; M15 (v0.2 foundation) is in
mutation.sh, W4 (v0.3 revocation) is re-aimed there as well.

Run from the repository root. Needs rws-go (or a link to go) on PATH."""
import hashlib
import subprocess
import sys

M = "modules/dvt/internal/"
PKG = {"engine": "./modules/dvt/internal/engine/", "runner": "./modules/dvt/internal/runner/"}

MUTANTS = [
    ("M08 (v0.3-pq) any TLS alert counted as a refusal", M + "engine/pq.go",
     "\tcase (o.Alert == 40 || o.Alert == 71) && connected", "\tcase o.Alert != 0 && connected", "engine"),
    ("M12 (v0.3-pq) missing group accepted", M + "engine/pq.go",
     "\t\t\tif !have[OfferMaxVersion[off]][g] {", "\t\t\tif false {", "engine"),
    ("M17 (v0.3-pq) classical refusal credited without a completed pq probe", M + "runner/pq.go",
     '\t\treturn false, "refused, not credited: no pq or cnsa probe to this target completed"',
     '\t\treturn true, "refused, not credited: no pq or cnsa probe to this target completed"', "runner"),
    ("M22 (v0.3-pq) OpenSSL check skipped", M + "runner/pq.go",
     "engine.ConfirmOffers...)...); err != nil {", "engine.ConfirmOffers...)...); err != nil && false {", "runner"),
    ("M06 (v0.3-tls-settings) tls_reject probe connections checked", M + "runner/tlssettings.go",
     "plan.Stow, plan.MWL, plan.MPPS:\n\t\treturn true", "plan.Stow, plan.MWL, plan.MPPS, plan.TLSReject:\n\t\treturn true", "runner"),
    ("R02 (v0.3-pq-audit) tls12 refusal credited without a pq probe", M + "runner/pq.go",
     'credit, refused := controlOffer(probes) != "", refusedProbe(t12)', "credit, refused := true, refusedProbe(t12)", "runner"),
    ("M30 (v0.4-mpps) few random digits", M + "runner/synthetic.go",
     'return c.UIDArc + "." + randomDigits(bits)', 'return c.UIDArc + "." + randomDigits(min(bits, 8))', "runner"),
]


def sha(path):
    with open(path, "rb") as f:
        return hashlib.sha256(f.read()).hexdigest()


def main():
    files = sorted({m[1] for m in MUTANTS})
    before = {f: sha(f) for f in files}
    saved = {f: open(f, encoding="utf-8").read() for f in files}
    killed = survived = invalid = 0
    try:
        for name, path, old, new, pkg in MUTANTS:
            src = saved[path]
            if src.count(old) != 1:
                print(f"{name}: INVALID (text found {src.count(old)} times)")
                invalid += 1
                continue
            with open(path, "w", encoding="utf-8") as f:
                f.write(src.replace(old, new, 1))
            r = subprocess.run(["rws-go", "test", "-count=1", PKG[pkg]], capture_output=True, text=True)
            out = r.stdout + r.stderr
            with open(path, "w", encoding="utf-8") as f:
                f.write(src)
            if r.returncode == 0:
                print(f"{name}: SURVIVED")
                survived += 1
            elif "build failed" in out or "[setup failed]" in out:
                first = next((l for l in out.splitlines() if ".go:" in l), "?")
                print(f"{name}: INVALID (does not compile) :: {first.strip()}")
                invalid += 1
            else:
                fails = [l.strip() for l in out.splitlines() if l.strip().startswith("--- FAIL")]
                print(f"{name}: killed :: {', '.join(fails[:3])}")
                killed += 1
    finally:
        for f in files:
            with open(f, "w", encoding="utf-8") as fh:
                fh.write(saved[f])
    restored = all(sha(f) == before[f] for f in files)
    print(f"total {len(MUTANTS)}: killed {killed}, survived {survived}, invalid {invalid}; "
          f"files restored byte-identical: {'yes' if restored else 'NO'}")
    return 0 if survived == 0 and invalid == 0 and restored else 1


if __name__ == "__main__":
    sys.exit(main())
