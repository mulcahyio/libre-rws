#!/usr/bin/env python3
"""Compare LibreDVT's report of mwl steps with a packet capture that
Wireshark (tshark -V) decoded. Called by wire-check.sh.

  python3 wire-check.py DECODED.txt RUN.json...

The run files are in the order in which the runs were made; each run makes
one TCP connection to port 11112. Compared per run:
  - the messages LibreDVT sent and the ones it received, each in order, with
    message ID and status. Only the order within one direction: the server
    may send its next response before a C-CANCEL reaches it, while the
    report lists messages in the order in which LibreDVT handled them;
  - the query: the requested tags are the keys of the step (which
    check-return-keys.py compares with the standard), only the matching keys
    named in the report have a value, and it is the reported one;
  - every returned attribute of every reported item: present, empty and, for
    a lab target, its value (characters outside ASCII are left out, because
    tshark does not decode them). A report of a production target must hold
    no value although the capture does.
Then the same comparison must find a difference in each of four changed
reports. Exit 0 only when that holds and the real reports agree.
"""
import copy
import importlib.util
import json
import pathlib
import re
import sys

HERE = pathlib.Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("return_keys", HERE / "check-return-keys.py")
return_keys = importlib.util.module_from_spec(spec)
spec.loader.exec_module(return_keys)

SPS, PORT = 0x00400100, "11112"
CODES = {0x00080100, 0x00080102}
ELEMENT = re.compile(r"^( +)\(([0-9a-f]{4}),([0-9a-f]{4})\) +(\d+) (.{45}) ?(?:\[\w\w\] ?)?(.*)$")


def decode(text):
    """{stream: [(sent by LibreDVT, message name, {(parent tags): value})]}"""
    streams, stream, sent, cur, path = {}, None, None, None, []
    for line in text.splitlines():
        if line.startswith("    Source Port: "):
            sent = line.split(": ")[1] != PORT
        elif line.startswith("    [Stream index: "):
            stream = int(line.split(": ")[1].rstrip("]"))  # the last one before the DICOM part is TCP's
        elif line.startswith("DICOM, "):
            cur, path = {}, []
            streams.setdefault(stream, []).append((sent, line[7:], cur))
        elif cur is not None and (m := ELEMENT.match(line)):
            indent, tag = len(m[1]), int(m[2] + m[3], 16)
            path = [p for p in path if p[0] < indent] + [(indent, tag)]
            key = tuple(t for _, t in path if t != 0xFFFEE000)
            cur[key] = "" if m[4] == "0" or m[6] == "<Empty>" else m[6].strip()
        elif not line.strip() or not line.startswith(" "):
            cur = None
    return streams


def names():
    """{attribute name in the report: (parent tags)}, from the worker's tables."""
    import ast
    worker = (return_keys.ROOT / "modules/dvt/worker/libredvt_worker.py").read_text(encoding="utf-8")
    t = {n.targets[0].id: ast.literal_eval(n.value) for n in ast.parse(worker).body
         if isinstance(n, ast.Assign) and isinstance(n.targets[0], ast.Name) and n.targets[0].id in ("MWL_TOP", "MWL_SPS")}
    return {**{n: (tag,) for n, tag, _ in t["MWL_TOP"]},
            **{"ScheduledProcedureStepSequence." + n: (SPS, tag) for n, tag, _ in t["MWL_SPS"]}}


def ascii_only(s):
    return "".join(c for c in s if " " <= c <= "~").strip()


