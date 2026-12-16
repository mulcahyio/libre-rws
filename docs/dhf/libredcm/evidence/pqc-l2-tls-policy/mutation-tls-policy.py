#!/usr/bin/env python3
"""Mutation check of the LibreDCM TLS policy (issue #81, PQC card L2).

Each mutant removes one control of DCM-SRS-104...108. The tests of
platform/tlspolicy, platform/runtime, the gateway and cmd/libredcm must fail for every
one. A mutant whose text is not found once, or that does not compile, is
INVALID, never killed. Every file is restored byte-identical (checked
against hashes taken before the run).

Run from the root of a snapshot of the work tree (never the live tree while
other runs use it):
    python3 docs/dhf/libredcm/evidence/pqc-l2-tls-policy/mutation-tls-policy.py
"""
import hashlib
import pathlib
import subprocess
import sys

ROOT = pathlib.Path.cwd()
P = "platform/tlspolicy/tlspolicy.go"
REC = "platform/tlspolicy/recorder.go"
G = "modules/dicom/internal/gateway/tlspolicy.go"
GW = "modules/dicom/internal/gateway/gateway.go"
AL = "modules/dicom/internal/gateway/allow.go"
AU = "modules/dicom/internal/gateway/audit.go"
RT = "platform/runtime/runtime.go"
MAIN = "modules/dicom/cmd/libredcm/main.go"
# The TLS policy tests, the existing DICOM TLS and audit tests, and the
# unit tests of platform/tlspolicy.
RUN = "TLS|Audit|^TestCanMeet$|^TestParse$|^TestGroupsAndVersions$|^TestCheck$|^TestServerConfig$|^TestNamesAndRecorder$"
PKGS = ["./platform/tlspolicy/", "./platform/runtime/", "./modules/dicom/internal/gateway/", "./modules/dicom/cmd/libredcm/"]

MUTANTS = [
    ("T01 pq-preferred also accepts x25519", P,
     "return []tls.CurveID{tls.X25519MLKEM768, tls.SecP384r1MLKEM1024, tls.CurveP384}\n\t}",
     "return []tls.CurveID{tls.X25519MLKEM768, tls.SecP384r1MLKEM1024, tls.CurveP384, tls.X25519}\n\t}"),
    ("T02 pq-preferred offers classical P-384 first", P,
     "return []tls.CurveID{tls.X25519MLKEM768, tls.SecP384r1MLKEM1024, tls.CurveP384}\n\t}",
     "return []tls.CurveID{tls.CurveP384, tls.X25519MLKEM768, tls.SecP384r1MLKEM1024}\n\t}"),
    ("T03 pq-required accepts P-384", P,
     "return []tls.CurveID{tls.X25519MLKEM768, tls.SecP384r1MLKEM1024}\n\tcase CNSA:",
     "return []tls.CurveID{tls.X25519MLKEM768, tls.SecP384r1MLKEM1024, tls.CurveP384}\n\tcase CNSA:"),
    ("T04 cnsa accepts X25519MLKEM768", P,
     "return []tls.CurveID{tls.SecP384r1MLKEM1024}", "return []tls.CurveID{tls.SecP384r1MLKEM1024, tls.X25519MLKEM768}"),
    ("T05 pq-required allows TLS 1.2", P, "if l.StricterOrEqual(PQRequired) {", "if l.StricterOrEqual(CNSA) {"),
    ("T06 version not checked", P, "if cs.Version < l.MinVersion() {", "if false {"),
    ("T07 group not checked", P, "\tif !ok {\n\t\treturn fmt.Errorf(\"TLS policy %s does not accept", "\tif !ok && false {\n\t\treturn fmt.Errorf(\"TLS policy %s does not accept"),
    ("T08 cnsa cipher not checked", P, "if l == CNSA && cs.CipherSuite != tls.TLS_AES_256_GCM_SHA384 {", "if false {"),
    ("T09 ServerConfig skips the level check", P, "if err := l.Check(cs); err != nil {", "if err := error(nil); err != nil {"),
    ("T10 ServerConfig keeps Go's default groups", P, "\tc.CurvePreferences = l.Groups()\n", "\n"),
    ("T11 strictness order inverted", P, "return rank[l] >= rank[other]", "return rank[l] <= rank[other]"),
    ("T12 unknown level becomes the default", P,
     "return \"\", fmt.Errorf(\"TLS policy %q: want", "return Default, nil\n\t\treturn \"\", fmt.Errorf(\"TLS policy %q: want"),
    ("T13 default level is compatible", P, "const Default = PQPreferred", "const Default = Compatible"),
    ("T14 refused handshakes not counted", REC, "r.conns.WithLabelValues(endpoint, \"none\", \"refused\").Inc()", "_ = endpoint"),
    ("G01 handshake not lowered for a looser per-AE level", G, "if !l.StricterOrEqual(handshake) {", "if false {"),
    ("G02 per-AE level never looked up", G, "l, ok := g.aeLevels[callingAE]", "l, ok := g.aeLevels[\"\"]"),
    ("G03 refused DICOM handshake not counted", G, "\t\tg.tlsRec.Observe(\"dicom\", nil)\n", "\n"),
    ("G04 negotiated state not kept", G, "\tg.tlsConns.Store(remote, cs)\n", "\n"),
    ("G05 empty per-AE level accepted", G, "if strings.TrimSpace(s) == \"\" {", "if false {"),
    ("G06 per-AE levels without TLS accepted", GW, "} else if len(g.cfg.TLSPolicyByAE) > 0 {", "} else if false {"),
    ("G07 node level ignored (compatible)", G, "node := g.tlsLevel.ServerConfig(base)", "node := tlspolicy.Compatible.ServerConfig(base)"),
    ("G08 per-AE refusal not enforced", AL, "if err := g.tlsAllowed(callingAE, remote.String()); err != nil {",
     "if err := g.tlsAllowed(callingAE, remote.String()); false && err != nil {"),
    ("G09 audit records lack the group", AU, "\t\t\tbase = append(base, tlspolicy.Attrs(*cs)...)\n", "\t\t\t_, _ = cs, tlspolicy.Attrs\n"),
    ("G10 invalid node level accepted", GW, "\t\t\treturn err // fail closed: a typo must not weaken the listener\n", "\t\t\tlevel, handshake, byAE = tlspolicy.Default, tlspolicy.Default, nil\n"),
    ("G11 AE without its own level not held to the node level", G, "\t\tl = g.tlsLevel\n", "\t\treturn nil\n"),
    ("G12 handshake always at the least strict level", G, "if canMeet(hi, l) {", "if l == levels[len(levels)-1] {"),
    ("G13 TLS 1.3 offer not checked", G,
     "if l.MinVersion() == tls.VersionTLS13 && !slices.Contains(hi.SupportedVersions, tls.VersionTLS13) {", "if false {"),
    ("G14 per-AE exceptions ignored at the handshake", G, "if g.hsLevel == g.tlsLevel {", "if true {"),
    ("G16 candidates verify their own level (cnsa cipher refuses an excepted AE)", G,
     "\t\tc.VerifyConnection = loosest\n", "\t\t_, _ = c, loosest\n"),
    ("G15 plain listener held to a TLS level", G, "\tif g.tlsLevel == \"\" {\n\t\treturn nil\n\t}\n\tl, ok", "\tl, ok"),
    ("R01 admin endpoint ignores its level", RT, "srv.TLSConfig = level.ServerConfig(&tls.Config{})",
     "srv.TLSConfig = tlspolicy.Compatible.ServerConfig(&tls.Config{})"),
    ("R02 invalid admin level accepted", RT, "if level, err = tlspolicy.Parse(r.cfg.TLSPolicy); err != nil {",
     "if level, err = tlspolicy.Parse(r.cfg.TLSPolicy); false && err != nil {"),
    ("R03 admin connections not counted", RT, "\t\t\tr.TLS.Observe(\"control\", &cs)\n", "\n"),
    ("R04 admin level does not follow the DICOM level", MAIN, "cfg.Admin.TLSPolicy = cfg.DICOM.TLSPolicy", "_ = cfg.DICOM.TLSPolicy"),
]


