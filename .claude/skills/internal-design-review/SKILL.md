---
name: internal-design-review
description: Run an Internal Design Review (DR-1 requirements, DR-2 design, DR-3 release) with a panel of three outside AI models (Gemini, ChatGPT and Grok), with Claude only as neutral coordinator, and write the result to a Google Doc ready for signature. It is an internal, advisory check, not the External Design Review by a human third party that the QMS requires. Use this whenever the user asks for an internal design review, an AI design review, a design review, release review, DR-1, DR-2 or DR-3, "have the other models review this", a multi-model or independent AI review of a design, release or QMS document, or asks for review minutes for a release, even if they don't name the models.
---

# Internal Design Review by a panel of three AI models

**Names (Patrick Mulcahy, 2026-12-30; SOP-DEV-QMS-0002 §6.1):** a review by AI models is an *Internal Design Review*. The review by a human from outside Libre Systems is the *External Design Review*, and this skill can't do that one. Use the full names in every title, file name, record and message. Don't write "IDR". If the user asks for the External Design Review, say that it needs a human third party and offer this one as preparation.

Three models from three other vendors review the same material alone, vote on each other's findings, and advise. You coordinate. People decide and sign.

## Your role: coordinator, not reviewer

You may have written the work under review, so your opinion would spoil the review. That's why the script, not you, sends the prompts, counts the votes and writes the record. What is left for you:

- **Do:** choose the documents by the SOP's list of inputs, group findings on the same issue, write the summary, and pass reasons between reviewers through the voting rounds.
- **Don't:** add, drop, reword, rate or answer a finding; tell a reviewer what you think; steer a new round towards a result; say in chat or in the record whether the panel is right. If you notice a problem yourself, or think a finding is wrong, tell the user that you have something outside the review and let them decide. Don't put it in the record.
- **If the user asks what you think of a finding,** remind them that they asked you to stay out of it, and offer to put the question to the panel.

Never play a missing reviewer, and never put another Claude model on the panel. Two reviewers are not a panel: stop and say so.

## What it can't do

By this QMS an AI tool can never be an approver or the independent reviewer (`docs/qms/quality-manual.md`). So the result is advice plus a record that is ready for signature. Never tell the user that the independent review or the External Design Review is done. Read `references/requirements.md` before you start: it maps each requirement to what this skill does and what people still do.

## Steps

The script is `scripts/design_review.py` in this skill (Python 3, no packages). Keep one folder per review, outside the repository until the user wants it filed.

### 1. Agree the scope

Find out which design, which stage (`DR-1`, `DR-2`, `DR-3`, or several for a small release) and which commit. Take these from the conversation or the release record if they are there. Read the module's current SOP section on design reviews; it may have changed.

### 2. Check access to the three models

The panel uses the sign-ins that Hermes already has on the user's computer, the same way as the user's critical-review skill, so nobody has to enter a key:

| Reviewer | Connection |
|---|---|
| ChatGPT | `"api": "hermes", "provider": "openai-codex"`: the ChatGPT sign-in in Hermes |
| Grok | `"api": "hermes", "provider": "xai-oauth"`: the SuperGrok or X Premium+ sign-in in Hermes |
| Gemini | `"api": "gemini"`: `GEMINI_API_KEY`, else the Gemini key in Hermes's store (`~/.hermes/auth.json`) |

These sign-ins exist only on that computer, so run the review there. Never copy a sign-in or key to another machine, print it or write it to a file, and don't open `auth.json` yourself; the script reads what it needs. If a sign-in is missing, the user adds it in their own terminal: `hermes auth add xai-oauth` or `hermes auth add openai-codex`.

Copy `references/panel.example.json`, fill in the models and run `models CONFIG`. For Gemini it lists what the service offers; for the Hermes seats it asks a one-word question. Pick each vendor's most capable general model that the account offers (`hermes model` shows them), not one from memory, because names change. Tell the user which three you picked.

Without Hermes, `"api"` can also be `openai`, `xai` or `openrouter` with a key in `OPENAI_API_KEY`, `XAI_API_KEY` or `OPENROUTER_API_KEY`. In a cloud session use `request_credential` instead. Never ask for a key in the chat.

### 3. Build the packet

Write a manifest like `references/manifest.example.json` (`manifest.libredvt-0.4.0.json` is a complete one), then:

`design_review.py packet DIR --repo REPO --commit REV --manifest FILE`

- It reads the files from the commit, not from the working copy, and stops if an input that the SOP requires has neither a document nor a reason.
- It also stops if an evidence folder has files that are neither supplied nor explained. Give each a reason under `left_out` (path or pattern); the reviewers and the record see it. "Too large" is a reason, "not needed" isn't. Follow links to records outside the folder yourself, such as `manual-verification.md`; the script doesn't check them.
- Choose by the list of inputs, not by what looks good. Include failures, open points and accepted risks; leaving them out would bias the review more than any opinion of yours.
- Everything in the packet goes to three outside companies. Say so before the first run, with the list of files. Public repository files are fine once the user has asked for the review. For anything private, ask first. Never include patient data, keys or personal notes.
- Every round sends the whole packet to each model. Tell the user the size the script prints if it is over 200k tokens, and check it against the models' limits.

### 4. Round 1: independent reviews

`design_review.py review DIR CONFIG`. If a model fails, fix the cause and run it again; finished answers are kept.

### 5. Group the findings

`design_review.py merge DIR` lists all findings and writes `groups.json` with one group each. Put two findings in one group only if one fix would settle both. If in doubt, leave them apart. The script refuses to drop a finding, and reviewers can object to a group.

### 6. Voting rounds

`design_review.py vote DIR CONFIG`, up to three times, while something is open. Reviewers see all findings and reasons, not the names. If a reviewer says that a group mixes issues, split it in `groups.json` before the next round.

Agreement needs the same answer from all three. What is still open after round three stays open in the record. Don't run more rounds to wear a reviewer down: a real disagreement is what the people who decide need to see.

### 7. Summary

Write `DIR/summary.md`: three to six short paragraphs on what was reviewed, what the panel agreed, where it disagreed and what it advises. Name the group (G3) or reviewer (A, B, C) for each statement. Use the panel's severity words and no judging words of your own.

Then `design_review.py confirm DIR CONFIG`: the reviewers check the summary. Correct what they say is wrong if the votes bear it out, and run it again, at most twice. Objections that remain are printed in the record.

### 8. Record and Google Doc

1. `design_review.py record DIR` writes `record.html` and `record.md`.
2. Create a Google Doc from `record.html` with the Drive connector (`create_file`, content type `text/html`, title `DR-<date> <design> Internal Design Review DRAFT`). If two accounts are connected, use the one that owns the QMS folder. Put it in the user's QMS area, not in `03 Design Reviews (signed)`, which is for signed records.
3. Read the Doc back and compare it with `record.md`: number of findings, votes, tables, empty decision and signature fields. Leave owner, due date, decision and signatures empty.
4. Don't share the Doc with anyone.

### 9. Report

Give the user the link, the panel's advice in one line, the counts (agreed, rejected, not agreed, by severity), and what is left for people: owners and dates, the decision, the signature, the independent human reviewer, one issue per action, and filing. Offer to open the issues, but don't do it unasked.

## Keep the evidence

`DIR` holds the packet, every prompt, the raw replies, the votes and the model versions. The record is worth little without it. **Never put it, the record or the panel's results into the repository, an issue or a pull request:** the repository is public, and AI reviews are internal checks (Patrick Mulcahy, 2026-12-28). Keep them in the private QMS area of Drive. Only the External Design Review goes into the repository. Ask where to file the folder before a temporary machine goes away.
