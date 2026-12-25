#!/usr/bin/env python3
"""Compare LibreDVT's report of mpps steps with a packet capture (tshark -V)
and with the files dcm4che mppsscp stored. Called by cross-check-mpps.sh.

  python3 mpps-check.py DECODED.txt STORED-JSON-FOLDER RUN.json...

The run files are in the order in which the runs were made. Compared:
  - every message, in order: operation, message ID, SOP Instance UID, and for
    answers the status, against the exchanges in the report;
  - every instance: the stored file holds the N-CREATE's attributes with the
    ones of the last accepted N-SET in place of the old ones, tag by tag and
    value by value, and its status is the one the report gives.
Then the same comparison must find a difference in three changed reports and
one changed file. Exit 0 only when that holds and the real ones agree.
"""
import copy
import importlib.util
import json
import pathlib
import re
import sys

HERE = pathlib.Path(__file__).resolve()
spec = importlib.util.spec_from_file_location("wire", HERE.parents[2] / "v0.4-mwl/scripts/wire-check.py")
wire = importlib.util.module_from_spec(spec)
spec.loader.exec_module(wire)


def uid(s):  # tshark may add a name after a UID
    return s.split(" ")[0]


def status(s):
    return int(re.search(r"0x([0-9a-fA-F]+)", s)[1], 16)


def messages(stream):
    """[(direction, operation, message ID, instance, status, data set)]"""
    found = []
    for sent, name, els in stream:
        m = re.match(r"(N-CREATE|N-SET)-(RQ|RSP)(-DATA)?", name)
        if not m:
            continue
        if m[3]:
            found[-1][5].update(els)
        elif m[2] == "RQ":
            found.append(("out", m[1], int(els[0x00000110,]), uid(els[(0x00001000,) if m[1] == "N-CREATE" else (0x00001001,)]), None, {}))
        else:
            found.append(("in", m[1], int(els[0x00000120,]), uid(els.get((0x00001000,), "")), status(els[0x00000900,]), {}))
        if sent != (m[2] == "RQ"):
            sys.exit(f"{name} in the wrong direction")
    return found


def reported(run):
    out = []
    for s in run["steps"]:
        for x in s["evidence"]["exchanges"]:
            if x["operation"] in ("N-CREATE", "N-SET"):
                d = x["dimse"]
                out.append((x["direction"], x["operation"], d["message_id"], d.get("sop_instance_uid", ""),
                            int(x["dimse_status"], 16) if x["direction"] == "in" else None))
    return out


def flat_json(ds, parent=()):
    """{(parent tags): value} of a DICOM JSON data set, like wire.decode."""
    out = {}
    for k, e in ds.items():
        key, v = parent + (int(k, 16),), e.get("Value", [])
        if e["vr"] == "SQ":
            out[key] = ""
            for it in v:
                out.update(flat_json(it, key))
        else:
            out[key] = "\\".join(x["Alphabetic"] if isinstance(x, dict) else str(x) for x in v)
    return out


def compare(ms, run, stored):
    diff = []
    told = reported(run)
    if [m[:5] for m in ms] != told:
        diff.append(f"messages: wire {[m[:5] for m in ms]}, report {told}")
    want = {}
    for rq, rsp in zip(ms[::2], ms[1::2]):
        if rsp[4] == 0:
            # A new sequence replaces the old one with all its items.
            new = {k for k in rq[5]}
            want[rq[3]] = {**{k: v for k, v in want.get(rq[3], {}).items() if (k[0],) not in new}, **rq[5]}
    values = 0
    for u, els in want.items():
        if u not in stored:
            diff.append(f"{u}: accepted, not stored")
            continue
        have = {k: v for k, v in flat_json(stored[u]).items() if k[0] >> 16 != 0x0002}
        els = {k: uid(v) if k[-1] in (0x0020000D, 0x0020000E, 0x00081150, 0x00081155) else v for k, v in els.items()}
        seq = {k[:i] for k in list(have) + list(els) for i in range(1, len(k))} | {k for k in have if k[-1] in SQ}
        for k in sorted(set(have) | set(els)):
            if (k in have) != (k in els) or (k not in seq and have[k].strip() != els[k].strip()):
                diff.append(f"{u} {['%08X' % t for t in k]}: file {have.get(k)!r}, wire {els.get(k)!r}")
            values += 1
    finals = {s["evidence"]["mpps"]["sop_instance_uid"]: s["evidence"]["mpps"].get("final") for s in run["steps"]}
    for u, final in finals.items():
        got = flat_json(stored.get(u, {})).get((0x00400252,))
        if got != (final or "DISCONTINUED"):  # no final: the clean-up closed it
            diff.append(f"{u}: stored status {got}, report {final}")
    return diff, f"{len(ms)} messages, {len(want)} instance(s), {values} elements"


SQ = {0x00400270, 0x00081110, 0x00081120, 0x00081032, 0x00400008, 0x00400260, 0x00400340, 0x00081140, 0x00400220}


def main():
    if len(sys.argv) < 4:
        sys.exit(__doc__)
    streams = [messages(s) for _, s in sorted(wire.decode(pathlib.Path(sys.argv[1]).read_text(encoding="utf-8", errors="replace")).items())]
    streams = [s for s in streams if s]
    stored = {p.stem: json.loads(p.read_text(encoding="utf-8")) for p in pathlib.Path(sys.argv[2]).glob("*.json")}
    runs = [json.loads(pathlib.Path(p).read_text(encoding="utf-8")) for p in sys.argv[3:]]
    bad, first = 0, None
    for run, path in zip(runs, sys.argv[3:]):
        ms, need = [], len(reported(run))
        while streams and len(ms) < need:
            ms += streams.pop(0)
        first = first or ms
        diff, what = compare(ms, run, stored)
        print(f"{pathlib.Path(path).name}: {what}, differences: {len(diff)}")
        for d in diff:
            print("  " + d)
        bad += len(diff)
    if streams:
        print(f"{len(streams)} connection(s) in the capture that no report names")
        bad += 1
    seen = {s["evidence"]["mpps"]["sop_instance_uid"] for r in runs for s in r["steps"]}
    if set(stored) != seen:
        print(f"stored files that no report names: {sorted(set(stored) - seen)}")
        bad += 1

    def answer(r):
        return next(x for x in r["steps"][0]["evidence"]["exchanges"] if x.get("direction") == "in")
    u = runs[0]["steps"][0]["evidence"]["mpps"]["sop_instance_uid"]
    changed = copy.deepcopy(stored)
    changed[u]["00100020"]["Value"] = ["OTHER"]
    for what, change, files in (
            ("another status", lambda r: answer(r).update(dimse_status="0x0116"), stored),
            ("another message left out", lambda r: r["steps"][0]["evidence"]["exchanges"].remove(answer(r)), stored),
            ("another final status", lambda r: r["steps"][0]["evidence"]["mpps"].update(final="DISCONTINUED"), stored),
            ("another stored Patient ID", lambda r: None, changed)):
        r = copy.deepcopy(runs[0])
        change(r)
        n = len(compare(first, r, files)[0])
        print(f"negative control, {what}: {n} difference(s)", "as expected" if n == 1 else "NOT AS EXPECTED")
        bad += n != 1
    print("problems:", bad)
    sys.exit(1 if bad else 0)


if __name__ == "__main__":
    main()
