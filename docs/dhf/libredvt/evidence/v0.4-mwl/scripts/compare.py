#!/usr/bin/env python3
"""DVT-SRS-195 comparison: LibreDVT 0.3.0 (pass a-) vs the build with the mwl step
(pass b-). Copied from v0.3-rc/scripts. Changes: this text, the titles, and
details that are an object (tls_pq steps, which the older runs did not have)
are read as well as those that are JSON text.

Reads every a-<label>-run.json / b-<label>-run.json pair in OUT and compares:
  - the run verdict,
  - every step's status and verdict (steps matched by id, same order required),
  - every assertion's outcome, keyed by (step, assertion id, subject, expected),
    and the set of assertions itself (an assertion only one side made is a
    difference).
Any difference in these is a FAIL (exit 1): DVT-SRS-195 requires identical
verdicts and assertion outcomes. Differences in evidence that is allowed to
change (negotiated TLS version and cipher, actual values) are listed as
INFO for review, not counted. Certificate fingerprints, validity dates,
times and durations are ignored (fresh synthetic PKI and clock).

  python3 compare.py OUT    -> writes OUT/compare.md and prints it
"""
import json
import pathlib
import sys


def load(p):
    return json.loads(p.read_text())


def assertions(step):
    ev = step.get("evidence") or {}
    out = {}
    for a in ev.get("assertions") or []:
        key = (a.get("id"), a.get("subject"), a.get("expected"))
        out.setdefault(key, []).append((a.get("outcome"), a.get("actual")))
    return out


def tls_facts(step):
    """Negotiated TLS version/cipher per exchange, plus the v0.1-style details."""
    facts = []
    ev = step.get("evidence") or {}
    for x in ev.get("exchanges") or []:
        t = x.get("tls") or {}
        if t:
            facts.append((t.get("version"), t.get("cipher")))
    det = step.get("details")
    if det:
        try:
            d = json.loads(det) if isinstance(det, str) else det
            t = d.get("tls") if isinstance(d, dict) else None
            if t:
                facts.append((t.get("version"), t.get("cipher")))
        except ValueError:
            pass
    return facts


def main(out):
    out = pathlib.Path(out)
    labels = sorted(p.name[2:-9] for p in out.glob("a-*-run.json"))
    fails, infos, rows = [], [], []
    for lab in labels:
        pa, pb = out / f"a-{lab}-run.json", out / f"b-{lab}-run.json"
        if not pb.exists():
            fails.append(f"{lab}: no b- result")
            continue
        a, b = load(pa), load(pb)
        ok = True
        if a.get("verdict") != b.get("verdict"):
            fails.append(f"{lab}: run verdict {a.get('verdict')} -> {b.get('verdict')}")
            ok = False
        sa, sb = a.get("steps") or [], b.get("steps") or []
        if [s["id"] for s in sa] != [s["id"] for s in sb]:
            fails.append(f"{lab}: step lists differ {[s['id'] for s in sa]} vs {[s['id'] for s in sb]}")
            ok = False
        n_assert = 0
        for x, y in zip(sa, sb):
            sid = x["id"]
            for k in ("status", "verdict"):
                if x.get(k) != y.get(k):
                    fails.append(f"{lab}/{sid}: {k} {x.get(k)} -> {y.get(k)}")
                    ok = False
            ax, ay = assertions(x), assertions(y)
            n_assert += sum(len(v) for v in ax.values())
            for key in sorted(set(ax) | set(ay), key=str):
                ox = [o for o, _ in ax.get(key, [])]
                oy = [o for o, _ in ay.get(key, [])]
                if ox != oy:
                    fails.append(f"{lab}/{sid}: assertion {key[0]} [{key[1]}] expected {key[2]!r}: {ox} -> {oy}")
                    ok = False
                else:
                    vx = [v for _, v in ax.get(key, [])]
                    vy = [v for _, v in ay.get(key, [])]
                    if vx != vy:
                        infos.append(f"{lab}/{sid}: {key[0]} actual {vx} -> {vy} (outcome {ox} unchanged)")
            tx, ty = tls_facts(x), tls_facts(y)
            if tx != ty:
                infos.append(f"{lab}/{sid}: TLS {sorted(set(tx))} -> {sorted(set(ty))}")
        rows.append((lab, a.get("verdict"), b.get("verdict"), len(sa),
                     sum(1 for s in sa if s.get("status") == "passed"),
                     sum(1 for s in sb if s.get("status") == "passed"), n_assert, "same" if ok else "DIFFERENT"))
    for p in out.glob("b-*-run.json"):
        if not (out / ("a-" + p.name[2:])).exists():
            fails.append(f"{p.name}: no a- result")

    md = ["# DVT-SRS-195 comparison: libre/dvt:0.3.0 (a) vs the build with the mwl step (b)", "",
          "| Run | Verdict a | Verdict b | Steps | Passed a | Passed b | Assertions | Result |",
          "|---|---|---|---|---|---|---|---|"]
    md += [f"| {r[0]} | {r[1]} | {r[2]} | {r[3]} | {r[4]} | {r[5]} | {r[6]} | {r[7]} |" for r in rows]
    md += ["", f"**Runs compared: {len(rows)}. Differences in verdicts, step status or assertion outcomes: {len(fails)}.**", ""]
    md += ["## Differences (FAIL)", ""] + ([f"- {f}" for f in fails] or ["none"])
    md += ["", "## Evidence that changed without changing any outcome (INFO, for review)", ""] + ([f"- {i}" for i in sorted(set(infos))] or ["none"])
    text = "\n".join(md) + "\n"
    (out / "compare.md").write_text(text)
    print(text)
    return 1 if fails or not rows else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1] if len(sys.argv) > 1 else "."))
