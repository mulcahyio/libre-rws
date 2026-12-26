#!/usr/bin/env python3
"""Compare the messages of the mpps step with PS3.4 Table F.7.2-1
(DVT-SRS-220), as captured and decoded by tshark.

  python3 check-attributes.py PS3.4.html DECODED.txt

PS3.4.html is the single-file HTML of the standard (dicom.nema.org, current
edition; not in the repository). Checked for every valid message:
  N-CREATE  every attribute with SCU type 1 or 2 is there, type 1 with a
            value; attributes in a sequence count when it has an item;
  final     the same for the final state: N-CREATE and N-SET together hold
  state     every type 1 value, and the N-SET's series are complete;
  N-SET     no attribute that the table does not allow in an N-SET.
Conditional attributes are listed, not judged. Then the check must report
each of four changed messages. Exit 0 only then.
"""
import copy
import html
import pathlib
import re
import sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import importlib  # noqa: E402

check = importlib.import_module("mpps-check")
END = (0x00400250, 0x00400251, 0x00400340)  # final state column "1"


def table(path):
    """{(parent tags): (N-CREATE SCU type, N-SET SCU type, final state)}"""
    t = pathlib.Path(path).read_text(encoding="utf-8", errors="replace")
    i = t.index("Modality Performed Procedure Step SOP Class N-CREATE, N-SET and Final State Attributes", t.index("Table\u00a0F.7.2-1.") if "Table\u00a0F.7.2-1." in t else 0)
    i = t.rindex("<table", 0, t.index("Scheduled Step Attributes Sequence", i))
    rows, parents = {}, []
    for tr in re.findall(r"(?s)<tr.*?</tr>", t[i:t.index("</table>", i)]):
        cells = [re.sub(r"\s+", " ", html.unescape(re.sub(r"<[^>]+>", " ", c))).strip() for c in re.findall(r"(?s)<td.*?</td>", tr)]
        m = re.fullmatch(r"\((\w{4}),(\w{4})\)", cells[1]) if len(cells) > 1 else None
        if not m:
            continue
        depth = len(cells[0]) - len(cells[0].lstrip(">"))
        parents = parents[:depth] + [int(m[1] + m[2], 16)]
        rows[tuple(parents)] = (cells[2].split("/")[0].strip(), cells[3].split("/")[0].strip(), cells[4][:1] if len(cells) > 4 else "")
    return rows


def problems(rows, create, final):
    bad = []

    def complete(els, column, what, only=None):
        for k, types in rows.items():
            need = types[column]
            if need not in ("1", "2") or (only and k[0] not in only):
                continue
            if len(k) > 1 and not any(e[:len(k) - 1] == k[:-1] and len(e) >= len(k) for e in els):
                continue  # the sequence has no item
            name = " > ".join("%08X" % t for t in k)
            if k not in els:
                bad.append(f"{what}: {name} (type {need}) is missing")
            elif need == "1" and not els[k] and not any(e[:len(k)] == k and len(e) > len(k) for e in els):
                bad.append(f"{what}: {name} (type 1) is empty")

    complete(create, 0, "N-CREATE")
    if final is not None:
        complete(final, 1, "N-SET", only={0x00400340})
        for tag in END:
            if not final.get((tag,)) and not any(k[0] == tag and len(k) > 1 for k in final):
                bad.append(f"final state: {tag:08X} has no value")
        bad += [f"N-SET: {k[-1]:08X} is not allowed" for k in final if k in rows and rows[k][1] in ("Not allowed", "-")]
        bad += [f"N-SET: {k[-1]:08X} was not created before" for k in final if (k[0],) not in create]
    bad += [f"{k[-1]:08X} is not in the table" for k in [*create, *(final or {})] if k not in rows]
    return bad


def main():
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    rows = table(sys.argv[1])
    print(f"Table F.7.2-1: {len(rows)} attributes, {sum(r[0] in ('1', '2') for r in rows.values())} of SCU type 1 or 2 in the N-CREATE")
    if len(rows) < 100 or rows.get((0x00400252,)) != ("1", "3", "") or rows.get((0x00400340,), "???")[2] != "1":
        sys.exit("the table was not read correctly")
    created, bad, n, sample = {}, 0, 0, None
    text = pathlib.Path(sys.argv[2]).read_text(encoding="utf-8", errors="replace")
    for _, stream in sorted(check.wire.decode(text).items()):
        ms = check.messages(stream)
        for rq, rsp in zip(ms[::2], ms[1::2]):
            if rsp[4] != 0:
                continue
            if rq[1] == "N-CREATE":
                created[rq[3]] = rq[5]
                found = problems(rows, rq[5], None)
            else:
                found = problems(rows, created[rq[3]], rq[5])
                sample = sample or (created[rq[3]], rq[5])
            n += 1
            bad += len(found)
            for p in found:
                print("  " + p)
    print(f"{n} accepted messages checked, {bad} problem(s)")
    for what, change in (("no Study ID in the N-CREATE", lambda c, f: c.pop((0x00200010,))),
                         ("empty Modality", lambda c, f: c.update({(0x00080060,): ""})),
                         ("Patient ID in the N-SET", lambda c, f: f.update({(0x00100020,): "X"})),
                         ("no Protocol Name in the series", lambda c, f: f.pop((0x00400340, 0x00181030)))):
        c, f = copy.deepcopy(sample)
        change(c, f)
        k = len(problems(rows, c, f))
        print(f"negative control, {what}: {k} problem(s)", "as expected" if k == 1 else "NOT AS EXPECTED")
        bad += k != 1
    sys.exit(1 if bad or not n else 0)


if __name__ == "__main__":
    main()
