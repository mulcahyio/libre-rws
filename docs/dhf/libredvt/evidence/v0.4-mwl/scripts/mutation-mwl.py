#!/usr/bin/env python3
"""Mutation check of the Modality Worklist step (DVT-SRS-191, -192, -200..206).

Each mutant changes one place that decides whether an mwl step passes, or
whether a returned value can leave the worker. A mutant whose text is not
found exactly once, or that does not compile, is INVALID, never killed.

  python3 mutation-mwl.py rules
      Worker rules only, against worker/testdata/test_mwl.py (standard
      library).
  python3 mutation-mwl.py all
      Also the Go mutants (golang:1.27) and the worker mutants that need
      pynetdicom (engines tests in the image named by ENGINES_IMG, built with
      `docker build -f deploy/docker/Dockerfile.dvt --target test`).

Mutated copies go to a temporary folder; the tree is never written. Up to
four mutants run at a time.
"""
import concurrent.futures
import os
import pathlib
import re
import subprocess
import sys
import tempfile

HERE = pathlib.Path(__file__).resolve()
W = "modules/dvt/worker/libredvt_worker.py"
RULES = "modules/dvt/worker/testdata/test_mwl.py"
E = "modules/dvt/internal/engine/mwl.go"
R = "modules/dvt/internal/runner/mwl.go"
P = "modules/dvt/internal/plan/plan.go"
RR = "modules/dvt/internal/runner/runner.go"
JOBS = min(4, os.cpu_count() or 1)

RULE_MUTANTS = [  # name, old, new
    ("R01 repeated element accepted", "        if tag <= last:", "        if False:"),
    ("R02 truncated element accepted", "            if pos + n > end:\n                raise BadDataset(\"element runs", "            if False:\n                raise BadDataset(\"element runs"),
    ("R03 no nesting limit", "    if depth > 16:", "    if depth > 900:"),
    ("R04 no identifier size limit", "    if len(data) > MWL_MAX_IDENTIFIER:", "    if False:"),
    ("R05 leftover escape sequences accepted", '        raise UnicodeError("control characters")', "        pass"),
    ("R06 undeclared escape sequence skipped", '                raise UnicodeError("undeclared escape sequence")', "                pos += 1\n                continue"),
    ("R07 missing character set reported as undecodable", '"undecodable" if any(terms) or vr in _ASCII_VR else "missing"', '"undecodable"'),
    ("R08 value kept in a masked item", "        if not mask and text:", "        if text:"),
    ("R09 comment kept in a masked query", '            if r["comment"] and not args.mask_values:', '            if r["comment"]:'),
    ("R10 time range applied to every day", "lo + tlo <= d + t <= hi + thi", "tlo <= t <= thi"),
    ("R11 end of the date range ignored", "    date_ok = d is not None and lo <= d <= hi", "    date_ok = d is not None and lo <= d"),
    ("R12 name key used as a regular expression", "else re.escape(c)", "else c"),
    ("R13 name always matches", '        m["PatientName"] = match_name(', '        m["PatientName"] = True or match_name('),
    ("R14 no C-CANCEL sent", "            assoc.send_c_cancel(1, query_model=MWL_SOP_CLASS)", "            pass"),
    ("R15 C-CANCEL sent for every further item", '        elif not doc["cancelled"]:', "        else:"),
    ("R16 no overall deadline", "        if left <= 0:", "        if False:"),
    ("R17 identifier with the final status ignored", 'st, bool(r["has_data"])', "st, False"),
    ("R18 response to another message accepted", '            if r["to"] == 1:', "            if True:"),
    ("R19 limit off by one", '        if doc["received"] <= args.max_items:', '        if doc["received"] < args.max_items:'),
    ("R20 code sequence without a code has a value", "        codes = (0x00080100, 0x00080119, 0x00080120) if MWL_NESTED.get(tag) is _CODE else None", "        codes = None"),
    ("R21 second scheduled step hidden", '"sps_count": len(steps)', '"sps_count": min(len(steps), 1)'),
    ("R22 step ID compared with the accession number", '(acc if k == "accession_number" else sid)', "acc"),
    ("R23 pending response without identifier accepted", '        return {"index": index, "identifier": "missing"}\n    if len(data)', '        return {"index": index, "identifier": "ok"}\n    if len(data)'),
    # DVT-SRS-203: a mutant that skips each key (patient name: R13).
    ("R24 station always matches", "            m[name] = _strip(keys[name]) in", '            m[name] = name == "ScheduledStationAETitle" or _strip(keys[name]) in'),
    ("R25 modality always matches", "            m[name] = _strip(keys[name]) in", '            m[name] = name == "Modality" or _strip(keys[name]) in'),
    ("R26 patient ID always matches", "            m[name] = _strip(keys[name]) in", '            m[name] = name == "PatientID" or _strip(keys[name]) in'),
    ("R27 performing physician always matches", 'm["ScheduledPerformingPhysicianName"] = match_name(', 'm["ScheduledPerformingPhysicianName"] = True or match_name('),
    ("R28 start date always matches", '        m["ScheduledProcedureStepStartDate"] = d\n', '        m["ScheduledProcedureStepStartDate"] = True\n'),
    ("R29 start time always matches", '            m["ScheduledProcedureStepStartTime"] = t\n', '            m["ScheduledProcedureStepStartTime"] = True\n'),
    ("R30 start of the date range ignored", "    date_ok = d is not None and lo <= d <= hi", "    date_ok = d is not None and d <= hi"),
]

