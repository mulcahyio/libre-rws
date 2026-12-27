"""Mutation check of the wider offers of DVT-SRS-174 and -189: each condition is weakened in a copy
of the tree; the unit tests must notice every one.
Usage (repository root): python3 mutation.py"""
import shutil, subprocess, sys, tempfile

E, R = "modules/dvt/internal/engine/pq.go", "modules/dvt/internal/runner/pq.go"
A40, A10 = "	case (o.Alert == 40 || o.Alert == 71) &&", '	case o.Alert == 10 && r.TLSMax == ""'
KEYS = 'OfferClassicalKeys: "'
GRP, TAB, KEY = "var OfferGroups", "var groupClass", "var tempKeys"
CR, RUN = "func classicalRefused", "	if off := controlOffer"
MUT = {  # name: file, start of the mutated part, old, new
    **{f"{g}: no key share": (E, GRP, "*" + g, g) for g in ("x448", "ffdhe2048", "ffdhe3072", "ffdhe4096", "ffdhe6144", "ffdhe8192", "brainpoolP256r1tls13", "brainpoolP384r1tls13", "brainpoolP512r1tls13")},
    **{f"tls12 without {g}": (E, "	OfferTLS12: \"", ":" + g, "") for g in ("x448", "brainpoolP384r1", "secp224k1", "sect283r1", "sect571r1")},
    "second offer not made": (E, "var ConfirmOffers", ", OfferClassicalKeys2", ""),
    "third offer not made": (E, "var ConfirmOffers", ", OfferClassicalKeys3", ""),
    "fourth offer not made": (E, "var ConfirmOffers", ", OfferClassicalKeys4", ""),
    "wrong class": (E, TAB, '"brainpoolP256r1tls13": ClassClassical', '"brainpoolP256r1tls13": ClassPQ'),
    "TLS 1.2 curves not checked": (E, "func CheckOpenSSL", "have[OfferMaxVersion[off]][g]", 'have[OfferMaxVersion[off]][g] && off != OfferTLS12'),
    "bits not checked": (E, "func checkBits", " || strconv.Itoa(k.bits) != bits", ""),
    "goes on after an answer": (R, RUN, "				break\n", ""),
    "accepted offer ignored": (R, CR, 'return false, "refused, but', 'return true, "refused, but'),
    "unconfirmed refusal counts": (R, CR, 'return false, "refused, not confirmed', 'return true, "refused, not confirmed'),
    "only the first offer counts": (R, CR, "range engine.ConfirmOffers {", "range engine.ConfirmOffers[:1] {"),
    "control result ignored": (R, CR, "if !completed(probes[controlProbe])", "if false"),
}
tmp = tempfile.mkdtemp()
shutil.copytree(".", tmp + "/t", ignore=shutil.ignore_patterns(".git", "evidence"))
src = {f: open(f).read() for f in (E, R)}
alive = 0


def test():
    return subprocess.run(["go", "test", "-count=1", "-run", "TestParseSClient|TestTLSPQ|TestClassicalRefused|TestGroupClass|TestCheckOpenSSL", "./modules/dvt/internal/engine", "./modules/dvt/internal/runner"], cwd=tmp + "/t", capture_output=True, text=True)


if test().returncode:
    sys.exit("the tests fail without a mutant")
for name, (f, start, a, b) in MUT.items():
    i = src[f].index(start)
    j = src[f].index(a, i)
    assert j - i < 3500, name
    with open(f"{tmp}/t/{f}", "w") as h:
        h.write(src[f][:j] + b + src[f][j + len(a):])
    r = test()
    with open(f"{tmp}/t/{f}", "w") as h:
        h.write(src[f])
    killed = r.returncode != 0 and "--- FAIL" in r.stdout
    alive += not killed
    print(f"{name}: {'killed' if killed else 'SURVIVED ' + r.stdout[-300:] + r.stderr[-300:]}", flush=True)
shutil.rmtree(tmp)
print(f"{len(MUT) - alive} of {len(MUT)} killed")
sys.exit(bool(alive))
