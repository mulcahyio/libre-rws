#!/usr/bin/env python3
"""Secret check for the comparison-run artefacts (same rule as the v0.2
system run, docs/dhf/libredvt/evidence/v0.2-rc/scripts/summarize.py): the
synthetic bearer token (plain, base64, base64url) and every private-key line
of the synthetic PKI must appear in no artefact.

  python3 secret-check.py OUTDIR PKIDIR    exit 0 only with 0 leaks
"""
import base64
import glob
import os
import sys

OUT, PKI = sys.argv[1], sys.argv[2]
needles = ["PRIVATE KEY"]
if os.path.exists(os.path.join(PKI, "token")):  # the L4f run has no token
    with open(os.path.join(PKI, "token")) as f:
        tok = f.read().strip()
    needles += [tok, base64.b64encode(tok.encode()).decode().rstrip("="),
                base64.urlsafe_b64encode(tok.encode()).decode().rstrip("=")]
for k in glob.glob(os.path.join(PKI, "*.key")):
    with open(k) as f:
        body = [l.strip() for l in f if l.strip() and not l.startswith("-----")]
    needles += [l for l in body if len(l) >= 40]
leaks = 0
files = sorted(p for p in glob.glob(os.path.join(OUT, "*")) if os.path.isfile(p))
for p in files:
    with open(p, errors="replace") as f:
        text = f.read()
    for n in needles:
        if n in text:
            leaks += 1
            print(f"LEAK {os.path.basename(p)}")
            break
print(f"secret check: {len(files)} artefacts, {len(needles)} needles (token in 3 forms when present, key lines), {leaks} leaks")
sys.exit(1 if leaks or not files else 0)