def sha(p):
    return hashlib.sha256((ROOT / p).read_bytes()).hexdigest()


def run():
    r = subprocess.run(["rws-go", "test", "-count=1", "-run", RUN] + PKGS, cwd=ROOT, capture_output=True, text=True)
    return r.returncode, r.stdout + r.stderr


def main():
    files = sorted({m[1] for m in MUTANTS})
    before = {f: sha(f) for f in files}
    orig = {f: (ROOT / f).read_text() for f in files}
    rc, out = run()
    print(f"baseline: {'pass' if rc == 0 else 'FAIL'}", flush=True)
    if rc != 0:
        print(out[-3000:])
        sys.exit(2)
    killed = survived = invalid = 0
    try:
        for name, f, old, new in MUTANTS:
            src = orig[f]
            if src.count(old) != 1:
                print(f"{name}: INVALID (text found {src.count(old)} times)", flush=True)
                invalid += 1
                continue
            (ROOT / f).write_text(src.replace(old, new))
            rc, out = run()
            (ROOT / f).write_text(src)
            if rc == 0:
                survived += 1
                print(f"{name}: SURVIVED", flush=True)
            elif "build failed" in out or "[setup failed]" in out:
                invalid += 1
                err = next((l for l in out.splitlines() if ".go:" in l), "")
                print(f"{name}: INVALID (does not compile) :: {err.strip()}", flush=True)
            else:
                killed += 1
                fails = [l.strip() for l in out.splitlines() if l.strip().startswith("--- FAIL")]
                print(f"{name}: killed :: {fails[0] if fails else out.strip().splitlines()[-1]}", flush=True)
    finally:
        for f in files:
            (ROOT / f).write_text(orig[f])
    same = all(sha(f) == before[f] for f in files)
    print(f"total {len(MUTANTS)}: killed {killed}, survived {survived}, invalid {invalid}; "
          f"files restored byte-identical: {'yes' if same else 'NO'}")
    sys.exit(0 if survived == 0 and invalid == 0 and same else 1)


if __name__ == "__main__":
    main()
