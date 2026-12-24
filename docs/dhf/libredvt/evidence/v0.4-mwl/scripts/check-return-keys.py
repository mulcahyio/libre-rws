#!/usr/bin/env python3
"""Compare the return keys of the mwl step with PS3.4 Table K.6-1.

The table is read from the standard's own HTML page, so the comparison does
not rest on anyone's reading of it:

  curl -sSLo sect_K.6.html \\
    https://dicom.nema.org/medical/dicom/current/output/chtml/part04/sect_K.6.html
  python3 check-return-keys.py sect_K.6.html

Expected keys (DVT-SRS-200, -202): every return key of Type 1 or 2 at the top
level or in the Scheduled Procedure Step Sequence, the two description/code
pairs (Type 1C there, "pair" here), and the reference sequences' two UIDs.
Read from the tree: the types in engine/mwl.go and the tags in the worker.

Before the real comparison the script checks itself on four changed tables;
each must give a difference. Exit 0 only when that holds and nothing differs.
"""
import ast
import hashlib
import html
import pathlib
import re
import sys

ROOT = pathlib.Path(__file__).resolve().parents[6]
SPS = 0x00400100
PAIRS = {0x00400007, 0x00400008, 0x00321060, 0x00321064}


def table(page):
    """[(nesting level, name, tag, matching key type, return key type)]"""
    t = page[page.index('<a id="table_K.6-1"'):]
    t = t[:t.index("</table>")]
    rows = []
    for tr in re.findall(r"<tr.*?</tr>", t, re.S):
        c = [re.sub(r"\s+", " ", html.unescape(re.sub(r"<[^>]+>", "", x))).strip()
             for x in re.findall(r"<t[dh].*?</t[dh]>", tr, re.S)]
        m = re.fullmatch(r"\(([0-9A-F]{4}),([0-9A-F]{4})\)", c[1]) if len(c) >= 4 else None
        if m:
            name = c[0].lstrip(">")
            rows.append((len(c[0]) - len(name), name.strip(), int(m.group(1) + m.group(2), 16), c[2], c[3]))
    return rows


def expected(rows):
    """{(parent sequence or 0, tag): type} of the keys LibreDVT must ask for."""
    want, path = {}, []
    for level, _, tag, _, typ in rows:
        del path[level:]
        parent = path[-1] if path else 0
        path.append(tag)
        if (level == 0 and tag != SPS) or path[:-1] == [SPS]:
            if typ in ("1", "2"):
                want[parent, tag] = typ
            elif tag in PAIRS and typ == "1C":
                want[parent, tag] = "pair"
        elif level == 1 and typ == "1" and want.get((0, parent)) == "2":
            want[parent, tag] = typ
    return want


def implemented():
    """The same map, from engine/mwl.go (types) and the worker (tags)."""
    worker = (ROOT / "modules/dvt/worker/libredvt_worker.py").read_text(encoding="utf-8")
    tables = {}
    for node in ast.parse(worker).body:
        if isinstance(node, ast.Assign) and isinstance(node.targets[0], ast.Name) \
                and node.targets[0].id in ("MWL_TOP", "MWL_SPS", "_REF_SOP"):
            tables[node.targets[0].id] = ast.literal_eval(node.value)
    go = (ROOT / "modules/dvt/internal/engine/mwl.go").read_text(encoding="utf-8")
    block = go[go.index("var MwlKeys = "):]
    block = block[:block.index("\n}\n")]
    order = re.findall(r'\{(MwlStep \+ )?"(\w+)", Mwl(Type1|Type2|Pair)\}', block)
    names = [("", n, t) for n, t, _ in tables["MWL_TOP"]] + [("MwlStep + ", n, t) for n, t, _ in tables["MWL_SPS"]]
    if [(p, n) for p, n, _ in order] != [(p, n) for p, n, _ in names]:
        sys.exit("engine/mwl.go and the worker do not list the same keys in the same order")
    out = {(SPS if p else 0, tag): {"Type1": "1", "Type2": "2", "Pair": "pair"}[typ]
           for (p, _, typ), (_, _, tag) in zip(order, names)}
    for seq in re.findall(r'"(\w+)": true', go[go.index("var mwlReferences"):].split("\n")[0]):
        parent = next(t for _, n, t in names if n == seq)
        out.update({(parent, t): "1" for _, t, _ in tables["_REF_SOP"]})
    return out


def differences(rows, have):
    want = expected(rows)
    return [f"{k[0]:08X}/{k[1]:08X}: table {want.get(k, '-')}, LibreDVT {have.get(k, '-')}"
            for k in sorted(set(want) | set(have)) if want.get(k) != have.get(k)]


def main():
    if len(sys.argv) != 2:
        sys.exit(__doc__)
    raw = pathlib.Path(sys.argv[1]).read_bytes()
    page = raw.decode("utf-8")
    print("source: PS3.4 section K.6,", re.search(r"PS3\.4 (20\d\d[a-e])", page).group(1), "sha256", hashlib.sha256(raw).hexdigest())
    rows, have = table(page), implemented()

    def change(tag, typ):
        return [(lv, n, t, m, typ if t == tag else r) for lv, n, t, m, r in rows]
    bad = 0
    for what, changed in (("Patient's Weight left out", [r for r in rows if r[2] != 0x00101030]),
                          ("Admission ID as Type 1", change(0x00380010, "1")),
                          ("Patient's Size as Type 2", change(0x00101020, "2")),
                          ("Scheduled Station Name as Type 3", change(0x00400010, "3"))):
        n = len(differences(changed, have))
        print(f"self-check, {what}: {n} difference(s)", "as expected" if n == 1 else "NOT AS EXPECTED")
        bad += n != 1
    diff = differences(rows, have)
    for d in diff:
        print(d)
    counts = {t: sum(v == t for v in have.values()) for t in ("1", "2", "pair")}
    print(f"rows with a tag in the table: {len(rows)}; keys asked for: {len(have)} "
          f"(Type 1 {counts['1']}, Type 2 {counts['2']}, in a pair {counts['pair']}); differences: {len(diff)}")
    sys.exit(1 if bad or diff else 0)


if __name__ == "__main__":
    main()
