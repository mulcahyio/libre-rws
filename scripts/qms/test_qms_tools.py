#!/usr/bin/env python3
"""Validation tests for the QMS scripts in scripts/qms (SOP-DEV-QMS-0011).

Each script is copied into a temporary repository with fixture documents
and run as a subprocess, so the tests exercise the real command-line
behaviour (exit status and messages) without touching this repository.

    python3 -m unittest scripts/qms/test_qms_tools.py -v
"""
import pathlib
import re
import shutil
import subprocess
import sys
import tempfile
import textwrap
import unittest

HERE = pathlib.Path(__file__).resolve().parent
REPO = HERE.parents[1]


class Repo:
    """A throwaway repository with the scripts copied in."""

    def __init__(self):
        self.dir = pathlib.Path(tempfile.mkdtemp(prefix="qms-tools-"))
        (self.dir / "scripts" / "qms").mkdir(parents=True)
        for s in ("trace.py", "needs.py", "mdlinks.py", "soup.py", "cbom.py"):
            shutil.copy(HERE / s, self.dir / "scripts" / "qms" / s)

    def write(self, rel: str, text: str) -> None:
        p = self.dir / rel
        p.parent.mkdir(parents=True, exist_ok=True)
        p.write_text(textwrap.dedent(text).lstrip("\n"), encoding="utf-8")

    def run(self, script: str, *args: str):
        r = subprocess.run([sys.executable, str(self.dir / "scripts" / "qms" / script), *args],
                           capture_output=True, text=True, cwd=self.dir)
        return r.returncode, r.stdout + r.stderr

    def close(self):
        shutil.rmtree(self.dir, ignore_errors=True)


SRS = """
| ID | Requirement | Status | Risk control for |
|---|---|---|---|
| DCM-SRS-001 | Echo. | Active | |
| DCM-SRS-002 | Store. | Active | HAZ-001 |
| DCM-SRS-003 | Future thing. | Draft | |
| DCM-SRS-004 | ~~Old~~ replaced. | Retired | |
"""


class TraceTests(unittest.TestCase):
    def setUp(self):
        self.r = Repo()
        self.r.write("docs/dhf/libredcm/SRS.md", SRS)

    def tearDown(self):
        self.r.close()

    def test_all_active_verified_passes(self):
        self.r.write("a/x_test.go", """
            // Verifies: DCM-SRS-001, DCM-SRS-002
            func TestX(t *testing.T) {}
        """)
        rc, out = self.r.run("trace.py", "--check")
        self.assertEqual(rc, 0, out)
        self.assertIn("Active without verification: 0", out)

    def test_untested_active_fails(self):
        self.r.write("a/x_test.go", """
            // Verifies: DCM-SRS-001
            func TestX(t *testing.T) {}
        """)
        rc, out = self.r.run("trace.py", "--check")
        self.assertEqual(rc, 1)
        self.assertIn("untested: DCM-SRS-002", out)

    def test_unknown_and_retired_ids_fail(self):
        self.r.write("a/x_test.go", """
            // Verifies: DCM-SRS-001, DCM-SRS-002, DCM-SRS-099, DCM-SRS-004
            func TestX(t *testing.T) {}
        """)
        rc, out = self.r.run("trace.py", "--check")
        self.assertEqual(rc, 1)
        self.assertIn("unknown ID in tests: DCM-SRS-099", out)
        self.assertIn("retired ID still referenced: DCM-SRS-004", out)

    def test_tag_must_be_directly_above_test(self):
        self.r.write("a/x_test.go", """
            // Verifies: DCM-SRS-001, DCM-SRS-002
            var helper = 1

            func TestX(t *testing.T) {}
        """)
        rc, out = self.r.run("trace.py", "--check")
        self.assertEqual(rc, 1, out)
        self.assertIn("untested: DCM-SRS-001", out)

    def test_fuzz_targets_and_manual_evidence_count(self):
        self.r.write("a/x_test.go", """
            // Verifies: DCM-SRS-001
            func FuzzX(f *testing.F) {}
        """)
        self.r.write("docs/dhf/libredcm/manual-verification.md", """
            - DCM-SRS-002: DCMTK run on the release build
        """)
        rc, out = self.r.run("trace.py", "--check", "--write")
        self.assertEqual(rc, 0, out)
        matrix = (self.r.dir / "docs/dhf/libredcm/generated/trace-matrix.md").read_text()
        self.assertIn("a/x_test.go:FuzzX", matrix)
        self.assertIn("manual: DCMTK run on the release build", matrix)
        self.assertIn("| DCM-SRS-003 | Draft | **NOT VERIFIED** |", matrix)


