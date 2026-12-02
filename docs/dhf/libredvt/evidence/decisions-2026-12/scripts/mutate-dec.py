#!/usr/bin/env python3
"""Mutation check for the LIBREDCM_DEV / LIBREDVT_DEV change (issue #44).
Each mutant must still build and must make at least one test fail.
Run from the repo root: python3 mutate-dec.py LOGFILE"""
import os, shutil, subprocess, sys, datetime

LOG = sys.argv[1]
ROOT = os.getcwd()

DCM_PKGS = ["./platform/dicomuid/", "./modules/dicom/internal/dcm/", "./modules/dicom/internal/gateway/"]
DCM_RUN = "Implementation|Conformance|DevelopmentAndRelease"
DVT_PKGS = ["./modules/dvt/internal/engine/"]
DVT_RUN = "^TestImplementationIdentification$"

M = [
 ("M1 dev suffix reverted to _0_0", "platform/dicomuid/dicomuid.go",
  'const devSuffix = "_DEV"', 'const devSuffix = "_0_0"', DCM_PKGS, DCM_RUN),
 ("M2 version 0.0.x counted as released", "platform/dicomuid/dicomuid.go",
  "return ok && (major != 0 || minor != 0)", "return ok || (major != 0 || minor != 0)", DCM_PKGS, DCM_RUN),
 ("M3 dev branch skipped (old 0.0 behaviour)", "platform/dicomuid/dicomuid.go",
  "if !Released(version) {", "if false && !Released(version) {", DCM_PKGS, DCM_RUN),
 ("M4 releases forced to the dev name", "platform/dicomuid/dicomuid.go",
  "if !Released(version) {", "if true || !Released(version) {", DCM_PKGS, DCM_RUN),
 ("M5 buildinfo uses the wrong product", "modules/dicom/internal/buildinfo/buildinfo.go",
  "dicomuid.Implementation(dicomuid.LibreDCM, Version)", "dicomuid.Implementation(dicomuid.LibreDVT, Version)", DCM_PKGS, DCM_RUN),
 ("M6 buildinfo ignores the build version", "modules/dicom/internal/buildinfo/buildinfo.go",
  "dicomuid.Implementation(dicomuid.LibreDCM, Version)", 'dicomuid.Implementation(dicomuid.LibreDCM, "0.2.0")', DCM_PKGS, DCM_RUN),
 ("D1 LibreDVT dev name reverted to LIBREDVT_0_0", "modules/dvt/internal/engine/identity.go",
  'const devVersionName = "LIBREDVT_DEV"', 'const devVersionName = "LIBREDVT_0_0"', DVT_PKGS, DVT_RUN),
 ("D2 LibreDVT version 0.0.x counted as released", "modules/dvt/internal/engine/identity.go",
  "a <= 999 && b <= 999 && (a != 0 || b != 0)", "a <= 999 && b <= 999 || (a != 0 || b != 0)", DVT_PKGS, DVT_RUN),
 ("D3 LibreDVT releases forced to the dev name", "modules/dvt/internal/engine/identity.go",
  'return fmt.Sprintf("%s.%d.%d", implementationArc, a, b), fmt.Sprintf("LIBREDVT_%d_%d", a, b)',
  'return fmt.Sprintf("%s.%d.%d", implementationArc, a, b), devVersionName', DVT_PKGS, DVT_RUN),
 ("D4 LibreDVT worker arguments ignore the build version", "modules/dvt/internal/engine/identity.go",
  "uid, name := Implementation(c.Version)", 'uid, name := Implementation("dev")', DVT_PKGS, DVT_RUN),
]

def log(s):
    with open(LOG, "a") as f:
        f.write(s + "\n")
    print(s, flush=True)

head = subprocess.run(["git", "rev-parse", "HEAD"], capture_output=True, text=True).stdout.strip()
log(f"# Mutation check, issue #44, commit {head}, {datetime.datetime.now().astimezone().isoformat(timespec='seconds')}")
log("# A mutant is KILLED when it builds and at least one test fails; a build failure proves nothing (counted as INVALID).")
killed = 0
for name, path, old, new, pkgs, run in M:
    src = open(path).read()
    if src.count(old) != 1:
        log(f"{name}: PATTERN NOT FOUND ({src.count(old)} matches)")
        continue
    shutil.copy(path, path + ".orig")
    try:
        open(path, "w").write(src.replace(old, new))
        b = subprocess.run(["rws-go", "vet"] + pkgs, capture_output=True, text=True)
        if b.returncode != 0 and ("cannot" in b.stderr or "undefined" in b.stderr or "declared and not used" in b.stderr):
            log(f"{name}: INVALID (does not build)\n{b.stderr[-800:]}")
            continue
        r = subprocess.run(["rws-go", "test", "-count=1", "-timeout", "90s", "-run", run] + pkgs, capture_output=True, text=True)
        out = r.stdout + r.stderr
        fails = [l for l in out.splitlines() if l.startswith("--- FAIL") or "_test.go:" in l]
        if r.returncode != 0 and fails:
            killed += 1
            log(f"{name}: KILLED (exit {r.returncode})")
            for l in fails[:6]:
                log("    " + l.strip()[:220])
        else:
            log(f"{name}: SURVIVED (exit {r.returncode})\n{out[-1500:]}")
    finally:
        shutil.move(path + ".orig", path)
log(f"# Result: {killed} of {len(M)} mutants killed")
d = subprocess.run(["git", "diff", "--quiet", "HEAD", "--", "modules", "platform"])
log("# Source restored: " + ("clean" if d.returncode == 0 else "DIRTY"))
