#!/usr/bin/env python3
"""Tests for release signing (issue #71, PQC plan LS-Q-06).

Positive and negative controls for scripts/qms/release-sign.sh and
release-verify-signatures.sh, with throwaway keys made for each run (never
the real release keys). The hybrid ML-DSA-44+Ed25519 cases need an OpenSSH
with that key type (10.6); where it is missing they are skipped with the
reason, and CI runs this file in a pinned Arch Linux container that has it
(deploy/docker/Dockerfile.sigtest).

    python3 -m unittest scripts/qms/test_release_signing.py
"""
import os
import pathlib
import shutil
import subprocess
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
SIGN = ROOT / "scripts/qms/release-sign.sh"
VERIFY = ROOT / "scripts/qms/release-verify-signatures.sh"


def has_hybrid():
    try:
        out = subprocess.run(["ssh", "-Q", "key"], capture_output=True, text=True, check=False).stdout
    except FileNotFoundError:
        return False
    return "ssh-mldsa44-ed25519" in out.split()


HYBRID = has_hybrid()


def run(cmd, env, cwd=None, stdin=None):
    r = subprocess.run(cmd, env=env, cwd=cwd, capture_output=True, text=True, check=False, input=stdin)
    return r.returncode, r.stdout + r.stderr


def keygen(path, typ, comment):
    args = ["ssh-keygen", "-q", "-N", "", "-C", comment, "-f", str(path)]
    args += ["-t", "rsa", "-b", "3072"] if typ == "rsa" else ["-t", typ]
    subprocess.run(args, check=True)


def allowed_line(pub, opts='namespaces="git,file",valid-after="20261214",valid-before="20281214"'):
    typ, blob = pathlib.Path(pub).read_text().split()[:2]
    return f"release@librerws {opts} {typ} {blob}\n"