class NeedsTests(unittest.TestCase):
    def setUp(self):
        self.r = Repo()
        self.r.write("docs/dhf/libredcm/SRS.md", SRS)

    def tearDown(self):
        self.r.close()

    def needs(self, cell1: str, cell2: str):
        self.r.write("docs/dhf/libredcm/intended-use.md", f"""
            | ID | Need | User | SRS requirements |
            |---|---|---|---|
            | UN-01 | a | U1 | {cell1} |
            | UN-02 | b | U1 | {cell2} |
        """)
        return self.r.run("needs.py")

    def test_all_traced_with_shorthand(self):
        rc, out = self.needs("DCM-SRS-001, -002", "DCM-SRS-003")
        self.assertEqual(rc, 0, out)

    def test_unserved_requirement_fails(self):
        rc, out = self.needs("DCM-SRS-001", "DCM-SRS-003")
        self.assertEqual(rc, 1)
        self.assertIn("not traced to a user need: DCM-SRS-002", out)

    def test_retired_or_unknown_citation_fails(self):
        rc, out = self.needs("DCM-SRS-001, -002, -004", "DCM-SRS-003, DCM-SRS-077")
        self.assertEqual(rc, 1)
        self.assertIn("cited but unknown or retired: DCM-SRS-004", out)
        self.assertIn("cited but unknown or retired: DCM-SRS-077", out)


class MdLinksTests(unittest.TestCase):
    def setUp(self):
        self.r = Repo()
        self.r.write("docs/b.md", "# Target heading\n\ntext\n")

    def tearDown(self):
        self.r.close()

    def test_good_links_pass(self):
        self.r.write("docs/a.md", "[b](b.md) [h](b.md#target-heading) [w](https://example.com) [s](#top)\n\n# Top\n")
        rc, out = self.r.run("mdlinks.py", str(self.r.dir))
        self.assertEqual(rc, 0, out)

    def test_missing_file_and_anchor_fail(self):
        self.r.write("docs/a.md", "[x](nope.md) [y](b.md#no-such)\n")
        rc, out = self.r.run("mdlinks.py", str(self.r.dir))
        self.assertEqual(rc, 1)
        self.assertIn("missing nope.md", out)
        self.assertIn("missing anchor b.md#no-such", out)

    def test_links_in_code_blocks_ignored(self):
        self.r.write("docs/a.md", "```\n[x](nope.md)\n```\n")
        rc, out = self.r.run("mdlinks.py", str(self.r.dir))
        self.assertEqual(rc, 0, out)


