"""Tests with a local stand-in for the three services. Run: python3 test_design_review.py"""
import http.server
import json
import os
import pathlib
import re
import subprocess
import sys
import tempfile
import threading
import unittest

TOOL = pathlib.Path(__file__).with_name("design_review.py")
ACTION = "Write the missing test"


class Fake(http.server.BaseHTTPRequestHandler):
    seen, mode = [], {}

    def log_message(self, *a):
        pass

    def do_POST(self):
        body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        who = self.path.split("/")[1]
        text = json.dumps(body)
        Fake.seen.append((who, self.path, dict(self.headers), body))
        if Fake.mode.get(who) == "down":
            self.send_response(401)
            self.end_headers()
            return self.wfile.write(b'{"error":"no key"}')
        if who == "openai":
            system, prompt = body["instructions"], body["input"]
        else:
            system, prompt = body["messages"][0]["content"], body["messages"][1]["content"]
        if "You work alone" in system:
            out = {"checklist": [{"id": i, "result": "met", "evidence": "a.md", "comment": "ok"} for i in re.findall(r"^- ([RDL]\d): ", prompt, re.M)],
                   "findings": [{"title": f"Gap seen by {who}", "where": "a.md", "problem": "No test <b>here</b> | really", "evidence": "line 1",
                                 "severity": "major" if who != "xai" else "minor", "proposed_action": ACTION}],
                   "missing_material": [], "recommendation": "approve_with_actions", "rationale": "Because.", "limits": "Text only."}
            if Fake.mode.get(who) == "garbled" and "could not be read" not in prompt:
                out = {"findings": []}
        elif "same_issue" in system:
            n = int(re.search(r"# Voting round (\d)", prompt)[1])
            out = {"votes": [], "recommendation": "approve_with_actions", "rationale": "Still."}
            for g in re.findall(r"^## (G\d+)$", prompt, re.M):
                stubborn = Fake.mode.get(who) == "stubborn"
                out["votes"].append({"group": g, "valid": "no" if stubborn else "yes", "same_issue": True, "action": "1", "reason": f"{who} says so",
                                     "severity": "minor" if who == "xai" and n == 1 else "major"})
        else:
            out = {"accurate": True, "corrections": []}
        t = "```json\n" + json.dumps(out) + "\n```"
        reply = {"gemini": {"id": "r1", "model": "g-1", "choices": [{"message": {"content": t}}]},
                 "openai": {"id": "r2", "model": "o-1", "output": [{"type": "reasoning"}, {"type": "message", "content": [{"type": "output_text", "text": t}]}]},
                 "xai": {"id": "r3", "model": "x-1", "choices": [{"message": {"content": t}}]}}[who]
        self.send_response(200)
        self.end_headers()
        self.wfile.write(json.dumps(reply).encode())