@unittest.skipUnless(HYBRID, "this OpenSSH lacks ssh-mldsa44-ed25519 (needs 10.6; CI runs Dockerfile.sigtest)")
class ReleaseSigning(unittest.TestCase):
    def setUp(self):
        self.tmp = pathlib.Path(tempfile.mkdtemp())
        self.keys = self.tmp / "keys"
        self.keys.mkdir()
        keygen(self.keys / "release-mldsa44-ed25519", "ssh-mldsa44-ed25519", "test hybrid")
        keygen(self.keys / "release-rsa3072", "rsa", "test rsa")
        self.allowed = self.tmp / "allowed_signers"
        self.allowed.write_text("# test\n" + allowed_line(self.keys / "release-mldsa44-ed25519.pub")
                                + allowed_line(self.keys / "release-rsa3072.pub"))
        self.env = dict(os.environ, LIBRE_RELEASE_KEY_DIR=str(self.keys),
                        LIBRE_RELEASE_ALLOWED_SIGNERS=str(self.allowed))
        self.env.pop("LIBRE_RELEASE_ASSUME_NO_HYBRID", None)
        self.sums = self.tmp / "SHA256SUMS"
        self.sums.write_text("0" * 64 + "  libre-thing-1.0.0.tar.gz\n")

    def tearDown(self):
        shutil.rmtree(self.tmp)

    def sign_sums(self):
        rc, out = run([str(SIGN), "sums", str(self.sums)], self.env)
        self.assertEqual(rc, 0, out)

    def verify_sums(self, env=None):
        return run([str(VERIFY), "sums", str(self.sums)], env or self.env)

    # --- SHA256SUMS

    def test_sums_good(self):
        self.sign_sums()
        for suffix in ("mldsa44-ed25519", "rsa3072"):
            self.assertTrue((self.tmp / f"SHA256SUMS.{suffix}.sig").is_file())
        rc, out = self.verify_sums()
        self.assertEqual(rc, 0, out)
        self.assertIn("GOOD RSA-3072 signature", out)
        self.assertIn("GOOD ML-DSA-44+Ed25519 signature", out)
        self.assertIn("MLDSA44-ED25519 key", out)

    def test_sums_tampered(self):
        self.sign_sums()
        self.sums.write_text(self.sums.read_text().replace("0" * 64, "1" * 64))
        rc, out = self.verify_sums()
        self.assertEqual(rc, 1, out)
        self.assertIn("BAD  RSA-3072 signature", out)
        self.assertIn("BAD  ML-DSA-44+Ed25519 signature", out)
        # The reason is the signature, not some later check.
        self.assertEqual(out.count("incorrect signature"), 2, out)
        self.assertNotIn("wrong key", out)

    def test_sums_one_signature_missing(self):
        self.sign_sums()
        for suffix, label in (("rsa3072", "RSA-3072"), ("mldsa44-ed25519", "ML-DSA-44+Ed25519")):
            sig = self.tmp / f"SHA256SUMS.{suffix}.sig"
            saved = sig.read_bytes()
            sig.unlink()
            rc, out = self.verify_sums()
            self.assertEqual(rc, 1, out)
            self.assertIn(f"BAD  {label} signature: signature file", out)
            sig.write_bytes(saved)

    def test_sums_one_key_cannot_stand_in_for_both(self):
        # Both files signed with the RSA key (good RSA signatures of the
        # right file, listed key): the hybrid one must still fail, or a
        # single classical key would stand in for the post-quantum one.
        self.sign_sums()
        rsa = (self.tmp / "SHA256SUMS.rsa3072.sig").read_bytes()
        (self.tmp / "SHA256SUMS.mldsa44-ed25519.sig").write_bytes(rsa)
        rc, out = self.verify_sums()
        self.assertEqual(rc, 1, out)
        self.assertIn("GOOD RSA-3072 signature", out)
        self.assertIn("BAD  ML-DSA-44+Ed25519 signature: made by the wrong key", out)
        # And the other way round.
        self.sign_sums()
        hyb = (self.tmp / "SHA256SUMS.mldsa44-ed25519.sig").read_bytes()
        (self.tmp / "SHA256SUMS.rsa3072.sig").write_bytes(hyb)
        rc, out = self.verify_sums()
        self.assertEqual(rc, 1, out)
        self.assertIn("BAD  RSA-3072 signature: made by the wrong key", out)

    def test_tag_signed_with_rsa_key_refused(self):
        r, g = self.repo()
        subprocess.run(g + ["-c", "gpg.format=ssh", "-c", f"user.signingkey={self.keys}/release-rsa3072.pub", "tag", "-s", "-m", "x", "v-rsa"], check=True)
        rc, out = run([str(VERIFY), "tag", "v-rsa"], self.env, cwd=r)
        self.assertEqual(rc, 1, out)

    def test_sums_unlisted_key(self):
        other = self.tmp / "other"
        other.mkdir()
        keygen(other / "release-mldsa44-ed25519", "ssh-mldsa44-ed25519", "intruder")
        keygen(other / "release-rsa3072", "rsa", "intruder")
        for k in ("release-mldsa44-ed25519", "release-rsa3072"):
            subprocess.run(["ssh-keygen", "-q", "-Y", "sign", "-f", str(other / k), "-n", "file", str(self.sums)], check=True)
            (self.tmp / "SHA256SUMS.sig").rename(self.tmp / f"SHA256SUMS.{k[8:]}.sig")
        rc, out = self.verify_sums()
        self.assertEqual(rc, 1, out)
        self.assertEqual(out.count("BAD "), 2, out)

    def test_sums_wrong_namespace(self):
        # A signature made for git (a tag) is not a signature of the file.
        for k in ("release-mldsa44-ed25519", "release-rsa3072"):
            subprocess.run(["ssh-keygen", "-q", "-Y", "sign", "-f", str(self.keys / k), "-n", "git", str(self.sums)], check=True)
            (self.tmp / "SHA256SUMS.sig").rename(self.tmp / f"SHA256SUMS.{k[8:]}.sig")
        rc, out = self.verify_sums()
        self.assertEqual(rc, 1, out)
        self.assertEqual(out.count("BAD "), 2, out)

    def test_sums_outside_validity(self):
        self.sign_sums()
        old = 'namespaces="git,file",valid-after="20200101",valid-before="20210101"'
        self.allowed.write_text(allowed_line(self.keys / "release-mldsa44-ed25519.pub", old)
                                + allowed_line(self.keys / "release-rsa3072.pub", old))
        rc, out = self.verify_sums()
        self.assertEqual(rc, 1, out)
        self.assertEqual(out.count("BAD "), 2, out)

    def test_sums_old_openssh_uses_rsa(self):
        self.sign_sums()
        env = dict(self.env, LIBRE_RELEASE_ASSUME_NO_HYBRID="1")
        rc, out = self.verify_sums(env)
        self.assertEqual(rc, 0, out)
        self.assertIn("GOOD RSA-3072 signature", out)
        self.assertIn("NOTE hybrid ML-DSA-44+Ed25519 signature not checked", out)
        # The fallback never skips the RSA check.
        self.sums.write_text("tampered\n")
        rc, out = self.verify_sums(env)
        self.assertEqual(rc, 1, out)

    def test_sign_refuses_unlisted_key(self):
        self.allowed.write_text(allowed_line(self.keys / "release-rsa3072.pub"))
        rc, out = run([str(SIGN), "sums", str(self.sums)], self.env)
        self.assertNotEqual(rc, 0, out)
        self.assertIn("is not in", out)
        self.assertFalse((self.tmp / "SHA256SUMS.mldsa44-ed25519.sig").exists())

    # --- tags

    def repo(self):
        r = self.tmp / "repo"
        subprocess.run(["git", "init", "-q", str(r)], check=True)
        g = ["git", "-C", str(r), "-c", "user.name=t", "-c", "user.email=t@example.test"]
        subprocess.run(g + ["commit", "-q", "--allow-empty", "-m", "one"], check=True)
        return r, g

    def test_tag_good_and_renamed(self):
        r, g = self.repo()
        msg = self.tmp / "msg"
        msg.write_text("Libre thing 1.0.0\n")
        env = dict(self.env, GIT_COMMITTER_NAME="t", GIT_COMMITTER_EMAIL="t@example.test")
        rc, out = run([str(SIGN), "tag", "v1.0.0", "HEAD", str(msg)], env, cwd=r)
        self.assertEqual(rc, 0, out)
        rc, out = run([str(VERIFY), "tag", "v1.0.0"], self.env, cwd=r)
        self.assertEqual(rc, 0, out)
        self.assertIn('GOOD tag v1.0.0', out)
        # The same signed object under another name is refused.
        obj = subprocess.run(g + ["rev-parse", "v1.0.0"], capture_output=True, text=True, check=True).stdout.strip()
        subprocess.run(g + ["update-ref", "refs/tags/v2.0.0", obj], check=True)
        rc, out = run([str(VERIFY), "tag", "v2.0.0"], self.env, cwd=r)
        self.assertEqual(rc, 1, out)
        self.assertIn('its object says "v1.0.0"', out)
        # An existing tag is never overwritten.
        rc, out = run([str(SIGN), "tag", "v1.0.0", "HEAD", str(msg)], env, cwd=r)
        self.assertNotEqual(rc, 0, out)
        self.assertIn("already exists", out)

    def test_tag_unsigned_or_unlisted(self):
        r, g = self.repo()
        subprocess.run(g + ["tag", "-a", "-m", "x", "v-unsigned"], check=True)
        rc, out = run([str(VERIFY), "tag", "v-unsigned"], self.env, cwd=r)
        self.assertEqual(rc, 1, out)
        subprocess.run(g + ["tag", "v-light"], check=True)
        rc, out = run([str(VERIFY), "tag", "v-light"], self.env, cwd=r)
        self.assertEqual(rc, 1, out)
        other = self.tmp / "intruder"
        keygen(other, "ssh-mldsa44-ed25519", "intruder")
        subprocess.run(g + ["-c", "gpg.format=ssh", "-c", f"user.signingkey={other}.pub", "tag", "-s", "-m", "x", "v-intruder"], check=True)
        rc, out = run([str(VERIFY), "tag", "v-intruder"], self.env, cwd=r)
        self.assertEqual(rc, 1, out)

    def test_tag_old_openssh_cannot_check(self):
        r, g = self.repo()
        msg = self.tmp / "msg"
        msg.write_text("x\n")
        env = dict(self.env, GIT_COMMITTER_NAME="t", GIT_COMMITTER_EMAIL="t@example.test")
        self.assertEqual(run([str(SIGN), "tag", "v1", "HEAD", str(msg)], env, cwd=r)[0], 0)
        rc, out = run([str(VERIFY), "tag", "v1"], dict(self.env, LIBRE_RELEASE_ASSUME_NO_HYBRID="1"), cwd=r)
        self.assertEqual(rc, 2, out)
        self.assertIn("CANNOT CHECK", out)