class SoupTests(unittest.TestCase):
    """soup.py must reproduce the committed soup.md exactly (evaluation
    columns preserved) and report new direct dependencies as TODO."""

    def setUp(self):
        self.r = Repo()
        shutil.copy(REPO / "go.mod", self.r.dir / "go.mod")
        for rel in ("docs/dhf/libredcm/soup.md", "docs/dhf/libredcm/generated/sbom.cdx.json"):
            (self.r.dir / rel).parent.mkdir(parents=True, exist_ok=True)
            shutil.copy(REPO / rel, self.r.dir / rel)

    def tearDown(self):
        self.r.close()

    def test_regeneration_is_identical(self):
        before = (REPO / "docs/dhf/libredcm/soup.md").read_text()
        rc, out = self.r.run("soup.py")
        self.assertEqual(rc, 0, out)
        after = (self.r.dir / "docs/dhf/libredcm/soup.md").read_text()
        self.assertEqual(before, after, "soup.py changed the committed soup.md; run it and commit the result")
        self.assertIn("0 direct without evaluation", out)

    def test_new_dependency_is_flagged(self):
        gm = self.r.dir / "go.mod"
        gm.write_text(gm.read_text().replace("require (\n", "require (\n\texample.com/newdep v1.2.3\n", 1))
        rc, out = self.r.run("soup.py")
        self.assertEqual(rc, 0, out)
        self.assertIn("1 direct without evaluation", out)
        self.assertIn("| `example.com/newdep` | v1.2.3 |", (self.r.dir / "docs/dhf/libredcm/soup.md").read_text())


class DcsTests(unittest.TestCase):
    """dcs.py must pass on the real statement and code, and fail on every kind
    of disagreement (positive controls) and on missing or garbage inputs
    (failure injection), never pass."""

    FILES = (
        "docs/dhf/libredcm/dicom-conformance-statement.md",
        "third_party/gonetdicom/ae/storage_sop_classes.go",
        "third_party/gonetdicom/ae/scp.go",
        "modules/dicom/internal/gateway/gateway.go",
        "modules/dicom/internal/gateway/query.go",
        "modules/dicom/internal/dcm/dcm.go",
        "modules/dicom/internal/index/index.go",
    )
    DOC = "docs/dhf/libredcm/dicom-conformance-statement.md"

    def setUp(self):
        self.r = Repo()
        shutil.copy(HERE / "dcs.py", self.r.dir / "scripts" / "qms" / "dcs.py")
        for rel in self.FILES:
            (self.r.dir / rel).parent.mkdir(parents=True, exist_ok=True)
            shutil.copy(REPO / rel, self.r.dir / rel)

    def tearDown(self):
        self.r.close()

    def edit(self, rel, old, new):
        p = self.r.dir / rel
        text = p.read_text(encoding="utf-8")
        self.assertIn(old, text, f"fixture text not found in {rel}")
        p.write_text(text.replace(old, new, 1), encoding="utf-8")

    def fails_with(self, *msgs):
        rc, out = self.r.run("dcs.py", str(self.r.dir))
        self.assertEqual(rc, 1, out)
        for m in msgs:
            self.assertIn(m, out)

    def test_real_statement_passes(self):
        rc, out = self.r.run("dcs.py", str(self.r.dir))
        self.assertEqual(rc, 0, out)
        self.assertIn("0 problems", out)
        self.assertRegex(out, r"storage \d{3}")

    def test_storage_class_removed_from_document(self):
        self.edit(self.DOC, "| CT Image Storage | `CTImageStorage` | `1.2.840.10008.5.1.4.1.1.2` | U; LL; L | Y | Y | Y |\n", "")
        self.fails_with("Storage SOP classes: in the code but not in the document: CTImageStorage")

    def test_storage_class_added_to_code(self):
        self.edit("third_party/gonetdicom/ae/storage_sop_classes.go",
                  "\tuid.CTImageStorage,\n", "\tuid.CTImageStorage,\n\tuid.MadeUpStorage,\n")
        self.fails_with("in the code but not in the document: MadeUpStorage")

    def test_transfer_syntax_removed_from_code(self):
        self.edit("modules/dicom/internal/dcm/dcm.go", '\t"1.2.840.10008.1.2.5",     // RLE Lossless\n', "")
        self.fails_with("Transfer syntaxes: in the document but not in the code: 1.2.840.10008.1.2.5")

    def test_query_key_matching_type_changed(self):
        self.edit("modules/dicom/internal/gateway/query.go",
                  '"AccessionNumber":                {"st.accession_number", kString}',
                  '"AccessionNumber":                {"st.accession_number", kExact}')
        self.fails_with("C-FIND STUDY AccessionNumber: matching type")

    def test_query_level_column_dropped(self):
        self.edit("modules/dicom/internal/gateway/query.go", '"InstanceNumber"', '"InstanceNumberX"')
        self.fails_with("C-FIND keys at IMAGE level")

    def test_qr_class_removed_from_server_config(self):
        self.edit("modules/dicom/internal/gateway/gateway.go",
                  "\t\tae.StudyRootQueryRetrieveInformationModelGet,\n", "")
        self.fails_with("Verification and Query/Retrieve SOP classes")

    def test_setting_added_to_code(self):
        self.edit("modules/dicom/internal/gateway/gateway.go",
                  '`yaml:"audit_log_off" env:"LIBRE_DCM_AUDIT_LOG_OFF"`',
                  '`yaml:"audit_log_off" env:"LIBRE_DCM_AUDIT_LOG_OFF"`\n\tNewThing bool `yaml:"new_thing" env:"LIBRE_DCM_NEW_THING"`')
        self.fails_with("Configuration settings")

    def test_required_section_and_draft_mark(self):
        self.edit(self.DOC, "## 8 Security\n", "## 8 Safety\n")
        self.edit(self.DOC, "DRAFT for approval", "Approved")
        self.fails_with("required section missing: 8 Security", "not marked 'DRAFT for approval'")

    def test_generated_block_missing(self):
        self.edit(self.DOC, "<!-- dcs:begin transfer-syntaxes -->", "<!-- dcs:begin transfer-syntax -->")
        self.fails_with("generated table missing: transfer-syntaxes")

    def test_missing_source_fails(self):
        (self.r.dir / "modules/dicom/internal/dcm/dcm.go").unlink()
        self.fails_with("source file missing: modules/dicom/internal/dcm/dcm.go")

    def test_garbage_document_fails(self):
        (self.r.dir / self.DOC).write_text("\x00\x01 not a statement\n", encoding="utf-8")
        self.fails_with("generated table missing: storage-sop-classes")

    def test_missing_document_fails(self):
        (self.r.dir / self.DOC).unlink()
        rc, out = self.r.run("dcs.py", str(self.r.dir))
        self.assertEqual(rc, 1, out)


