#!/usr/bin/env python3
"""Secret check for the LibreDVT 0.3.0-rc.1 artefacts (issue #91).

Copied from v0.3-pq-audit/scripts/secret-check.py (same rule as the v0.2
system run, v0.2-rc/scripts/summarize.py): the synthetic bearer token (plain,
base64, base64url), the text "PRIVATE KEY" and every private-key PEM line of
the synthetic PKI must appear in no artefact. Two changes:

1. A key line whose decoded bytes lie entirely inside the key's *public* key
   (SubjectPublicKeyInfo DER, from `openssl pkey -pubout`) is not a needle:
   an EC PKCS#8 key embeds the public point, which every certificate and
   report shows by design. The first run of 2026-12-18 flagged line 3 of two
   P-384 keys in two reports for this reason (both lines lie in the public
   point). The private scalar is added as a needle instead, in hex and in
   base64 at all three alignments.
2. Each hit names the needle (file and line, or kind), never its value.

  python3 secret-check.py OUTDIR PKIDIR    exit 0 only with 0 leaks
"""
import base64
import glob
import os
import re
import subprocess
import sys

OUT, PKI = sys.argv[1], sys.argv[2]
needles = [("marker", "PRIVATE KEY")]
if os.path.exists(os.path.join(PKI, "token")):
    with open(os.path.join(PKI, "token")) as f:
        tok = f.read().strip()
    needles += [("token", tok), ("token base64", base64.b64encode(tok.encode()).decode().rstrip("=")),
                ("token base64url", base64.urlsafe_b64encode(tok.encode()).decode().rstrip("="))]
skipped = 0
for k in sorted(glob.glob(os.path.join(PKI, "*.key"))):
    name = os.path.basename(k)
    with open(k) as f:
        body = [l.strip() for l in f if l.strip() and not l.startswith("-----")]
    pub = subprocess.run(["openssl", "pkey", "-in", k, "-pubout", "-outform", "DER"],
                         capture_output=True, check=True).stdout
    for i, l in enumerate(body):
        if len(l) < 40:
            continue
        try:
            raw = base64.b64decode(l + "=" * (-len(l) % 4))
        except ValueError:
            raw = b""
        if raw and len(l) % 4 == 0 and raw in pub:
            skipped += 1
            continue
        needles.append((f"{name} line {i + 1}", l))
    text = subprocess.run(["openssl", "pkey", "-in", k, "-noout", "-text"],
                          capture_output=True, text=True, check=True).stdout
    m = re.search(r"priv:\s*\n((?:\s+[0-9a-f:]+\n)+)", text)
    if m:  # EC keys: the private scalar
        scalar = bytes.fromhex(re.sub(r"[\s:]", "", m.group(1)))
        needles.append((f"{name} scalar hex", scalar.hex()))
        for a in range(3):  # base64 of the scalar at each byte alignment, inner part only
            b = base64.b64encode(b"\0" * a + scalar).decode()
            needles.append((f"{name} scalar base64/{a}", b[4:-4]))
leaks = 0
files = sorted(p for p in glob.glob(os.path.join(OUT, "*")) if os.path.isfile(p))
for p in files:
    with open(p, errors="replace") as f:
        text = f.read()
    hits = [what for what, n in needles if n in text]
    if hits:
        leaks += 1
        print(f"LEAK {os.path.basename(p)}: {', '.join(hits)}")
print(f"secret check: {len(files)} artefacts, {len(needles)} needles (token forms, key lines, EC scalars; "
      f"{skipped} public-key-only lines not used), {leaks} leaks")
sys.exit(1 if leaks or not files else 0)