def compare(messages, run, tags):
    ev, diff = run["steps"][0]["evidence"], []
    status = {}
    for i, (_, name, els) in enumerate(messages):
        if name.startswith("C-FIND-RSP ID="):
            status[i] = f"0x{int(re.search(r'[(]0x([0-9a-f]+)[)]$', els[0x00000900,])[1], 16):04X}"  # tshark: Success (0x00)
    wire = {"out": [(n.split("-RQ")[0], int(n.split("ID=")[1])) for s, n, _ in messages if s and "-RQ ID=" in n],
            "in": [("C-FIND", int(messages[i][2][0x00000120,]), st) for i, st in status.items()]}
    told = {"out": [(x["operation"], x["dimse"]["message_id"]) for x in ev["exchanges"] if x.get("direction") == "out"],
            "in": [(x["operation"], x["dimse"]["message_id"], x["dimse_status"]) for x in ev["exchanges"] if x.get("direction") == "in"]}
    for d in wire:
        if wire[d] != told[d]:
            diff.append(f"messages {d}: wire {wire[d]}, report {told[d]}")

    query = next(els for s, n, els in messages if s and n == "C-FIND-RQ-DATA")
    want = {(t,) if not p else (p, t) if (p == SPS) else (p, t) for p, t in return_keys.implemented()} | {(SPS,)}
    want |= {(0x00321064, c) for c in CODES} | {(SPS, 0x00400008, c) for c in CODES}
    if set(query) != want:
        diff.append(f"query: {len(set(query) ^ want)} tag(s) differ from the keys of the step")
    keys = {tags[k["name"]]: k["value"] for k in ev["worklist"]["keys"]}
    valued = {k: v for k, v in query.items() if v and k not in {(SPS,), (0x00321064,), (0x00081110,), (0x00081120,), (SPS, 0x00400008)}}
    if valued != keys:
        diff.append("query: values on the wire are not the matching keys in the report")

    items = [els for s, n, els in messages if not s and n == "C-FIND-RSP-DATA"]
    checked, wire_values = 0, 0
    if len(ev["worklist"]["items"]) > len(items):
        diff.append("report holds more items than the wire")
    for it, els in zip(ev["worklist"]["items"], items):
        for a in it["attributes"]:
            on_wire = els.get(tags[a["name"]])
            checked += 1
            wire_values += bool(on_wire)
            where = f"item {it['index']}, {a['name']}"
            if a["present"] != (on_wire is not None):
                diff.append(where + ": present differs")
            elif a["empty"] == bool(on_wire):
                diff.append(where + ": empty differs")
            elif ev["worklist"]["masked"]:
                if a.get("value"):
                    diff.append(where + ": value in a masked report")
            elif ascii_only(a.get("value", "")) != ascii_only(on_wire or ""):
                diff.append(where + ": value differs")
    return diff, f"{len(wire['out'])} sent, {len(wire['in'])} received, {len(query)} query elements, " \
                 f"{checked} attributes of {len(ev['worklist']['items'])} item(s), {wire_values} with a value on the wire"


def main():
    if len(sys.argv) < 3:
        sys.exit(__doc__)
    streams = decode(pathlib.Path(sys.argv[1]).read_text(encoding="utf-8", errors="replace"))
    tags, bad = names(), 0
    if len(streams) != len(sys.argv) - 2:
        sys.exit(f"{len(streams)} connections in the capture, {len(sys.argv) - 2} runs")
    runs = [json.loads(pathlib.Path(p).read_text(encoding="utf-8")) for p in sys.argv[2:]]
    for (_, messages), run, path in zip(sorted(streams.items()), runs, sys.argv[2:]):
        diff, what = compare(messages, run, tags)
        masked = run["steps"][0]["evidence"]["worklist"]["masked"]
        print(f"{pathlib.Path(path).name}: {what}, masked: {masked}, differences: {len(diff)}")
        for d in diff:
            print("  " + d)
        bad += len(diff)

    messages = sorted(streams.items())[0][1]

    def ev(run):
        return run["steps"][0]["evidence"]

    def attribute(run, name):
        return next(a for a in ev(run)["worklist"]["items"][0]["attributes"] if a["name"] == name)
    for what, change in (
            ("another status", lambda r: next(x for x in ev(r)["exchanges"] if x.get("direction") == "in").update(dimse_status="0xFF01")),
            ("another key value", lambda r: ev(r)["worklist"]["keys"][0].update(value="OTHER")),
            ("another returned value", lambda r: attribute(r, "PatientID").update(value="OTHER")),
            ("an attribute reported absent", lambda r: attribute(r, "PatientSex").update(present=False))):
        r = copy.deepcopy(runs[0])
        change(r)
        n = len(compare(messages, r, tags)[0])
        print(f"negative control, {what}: {n} difference(s)", "as expected" if n == 1 else "NOT AS EXPECTED")
        bad += n != 1
    print("problems:", bad)
    sys.exit(1 if bad else 0)


if __name__ == "__main__":
    main()