CBOM_INVENTORY = """
## Assets

| Asset | Products | Name | Type | Primitive | Functions | NIST QL | Status | Purpose |
|---|---|---|---|---|---|---|---|---|
| A01 | libredcm | TLS 1.3 | protocol | other | other | 0 | approved | DICOM TLS |
| A02 | libredcm | ECDSA P-384 with SHA-384 | algorithm | signature | keygen, sign | 0 | approved | certificates |
| A03 | libredvt | ECDSA P-256 (test peer) | algorithm | signature | keygen | 0 | flagged-accepted | positive control |
| A04 | libredvt | SHA-256 | algorithm | hash | digest | 2 | approved | integrity |

## Imports

| Package | Crypto imports | Assets |
|---|---|---|
| `modules/dicom/gw` | crypto/ecdsa, crypto/elliptic, crypto/tls | A01, A02 |
| `modules/dvt/peer` | crypto/ecdsa, crypto/elliptic | A03 |
| `modules/dvt/worker` | hashlib, openssl-cli | A04 |

## Flagged uses

| File | Use | Asset | Reason |
|---|---|---|---|
| `modules/dvt/peer/peer.go` | P-256 | A03 | positive control |
"""

CBOM_GW = """
package gw

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"  // replaced below
	"crypto/tls"
)

// elliptic.P256() in a comment is not a use.
var _ = tls.Config{CurvePreferences: []tls.CurveID{tls.X25519MLKEM768, tls.CurveP384}}

func key() (*ecdsa.PrivateKey, error) { return ecdsa.GenerateKey(elliptic.P384(), nil) }
"""

CBOM_PEER = """
package peer

import (
	"crypto/ecdsa"
	"crypto/elliptic"
)

func key() (*ecdsa.PrivateKey, error) { return ecdsa.GenerateKey(elliptic.P256(), nil) }
"""

