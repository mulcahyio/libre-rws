#!/usr/bin/env python3
"""Lists the scan entries of LibreDVT 0.4.0 (final build) that are not rated HIGH, with
their assessment. Reads the full Trivy report; stops at an entry without one.
Usage: python3 assess.py > table.md"""
import collections
import pathlib
import re
import sys

LOG = pathlib.Path(__file__).parent.parent / "system/11-trivy-full.log"
EXPECTED = {"MEDIUM": 87, "LOW": 71, "UNKNOWN": 42}

NOT_USED = "Not started and not loaded by LibreDVT"
# Packages of which LibreDVT neither starts a program nor loads a library.
UNUSED = {"apt", "bash", "coreutils", "dash", "diffutils", "libacl1", "libattr1", "libncursesw6", "libpam-modules",
          "libseccomp2", "libsqlite3-0", "libsystemd0", "login.defs", "perl-base", "sysvinit-utils", "tar"}
HEADER = "Code of this kind is compiled into a program, so the image cannot show whether the validators have it. See README, *What remains*"
LOADED = {
    "CVE-2022-0563": "Flaw in the programs `chfn` and `chsh`; not started. Only `libuuid1` of this group is loaded",
    "CVE-2026-3184": "Flaw in the `login` program; not started. Only `libuuid1` of this group is loaded",
    "CVE-2026-42250": "Flaw in the program `bzip2recover`; not started",
    "TEMP-0000000-071C74": "Flaw in xz compression; LibreDVT does not compress with xz",
    "TEMP-0000000-6EAC3E": "Flaw in an xz filter; LibreDVT does not use xz",
    "TEMP-0000000-BA0480": "Flaw in xz compression; LibreDVT does not compress with xz",
    "CVE-2010-4756": "`glob`: not called by the worker, its libraries or the validators",
    "CVE-2018-20796": "`regexec`: not called by the worker, its libraries or the validators",
    "CVE-2019-9192": "`regexec`: not called by the worker, its libraries or the validators",
    "CVE-2026-145112": "`regcomp`, `regexec`: not called by the worker, its libraries or the validators",
    "CVE-2026-146837": "`catopen`: not called by the worker, its libraries or the validators",
    "CVE-2019-1010022": "Makes another flaw easier to use; no flaw by itself (glibc developers)",
    "CVE-2019-1010024": "Makes another flaw easier to use; no flaw by itself (glibc developers)",
    "CVE-2019-1010025": "Makes another flaw easier to use; no flaw by itself (glibc developers)",
    "CVE-2019-1010023": "Needs `ldd` on a hostile program; LibreDVT does not run `ldd`",
    "CVE-2026-148716": "Needs the resolver option `no-aaaa`, which only the administrator can set, and a hostile DNS server. Effect: the worker crashes and the step fails",
    "CVE-2026-120664": "Needs a program that goes on after a certificate error. Every `openssl s_client` call has `-verify_return_error`; the worker's own TLS has no callback that accepts errors",
    "CVE-2026-121481": "Needs about 2 GB of input to one base64 call; OpenSSL limits a certificate chain to about 100 KB",
    # New since the scan of 2026-12-28. Conditions as stated in the publisher's description.
    "CVE-2026-107495": "CCM with associated data in several calls; OpenSSL's TLS uses one call. LibreDVT does not call CCM itself",
    "CVE-2026-72896": "CCM with the key set before the parameters; cannot be reached through TLS. LibreDVT does not call CCM itself",
    "CVE-2026-133887": "RSA with X9.31 padding; TLS does not select it by default. LibreDVT does not select it either",
    "CVE-2026-136763": "TLS server with the GOST engine; the image has no such engine",
    "CVE-2026-95690": "DTLS only; LibreDVT uses TLS over TCP",
    "CVE-2026-114690": "Only in programs built in parallel mode, which need `libgomp`; the validators do not link it",
    "CVE-2026-95619": "Aligned `operator new`; not imported by the validators",
    "CVE-2026-125709": "Needs failing writes to a file; the validators only read (they work in a read-only container)",
    "CVE-2026-102010": HEADER, "CVE-2026-114691": HEADER, "CVE-2026-115455": HEADER, "CVE-2026-115456": HEADER,
}


def entries():
    rows, cur = [], [""] * 7
    for line in LOG.read_text().splitlines():
        if not line.startswith("│"):
            continue
        c = [x.strip() for x in line.strip("│").split("│")]
        if len(c) != 7 or c[0] == "Library":
            continue
        if re.match(r"(CVE|TEMP)-", c[1]):
            cur = [c[i] or (cur[i] if i in (0, 2, 3, 4) else "") for i in range(7)]
            rows.append(cur)
        elif c[0]:
            cur = [c[0]] + cur[1:]  # name of the next package in a merged cell
    return rows


rows = [r for r in entries() if r[2] != "HIGH"]
count = collections.Counter(r[2] for r in rows)
if count != EXPECTED:
    sys.exit(f"wrong number of entries: {dict(count)}, expected {EXPECTED}")
if any(r[5] for r in rows):
    sys.exit("an entry has a fixed version: update the package instead")
found = collections.defaultdict(set)
for r in rows:
    found[r[1], r[2]].add(r[0])
print("# Scan entries of 0.4.0 (final build) not rated HIGH\n")
print(f"Made by `assess.py` from the full Trivy report: {len(rows)} entries, {len(found)} different vulnerabilities.\n")
print("| Vulnerability | Rating | Packages | Assessment |\n|---|---|---|---|")
for (cve, rating), pkgs in sorted(found.items(), key=lambda x: (min(x[1]), x[0])):
    why = LOADED.get(cve) or (NOT_USED if pkgs & UNUSED else None)
    if not why:
        sys.exit(f"no assessment for {cve} ({', '.join(sorted(pkgs))})")
    print(f"| {cve} | {rating} | {', '.join(sorted(pkgs))} | {why} |")
unknown = set(LOADED) - {k[0] for k in found}
if unknown:
    sys.exit(f"assessed, but not in the scan: {sorted(unknown)}")
