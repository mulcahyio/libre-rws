#!/usr/bin/env python3
"""Mutation check of scripts/qms/cbom.py (card L1, issue #79).

Each mutant removes one control of the CBOM check. The validation tests
(`test_qms_tools.CbomTests`) must fail for every one. A mutant whose text
is not found, or that makes the script not compile, is INVALID, never
killed. cbom.py is restored byte-identical (checked against its hash).

    python3 docs/qms/cbom/evidence/mutation-cbom.py      # from the repository root
"""
import hashlib
import pathlib
import py_compile
import subprocess
import sys

ROOT = pathlib.Path(__file__).resolve().parents[4]
F = ROOT / "scripts/qms/cbom.py"

MUTANTS = [
    ("M01 test files scanned as product code", 'if f.name.endswith("_test.go") or "/testdata/" in rel:', 'if False:'),
    ("M02 comments not skipped", "if not line.lstrip().startswith(comment):", "if True:"),
    ("M03 P-256 call not flagged", '"P-256": re.compile(r"elliptic\\.P256\\(|ecdh\\.P256\\(|tls\\.CurveP256\\b"),', '"P-256": re.compile(r"$^"),'),
    ("M04 hybrid X25519MLKEM768 flagged as X25519", 'tls\\.X25519\\b(?!MLKEM)', 'tls\\.X25519'),
    ("M05 RSA-2048 allowed", "(?:[0-9]|[12][0-9]{3}|30[0-6][0-9]|307[01])", "(?:[0-9]|1[0-9]{3})"),
    ("M06 stale flagged row not reported", 'errors.append(f"Flagged-uses row {f} {use}: stale (no such use in the file)")', "pass"),
    ("M07 stale import row not reported", 'errors.append(f"Imports row for {pkg}: stale (no crypto imports there)")', "pass"),
    ("M08 flagged use accepted on an approved asset", 'elif a["status"] != "flagged-accepted":', "elif False:"),
    ("M09 asset products not checked", "if where and derived != set(a[\"products\"]):", "if False:"),
    ("M10 changed imports of a listed package not reported", 'if row["imports"] != imps:', "if False:"),
    ("M11 --check never fails", "if errors and (a.check or a.write):", "if False:"),
    ("M12 CBOM written despite problems", "if a.write and not errors:", "if a.write:"),
    ("M13 Python worker not scanned for flagged uses", "for use, pat in PY_FLAGGED.items():", "for use, pat in {}.items():"),
    ("M14 Go string literals not scanned", "for use, pat in GO_STRING_FLAGGED.items():", "for use, pat in {}.items():"),
    ("M15 openssl command line not inventoried", 'c.add("openssl-cli")', "pass"),
    ("M16 undeclared package import not reported", 'errors.append(f"{pkg}: crypto imports {\', \'.join(imps)} not in the inventory (add an Imports row)")', "pass"),
]


def sha(p):
    return hashlib.sha256(p.read_bytes()).hexdigest()


def run_tests():
    r = subprocess.run([sys.executable, "-m", "unittest", "scripts.qms.test_qms_tools.CbomTests"],
                       cwd=ROOT, capture_output=True, text=True)
    return r.returncode, r.stdout + r.stderr


def main():
    before, orig = sha(F), F.read_text()
    rc, out = run_tests()
    print(f"baseline: {'pass' if rc == 0 else 'FAIL'}", flush=True)
    if rc != 0:
        print(out[-2000:])
        sys.exit(2)
    killed = survived = invalid = 0
    try:
        for name, old, new in MUTANTS:
            if orig.count(old) != 1:
                print(f"{name}: INVALID (text found {orig.count(old)} times)", flush=True)
                invalid += 1
                continue
            F.write_text(orig.replace(old, new))
            try:
                py_compile.compile(str(F), doraise=True)
            except py_compile.PyCompileError:
                print(f"{name}: INVALID (does not compile)", flush=True)
                invalid += 1
                continue
            rc, out = run_tests()
            failed = [l for l in out.splitlines() if l.startswith(("FAIL:", "ERROR:"))]
            if rc != 0 and failed:
                killed += 1
                print(f"{name}: killed :: {failed[0]}", flush=True)
            else:
                survived += 1
                print(f"{name}: SURVIVED", flush=True)
    finally:
        F.write_text(orig)
    same = sha(F) == before
    print(f"total {len(MUTANTS)}: killed {killed}, survived {survived}, invalid {invalid}; "
          f"cbom.py restored byte-identical: {'yes' if same else 'NO'}")
    sys.exit(0 if survived == 0 and invalid == 0 and same else 1)


if __name__ == "__main__":
    main()
