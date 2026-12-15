#!/usr/bin/env python3
"""Cryptographic bill of materials (CBOM) and flagged-algorithm check
(card L1, issue #79; SDP §4.2 rule 7).

The controlled inventory is docs/qms/cryptography-inventory.md, with three
tables:

  Assets        | Asset | Products | Name | Type | Primitive | Functions | NIST QL | Status | Purpose |
  Imports       | Package | Crypto imports | Assets |
  Flagged uses  | File | Use | Asset | Reason |

--check compares the inventory with the code and exits 1 when:
  1. a package's crypto imports (Go `crypto/...`, `golang.org/x/crypto/...`;
     the LibreDVT worker's `ssl`, `hashlib` and the openssl command line)
     differ from its Imports row, or a package with crypto imports has no row;
  2. a flagged-algorithm use (SDP §4.2 rule 1 plus legacy primitives) is
     found in a file without a matching Flagged-uses row;
  3. a row is stale (its package, file or use no longer exists), names an
     unknown asset, or an asset is referenced by nothing;
  4. a flagged use points at an asset whose status is not `flagged-accepted`.
Test files (`*_test.go`, `testdata/`) are not product code and are skipped.

--write DIR writes DIR/cbom-<product>.cdx.json (CycloneDX 1.6) per product,
byte-identical for the same inventory.

    cbom.py --check [--write DIR]
"""
import argparse
import json
import pathlib
import re
import sys
import uuid

ROOT = pathlib.Path(__file__).resolve().parents[2]
INVENTORY = "docs/qms/cryptography-inventory.md"
GO_DIRS = ("modules", "platform", "third_party/librekey", "third_party/gonetdicom")
PY_DIRS = ("modules/dvt/worker",)
PRODUCTS = ("libredcm", "librewt", "libredvt", "librekey")
STATUSES = ("approved", "flagged-accepted")
# Which products a source path is compiled into. The LibreKey client copy is
# linked into LibreDCM; the crypto-using `platform` packages (runtime,
# dicomuid) only into LibreDCM (`go list -deps` of each command).
PRODUCT_OF = (
    ("modules/dicom/", ("libredcm",)),
    ("third_party/gonetdicom/", ("libredcm",)),
    ("platform/", ("libredcm",)),
    ("third_party/librekey/", ("libredcm", "librekey")),
    ("modules/wt/", ("librewt",)),
    ("modules/dvt/", ("libredvt",)),
)


def products_of(path):
    for prefix, prods in PRODUCT_OF:
        if (path + "/").startswith(prefix):
            return set(prods)
    return set()
TYPES = ("algorithm", "protocol")

# Flagged uses: SDP §4.2 rule 1 (P-256, X25519 alone, Ed25519, secp256k1)
# plus RSA below 3072 (rule 3) and legacy primitives and protocol versions.
GO_FLAGGED = {
    "P-256": re.compile(r"elliptic\.P256\(|ecdh\.P256\(|tls\.CurveP256\b"),
    "X25519": re.compile(r"ecdh\.X25519\(|tls\.X25519\b(?!MLKEM)"),
    "Ed25519": re.compile(r"\bed25519\.|x509\.PureEd25519\b"),
    "secp256k1": re.compile(r"secp256k1", re.I),
    "RSA<3072": re.compile(r"rsa\.GenerateKey\([^,]+,\s*(?:[0-9]|[12][0-9]{3}|30[0-6][0-9]|307[01])\s*\)"),
    "SHA-1": re.compile(r"\bsha1\.|x509\.(?:SHA1WithRSA|ECDSAWithSHA1|DSAWithSHA1)\b|crypto\.SHA1\b"),
    "MD5": re.compile(r"\bmd5\.|x509\.MD5WithRSA\b|crypto\.MD5\b"),
    "DES": re.compile(r"\bdes\."),
    "RC4": re.compile(r"\brc4\."),
    "TLS<1.2": re.compile(r"tls\.Version(?:TLS10|TLS11|SSL30)\b"),
}
PY_FLAGGED = {
    "P-256": re.compile(r"\b(?:secp256r1|prime256v1|P-256)\b"),
    "X25519": re.compile(r"\bx25519\b(?!MLKEM)", re.I),
    "SHA-1": re.compile(r"hashlib\.sha1\b|hashlib\.new\(\s*[\"']sha1"),
    "MD5": re.compile(r"hashlib\.md5\b|hashlib\.new\(\s*[\"']md5"),
    "TLS<1.2": re.compile(r"TLSVersion\.TLSv1(?:_1)?\b"),
    "SECLEVEL=0": re.compile(r"SECLEVEL=0"),
}
# TLS group and curve names inside Go string literals (offers, tables).
GO_STRING_FLAGGED = {
    "P-256": re.compile(r"(?<![A-Za-z])(?:secp256r1|prime256v1|P-256)(?![A-Za-z0-9])"),
    "X25519": re.compile(r"(?<![A-Za-z])[xX]25519(?![A-Za-z0-9])"),
}
GO_CRYPTO = re.compile(r"^(?:crypto|golang\.org/x/crypto)(?:/|$)")


