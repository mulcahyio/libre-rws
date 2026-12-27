"""Mutation check of DVT-SRS-173: each condition of the alert 10 rule is
weakened in a copy of the tree; the unit tests must notice every one.
Usage (repository root): python3 mutation-java-refusal.py"""
import shutil, subprocess, sys, tempfile

F = "modules/dvt/internal/engine/pq.go"
src = open(F).read()
start = src.index("	case o.Alert == 10 &&")
end = src.index("o.Outcome, o.Detail = ProbeRefused", start)
rule = src[start:end]
MUT = {
    "any alert": ("o.Alert == 10", "o.Alert != 0"),
    "rule removed": ("o.Alert == 10", "o.Alert == 999"),
    "any offer": ("(r.Offer == OfferPQ || r.Offer == OfferCNSA)", "true"),
    "pq only": ("(r.Offer == OfferPQ || r.Offer == OfferCNSA)", "r.Offer == OfferPQ"),
    "cnsa only": ("(r.Offer == OfferPQ || r.Offer == OfferCNSA)", "r.Offer == OfferCNSA"),
    "classical too": ("r.Offer == OfferPQ ||", "r.Offer == OfferPQ || r.Offer == OfferClassical ||"),
    "tls12 too": ("r.Offer == OfferPQ ||", "r.Offer == OfferPQ || r.Offer == OfferTLS12 ||"),
    "any byte count": ('seen["bytes read"] == alertRecordBytes', "true"),
    "connection not needed": ("connected && noPeerCert", "noPeerCert"),
    "certificate allowed": ("connected && noPeerCert", "connected"),
    "session allowed": ("noPeerCert && noSession", "noPeerCert"),
    "group line allowed": (' && (!hasNeg || neg == "<NULL>")', ""),
    "temporary key allowed": (' && tempGroup == ""', ""),
}
tmp = tempfile.mkdtemp()
shutil.copytree(".", tmp + "/t", ignore=shutil.ignore_patterns(".git", "evidence"))
alive = 0
for name, (a, b) in MUT.items():
    assert rule.count(a) == 1, name
    with open(f"{tmp}/t/{F}", "w") as f:
        f.write(src[:start] + rule.replace(a, b) + src[end:])
    r = subprocess.run(["go", "test", "-count=1", "-run", "TestParseSClient|TestTLSPQ", "./modules/dvt/internal/engine", "./modules/dvt/internal/runner"], cwd=tmp + "/t", capture_output=True, text=True)
    killed = r.returncode != 0 and "--- FAIL" in r.stdout
    alive += not killed
    print(f"{name}: {'killed' if killed else 'SURVIVED ' + r.stdout[-300:] + r.stderr[-300:]}")
shutil.rmtree(tmp)
print(f"{len(MUT) - alive} of {len(MUT)} killed")
sys.exit(bool(alive))
