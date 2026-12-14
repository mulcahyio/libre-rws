#!/usr/bin/env python3
"""Mutation check of release signing (issue #71).

Each mutant breaks one check in release-verify-signatures.sh or
release-sign.sh; scripts/qms/test_release_signing.py must fail for every
one. A mutant whose text is not found exactly once is INVALID. Runs on a
snapshot of the repository (never the live tree); files are restored
byte-identical (checked against copies taken before the run).

Two checks are deliberately not mutated, because removing either alone
changes nothing (equivalent mutants, found in the first run):
- the tag check's `$rc -eq 0`: the line it also requires, `Good "git"
  signature for release@librerws with MLDSA44-ED25519 key`, is printed only
  for a valid signature by a listed key;
- release-sign.sh's "tag already exists" guard: `git tag -s` without `-f`
  refuses to overwrite a tag by itself.
Both stay as defence in depth.

    python3 mutation-release-signing.py <snapshot-root>
"""
import hashlib
import os
import subprocess
import sys

ROOT = os.path.abspath(sys.argv[1])
V = "scripts/qms/release-verify-signatures.sh"
S = "scripts/qms/release-sign.sh"

MUTANTS = [
    ("V1 key type not checked", V, 'if ! grep -q "^Good \\"file\\" signature for $PRINCIPAL with $4 key SHA256:" <<<"$out"; then', "if false; then"),
    ("V2 bad signature accepted", V, '\tif [ $? -ne 0 ]; then\n\t\techo "BAD  $3: $(tr', '\tif false; then\n\t\techo "BAD  $3: $(tr'),
    ("V3 missing signature file accepted", V, '\t\techo "BAD  $3: signature file $2 missing"\n\t\treturn 1', '\t\techo "BAD  $3: signature file $2 missing"\n\t\treturn 0'),
    ("V4 RSA failure not counted", V, 'verify_one "$f" "$f.rsa3072.sig" "RSA-3072 signature" RSA || rc=1', 'verify_one "$f" "$f.rsa3072.sig" "RSA-3072 signature" RSA || true'),
    ("V5 hybrid failure not counted", V, '"ML-DSA-44+Ed25519 signature" MLDSA44-ED25519 || rc=1', '"ML-DSA-44+Ed25519 signature" MLDSA44-ED25519 || true'),
    ("V6 old OpenSSH skips RSA too", V, '\tverify_one "$f" "$f.rsa3072.sig"', '\thybrid_supported && verify_one "$f" "$f.rsa3072.sig"'),
    ("V7 renamed tag accepted", V, '\tif [ "$inner" != "$tag" ]; then', "\tif false; then"),
    ("V8 tag key type not checked", V, "with MLDSA44-ED25519 key SHA256:' <<<\"$out\"; then", "' <<<\"$out\"; then"),
    ("V10 cannot-check reported as good", V, '\t\treturn 2\n\tfi\n\t# A signed tag', '\t\treturn 0\n\tfi\n\t# A signed tag'),
    ("V11 wrong principal accepted", V, 'ssh-keygen -Y verify -f "$ALLOWED" -I "$PRINCIPAL" -n file', 'ssh-keygen -Y verify -f "$ALLOWED" -I "$PRINCIPAL" -n git'),
    ("S1 signer key not checked against allowed_signers", S, '\tgrep -v \'^#\' "$ALLOWED" | grep -qF " $blob" || die', '\ttrue || die'),
]


def sha(p):
    return hashlib.sha256(open(p, "rb").read()).hexdigest()


def run_tests():
    r = subprocess.run([sys.executable, "-m", "unittest", "scripts/qms/test_release_signing.py"],
                       cwd=ROOT, capture_output=True, text=True)
    return r.returncode, r.stdout + r.stderr


def main():
    files = sorted({m[1] for m in MUTANTS})
    before = {f: sha(os.path.join(ROOT, f)) for f in files}
    orig = {f: open(os.path.join(ROOT, f)).read() for f in files}
    rc, out = run_tests()
    print(f"baseline: {'pass' if rc == 0 else 'FAIL'} ({out.strip().splitlines()[-1]})", flush=True)
    if rc != 0 or "skipped" in out:
        print(out[-1500:])
        sys.exit(2)
    killed = survived = invalid = 0
    try:
        for name, path, old, new in MUTANTS:
            src = orig[path]
            if src.count(old) != 1:
                print(f"{name}: INVALID (text found {src.count(old)} times)", flush=True)
                invalid += 1
                continue
            open(os.path.join(ROOT, path), "w").write(src.replace(old, new))
            if subprocess.run(["bash", "-n", os.path.join(ROOT, path)], capture_output=True).returncode != 0:
                print(f"{name}: INVALID (syntax)", flush=True)
                invalid += 1
            else:
                rc, out = run_tests()
                fails = [l for l in out.splitlines() if l.startswith(("FAIL:", "ERROR:"))]
                if rc != 0 and fails:
                    killed += 1
                    print(f"{name}: killed :: {fails[0]}", flush=True)
                elif rc != 0:
                    invalid += 1
                    print(f"{name}: INVALID (tests did not run)", flush=True)
                else:
                    survived += 1
                    print(f"{name}: SURVIVED", flush=True)
            open(os.path.join(ROOT, path), "w").write(src)
    finally:
        for f in files:
            open(os.path.join(ROOT, f), "w").write(orig[f])
    same = all(sha(os.path.join(ROOT, f)) == before[f] for f in files)
    print(f"total {len(MUTANTS)}: killed {killed}, survived {survived}, invalid {invalid}; "
          f"files restored byte-identical: {'yes' if same else 'NO'}")
    sys.exit(0 if survived == 0 and invalid == 0 and same else 1)


if __name__ == "__main__":
    main()