def cells(line):
    return [c.strip() for c in line.strip().strip("|").split("|")]


def split_list(s):
    return sorted({x.strip().strip("`") for x in re.split(r"[,\s]+", s) if x.strip().strip("`")})


def load_inventory(root):
    """Return (assets, imports, flagged, errors) from the inventory tables."""
    text = (root / INVENTORY).read_text(encoding="utf-8")
    tables, current = {}, None
    for line in text.splitlines():
        h = re.match(r"^##\s+(.+?)\s*$", line)
        if h:
            current = h.group(1).strip()
            continue
        if current and line.startswith("|") and not re.match(r"^\|\s*-", line):
            tables.setdefault(current, []).append(cells(line))
    errors = []
    for name in ("Assets", "Imports", "Flagged uses"):
        if name not in tables:
            errors.append(f"{INVENTORY}: table '## {name}' missing")
            tables[name] = [[]]
    assets = {}
    for row in tables["Assets"][1:]:
        if len(row) != 9:
            errors.append(f"Assets row has {len(row)} cells, want 9: {row}")
            continue
        aid, products, name, typ, prim, funcs, ql, status, purpose = row
        a = {"products": split_list(products), "name": name, "type": typ, "primitive": prim,
             "functions": split_list(funcs), "ql": ql, "status": status, "purpose": purpose}
        if aid in assets:
            errors.append(f"asset {aid}: listed twice")
        if status not in STATUSES:
            errors.append(f"asset {aid}: status {status!r} not one of {STATUSES}")
        if typ not in TYPES:
            errors.append(f"asset {aid}: type {typ!r} not one of {TYPES}")
        if not ql.isdigit() or int(ql) > 6:
            errors.append(f"asset {aid}: NIST quantum security level {ql!r} not 0-6")
        for p in a["products"]:
            if p not in PRODUCTS:
                errors.append(f"asset {aid}: unknown product {p!r}")
        assets[aid] = a
    imports = {}
    for row in tables["Imports"][1:]:
        if len(row) != 3:
            errors.append(f"Imports row has {len(row)} cells, want 3: {row}")
            continue
        pkg = row[0].strip("`")
        if pkg in imports:
            errors.append(f"Imports row for {pkg}: listed twice")
        imports[pkg] = {"imports": split_list(row[1]), "assets": split_list(row[2])}
    flagged = {}
    for row in tables["Flagged uses"][1:]:
        if len(row) != 4:
            errors.append(f"Flagged-uses row has {len(row)} cells, want 4: {row}")
            continue
        key = (row[0].strip("`"), row[1].strip("`"))
        if key in flagged:
            errors.append(f"Flagged-uses row {key}: listed twice")
        if not row[3]:
            errors.append(f"Flagged-uses row {key}: no reason")
        flagged[key] = {"asset": row[2].strip("`"), "reason": row[3]}
    return assets, imports, flagged, errors


def code_lines(path, comment):
    """Yield (lineno, text) of a source file, without whole-line comments."""
    for n, line in enumerate(path.read_text(encoding="utf-8", errors="replace").splitlines(), 1):
        if not line.lstrip().startswith(comment):
            yield n, line


