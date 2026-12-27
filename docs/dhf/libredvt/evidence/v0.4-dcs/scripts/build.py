# SPDX-License-Identifier: Apache-2.0
"""Put the tables of facts.md into the conformance statement (between the dvt-dcs markers)."""
import pathlib, re, sys
here = pathlib.Path(__file__).resolve().parent.parent
doc = here.parents[1] / "dicom-conformance-statement.md"
facts = (here / "facts.md").read_text()
names = {"66.7": "Label Map Segmentation Storage", "66.8": "Height Map Segmentation Storage",
         "9.100.1": "Waveform Presentation State Storage", "9.100.2": "Waveform Acquisition Presentation State Storage"}
for k, v in names.items():  # not in pydicom 3.0.2's dictionary; names from PS3.6 2026d
    u = "1.2.840.10008.5.1.4.1.1." + k
    facts = facts.replace(f"| {u} |", f"| {v} |")
text = doc.read_text()
for t in ("transfer-syntaxes", "storage-sop-classes"):
    table = re.search(rf"<!-- table {t} -->\n(.*?)\n<!--", facts, re.S).group(1)
    text, n = re.subn(rf"(<!-- dvt-dcs:begin {t} -->\n).*?(<!-- dvt-dcs:end {t} -->)", lambda m: m[1] + table + "\n" + m[2], text, flags=re.S)
    assert n == 1, t
if "--check" in sys.argv:
    sys.exit(0 if text == doc.read_text() else "tables differ")
doc.write_text(text)
