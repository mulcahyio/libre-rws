#!/usr/bin/env python3
"""Puts one fault at a time into the worker code that keeps a target's fast
refusal (decision-log entry 87); TestFastRefusalReportedAsReceived must fail.
Runs in the test image, whose files are thrown away afterwards:
  docker run --rm -v FOLDER:/s:ro -w /src TESTIMAGE python3 /s/mutation-fast-refusal.py"""
import pathlib
import subprocess
import sys

# The slow worker of the test loads the copy in /src, the normal one the installed copy.
FILES = [pathlib.Path("modules/dvt/worker/libredvt_worker.py"), pathlib.Path("/opt/libredvt/worker/libredvt_worker.py")]
KEEP = "isinstance(event.pdu, (A_ASSOCIATE_RJ, A_ABORT_RQ))"
MUTANTS = [
    ("rejection not kept", KEEP, "isinstance(event.pdu, A_ABORT_RQ)"),
    ("abort not kept", KEEP, "isinstance(event.pdu, A_ASSOCIATE_RJ)"),
    ("abort shown as a rejection", "if isinstance(refusals[0], A_ASSOCIATE_RJ):", "if True:"),
    ("rejection not reported", "assoc.is_rejected, assoc.is_aborted = True, False", "pass"),
    ("workflow steps do not use it", 'getattr(assoc, "libredvt_refusal", None)', "None"),
    ("handler not connected", "[(evt.EVT_PDU_RECV, on_pdu), *handlers]", "[*handlers]"),
]


def test():
    r = subprocess.run(["go", "test", "-count=1", "-tags", "engines", "-run", "TestFastRefusal", "./modules/dvt/internal/engine"],
                       capture_output=True, text=True)
    return r.returncode, r.stdout + r.stderr


src = FILES[0].read_text()
assert src == FILES[1].read_text(), "the two worker copies differ"
rc, out = test()
print("baseline:", "pass" if rc == 0 else "FAIL\n" + out[-2000:], flush=True)
if rc:
    sys.exit(2)
killed = 0
for name, old, new in MUTANTS:
    assert src.count(old) == 1, (name, src.count(old))
    for f in FILES:
        f.write_text(src.replace(old, new))
    rc, out = test()
    v = "killed" if rc and "--- FAIL" in out and "SyntaxError" not in out and "NameError" not in out else "NOT VALID" if rc else "SURVIVED"
    killed += v == "killed"
    print(f"{name}: {v}", flush=True)
for f in FILES:
    f.write_text(src)
print(f"{killed} of {len(MUTANTS)} killed")
sys.exit(killed != len(MUTANTS))