ENGINE_MUTANTS = [  # worker mutants only the real pynetdicom path can show
    ("N01 matching keys not sent", "                setattr(ds, name, keys.get(name) or None)", "                setattr(ds, name, None)"),
    ("N02 scheduled step keys sent at the top level", "    q.ScheduledProcedureStepSequence = Sequence([level(MWL_SPS)])", "    q.update(level(MWL_SPS))"),
    ("N03 comment kept in a masked query", '            if r["comment"] and not args.mask_values:', '            if r["comment"]:'),
    ("N04 value kept in a masked item", "        if not mask and text:", "        if text:"),
    ("N05 no C-CANCEL sent", "            assoc.send_c_cancel(1, query_model=MWL_SOP_CLASS)", "            pass"),
    ("N06 identifier read with the wrong syntax", "syntax == EXPLICIT_LE, responses", "syntax != EXPLICIT_LE, responses"),
]

GO_MUTANTS = [  # name, file, old, new
    ("G01 production guard off", RR, "\tif ps.Type == plan.MWL && t.Class != store.Lab {", "\tif ps.Type == plan.MWL && false {"),
    ("G02 guard: patient keys allowed", R, '\tcase ps.PatientID != "" || ps.PatientName != "":', "\tcase false:"),
    ("G03 guard: no station needed", R, '\tcase ps.StationAET == "":', "\tcase false:"),
    ("G04 guard: no date needed", R, '\tcase ps.StartDate == "":', "\tcase false:"),
    ("G05 guard: 8 days allowed", R, "mwlMaxProductionDays  = 7", "mwlMaxProductionDays  = 8"),
    ("G06 guard: limit above 100 allowed", R, "\tcase ps.MaxItems != nil && *ps.MaxItems > mwlMaxItems:", "\tcase false:"),
    ("G07 masking not requested", R, "Mask: t.Class != store.Lab,", "Mask: false,"),
    ("G08 masked output returned", E, '\t\traw = ""\n', ""),
    ("G09 masked error text returned", E, 'errors.New("worker mwl: no usable result (details withheld for a production target)")', "err"),
    ("G10 final status not judged", R, 'ev.Assert("mwl.final_status", "", "0x0000", statusText(res.FinalStatus), "")', 'ev.Assert("mwl.final_status", "", "0x0000", "0x0000", "")'),
    ("G11 identifier with the final status accepted", R, "\tif res.FinalIdentifier {", "\tif false {"),
    ("G12 limit not reported", R, "\tif res.Received > q.MaxItems {", "\tif false {"),
    ("G13 unreadable identifier accepted", R, 'engine.MwlIdentOK, it.Identifier, "") {', 'it.Identifier, it.Identifier, "") {'),
    ("G14 number of scheduled steps not judged", R, '"1", fmt.Sprint(it.SPSCount),', '"1", "1",'),
    ("G15 absent return key accepted", R, "\t\tcase !a.Present:", "\t\tcase false:"),
    ("G16 empty Type 1 key accepted", R, "\t\tcase value && a.Empty:", "\t\tcase false:"),
    ("G17 description/code pair not judged", R, "\t\tif by[pair[0]].Empty && by[pair[1]].Empty {", "\t\tif false {"),
    ("G18 mismatch accepted", R, "m == nil || !*m {", "m == nil {"),
    ("G19 character set errors accepted", R, "len(text) == 0, \"\")", 'true, "")'),
    ("G20 too few items accepted", R, "res.Received >= *ps.MinItems", "true"),
    ("G21 items accepted with expect_none", R, 'ev.Assert("mwl.expect_none", "", "0", fmt.Sprint(res.Received), "")', 'ev.Assert("mwl.expect_none", "", "0", "0", "")'),
    ("G22 missing expected item accepted", R, 'fmt.Sprintf("returned %s", times(n))', 'fmt.Sprintf("returned %s", times(n*0+1))'),
    ("G23 profile silently ignored", R, '\tif ps.Profile != "" {', "\tif false {"),
    ("G24 second request accepted", E, "\tif r.Associated && requests != 1 {", "\tif false {"),
    ("G25 missing return-key record accepted", E, "\t\tif i >= len(it.Attributes) || it.Attributes[i].Name != name {", "\t\tif i >= len(it.Attributes) {"),
    ("G26 plan without an expectation accepted", P, "\tif !s.ExpectNone && len(s.MwlExpectItems) == 0 && s.MinItems == nil {", "\tif false {"),
    ("G27 plan without a matching key accepted", P, "\tif !matching {", "\tif !matching && false {"),
]