def scan(root):
    """Return (imports by package, flagged uses {(file, use): [linenos]})."""
    imports, flagged = {}, {}

    def hit(rel, use, n):
        flagged.setdefault((rel, use), []).append(n)

    for d in GO_DIRS:
        for f in sorted((root / d).rglob("*.go")) if (root / d).exists() else []:
            rel = f.relative_to(root).as_posix()
            if f.name.endswith("_test.go") or "/testdata/" in rel:
                continue
            src = f.read_text(encoding="utf-8", errors="replace")
            found = []
            for block in re.findall(r"(?ms)^import\s*\((.*?)^\)", src):
                found += re.findall(r'"([^"]+)"', block)
            found += re.findall(r'(?m)^import\s+(?:[\w.]+\s+)?"([^"]+)"', src)
            c = {i for i in found if GO_CRYPTO.match(i)}
            if c:
                imports.setdefault(f.parent.relative_to(root).as_posix(), set()).update(c)
            for n, line in code_lines(f, "//"):
                for use, pat in GO_FLAGGED.items():
                    if pat.search(line):
                        hit(rel, use, n)
                for lit in re.findall(r'"(?:[^"\\]|\\.)*"|`[^`]*`', line):
                    for use, pat in GO_STRING_FLAGGED.items():
                        if pat.search(lit):
                            hit(rel, use, n)
    for d in PY_DIRS:
        for f in sorted((root / d).glob("*.py")) if (root / d).exists() else []:
            rel = f.relative_to(root).as_posix()
            src = f.read_text(encoding="utf-8", errors="replace")
            c = set(re.findall(r"(?m)^\s*import\s+(ssl|hashlib|hmac|secrets)\b", src))
            c |= set(re.findall(r"(?m)^\s*from\s+(ssl|hashlib|hmac|secrets|cryptography)\b", src))
            if re.search(r"[\"'](?:[^\"']*/)?openssl[\"']", src):
                c.add("openssl-cli")
            if c:
                imports.setdefault(f.parent.relative_to(root).as_posix(), set()).update(c)
            for n, line in code_lines(f, "#"):
                for use, pat in PY_FLAGGED.items():
                    if pat.search(line):
                        hit(rel, use, n)
    return {k: sorted(v) for k, v in imports.items()}, flagged


def check(root):
    assets, inv_imports, inv_flagged, errors = load_inventory(root)
    code_imports, code_flagged = scan(root)
    used = set()
    for pkg, imps in sorted(code_imports.items()):
        row = inv_imports.get(pkg)
        if row is None:
            errors.append(f"{pkg}: crypto imports {', '.join(imps)} not in the inventory (add an Imports row)")
            continue
        if row["imports"] != imps:
            new = sorted(set(imps) - set(row["imports"]))
            gone = sorted(set(row["imports"]) - set(imps))
            errors.append(f"{pkg}: crypto imports differ from the inventory"
                          + (f"; new: {', '.join(new)}" if new else "")
                          + (f"; no longer imported: {', '.join(gone)}" if gone else ""))
    for pkg, row in sorted(inv_imports.items()):
        if pkg not in code_imports:
            errors.append(f"Imports row for {pkg}: stale (no crypto imports there)")
        for a in row["assets"]:
            used.add(a)
            if a not in assets:
                errors.append(f"Imports row for {pkg}: unknown asset {a}")
        if not row["assets"]:
            errors.append(f"Imports row for {pkg}: no asset")
    for (f, use), lines in sorted(code_flagged.items()):
        row = inv_flagged.get((f, use))
        where = f"{f}:{','.join(map(str, lines))}"
        if row is None:
            errors.append(f"{where}: flagged use {use} not in the inventory (SDP §4.2: "
                          f"remove it, or add a Flagged-uses row with a written reason and a risk assessment in the PR)")
    for (f, use), row in sorted(inv_flagged.items()):
        if (f, use) not in code_flagged:
            errors.append(f"Flagged-uses row {f} {use}: stale (no such use in the file)")
        a = assets.get(row["asset"])
        used.add(row["asset"])
        if a is None:
            errors.append(f"Flagged-uses row {f} {use}: unknown asset {row['asset']}")
        elif a["status"] != "flagged-accepted":
            errors.append(f"Flagged-uses row {f} {use}: asset {row['asset']} has status {a['status']}, "
                          f"want flagged-accepted")
    for aid in sorted(set(assets) - used):
        errors.append(f"asset {aid}: referenced by no Imports or Flagged-uses row (stale)")
    # Each asset's Products must be exactly the products its rows are compiled into.
    for aid, a in sorted(assets.items()):
        where = [p for p, r in inv_imports.items() if aid in r["assets"]]
        where += [f for (f, _), r in inv_flagged.items() if r["asset"] == aid]
        derived = set().union(*(products_of(w) for w in where)) if where else set()
        if where and derived != set(a["products"]):
            errors.append(f"asset {aid}: Products {', '.join(a['products'])}, but its rows are in "
                          f"{', '.join(sorted(derived)) or 'no product'}")
    return assets, inv_imports, inv_flagged, errors


