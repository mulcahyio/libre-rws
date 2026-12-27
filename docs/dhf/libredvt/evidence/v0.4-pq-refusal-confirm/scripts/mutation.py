"""Mutation check of DVT-SRS-173 and -174: each condition is weakened in a copy
of the tree; the unit tests must notice every one.
Usage (repository root): python3 mutation.py"""
import shutil, subprocess, sys, tempfile

E, R = "modules/dvt/internal/engine/pq.go", "modules/dvt/internal/runner/pq.go"
A40, A10 = "	case (o.Alert == 40 || o.Alert == 71) &&", '	case o.Alert == 10 && r.TLSMax == ""'
KEYS = 'OfferClassicalKeys: "'
MUT = {  # name: file, start of the mutated part, old, new
    "alert 10: any alert": (E, A10, "o.Alert == 10", "o.Alert != 0"),
    "alert 10: rule removed": (E, A10, "o.Alert == 10", "o.Alert == 999"),
    "alert 10: tls12 too": (E, A10, ' && r.TLSMax == ""', ""),
    "alert 10: any byte count": (E, A10, 'seen["bytes read"] == alertRecordBytes', "true"),
    "alert 10: connection not needed": (E, A10, "connected && noPeerCert", "noPeerCert"),
    "alert 10: certificate allowed": (E, A10, "connected && noPeerCert", "connected"),
    "alert 10: session allowed": (E, A10, "noPeerCert && noSession", "noPeerCert"),
    "alert 10: group line allowed": (E, A10, ' && (!hasNeg || neg == "<NULL>")', ""),
    "alert 10: temporary key allowed": (E, A10, ' && tempGroup == ""', ""),
    "alert 71 not a refusal": (E, A40, " || o.Alert == 71", ""),
    "alert 40 not a refusal": (E, A40, "o.Alert == 40 || ", ""),
    "no key share for P-256": (E, KEYS, "*secp256r1", "secp256r1"),
    "x448 not listed": (E, KEYS, ":x448", ""),
    "ffdhe8192 not listed": (E, KEYS, ":ffdhe8192", ""),
    "not confirmed at pq-required": (R, "	if off := controlOffer", "ps.Level == plan.LevelPQRequired || ", ""),
    "not confirmed at cnsa": (R, "	if off := controlOffer", " || ps.Level == plan.LevelCNSA", ""),
    "confirmed at every level": (R, "	if off := controlOffer", "(ps.Level == plan.LevelPQRequired || ps.Level == plan.LevelCNSA)", "true"),
    "no control probe": (R, "	if off := controlOffer", "		run(controlProbe, off)\n", ""),
    "control probe before classical-keys": (R, "	if off := controlOffer", "		run(engine.OfferClassicalKeys, engine.OfferClassicalKeys)\n		run(controlProbe, off)\n", "		run(controlProbe, off)\n		run(engine.OfferClassicalKeys, engine.OfferClassicalKeys)\n"),
    "accepted classical-keys ignored": (R, "func classicalRefused", 'return false, "refused, but', 'return true, "refused, but'),
    "unconfirmed refusal counts": (R, "func classicalRefused", 'return false, "refused, not confirmed', 'return true, "refused, not confirmed'),
    "control result ignored": (R, "func classicalRefused", 'return false, "refused, not credited: no pq or cnsa probe completed after it"', 'return true, ""'),
    "refusal without any pq probe counts": (R, "func classicalRefused", 'return false, "refused, not credited: no pq or cnsa probe to', 'return true, "refused, not credited: no pq or cnsa probe to'),
    "accepted classical counts": (R, "func classicalRefused", "return false, groupText(cl)", "return true, groupText(cl)"),
}
tmp = tempfile.mkdtemp()
shutil.copytree(".", tmp + "/t", ignore=shutil.ignore_patterns(".git", "evidence"))
src = {f: open(f).read() for f in (E, R)}
alive = 0
for name, (f, start, a, b) in MUT.items():
    i = src[f].index(start)
    j = src[f].index(a, i)
    assert j - i < 1600, name
    with open(f"{tmp}/t/{f}", "w") as h:
        h.write(src[f][:j] + b + src[f][j + len(a):])
    r = subprocess.run(["go", "test", "-count=1", "-run", "TestParseSClient|TestTLSPQ|TestClassicalRefused", "./modules/dvt/internal/engine", "./modules/dvt/internal/runner"], cwd=tmp + "/t", capture_output=True, text=True)
    with open(f"{tmp}/t/{f}", "w") as h:
        h.write(src[f])
    killed = r.returncode != 0 and "--- FAIL" in r.stdout
    alive += not killed
    print(f"{name}: {'killed' if killed else 'SURVIVED ' + r.stdout[-300:] + r.stderr[-300:]}", flush=True)
shutil.rmtree(tmp)
print(f"{len(MUT) - alive} of {len(MUT)} killed")
sys.exit(bool(alive))