CBOM_WORKER = """
import hashlib
OPENSSL_BIN = "/usr/bin/openssl"
# hashlib.sha1 in a comment is not a use
digest = hashlib.sha256(b"x").hexdigest()
"""


class CbomTests(unittest.TestCase):
    """scripts/qms/cbom.py (card L1, issue #79): positive controls."""

    def setUp(self):
        self.r = Repo()
        self.r.write("docs/qms/cryptography-inventory.md", CBOM_INVENTORY)
        self.r.write("modules/dicom/gw/gw.go", CBOM_GW.replace('\t"crypto/rand"  // replaced below\n', ""))
        self.r.write("modules/dvt/peer/peer.go", CBOM_PEER)
        self.r.write("modules/dvt/worker/w.py", CBOM_WORKER)

    def tearDown(self):
        self.r.close()

    def check(self, want_rc, *want):
        rc, out = self.r.run("cbom.py", "--check")
        self.assertEqual(rc, want_rc, out)
        for w in want:
            self.assertIn(w, out)
        return out

    def test_clean_inventory_passes_and_writes_identical_cyclonedx_16(self):
        self.check(0, "4 assets, 3 packages with crypto imports, 1 accepted flagged uses; 0 problems")
        outs = []
        for d in ("o1", "o2"):
            rc, out = self.r.run("cbom.py", "--check", "--write", d)
            self.assertEqual(rc, 0, out)
            outs.append({p: (self.r.dir / d / f"cbom-{p}.cdx.json").read_text()
                         for p in ("libredcm", "librewt", "libredvt", "librekey")})
        self.assertEqual(outs[0], outs[1])
        import json
        dcm = json.loads(outs[0]["libredcm"])
        self.assertEqual((dcm["bomFormat"], dcm["specVersion"]), ("CycloneDX", "1.6"))
        self.assertEqual([c["name"] for c in dcm["components"]], ["TLS 1.3", "ECDSA P-384 with SHA-384"])
        self.assertEqual(dcm["components"][0]["cryptoProperties"],
                         {"assetType": "protocol", "protocolProperties": {"type": "tls", "version": "1.3"}})
        self.assertEqual(dcm["components"][1]["type"], "cryptographic-asset")
        self.assertEqual(json.loads(outs[0]["libredvt"])["components"][1]["cryptoProperties"]["algorithmProperties"],
                         {"primitive": "hash", "cryptoFunctions": ["digest"], "nistQuantumSecurityLevel": 2})

    def test_new_flagged_use_fails_with_file_and_line(self):
        for code, use in (("elliptic.P256()", "P-256"), ("tls.X25519", "X25519"), ("ed25519.Sign(k, m)", "Ed25519"),
                          ("rsa.GenerateKey(rand.Reader, 2048)", "RSA<3072"), ("sha1.Sum(b)", "SHA-1"),
                          ("md5.Sum(b)", "MD5"), ("tls.VersionTLS11", "TLS<1.2"), ('"secp256r1"', "P-256"),
                          ('"x25519:secp384r1"', "X25519")):
            with self.subTest(code=code):
                self.r.write("modules/dicom/gw/gw.go", CBOM_GW.replace('\t"crypto/rand"  // replaced below\n', "")
                             + f"\nvar _ = {code}\n")
                self.check(1, f"modules/dicom/gw/gw.go:14: flagged use {use} not in the inventory")

    def test_allowed_forms_pass(self):
        self.r.write("modules/dicom/gw/gw.go", CBOM_GW.replace('\t"crypto/rand"  // replaced below\n', "")
                     + '\nvar _ = rsa.GenerateKey(rand.Reader, 3072)\nvar _ = "X25519MLKEM768:SecP384r1MLKEM1024"\n')
        self.check(0)

    def test_test_files_are_not_scanned(self):
        self.r.write("modules/dicom/gw/gw_test.go", 'package gw\nimport "crypto/md5"\nvar _ = md5.Sum(nil)\n')
        self.check(0)

    def test_undeclared_crypto_import_fails(self):
        self.r.write("modules/dicom/gw/gw.go", CBOM_GW.replace("  // replaced below", ""))
        self.check(1, "modules/dicom/gw: crypto imports differ from the inventory; new: crypto/rand")
        self.r.write("modules/wt/x/x.go", 'package x\nimport "golang.org/x/crypto/argon2"\nvar _ = argon2.IDKey\n')
        self.check(1, "modules/wt/x: crypto imports golang.org/x/crypto/argon2 not in the inventory")

    def test_stale_rows_fail(self):
        self.r.write("modules/dvt/peer/peer.go", CBOM_PEER.replace("P256", "P384"))
        self.check(1, "Flagged-uses row modules/dvt/peer/peer.go P-256: stale")
        (self.r.dir / "modules/dvt/peer/peer.go").unlink()
        self.check(1, "Imports row for modules/dvt/peer: stale")

    def test_flagged_use_needs_a_flagged_accepted_asset(self):
        inv = CBOM_INVENTORY.replace("| P-256 | A03 |", "| P-256 | A02 |")
        self.r.write("docs/qms/cryptography-inventory.md", inv)
        self.check(1, "asset A02 has status approved, want flagged-accepted")

    def test_asset_products_must_match_where_it_is_used(self):
        inv = CBOM_INVENTORY.replace("| A03 | libredvt |", "| A03 | libredcm |")
        self.r.write("docs/qms/cryptography-inventory.md", inv)
        self.check(1, "asset A03: Products libredcm, but its rows are in libredvt")

    def test_python_worker_flagged_use_and_imports(self):
        self.r.write("modules/dvt/worker/w.py", CBOM_WORKER + 'old = hashlib.sha1(b"x")\n')
        self.check(1, "modules/dvt/worker/w.py:5: flagged use SHA-1 not in the inventory")
        self.r.write("modules/dvt/worker/w.py", CBOM_WORKER.replace('OPENSSL_BIN = "/usr/bin/openssl"\n', ""))
        self.check(1, "modules/dvt/worker: crypto imports differ from the inventory; no longer imported: openssl-cli")

    def test_write_refused_when_check_fails(self):
        self.r.write("modules/dvt/peer/peer.go", CBOM_PEER + "\nvar _ = md5.Sum(nil)\n")
        rc, out = self.r.run("cbom.py", "--write", "o")
        self.assertEqual(rc, 1, out)
        self.assertFalse((self.r.dir / "o").exists())


