# What a design review has to satisfy

The requirements below apply to the External Design Review (human third party, SOP-DEV-QMS-0002 §6.1). The Internal Design Review made with this skill prepares for it and never replaces it.

Sources: ISO 13485:2016 §7.3.5 and §4.2.5, and in this repository SOP-DEV-QMS-0002 §6, `docs/qms/quality-manual.md` (roles), WI-001 step 10 and `docs/qms/release-checklist.md`. If the SOP and this table differ, the SOP wins; tell the user.

| Requirement | How this skill covers it | What people still do |
|---|---|---|
| Held at planned stages (DR-1, DR-2, DR-3; may be combined, stated in the record) | `review_types` in the manifest | Choose the stage |
| Judges whether the design results can meet the requirements | Fixed questions per stage in `checklist.json` | |
| Identifies and proposes necessary actions | Findings with proposed actions | Set owner and due date; open the issues |
| Uses the inputs the SOP lists, with versions | The packet step stops if an input has no document and no reason; commit and SHA-256 per item | Agree with every "not supplied" |
| Representatives of the functions concerned, and other specialists | The AI reviewers act as advisers | Module lead and QA approver take part |
| **An independent reviewer** without responsibility for the work | **Not covered.** The quality manual says an AI tool can never be an approver or the independent reviewer | Name one, or record the absence (decision D5) and do the review later, before the QMS baseline and any submission |
| Decision | **Not covered.** The panel gives advice | QA approver decides |
| Record: design under review, participants with roles, date, items, findings, actions with owners, decision | `record.html` and `record.md` | Complete, sign, and file as below |

Filing: the Internal Design Review is an internal check and stays out of the public repository, with its record and all files. The External Design Review is filed as the SOP says: minutes in `docs/dhf/<module>/reviews/DR-<date>.md` through a pull request, the signed PDF in the Drive folder `03 Design Reviews (signed)`, and one issue per action.

The three AI services are tools that produce a record. SOP-DEV-QMS-0006 (suppliers) and SOP-DEV-QMS-0011 (tool validation) ask for an entry for each. Check whether they have one, and tell the user if not.