def cbom(product, assets, imports, flagged):
    comps, refs = [], []
    for aid, a in sorted(assets.items()):
        if product not in a["products"]:
            continue
        where = sorted({p for p, r in imports.items() if aid in r["assets"] and product in products_of(p)}
                       | {f for (f, _), r in flagged.items() if r["asset"] == aid and product in products_of(f)})
        if a["type"] == "protocol":
            name, _, ver = a["name"].partition(" ")
            cp = {"assetType": "protocol", "protocolProperties": {"type": name.lower(), "version": ver}}
        else:
            ap = {"primitive": a["primitive"], "cryptoFunctions": a["functions"],
                  "nistQuantumSecurityLevel": int(a["ql"])}
            cp = {"assetType": "algorithm", "algorithmProperties": ap}
        props = [{"name": "libre:status", "value": a["status"]}, {"name": "libre:purpose", "value": a["purpose"]}]
        props += [{"name": "libre:location", "value": w} for w in where]
        comps.append({"type": "cryptographic-asset", "bom-ref": f"{product}:{aid}", "name": a["name"],
                      "cryptoProperties": cp, "properties": props})
        refs.append(f"{product}:{aid}")
    body = json.dumps(comps, sort_keys=True)
    return {
        "bomFormat": "CycloneDX", "specVersion": "1.6",
        "serialNumber": "urn:uuid:" + str(uuid.uuid5(uuid.NAMESPACE_URL, "libre-cbom:" + product + ":" + body)),
        "version": 1,
        "metadata": {
            "component": {"type": "application", "bom-ref": product, "name": product},
            "tools": {"components": [{"type": "application", "name": "scripts/qms/cbom.py"}]},
            "properties": [{"name": "libre:inventory", "value": INVENTORY}],
        },
        "components": comps,
        "dependencies": [{"ref": product, "dependsOn": refs}] + [{"ref": r} for r in refs],
    }


def main():
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("--check", action="store_true")
    ap.add_argument("--write", metavar="DIR")
    ap.add_argument("--root", default=str(ROOT))
    a = ap.parse_args()
    root = pathlib.Path(a.root)
    assets, imports, flagged, errors = check(root)
    for e in errors:
        print("ERROR " + e)
    print(f"cbom: {len(assets)} assets, {len(imports)} packages with crypto imports, "
          f"{len(flagged)} accepted flagged uses; {len(errors)} problems")
    if a.write and not errors:
        out = pathlib.Path(a.write)
        out.mkdir(parents=True, exist_ok=True)
        for p in PRODUCTS:
            doc = cbom(p, assets, imports, flagged)
            (out / f"cbom-{p}.cdx.json").write_text(json.dumps(doc, indent=2) + "\n", encoding="utf-8")
            print(f"wrote {out / f'cbom-{p}.cdx.json'} ({len(doc['components'])} assets)")
    if errors and (a.check or a.write):
        sys.exit(1)


if __name__ == "__main__":
    main()
