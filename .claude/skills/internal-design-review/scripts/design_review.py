#!/usr/bin/env python3
"""Runs an Internal Design Review by three outside AI models. Standard library only.

The coordinator (Claude) starts these steps and groups duplicates. The script
sends the same material to every reviewer, checks the answers, counts the votes
by fixed rules and writes the record, so no step needs the coordinator's opinion.

  design_review.py models  CONFIG
  design_review.py packet  DIR --repo . --commit REV --manifest manifest.json
  design_review.py review  DIR CONFIG            round 1, independent
  design_review.py merge   DIR                   findings.json, first groups.json
  design_review.py vote    DIR CONFIG            next voting round
  design_review.py tally   DIR                   consensus.json
  design_review.py confirm DIR CONFIG            reviewers check summary.md
  design_review.py record  DIR                   record.html, record.md
"""
import argparse
import concurrent.futures as cf
import datetime as dt
import fnmatch
import hashlib
import html
import json
import os
import pathlib
import re
import shutil
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request

HERE = pathlib.Path(__file__).resolve().parent.parent
SEVERITY = ["critical", "major", "minor", "observation"]
DECISION = ["approve", "approve_with_actions", "do_not_approve"]
CHECK = ["met", "partly", "not_met", "cannot_judge"]
SECRET = re.compile(r"-----BEGIN [A-Z ]*PRIVATE KEY-----\s+[A-Za-z0-9+/]{40}|\bghp_[A-Za-z0-9]{30}|\bsk-[A-Za-z0-9_-]{30}"
                    r"|\bxai-[A-Za-z0-9]{30}|\bAIza[A-Za-z0-9_-]{30}|\bAKIA[A-Z0-9]{16}\b")
MAIL = re.compile(r"[\w.+-]+@[\w-]+(?:\.[\w-]+)*\.[A-Za-z]{2,}")
BASE = {"openai": "https://api.openai.com/v1", "xai": "https://api.x.ai/v1",
        "gemini": "https://generativelanguage.googleapis.com/v1beta/openai", "openrouter": "https://openrouter.ai/api/v1"}
KEYENV = {"openai": "OPENAI_API_KEY", "xai": "XAI_API_KEY", "gemini": "GEMINI_API_KEY", "openrouter": "OPENROUTER_API_KEY"}


def die(msg, code=2):
    sys.exit(print(f"error: {msg}", file=sys.stderr) or code)