def last_failure(text):
    m = re.search(r"^(--- FAIL: \S+|\s+--- FAIL: \S+|(?:FAIL|ERROR): \S+)", text, re.M)
    return m.group(1).strip() if m else ""


def report(rows):
    n = {"killed": 0, "SURVIVED": 0, "INVALID": 0}
    for _, state, _ in rows:
        n[state] += 1
    print(f"total {len(rows)}: killed {n['killed']}, survived {n['SURVIVED']}, invalid {n['INVALID']}")
    return n["SURVIVED"] + n["INVALID"]


def show(rows, name, state, why):
    rows.append((name, state, why))
    print(f"{name}: {state}" + (f" :: {why}" if why else ""), flush=True)


def mutate(root, name, f, old, new, folder):
    """Write the mutated copy: (path, "") or (None, why it is invalid)."""
    src = (root / f).read_text(encoding="utf-8")
    if src.count(old) != 1:
        return None, f"text found {src.count(old)} times"
    code = src.replace(old, new)
    if f.endswith(".py"):
        try:
            compile(code, name, "exec")
        except SyntaxError as e:
            return None, str(e)
    path = pathlib.Path(folder) / (name.split()[0] + "-" + pathlib.Path(f).name)
    path.write_text(code, encoding="utf-8")
    path.chmod(0o644)
    return path, ""


def parallel(jobs, fn):
    """fn(*job) for every job, JOBS at a time; results in job order."""
    rows = []
    with concurrent.futures.ThreadPoolExecutor(JOBS) as pool:
        for job, (state, why) in zip(jobs, pool.map(lambda j: fn(*j), jobs)):
            show(rows, job[0], state, why)
    return report(rows)