class RepositoryKeys(unittest.TestCase):
    """The committed allowed_signers file holds exactly the two keys of
    card L7a, with their recorded fingerprints (no hybrid support needed)."""

    def test_allowed_signers_matches_published_keys(self):
        d = ROOT / "docs/qms/release-signing"
        lines = [l for l in (d / "allowed_signers").read_text().splitlines() if l and not l.startswith("#")]
        self.assertEqual(len(lines), 2)
        want = {
            "release-mldsa44-ed25519.pub": "SHA256:ppVmX+7TkhzJSYGrykdXMa5nRHiRrI9nXrP+qEGibhE",
            "release-rsa3072.pub": "SHA256:3WES4pGhYZdIp/jn/LwXaoH1JQKRs3bN4qjeViUnZic",
        }
        for name, fp in want.items():
            typ, blob = (d / name).read_text().split()[:2]
            self.assertTrue(any(l.endswith(f" {typ} {blob}") for l in lines), name)
            self.assertTrue(all(l.startswith('release@librerws namespaces="git,file",valid-after="20261214",valid-before="20281214" ') for l in lines))
            if typ == "ssh-rsa" or HYBRID:  # ssh-keygen -l needs the key type
                out = subprocess.run(["ssh-keygen", "-l", "-f", str(d / name)], capture_output=True, text=True, check=True).stdout
                self.assertIn(fp, out)


if __name__ == "__main__":
    unittest.main()
