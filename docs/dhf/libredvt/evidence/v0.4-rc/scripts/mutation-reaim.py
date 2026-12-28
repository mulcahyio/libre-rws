"""LibreDVT 0.4.0-rc.1: the 0.4 mutation scripts whose target lines a later
change reworded. Each edit below aims the same fault at the line as it reads
now; nothing else in the scripts changes. The edited copy goes next to the
original (some find the repository by their own path) and is deleted.

  python3 mutation-reaim.py refusal | client-auth | mpps [ARGS of the script]
(repository root). v0.4-tls-client-auth-thirdparty/scripts/mutation-java-refusal.py
is not run: all its rule conditions are "alert 10" mutants of `refusal`, and its
offer conditions left the code with DVT-SRS-174."""
import pathlib, subprocess, sys

E = pathlib.Path("docs/dhf/libredvt/evidence")
EDITS = {
    "refusal": ("v0.4-pq-refusal-confirm/scripts/mutation.py", [
        # gofmt now puts two spaces after the name
        (r"""KEYS = 'OfferClassicalKeys: "'""", r"""KEYS = 'OfferClassicalKeys:  "'"""),
        # one offer became a loop over four
        ('''"\t\trun(engine.OfferClassicalKeys, engine.OfferClassicalKeys)\\n\t\trun(controlProbe, off)\\n", "\t\trun(controlProbe, off)\\n\t\trun(engine.OfferClassicalKeys, engine.OfferClassicalKeys)\\n"''',
         '''"\t\tfor _, keys := range engine.ConfirmOffers {\\n", "\t\trun(controlProbe, off)\\n\t\toff = \\"\\"\\n\t\tfor _, keys := range engine.ConfirmOffers {\\n"'''),
    ]),
    "client-auth": ("v0.4-tls-client-auth/scripts/mutation-client-auth.py", [
        # the loop now covers the confirming offers too
        (r'''"\tfor _, off := range engine.Offers {\n\t\tp := probes[off]\n\t\tif p == nil ||", "\tfor _, off := range engine.Offers[:1] {\n\t\tp := probes[off]\n\t\tif p == nil ||"''',
         r'''"range append(append(slices.Clone(engine.Offers), engine.ConfirmOffers...), controlProbe) {", "range slices.Clone(engine.Offers[:1]) {"'''),
    ]),
    "mpps": ("v0.4-mpps/scripts/mutation-mpps.py", [
        # the arc and the number of digits became settings (DVT-SRS-226 to -228)
        (r"""'runtimeArc + "." + randomDigits(120)', 'runtimeArc + "." + randomDigits(8)'""", r"""'c.UIDArc + "." + randomDigits(bits)', 'c.UIDArc + "." + randomDigits(8)'"""),
        ("""'StudyID="", '""", """'StudyID=o["study_id"], '"""),
    ]),
}

name, edits = EDITS[sys.argv[1]]
script = E / name
text = script.read_text(encoding="utf-8")
for old, new in edits:
    if text.count(old) != 1:
        sys.exit(f"edit does not apply to {name}: {old[:60]}")
    text = text.replace(old, new)
copy = script.with_name("reaimed-" + script.name)
copy.write_text(text, encoding="utf-8")
try:
    print(f"{name}, {len(edits)} mutant(s) re-aimed", flush=True)
    sys.exit(subprocess.run([sys.executable, "-B", str(copy), *sys.argv[2:]]).returncode)
finally:
    copy.unlink()