def rules(root):
    def run(path):
        try:
            r = subprocess.run([sys.executable, "-B", str(root / RULES)], env={**os.environ, "MWL_WORKER": str(path)},
                               capture_output=True, text=True, timeout=10)  # unmutated: under 1 s
        except subprocess.TimeoutExpired:
            return 1, "FAIL: no-end-within-10s"
        return r.returncode, r.stdout + r.stderr

    rc, text = run(root / W)
    print("baseline rules:", "pass" if rc == 0 else "FAIL\n" + text, flush=True)
    if rc:
        sys.exit(2)
    with tempfile.TemporaryDirectory() as d:
        def one(name, old, new):
            path, why = mutate(root, name, W, old, new, d)
            if path is None:
                return "INVALID", why
            rc, text = run(path)
            why = last_failure(text)
            return "SURVIVED" if rc == 0 else "killed" if why else "INVALID", why
        return parallel(RULE_MUTANTS, one)


def docker_mutants(root):
    """The mutated file is mounted over the original in the container, so
    mutants run side by side and the tree is never written."""
    img = os.environ.get("ENGINES_IMG", "libre/dvt-devtest:mwl")
    worker = "/opt/libredvt/worker/libredvt_worker.py"

    def go(*mounts):
        return ["docker", "run", "--rm", "-v", f"{root}:/src:ro", *mounts, "-v", "dvt04mwl-mod:/go/pkg/mod",
                "-v", "dvt04mwl-cache:/root/.cache", "-w", "/src", "golang:1.27", "go", "test", "-count=1",
                "./modules/dvt/internal/plan/", "./modules/dvt/internal/engine/", "./modules/dvt/internal/runner/"]

    def engines(path):
        return ["docker", "run", "--rm", "-v", f"{root}/modules:/src/modules:ro", "-v", f"{path}:{worker}:ro",
                "-v", "dvt04mwl-ecache:/root/.cache", img, "go", "test", "-count=1", "-tags", "engines",
                "-run", "TestRealMwl", "./modules/dvt/internal/runner/"]

    for name, cmd in (("go", go()), ("engines", engines(root / W))):  # these also fill the build caches
        r = subprocess.run(cmd, capture_output=True, text=True)
        print(f"baseline {name}:", "pass" if r.returncode == 0 else "FAIL\n" + (r.stdout + r.stderr)[-3000:], flush=True)
        if r.returncode:
            sys.exit(2)
    with tempfile.TemporaryDirectory() as d:
        def one(name, f, old, new):
            path, why = mutate(root, name, f, old, new, d)
            if path is None:
                return "INVALID", why
            r = subprocess.run(engines(path) if f == W else go("-v", f"{path}:/src/{f}:ro"), capture_output=True, text=True)
            text = r.stdout + r.stderr
            if "build failed" in text or "setup failed" in text:
                return "INVALID", "does not compile"
            why = last_failure(text)
            return "SURVIVED" if r.returncode == 0 else "killed" if why else "INVALID", why
        return parallel(GO_MUTANTS + [(n, W, o, x) for n, o, x in ENGINE_MUTANTS], one)


def check_texts(root):
    """Every mutant's text must be in the tree exactly once, also when Docker is not there to run it."""
    bad = 0
    for name, f, old in [(n, f, o) for n, f, o, _ in GO_MUTANTS] + [(n, W, o) for n, o, _ in ENGINE_MUTANTS]:
        n = (root / f).read_text(encoding="utf-8").count(old)
        if n != 1:
            bad += 1
            print(f"{name}: text found {n} times in {f}")
    print(f"Go and engines mutants listed: {len(GO_MUTANTS) + len(ENGINE_MUTANTS)}, text not found once: {bad}")
    return bad


def main():
    mode = sys.argv[1] if len(sys.argv) == 2 else ""
    if mode not in ("rules", "all"):
        sys.exit(__doc__)
    root = HERE.parents[6]
    bad = rules(root) + check_texts(root)
    if mode == "all":
        bad += docker_mutants(root)
    else:
        print("Go and engines mutants: NOT RUN in this mode")
    sys.exit(1 if bad else 0)


if __name__ == "__main__":
    main()
