#!/usr/bin/env python3
"""LibreDVT 0.3.0-rc.1 (issue #91, card L4g): the six mutants that the
re-run of every earlier mutation script reported INVALID, re-aimed at the
current code.

A mutant is INVALID when the line it changes no longer exists in that exact
form, because a later card rewrote the line (it is never counted as killed).
Each mutant below makes the same fault as the original in the line as it
reads now; the original name is kept and the card that changed the line is
given. Mechanism (apply, run the package's unit tests, restore, check the
files byte-identical) copied unchanged from v0.3-pq/scripts/mutation-pq.py.

  U9  (v0.2-ui, card 5)  line extended by L4c (KeyExchange added)
  W2  (v0.2-ui, card 5)  line changed by L4e #67 (reflect.DeepEqual)
  C06 (L4c-fix)          line extended by L4f (TLSMax added)
  M20 (L4c-pq)           line changed by L4c-fix (CNSAGroup accepts ML-KEM-1024)
  M25 (L4c-pq)           text now twice: L4e added the same guard for the
                         revocation probe; aimed at the identity probe by
                         including its comment
  G14 (v0.2-assoc-tls, card 3)  line changed by L4d (trustArgs -> offerArgs);
                         card 3's script reports it "MUTANT NOT APPLIED"
                         without failing, found on reading the log

A first run of this script (mutation/retarget-first-run.log, without G14)
reported W2 INVALID: removing the DeepEqual call left the reflect import
unused, so the mutant did not compile; W2 now keeps the call behind
"false &&".

Run from the repository root (or a snapshot root). Needs rws-go on PATH.
"""
import hashlib
import subprocess
import sys

M = "modules/dvt/internal/"
PKG = {"engine": "./modules/dvt/internal/engine/", "runner": "./modules/dvt/internal/runner/",
       "report": "./modules/dvt/internal/report/", "web": "./modules/dvt/internal/web/"}

MUTANTS = [
    # name, file, old, new, package
    ("U9 v0.1 runs get an (empty) identity card: v0.1 report changes", M + "report/evidence.go",
     "if len(id.TLSVersions) == 0 && len(id.Certs) == 0 && len(id.Impl) == 0 && id.KeyExchange == nil {\n\t\treturn nil",
     "if false {\n\t\treturn nil", "report"),
    ("W2 TLS fields without the check box silently mean clear text", M + "web/server.go",
     # "&& false" keeps the reflect import used (first run: the plain removal did not compile)
     'if g("tls") == "on" || !reflect.DeepEqual(tl, store.TLS{}) {',
     'if g("tls") == "on" || (false && !reflect.DeepEqual(tl, store.TLS{})) {', "web"),
    ("C06 worker echo not checked (suites)", M + "engine/pq.go",
     "|| r.Groups != groups || r.Ciphersuites != ciphers || r.TLSMax != maxV:",
     "|| r.Groups != groups || r.TLSMax != maxV:", "engine"),
    ("M20 cnsa level accepts any group", M + "runner/pq.go",
     "\t\tok := completed(c) && engine.CNSAGroup(c.obs.Group)\n", "\t\tok := true\n", "runner"),
    ("M25 identity probe on a target without TLS", M + "runner/runner.go",
     "// for a TLS target and the run was not cancelled; information only.\n\tif t != nil && !rejected && t.HasTLS() && ctx.Err() == nil {",
     "// for a TLS target and the run was not cancelled; information only.\n\tif t != nil && !rejected && ctx.Err() == nil {", "runner"),
    ("G14 probe passed the client key", M + "engine/assoc.go",
     "\t\targs = append(args, p.TLS.offerArgs()...)", "\t\targs = append(args, p.TLS.args()...)", "engine"),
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