def now():
    return dt.datetime.now(dt.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def sha(text):
    return hashlib.sha256(text.encode() if isinstance(text, str) else text).hexdigest()


def load(path):
    return json.loads(pathlib.Path(path).read_text(encoding="utf-8"))


def save(path, data):
    path = pathlib.Path(path)
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(data if isinstance(data, str) else json.dumps(data, indent=1, ensure_ascii=False) + "\n", encoding="utf-8")


# ---------------------------------------------------------------- providers

def config(path):
    c = load(path)["reviewers"]
    if len(c) != 3 or len({r["name"] for r in c}) != 3 or len({r["vendor"] for r in c}) != 3:
        die("the panel needs three reviewers with different names and vendors")
    for r in c:
        if r.get("api") == "hermes":
            if not r.get("provider"):
                die(f"{r['name']}: a hermes reviewer needs a provider, such as openai-codex or xai-oauth")
        elif r.get("api") not in BASE:
            die(f"unknown api {r.get('api')!r} for {r['name']}")
        if re.search(r"claude|anthropic", (r["vendor"] + r.get("model", "") + r.get("provider", "")).lower()):
            die("Claude is the coordinator and cannot be a reviewer")
    return c


def stored_key(api):
    """The key from the environment, else for Gemini the one Hermes has stored on this computer. Never printed or saved."""
    if os.environ.get(KEYENV[api]):
        return os.environ[KEYENV[api]]
    pool = pathlib.Path.home() / ".hermes" / "auth.json"
    if api == "gemini" and pool.exists():
        e = load(pool).get("credential_pool", {}).get("gemini") or {}
        e = e[0] if isinstance(e, list) else e
        key = e.get("access_token") or e.get("api_key") or e.get("key")
        if key:
            return key
    return "set-by-proxy"  # a managed cloud session puts the stored key in on the way out


def hermes(r, prompt):
    """One question through the sign-in Hermes has stored. No tools; without the user's settings, so no other model can step in."""
    if not shutil.which("hermes"):
        raise RuntimeError("Hermes is not installed here. Its sign-ins exist only on the computer where it runs.")
    with tempfile.TemporaryDirectory() as t:
        q = pathlib.Path(t) / "prompt.md"
        q.write_text(prompt, encoding="utf-8")
        try:
            p = subprocess.run(["hermes", "chat", "--query-file", str(q), "--oneshot", "-Q", "--ignore-user-config", "--ignore-rules",
                                "--provider", r["provider"], "-m", r["model"], "-t", ""], capture_output=True, text=True, timeout=1800, cwd=t)
        except subprocess.TimeoutExpired:
            raise RuntimeError("no answer from Hermes in 30 minutes") from None
    sid = re.search(r"^session_id:\s*(\S+)", p.stdout + "\n" + p.stderr, re.M)
    text = re.sub(r"^session_id:.*\n?", "", p.stdout, flags=re.M)
    if p.returncode or not text.strip():
        raise RuntimeError(f"Hermes ended with {p.returncode}: {(p.stderr or p.stdout)[-600:]}")
    return text, None, sid[1] if sid else None, None, {"stdout": p.stdout, "stderr": p.stderr}


def http(r, path, body=None):
    api = r["api"]
    key = stored_key(api)
    head = {"Content-Type": "application/json", "User-Agent": "design-review"}
    head["Authorization"] = "Bearer " + key
    req = urllib.request.Request(r.get("base_url", BASE[api]) + path, headers=head,
                                 data=json.dumps(body).encode() if body is not None else None)
    for attempt in range(4):
        try:
            with urllib.request.urlopen(req, timeout=900) as f:
                return json.load(f)
        except urllib.error.HTTPError as e:
            text = e.read().decode(errors="replace")[:600]
            if e.code not in (429, 500, 502, 503, 504, 529) or attempt == 3:
                raise RuntimeError(f"HTTP {e.code}: {text}") from None
        except (urllib.error.URLError, TimeoutError, ConnectionError) as e:
            if attempt == 3:
                raise RuntimeError(str(e)) from None
        time.sleep(5 * 3 ** attempt)


def ask(r, system, prompt):
    """One request without history or tools: (text, model that answered, id, usage, raw)."""
    if r["api"] == "hermes":
        return hermes(r, system + "\n\n" + prompt)
    if r["api"] == "openai":
        d = http(r, "/responses", {"model": r["model"], "instructions": system, "input": prompt, "store": False})
        text = "".join(c.get("text", "") for o in d.get("output", []) if o.get("type") == "message" for c in o.get("content", []))
        return text, d.get("model"), d.get("id"), d.get("usage"), d
    d = http(r, "/chat/completions", {"model": r["model"], "messages": [
        {"role": "system", "content": system}, {"role": "user", "content": prompt}]})
    return d["choices"][0]["message"]["content"] or "", d.get("model"), d.get("id"), d.get("usage"), d


def parse(text):
    text = re.sub(r"^\s*```(?:json)?\s*|\s*```\s*$", "", text)
    a, b = text.find("{"), text.rfind("}")
    if a < 0 or b < a:
        raise ValueError("no JSON object in the answer")
    return json.loads(text[a:b + 1])


def panel(d, cfg, folder, system, prompt, check):
    """Same prompt to all three at once. An answer that is already saved is kept, so a rerun asks only who is missing."""
    out = d / folder
    save(out / "prompt.md", prompt)
    save(out / "system.md", system)

    def one(r):
        done = out / f"{r['name']}.json"
        if done.exists() and load(done)["prompt_sha256"] == sha(system + prompt):
            return r["name"], None
        extra, problem = "", ""
        for attempt in (1, 2, 3):
            text, model, rid, usage, raw = ask(r, system, prompt + extra)
            save(out / "raw" / f"{r['name']}-{attempt}.json", raw)
            try:
                answer = parse(text)
                check(answer)
            except (ValueError, KeyError, TypeError) as e:
                problem = f"{type(e).__name__}: {e}"
                extra = f"\n\nYour last answer could not be read ({problem}). Give the whole answer again as one JSON object in the stated form."
                continue
            save(done, {"reviewer": r["name"], "vendor": r["vendor"], "api": r["api"] + (f" ({r['provider']} sign-in)" if r["api"] == "hermes" else ""), "model_requested": r["model"], "model_answered": model,
                        "response_id": rid, "time": now(), "usage": usage, "attempts": attempt, "prompt_sha256": sha(system + prompt),
                        "answer": answer})
            return r["name"], None
        return r["name"], problem

    bad = []
    with cf.ThreadPoolExecutor(3) as ex:
        for r, f in [(r, ex.submit(one, r)) for r in cfg]:
            try:
                problem = f.result()[1]
            except RuntimeError as e:
                problem = str(e)
            print(f"{r['name']}: {'ok' if not problem else 'FAILED: ' + problem}")
            bad += [r["name"]] if problem else []
    if bad:
        die(f"no usable answer from {', '.join(bad)}. The panel is incomplete: fix the cause and run this step again. "
            "Never fill in for a missing reviewer.", 3)


def answers(d, folder):
    files = sorted(p for p in (d / folder).glob("*.json"))
    if len(files) != 3:
        die(f"{folder}: {len(files)} of 3 reviews")
    return [load(p) for p in files]


def need(cond, msg):
    if not cond:
        raise ValueError(msg)


def text_field(o, *names):
    for n in names:
        need(isinstance(o.get(n), str) and o[n].strip(), f"{n} is empty or missing")


# ---------------------------------------------------------------- packet

def cmd_packet(a):
    m, d = load(a.manifest), pathlib.Path(a.dir)
    for k in ("title", "review_types", "design", "module", "items", "people"):
        if not m.get(k):
            die(f"manifest: {k} is missing")
    checks = load(HERE / "references" / "checklist.json")
    unknown = set(m["review_types"]) - set(checks)
    if unknown:
        die(f"unknown review type {unknown}")

    def git(*args):
        return subprocess.run(["git", "-C", a.repo, *args], capture_output=True, check=True).stdout

    commit = git("rev-parse", a.commit + "^{commit}").decode().strip()
    parts, items = [], []
    for it in m["items"]:
        try:
            raw = git("show", f"{commit}:{it['path']}")
        except subprocess.CalledProcessError:
            die(f"{it['path']} is not in {commit[:7]}")
        text = raw.decode("utf-8")
        if it.get("lines"):
            lo, hi = it["lines"]
            text = "\n".join(text.splitlines()[lo - 1:hi])
        if SECRET.search(text):
            die(f"{it['path']} looks like it holds a key or token; it must not leave this machine")
        text, hidden = MAIL.subn("[e-mail address removed]", text)
        items.append({**it, "mail_removed": hidden, "sha256": sha(raw), "bytes": len(text.encode())})
        note = f" (lines {it['lines'][0]} to {it['lines'][1]} only)" if it.get("lines") else ""
        parts.append(f"===== FILE {it['path']}{note} =====\n{text}\n===== END {it['path']} =====\n")
    covered = {i for it in m["items"] for i in it.get("covers", [])}
    inputs = {k: v for t in m["review_types"] for k, v in checks[t]["inputs"].items()}
    gaps = {k: v for k, v in inputs.items() if k not in covered and k not in m.get("not_supplied", {})}
    if gaps:
        die("required inputs with no item: " + "; ".join(f"{k} ({v})" for k, v in gaps.items()) +
            '. Add an item that covers each, or give the reason under "not_supplied".')
    for k in m.get("not_supplied", {}):
        if k in covered:
            die(f"{k} is both supplied and not supplied")
    # Evidence next to a supplied file: every file is supplied, or left out with a reason that the reviewers see.
    given, folders = {it["path"] for it in m["items"]}, set()
    for path in given:
        parts_ = pathlib.PurePosixPath(path).parts
        if "evidence" in parts_[:-2]:
            folders.add("/".join(parts_[:parts_.index("evidence") + 2]) + "/")
    listed = git("ls-tree", "-r", "-z", "--name-only", commit).decode().split("\0")
    beside = [f for f in listed if f.startswith(tuple(folders)) and f not in given] if folders else []
    omitted = m.get("left_out", {})
    forgotten = [f for f in beside if not any(fnmatch.fnmatchcase(f, g) and why.strip() for g, why in omitted.items())]
    if forgotten:
        die(f"{len(forgotten)} evidence files are neither supplied nor explained: " + ", ".join(forgotten[:20]) + (" ..." if len(forgotten) > 20 else "")
            + '. Add them as items, or give the reason under "left_out" (path or pattern: reason).')
    for g in omitted:
        if not any(fnmatch.fnmatchcase(f, g) for f in listed):
            die(f"left_out: {g} matches no file in {commit[:7]}")
        if any(fnmatch.fnmatchcase(f, g) for f in given):
            die(f"left_out: {g} matches a file that is supplied")
    questions = {k: v for t in m["review_types"] for k, v in checks[t]["questions"].items()}
    left_out = "".join(f"- {inputs.get(k, k)}: {v}\n" for k, v in m.get("not_supplied", {}).items())
    packet = (f"# Review material\n\nDesign under review: {m['design']}\nCommit: {commit}\nReview: {', '.join(m['review_types'])}\n\n"
              + (f"Required inputs that are not supplied, with the reason given:\n{left_out}\n" if left_out else "")
              + ("Evidence files that exist in the repository but are not supplied, with the reason given:\n"
                 + "".join(f"- {g}: {why}\n" for g, why in omitted.items()) + "\n" if omitted else "")
              + "\n".join(parts))
    m.update(commit=commit, items=items, inputs=inputs, questions=questions, packet_sha256=sha(packet), created=now())
    save(d / "manifest.json", m)
    save(d / "packet.md", packet)
    print(f"{len(items)} items, {len(packet.encode()) // 1024} KiB, about {len(packet) // 4000}k tokens per reviewer and round, commit {commit[:7]}")


# ---------------------------------------------------------------- round 1

def cmd_review(a):
    d = pathlib.Path(a.dir)
    m, ids = load(d / "manifest.json"), None
    ids = set(m["questions"])

    def check(o):
        need({c["id"] for c in o["checklist"]} == ids, f"checklist must answer exactly {sorted(ids)}")
        for c in o["checklist"]:
            need(c["result"] in CHECK, f"checklist result must be one of {CHECK}")
            text_field(c, "evidence")
        for f in o["findings"]:
            need(f["severity"] in SEVERITY, f"severity must be one of {SEVERITY}")
            text_field(f, "title", "where", "problem", "evidence", "proposed_action")
        need(isinstance(o["missing_material"], list), "missing_material must be a list")
        need(o["recommendation"] in DECISION, f"recommendation must be one of {DECISION}")
        text_field(o, "rationale", "limits")

    system = (HERE / "references" / "reviewer-round1.md").read_text(encoding="utf-8")
    prompt = ("# Questions\n\n" + "\n".join(f"- {k}: {v}" for k, v in m["questions"].items()) + "\n\n" +
              (d / "packet.md").read_text(encoding="utf-8"))
    panel(d, config(a.config), "round1", system, prompt, check)


def letters(d):
    return {r["reviewer"]: "ABC"[i] for i, r in enumerate(sorted(answers(d, "round1"), key=lambda r: sha(r["reviewer"] + r["prompt_sha256"])))}


def cmd_merge(a):
    d = pathlib.Path(a.dir)
    if (d / "vote1").exists():
        die("voting has started; the groups can't change any more")
    who, out = letters(d), []
    for r in sorted(answers(d, "round1"), key=lambda r: who[r["reviewer"]]):
        for f in r["answer"]["findings"]:
            out.append({"id": f"F{len(out) + 1}", "reviewer": who[r["reviewer"]], **f})
    save(d / "findings.json", out)
    if not (d / "groups.json").exists():
        save(d / "groups.json", {f"G{i + 1}": [f["id"]] for i, f in enumerate(out)})
    print(f"{len(out)} findings. Edit groups.json to put findings about the same issue together, then run vote.")
    for f in out:
        print(f"  {f['id']} [{f['reviewer']}, {f['severity']}] {f['title']}  ({f['where']})")


def groups(d):
    g, f = load(d / "groups.json"), {x["id"]: x for x in load(d / "findings.json")}
    used = [i for v in g.values() for i in v]
    if sorted(used) != sorted(f):
        die("groups.json must hold every finding exactly once; no finding may be dropped")
    return {k: [f[i] for i in v] for k, v in g.items()}


# ---------------------------------------------------------------- voting

def rounds(d):
    return sorted(int(p.name[4:]) for p in d.glob("vote[0-9]*") if len(list(p.glob("*.json"))) == 3)


def state(d):
    """Votes of the last round in which each group was open, by fixed rules."""
    g, who, res = groups(d), letters(d), {}
    for n in rounds(d):
        got = answers(d, f"vote{n}")
        voted_on = json.loads((d / f"vote{n}" / "groups.txt").read_text())
        for k in g:
            if voted_on.get(k) != [f["id"] for f in g[k]]:
                continue  # the group changed since, so these votes are about something else
            v = {who[r["reviewer"]]: x for r in got for x in r["answer"]["votes"] if x["group"] == k}
            if len(v) != 3:
                continue
            valid, sev = {x["valid"] for x in v.values()}, {x["severity"] for x in v.values()}
            acts = {x["action"] for x in v.values()}
            split = any(x["same_issue"] is False for x in v.values())
            if split:
                status = "open"
            elif valid == {"no"}:
                status = "rejected"
            elif valid == {"yes"} and len(sev) == 1:
                status = "agreed"
            else:
                status = "open"
            res[k] = {"status": status, "round": n, "split": split, "votes": v,
                      # without agreement the most serious view stays visible
                      "severity": min((x["severity"] for x in v.values() if x["valid"] != "no"), key=SEVERITY.index, default=None),
                      "action": acts.pop() if len(acts) == 1 else None}
    return res


def options(members, votes):
    """Every action any reviewer has proposed, in a stable order."""
    out = list(dict.fromkeys(f["proposed_action"].strip() for f in members))
    for x in (votes or {}).values():
        if x["action"].strip() not in out:
            out.append(x["action"].strip())
    return out


def cmd_vote(a):
    d = pathlib.Path(a.dir)
    g, st, who, done = groups(d), state(d), letters(d), rounds(d)
    n = len(done) + 1
    todo = [k for k in g if st.get(k, {}).get("status", "open") == "open"]
    if n > 1 and any(s["split"] for s in st.values()):
        print("note: a reviewer says a group mixes different issues: " + ", ".join(k for k, s in st.items() if s["split"]))
    if n > a.max_rounds:
        die(f"{a.max_rounds} rounds are done. What is still open goes into the record as a disagreement.")
    if not todo and n > 1:
        print("nothing is open")
        return
    lines = []
    for k in todo:
        lines.append(f"## {k}")
        for f in g[k]:
            lines.append(f"- Reviewer {f['reviewer']}, {f['id']}, {f['severity']}: {f['title']}\n  Where: {f['where']}\n  Problem: {f['problem']}\n  Evidence: {f['evidence']}")
        prev = st.get(k, {}).get("votes")
        lines += [f"  Action {i}: {t}" for i, t in enumerate(options(g[k], prev), 1)]
        for r, v in sorted((prev or {}).items()):
            lines.append(f"- Round {n - 1}, reviewer {r}: valid {v['valid']}, {v['severity']}. {v['reason']}")
        lines.append("")
    recs = [f"- Reviewer {who[r['reviewer']]}: {r['answer']['recommendation']}. {r['answer']['rationale']}"
            for r in answers(d, f"vote{n - 1}" if n > 1 else "round1")]

    def check(o):
        need(sorted(v["group"] for v in o["votes"]) == sorted(todo), f"vote exactly once on each of {todo}")
        for v in o["votes"]:
            need(v["valid"] in ("yes", "no", "cannot_judge"), "valid must be yes, no or cannot_judge")
            need(v["severity"] in SEVERITY, f"severity must be one of {SEVERITY}")
            need(isinstance(v["same_issue"], bool), "same_issue must be true or false")
            text_field(v, "reason", "action")
            opts = options(g[v["group"]], st.get(v["group"], {}).get("votes"))
            pick = re.fullmatch(r"\s*(?:Action\s+)?(\d+)\s*", v["action"])
            if pick:  # store the wording, not the number
                need(1 <= int(pick[1]) <= len(opts), f"{v['group']}: there is no action {pick[1]}")
                v["action"] = opts[int(pick[1]) - 1]
            v["action"] = v["action"].strip()
        need(o["recommendation"] in DECISION, f"recommendation must be one of {DECISION}")
        text_field(o, "rationale")

    system = (HERE / "references" / "reviewer-vote.md").read_text(encoding="utf-8")
    prompt = (f"# Voting round {n}\n\n" + "\n".join(lines) + "\n# Overall recommendations so far\n\n" + "\n".join(recs) + "\n\n" +
              (d / "packet.md").read_text(encoding="utf-8"))
    save(d / f"vote{n}" / "groups.txt", json.dumps(load(d / "groups.json")))
    panel(d, config(a.config), f"vote{n}", system, prompt, check)
    cmd_tally(a)


def cmd_tally(a):
    d = pathlib.Path(a.dir)
    st, who, n = state(d), letters(d), len(rounds(d))
    if not n:
        die("no complete voting round yet")
    recs = {who[r["reviewer"]]: {k: r["answer"][k] for k in ("recommendation", "rationale")} for r in answers(d, f"vote{n}")}
    kinds = {r["recommendation"] for r in recs.values()}
    out = {"rounds": n, "groups": st, "recommendations": recs,
           "panel_recommendation": kinds.pop() if len(kinds) == 1 else None}
    save(d / "consensus.json", out)
    for k, s in st.items():
        print(f"  {k}: {s['status']}, {s['severity']}, round {s['round']}, action {'agreed' if s['action'] else 'not agreed'}")
    print("overall:", out["panel_recommendation"] or "no agreement: " + ", ".join(f"{r} {v['recommendation']}" for r, v in sorted(recs.items())))
    return out


def cmd_confirm(a):
    d = pathlib.Path(a.dir)
    summary = (d / "summary.md").read_text(encoding="utf-8")
    known = set(groups(d))
    for ref in set(re.findall(r"\bG\d+\b", summary)) - known:
        die(f"summary.md names {ref}, which does not exist")

    def check(o):
        need(isinstance(o["accurate"], bool), "accurate must be true or false")
        need(isinstance(o["corrections"], list) and (o["accurate"] or o["corrections"]), "say what is wrong under corrections")

    system = ("You are one of three reviewers of an Internal Design Review. A coordinator who has no opinion of its own wrote a summary of the panel's results. "
              "Check only whether the summary states the panel's results correctly and neutrally: nothing added, left out, softened or made worse. "
              'Answer with one JSON object: {"accurate": true or false, "corrections": ["..."]}')
    lines = [f"# Summary\n\n{summary}\n\n# Results\n"]
    st = load(d / "consensus.json")
    for k, m in groups(d).items():
        s = st["groups"][k]
        lines.append(f"## {k}: {s['status']}, {s['severity']}\n" + "\n".join(f"- {f['reviewer']}: {f['title']}. {f['problem']}" for f in m)
                     + "\n" + "\n".join(f"- vote {r}: {v['valid']}, {v['severity']}. {v['reason']}" for r, v in sorted(s["votes"].items())))
    lines.append("# Overall\n" + "\n".join(f"- {r}: {v['recommendation']}. {v['rationale']}" for r, v in sorted(st["recommendations"].items())))
    old = d / "confirm"
    if old.exists() and (old / "prompt.md").exists() and sha(summary) not in (old / "summary.sha256").read_text():
        n = 1 + len(list(d.glob("confirm-old*")))
        old.rename(d / f"confirm-old{n}")
    save(d / "confirm" / "summary.sha256", sha(summary) + "\n")
    panel(d, config(a.config), "confirm", system, "\n".join(lines), check)
    for r in answers(d, "confirm"):
        print(f"{r['reviewer']}: {'accurate' if r['answer']['accurate'] else 'NOT accurate: ' + '; '.join(r['answer']['corrections'])}")


# ---------------------------------------------------------------- record

def cmd_record(a):
    d = pathlib.Path(a.dir)
    m, st, g, who = load(d / "manifest.json"), cmd_tally(a), groups(d), letters(d)
    r1 = {who[r["reviewer"]]: r for r in answers(d, "round1")}
    conf = {who[r["reviewer"]]: r["answer"] for r in answers(d, "confirm")}
    summary = (d / "summary.md").read_text(encoding="utf-8").strip()
    if sha((d / "summary.md").read_text(encoding="utf-8")) != (d / "confirm" / "summary.sha256").read_text().strip():
        die("summary.md changed after the reviewers checked it; run confirm again")
    mock = any(r["vendor"].lower().startswith("test") for r in r1.values())
    if set(st["groups"]) != set(g):
        die("not every group has been voted on in its present form; run vote")
    H, M = [], []

    def esc(x):
        return html.escape(str(x)).replace("\n", "<br>")

    def head(t, n=2):
        H.append(f"<h{n}>{esc(t)}</h{n}>")
        M.append("#" * n + " " + t + "\n")

    def para(t):
        H.append(f"<p>{esc(t)}</p>")
        M.append(t + "\n")

    def table(cols, rows):
        H.append('<table border="1" style="border-collapse:collapse">' + "<tr>" + "".join(f"<th>{esc(c)}</th>" for c in cols) + "</tr>" +
                 "".join("<tr>" + "".join(f"<td>{esc(c)}</td>" for c in r) + "</tr>" for r in rows) + "</table><p></p>")
        cell = lambda c: str(c).replace("|", "\\|").replace("\n", "<br>")
        M.append("| " + " | ".join(cols) + " |\n|" + "---|" * len(cols) + "\n" + "".join("| " + " | ".join(map(cell, r)) + " |\n" for r in rows))

    word = {"approve": "Approve", "approve_with_actions": "Approve with actions", "do_not_approve": "Do not approve",
            "agreed": "Agreed", "rejected": "Rejected by all", "open": "Not agreed",
            "met": "Met", "partly": "Partly met", "not_met": "Not met", "cannot_judge": "Can't judge"}
    name = "Internal Design Review"             # SOP-DEV-QMS-0002 section 6.1: never "design review" alone
    title = m["title"] if m["title"].startswith(name) else f"{name}: {m['title']}"
    head(("TEST RUN, NOT A REVIEW. " if mock else "") + title, 1)
    para("INTERNAL DOCUMENT. This review was made by a panel of AI models. It is not the External Design Review by a human "
         "third party that SOP-DEV-QMS-0002 section 6 requires, and it doesn't replace it.")
    para("DRAFT, not signed. The decision in section 10 is made by people; the AI panel only advises.")
    head("1. Design under review")
    table(["", ""], [["Design", m["design"]], ["Module", m["module"]], ["Commit", m["commit"]], ["Review", ", ".join(m["review_types"])],
                     ["Dates", f"{min(r['time'] for r in r1.values())} to {now()}"], ["Procedure", m.get("procedure", "not stated")]])
    head("2. Participants")
    rows = [[p["name"], p["role"], p.get("note", "")] for p in m["people"]]
    rows += [[f"Reviewer {k}: {r['vendor']} {r['model_answered'] or r['model_requested']}", "AI reviewer (advisory)",
              f"Through: {r['api']}; asked for {r['model_requested']}; answer {r['response_id']}" + ("" if r["model_answered"] else "; the service did not report which model answered")] for k, r in sorted(r1.items())]
    rows.append(["Claude (Anthropic)", "Coordinator", "No opinion, vote or finding of its own. " + m.get("coordinator_note", "")])
    table(["Who", "Role", "Note"], rows)
    if not any(p.get("independent") for p in m["people"]):
        para("No human independent reviewer took part. AI tools don't fill that role. " + m.get("independence_note", ""))
    head("3. Items reviewed")
    table(["Item", "Covers", "SHA-256 of the file"], [[i["path"] + (f" (lines {i['lines'][0]} to {i['lines'][1]})" if i.get("lines") else ""),
          "; ".join(m["inputs"].get(c, c) for c in i.get("covers", [])), i["sha256"]] for i in m["items"]])
    if m.get("not_supplied"):
        para("Required inputs that were not supplied:")
        table(["Input", "Reason"], [[m["inputs"].get(k, k), v] for k, v in m["not_supplied"].items()])
    if m.get("left_out"):
        para("Evidence files that exist in the repository but were not supplied:")
        table(["File or pattern", "Reason"], [[g, why] for g, why in m["left_out"].items()])
    miss = [[k, x] for k, r in sorted(r1.items()) for x in r["answer"]["missing_material"]]
    if miss:
        para("Material the reviewers missed:")
        table(["Reviewer", "Missing"], miss)
    head("4. Method")
    para(f"All three reviewers got the same material and questions and first reviewed alone. They then voted on every finding in {st['rounds']} round(s), "
         "seeing each other's findings and reasons but not the names. A finding is agreed when all three call it valid with the same severity, and "
         "rejected when all three call it not valid. Anything else is recorded as not agreed, with the most serious severity given. "
         "The votes were counted by a script. The coordinator chose the documents, grouped findings on the same issue and wrote the summary; "
         "the reviewers could object to a grouping and checked the summary."
         + (" E-mail addresses were removed from the material." if any(i.get("mail_removed") for i in m["items"]) else ""))
    head("5. Summary by the coordinator")
    for p in summary.split("\n\n"):
        para(p)
    table(["Reviewer", "Is the summary accurate?"], [[k, "Yes" if v["accurate"] else "No: " + "; ".join(v["corrections"])] for k, v in sorted(conf.items())])
    head("6. Does the design meet its requirements?")
    rows = []
    for q, t in m["questions"].items():
        c = {k: next(x for x in r["answer"]["checklist"] if x["id"] == q) for k, r in sorted(r1.items())}
        rows.append([f"{q}. {t}"] + [word[x["result"]] + ". " + (x.get("comment") or x["evidence"]) for x in c.values()])
    table(["Question", "Reviewer A", "Reviewer B", "Reviewer C"], rows)
    head("7. Findings")
    order = sorted(g, key=lambda k: (["agreed", "open", "rejected"].index(st["groups"][k]["status"]), SEVERITY.index(st["groups"][k]["severity"] or "observation"), int(k[1:])))
    if g:
        table(["Finding", "What", "Where", "Result", "Severity", "Votes (valid, severity)"],
              [[k, "\n".join(f"{f['id']} ({f['reviewer']}): {f['title']}. {f['problem']}" for f in g[k]), "\n".join(dict.fromkeys(f["where"] for f in g[k])),
                word[st["groups"][k]["status"]], st["groups"][k]["severity"] or "none",
                "\n".join(f"{r}: {v['valid']}, {v['severity']}" for r, v in sorted(st["groups"][k]["votes"].items()))] for k in order])
    else:
        para("No reviewer reported a finding.")
    opened = [k for k in order if st["groups"][k]["status"] == "open"]
    if opened:
        para("Reasons where the reviewers did not agree:")
        table(["Finding", "Reviewer", "Reason"], [[k, r, v["reason"]] for k in opened for r, v in sorted(st["groups"][k]["votes"].items())])
    head("8. Actions")
    rows = []
    for k in order:
        s = st["groups"][k]
        if s["status"] == "rejected":
            continue
        act = s["action"] or "\n".join(["Not agreed. Proposed:"] + [f"{r}: {v['action']}" for r, v in sorted(s["votes"].items()) if v["valid"] != "no"])
        rows.append([k, act, "", "", ""])
    table(["Finding", "Action", "Owner", "Due", "Issue"], rows) if rows else para("None.")
    head("9. Advice of the panel")
    para("All three: " + word[st["panel_recommendation"]] if st["panel_recommendation"] else "The reviewers did not agree.")
    table(["Reviewer", "Recommendation", "Reason", "Limits of the review"], [[k, word[v["recommendation"]], v["rationale"], r1[k]["answer"]["limits"]]
                                                                              for k, v in sorted(st["recommendations"].items())])
    head("10. Decision (people only)")
    table(["", ""], [["Decision", "[ ] Approved   [ ] Approved with the actions above   [ ] Not approved"], ["Reasons, and any advice not followed", ""]])
    table(["Name", "Role", "Signature", "Date"], [[p["name"], p["role"], "", ""] for p in m["people"]])
    head("Appendix: the independent reviews, word for word")
    for k, r in sorted(r1.items()):
        head(f"Reviewer {k}: {r['vendor']}", 3)
        para(f"First recommendation: {word[r['answer']['recommendation']]}. {r['answer']['rationale']}")
        if r["answer"]["findings"]:
            ids = [f["id"] for f in load(d / "findings.json") if f["reviewer"] == k]
            table(["ID", "Severity", "Finding", "Where", "Evidence", "Proposed action"],
                  [[i, f["severity"], f"{f['title']}. {f['problem']}", f["where"], f["evidence"], f["proposed_action"]] for i, f in zip(ids, r["answer"]["findings"])])
    save(d / "record.html", "<html><head><meta charset='utf-8'></head><body>" + "\n".join(H) + "</body></html>")
    save(d / "record.md", "\n".join(M))
    print(f"record.html, record.md written; SHA-256 of record.md {sha(chr(10).join(M))}")


def cmd_models(a):
    for r in config(a.config):
        try:
            if r["api"] == "hermes":
                text = ask(r, "Answer with the single word READY.", "Are you there?")[0]
                print(f"{r['name']}: {r['model']} answers through Hermes: {text.strip()[:60]}")
                continue
            l = http(r, "/models")
            names = [x["id"].removeprefix("models/") for x in l["data"]]
            print(f"{r['name']}: asked for {r['model']!r}, {'available' if r['model'] in names else 'NOT in the list'}\n  " + " ".join(sorted(names)))
        except RuntimeError as e:
            print(f"{r['name']}: {e}")


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    s = p.add_subparsers(dest="cmd", required=True)
    for name in ("models", "packet", "review", "merge", "vote", "tally", "confirm", "record"):
        c = s.add_parser(name)
        if name != "models":
            c.add_argument("dir")
        if name in ("models", "review", "vote", "confirm"):
            c.add_argument("config")
        if name == "packet":
            c.add_argument("--repo", default=".")
            c.add_argument("--commit", required=True)
            c.add_argument("--manifest", required=True)
        if name == "vote":
            c.add_argument("--max-rounds", type=int, default=3)
    a = p.parse_args()
    globals()["cmd_" + a.cmd](a)


if __name__ == "__main__":
    main()
