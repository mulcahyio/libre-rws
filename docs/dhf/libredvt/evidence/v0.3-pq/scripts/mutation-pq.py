#!/usr/bin/env python3
"""Mutation check of the LibreDVT 0.3 post-quantum checks (issue #58, card L4c).

Each mutant changes one line of the code that decides a post-quantum result
(DVT-HAZ-011). The unit tests of the named package must fail for every one.
A mutant whose text is not found, or that does not compile, is reported as
INVALID, never as killed. Every file is restored byte-identical afterwards
(checked against a copy taken before the run).

Run from the repository root:  python3 docs/dhf/libredvt/evidence/v0.3-pq/scripts/mutation-pq.py
Needs the rws-go wrapper (Go toolchain in Docker) on PATH.
"""
import hashlib
import subprocess
import sys

ENG = "modules/dvt/internal/engine/pq.go"
RUN = "modules/dvt/internal/runner/pq.go"
RUNNER = "modules/dvt/internal/runner/runner.go"
TMPL = "modules/dvt/internal/report/report.html.tmpl"
EV = "modules/dvt/internal/report/evidence.go"
PKG = {"engine": "./modules/dvt/internal/engine/", "runner": "./modules/dvt/internal/runner/",
       "report": "./modules/dvt/internal/report/"}

MUTANTS = [
    # name, file, old, new, package
    ("M01 group class by substring (x25519 inside X25519MLKEM768)", ENG,
     "\tc, ok := groupClass[name]\n\treturn c, ok",
     "\tfor k, c := range groupClass {\n\t\tif strings.HasPrefix(name, k) {\n\t\t\treturn c, true\n\t\t}\n\t}\n\treturn \"\", false", "engine"),
    ("M02 x25519 classed as pq-hybrid", ENG,
     '\t"x25519":             ClassClassical,', '\t"x25519":             ClassPQHybrid,', "engine"),
    ("M03 Peer Temp Key taken as post-quantum", ENG,
     "\t\to.GroupClass, o.Outcome = c, ProbeCompleted",
     "\t\tif o.GroupSource == \"Peer Temp Key\" {\n\t\t\tc = ClassPQHybrid\n\t\t}\n\t\to.GroupClass, o.Outcome = c, ProbeCompleted", "engine"),
    ("M04 unknown group-line format skipped", ENG,
     "\t\t\tm := reNegotiated.FindStringSubmatch(line)\n\t\t\tif m == nil {\n\t\t\t\treturn o, errFormat(\"%q\", line)\n\t\t\t}",
     "\t\t\tm := reNegotiated.FindStringSubmatch(line)\n\t\t\tif m == nil {\n\t\t\t\tcontinue\n\t\t\t}", "engine"),
    ("M05 contradicting lines accepted", ENG,
     "\tif old, ok := seen[key]; ok && old != v {", "\tif old, ok := seen[key]; ok && old != v && false {", "engine"),
    ("M06 exit 0 accepted without verification ok", ENG,
     "\t\tcase !hasVerify || verify != \"0 ok\":", "\t\tcase false:", "engine"),
    ("M07 verification failure ignored on exit 1", ENG,
     "\tcase hasVerify && verify != \"0 ok\":", "\tcase false:", "engine"),
    ("M08 any TLS alert counted as a refusal", ENG,
     "\tcase o.Alert == 40 && connected", "\tcase o.Alert != 0 && connected", "engine"),
    ("M09 group and temporary key both accepted", ENG,
     "\t\tcase hasNeg && tempGroup != \"\":", "\t\tcase false:", "engine"),
    ("M10 OpenSSL older than 3.5 accepted", ENG,
     "\tif major < 3 || (major == 3 && minor < 5) {", "\tif major < 3 || (major == 3 && minor < 0) {", "engine"),
    ("M11 OpenSSL library/tool mismatch accepted", ENG,
     "\tif toolV != tm[4] || toolV != lm[1] {", "\tif false {", "engine"),
    ("M12 missing group accepted", ENG,
     "\t\t\tif !have[g] {", "\t\t\tif false {", "engine"),
    ("M13 P-256 certificate not flagged", ENG,
     "\t\t\tdefault:\n\t\t\t\ta.flag(name + \" key (SDP §4.2 rule 1: only P-384 and P-521 curves)\")",
     "\t\t\tdefault:", "engine"),
    ("M14 RSA threshold lowered to 2048", ENG,
     "\t\t\tif bits < 3072 {", "\t\t\tif bits < 2048 {", "engine"),
    ("M15 Ed25519 key not flagged", ENG,
     "\t\t\ta.flag(\"Ed25519 key (EdDSA, SDP §4.2 rule 1)\")", "", "engine"),
    ("M16 session secrets in worker output kept", ENG,
     "\t\tif strings.Contains(r.Stdout, k) || strings.Contains(r.Stderr, k) {", "\t\tif false {", "engine"),
    ("M17 classical refusal credited without a completed pq probe", RUN,
     "\tcredit := completed(probes[engine.OfferPQ]) || completed(probes[engine.OfferCNSA])", "\tcredit := true", "runner"),
    ("M18 pq-preferred accepts a classical group", RUN,
     "\t\tpq := completed(def) && (def.obs.GroupClass == engine.ClassPQHybrid || def.obs.GroupClass == engine.ClassPQ)",
     "\t\tpq := completed(def)", "runner"),
    ("M19 compatible passes without a completed default probe", RUN,
     "\"completed\", groupText(def), completed(def), \"\")", "\"completed\", groupText(def), true, \"\")", "runner"),
    ("M20 cnsa level accepts any group", RUN,
     "\t\tok := completed(c) && c.obs.Group == \"SecP384r1MLKEM1024\"", "\t\tok := true", "runner"),
    ("M21 unrecognised certificate counted as not flagged", RUN,
     "c.Status, c.Status == engine.AlgOK, reason)", "c.Status, c.Status != engine.AlgFlagged, reason)", "runner"),
    ("M22 OpenSSL check skipped", RUN,
     "\tif err := engine.CheckOpenSSL(st.versions, engine.Offers...); err != nil {",
     "\tif err := engine.CheckOpenSSL(st.versions, engine.Offers...); err != nil && false {", "runner"),
    ("M23 probe problem not failing the step", RUN,
     "\t\t\tev.Problemf(pr.obs.ProblemKind, \"probe %s: %s\", off, pr.obs.Detail)", "", "runner"),
    ("M24 identity probe changes the verdict", RUNNER,
     "\t\tr.IdentityProbe = rn.identityProbe(ctx, p, t, r.Versions)\n",
     "\t\tr.IdentityProbe = rn.identityProbe(ctx, p, t, r.Versions)\n\t\tif r.IdentityProbe.Probe == nil {\n\t\t\tr.Error = \"identity not determined\"\n\t\t}\n", "runner"),
    ("M25 identity probe on a target without TLS", RUNNER,
     "\tif t != nil && !rejected && t.HasTLS() && ctx.Err() == nil {", "\tif t != nil && !rejected && ctx.Err() == nil {", "runner"),
    ("M26 probe statement missing from reports", TMPL,
     "  <p class=\"muted\">{{probeStatement}}</p>\n", "", "report"),
    ("M27 'quantum-safe' wording in a report", TMPL,
     "<h3>Probe handshakes</h3>", "<h3>Probe handshakes (quantum-safe check)</h3>", "report"),
    ("M28 refused probe shown without its alert", EV,
     "\t\treturn fmt.Sprintf(\"offer %s: refused (TLS alert %d)\", p.Offer, p.Alert)",
     "\t\treturn fmt.Sprintf(\"offer %s: refused\", p.Offer)", "report"),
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