class Review(unittest.TestCase):
    def setUp(self):
        Fake.seen, Fake.mode = [], {}
        t = tempfile.TemporaryDirectory()
        self.addCleanup(t.cleanup)
        self.t = pathlib.Path(t.name)
        self.srv = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Fake)
        threading.Thread(target=self.srv.serve_forever, daemon=True).start()
        self.addCleanup(self.srv.server_close)
        self.addCleanup(self.srv.shutdown)
        self.env = {**os.environ, "HOME": str(self.t)}
        self.cfg = {"reviewers": [{"name": n, "vendor": "Test " + n, "api": n, "model": "m", "base_url": f"http://127.0.0.1:{self.srv.server_port}/{n}"}
                                  for n in ("gemini", "openai", "xai")]}
        repo = self.t / "repo"
        repo.mkdir()
        self.git = lambda *a: subprocess.run(["git", "-C", repo, "-c", "user.name=t", "-c", "user.email=t@example.invalid", *a], check=True, capture_output=True)
        self.git("init", "-q")
        (repo / "a.md").write_text("COMMITTED TEXT\nsecond line, someone@example.org\n")
        self.git("add", ".")
        self.git("commit", "-qm", "x")
        (repo / "a.md").write_text("WORKING COPY\n")
        self.man = {"title": "Test", "review_types": ["DR-1"], "design": "Demo 1", "module": "Demo",
                    "people": [{"name": "Test Person", "role": "QA approver"}],
                    "items": [{"path": "a.md", "covers": ["intended_use", "requirements"]}], "not_supplied": {"risk_analysis": "none in the demo"}}

    def run_tool(self, *a, ok=True):
        (self.t / "cfg.json").write_text(json.dumps(self.cfg))
        (self.t / "man.json").write_text(json.dumps(self.man))
        args = [str(self.t / "cfg.json") if x == "CFG" else x for x in a]
        args.insert(1, str(self.t / "d"))
        p = subprocess.run([sys.executable, TOOL, *args], capture_output=True, text=True, env=self.env)
        self.assertEqual(p.returncode == 0, ok, p.stdout + p.stderr)
        return p.stdout + p.stderr

    def packet(self, ok=True):
        return self.run_tool("packet", "--repo", str(self.t / "repo"), "--commit", "HEAD", "--manifest", str(self.t / "man.json"), ok=ok)

    def to_votes(self):
        self.packet()
        self.run_tool("review", "CFG")
        self.run_tool("merge")

    def finish(self):
        (self.t / "d" / "summary.md").write_text("The panel agreed on G1.")
        self.run_tool("confirm", "CFG")
        self.run_tool("record")
        return (self.t / "d" / "record.md").read_text(), (self.t / "d" / "record.html").read_text()

    def test_whole_review(self):
        self.to_votes()
        (self.t / "d" / "groups.json").write_text('{"G1": ["F1", "F2", "F3"]}')
        self.assertIn("G1: open", self.run_tool("vote", "CFG"))
        self.assertIn("G1: agreed, major, round 2, action agreed", self.run_tool("vote", "CFG"))
        md, page = self.finish()
        for want in ("TEST RUN, NOT A REVIEW. Internal Design Review: Test", "INTERNAL DOCUMENT", "not the External Design Review", "SHA-256", "No human independent reviewer took part", "Claude (Anthropic) | Coordinator", "[ ] Approved", ACTION, "Test Person | QA approver |  |  |"):
            self.assertIn(want, md)
        self.assertNotIn("<b>here</b>", page)
        first = [json.dumps(b) for _, _, _, b in Fake.seen[:3]]
        self.assertTrue(all("COMMITTED TEXT" in b and "WORKING COPY" not in b for b in first))
        self.assertFalse(any("someone@" in b for b in first))
        self.assertIn("E-mail addresses were removed", md)
        self.assertEqual(len({w for w, *_ in Fake.seen[:3]}), 3)
        for _, _, h, b in Fake.seen:
            self.assertNotIn("Test Person", json.dumps(b))
        prompts = [json.dumps(b) for _, _, _, b in Fake.seen[3:6]]
        self.assertTrue(all("Reviewer A" in p and "Test gemini" not in p for p in prompts))
        heads = {w: {k.lower(): v for k, v in h.items()} for w, _, h, _ in Fake.seen}
        self.assertTrue(all(h["authorization"].startswith("Bearer ") for h in heads.values()))

    def test_disagreement_is_kept_and_rounds_end(self):
        Fake.mode = {"xai": "stubborn"}
        self.to_votes()
        for _ in range(3):
            self.run_tool("vote", "CFG")
        self.assertIn("3 rounds are done", self.run_tool("vote", "CFG", ok=False))
        md, _ = self.finish()
        self.assertIn("Not agreed", md)
        self.assertIn("xai says so", md)

    def test_missing_reviewer_stops_and_resumes(self):
        Fake.mode = {"xai": "down"}
        self.packet()
        self.assertIn("panel is incomplete", self.run_tool("review", "CFG", ok=False))
        self.run_tool("merge", ok=False)
        Fake.mode, before = {}, len(Fake.seen)
        self.run_tool("review", "CFG")
        self.assertEqual([w for w, *_ in Fake.seen[before:]], ["xai"])

    def test_unreadable_answer_is_asked_again(self):
        Fake.mode = {"openai": "garbled"}
        self.packet()
        self.run_tool("review", "CFG")
        self.assertEqual(json.loads((self.t / "d/round1/openai.json").read_text())["attempts"], 2)

    def test_no_finding_can_be_dropped(self):
        self.to_votes()
        (self.t / "d" / "groups.json").write_text('{"G1": ["F1", "F2"]}')
        self.assertIn("no finding may be dropped", self.run_tool("vote", "CFG", ok=False))

    def test_votes_dont_carry_over_to_a_changed_group(self):
        self.to_votes()
        self.run_tool("vote", "CFG")
        self.run_tool("vote", "CFG")
        (self.t / "d" / "groups.json").write_text('{"G1": ["F1", "F2"], "G3": ["F3"]}')
        (self.t / "d" / "summary.md").write_text("G1.")
        self.assertIn("G1", self.run_tool("vote", "CFG"))
        self.assertEqual(json.loads((self.t / "d/consensus.json").read_text())["groups"]["G1"]["round"], 3)

    def test_packet_guards(self):
        del self.man["not_supplied"]
        self.assertIn("risk_analysis", self.packet(ok=False))
        self.man["not_supplied"] = {"risk_analysis": "x"}
        (self.t / "repo" / "a.md").write_text("ghp_" + "a" * 36)
        self.git("commit", "-qam", "y")
        self.assertIn("key or token", self.packet(ok=False))

    def test_evidence_beside_a_supplied_file_needs_a_reason(self):
        e = self.t / "repo" / "docs" / "evidence" / "rc1"
        (e / "system").mkdir(parents=True)
        (e / "README.md").write_text("Summary\n")
        (e / "system" / "wire.log").write_text("raw\n")
        self.git("add", "docs")
        self.git("commit", "-qm", "evidence")
        self.man["items"].append({"path": "docs/evidence/rc1/README.md", "covers": []})
        self.assertIn("docs/evidence/rc1/system/wire.log", self.packet(ok=False))
        self.man["left_out"] = {"docs/evidence/rc1/system/*": " "}
        self.assertIn("neither supplied nor explained", self.packet(ok=False))
        self.man["left_out"] = {"docs/evidence/rc1/system/*": "too long", "docs/evidence/rc9/*": "typo"}
        self.assertIn("matches no file", self.packet(ok=False))
        self.man["left_out"] = {"docs/evidence/rc1/*": "too long"}
        self.assertIn("file that is supplied", self.packet(ok=False))
        self.man["left_out"] = {"docs/evidence/rc1/system/*": "too long"}
        self.to_votes()
        self.assertIn("- docs/evidence/rc1/system/*: too long", (self.t / "d" / "packet.md").read_text())
        self.run_tool("vote", "CFG")
        self.run_tool("vote", "CFG")
        self.assertIn("| docs/evidence/rc1/system/* | too long |", self.finish()[0])

    def test_claude_is_no_reviewer(self):
        self.cfg["reviewers"][0]["model"] = "anthropic/claude-x"
        self.packet()
        self.assertIn("cannot be a reviewer", self.run_tool("review", "CFG", ok=False))

    def hermes(self, script):
        b = self.t / "bin"
        b.mkdir()
        (b / "hermes").write_text(f"#!{sys.executable}\n" + script)
        (b / "hermes").chmod(0o755)
        self.env["PATH"] = f"{b}:{self.env['PATH']}"
        self.cfg["reviewers"][1] = {"name": "chatgpt", "vendor": "Test ChatGPT", "api": "hermes", "provider": "openai-codex", "model": "m"}

    def test_hermes_sign_ins(self):
        # The stand-in passes the question on to the fake service, as Hermes does.
        self.hermes(f"""import json, sys, urllib.request
a = sys.argv
assert "--ignore-user-config" in a and a[a.index("--provider") + 1] == "openai-codex" and a[a.index("-t") + 1] == ""
q = open(a[a.index("--query-file") + 1]).read()
body = json.dumps({{"messages": [{{"content": q}}, {{"content": q}}]}}).encode()
r = json.load(urllib.request.urlopen(urllib.request.Request("http://127.0.0.1:{self.srv.server_port}/xai/x", data=body)))
print("session_id: s-1")
print(r["choices"][0]["message"]["content"])
""")
        (self.t / ".hermes").mkdir()
        (self.t / ".hermes" / "auth.json").write_text('{"credential_pool": {"gemini": [{"access_token": "stored-test-key"}]}}')
        self.env.pop("GEMINI_API_KEY", None)
        self.to_votes()
        self.run_tool("vote", "CFG")
        md, _ = self.finish()
        self.assertIn("hermes (openai-codex sign-in)", md)
        self.assertIn("answer s-1", md)
        self.assertEqual({h["Authorization"] for w, _, h, _ in Fake.seen if w == "gemini"}, {"Bearer stored-test-key"})
        self.assertFalse([p for p in (self.t / "d").rglob("*") if p.is_file() and "stored-test-key" in p.read_text()])

    def test_hermes_not_signed_in_stops(self):
        self.hermes("import sys; sys.exit('not signed in')")
        self.packet()
        self.assertIn("not signed in", self.run_tool("review", "CFG", ok=False))

    def test_changed_summary_needs_a_new_check(self):
        self.to_votes()
        self.run_tool("vote", "CFG")
        self.finish()
        (self.t / "d" / "summary.md").write_text("G1 is harmless.")
        self.assertIn("run confirm again", self.run_tool("record", ok=False))


if __name__ == "__main__":
    unittest.main()