class QuietBuildTests(unittest.TestCase):
    """A quiet build hides which test failed (LibreDVT 0.4.0-rc.3, finding F1)."""

    QUIET = re.compile(r"docker build\b[^\n|;&]*\s(-q|--quiet)\b")

    def bad(self, text):
        # Dockerfile.sigtest runs no tests while it is built.
        return [m[0] for m in self.QUIET.finditer(text) if "Dockerfile.sigtest" not in text[m.start():text.find("\n", m.start())]]

    def test_check_sees_a_quiet_build(self):
        self.assertTrue(self.bad("docker build -q -f deploy/docker/Dockerfile.dvt .\n"))
        self.assertTrue(self.bad("docker build -f deploy/docker/Dockerfile.dvt --quiet .\n"))
        self.assertFalse(self.bad("docker build --progress plain -f deploy/docker/Dockerfile.dvt .\n"))

    def test_no_quiet_build_in_live_scripts(self):
        files = [f for d in ("scripts", ".github/workflows") for f in (REPO / d).rglob("*") if f.suffix in (".sh", ".yml", ".yaml")]
        self.assertTrue(files)
        self.assertEqual([], [(str(f.relative_to(REPO)), b) for f in files for b in self.bad(f.read_text(encoding="utf-8"))])


if __name__ == "__main__":
    unittest.main()
