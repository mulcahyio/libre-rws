# MPPS design inputs compared with the standard and a reference source (issue #112)

**DRAFT for approval.** Written 2026-12-25 by Claude, before the step was
built, as QMS-WI-001 asks for a new protocol feature. Each statement is one
of: **[N]** normative requirement (DICOM), **[S]** source observation,
**[R]** runtime observation, **[D]** Libre design decision.

Sources read on 2026-12-25: DICOM PS3.4 2026e F.7.2 (Tables F.7.2-1 and
F.7.2-2), PS3.7 2026e 10.1.3, 10.1.5 and Annex C; dcm4che 5.35.1 `MppsSCP.java`,
`BasicMPPSSCP.java` and the `mppsscp` attribute lists in the pinned image.
DCMTK has no MPPS SCP tool, so there is no DCMTK source to study here. The
runtime observations are in `../v0.4-design/run.log`.

## What the design inputs already had right

| Input | Basis |
|---|---|
| N-CREATE only with IN PROGRESS; anything else is refused with 0x0106 | [N] F.7.2.1.3; [R] `mppsscp` answers 0x0106 |
| A known UID is refused with 0x0111 | [N] PS3.7 10.1.5.1.6; [S][R] `mppsscp` |
| N-SET after the final state is refused with 0x0110 | [N] F.7.2.2.3; [S][R] `mppsscp`, with Error ID 0xA710 |
| Missing Error ID 0xA710 is a warning, not a failure | [N] F.7.2.2.4 says the comment and ID "may be returned" |
| 0x0107 and 0x0116 are warnings: the operation was performed | [N] PS3.7 C.4, 10.1.3.1.9, 10.1.5.1.6 |
| The final N-SET holds at least one series, which may have no instances | [N] Table F.7.2-1 note 2, F.7.2.2.2 |

## What is made more precise

| # | Finding | Effect |
|---|---|---|
| 1 | [N] The Affected SOP *Class* UID, when a response has one, must equal the request's too (PS3.7 10.1.3.1.7, 10.1.5.1.3) | [D] DVT-SRS-221 checks both UIDs |
| 2 | [S] `mppsscp` checks the content of a request before it looks for a known UID or a final state | [D] DVT-SRS-222: each wrong request is valid except for the one thing under test. Otherwise a refusal says nothing about the rule |
| 3 | [N] An SCU "shall not send" N-SET after the final state (F.7.2.2.2) and "shall only send" N-CREATE with IN PROGRESS (F.7.2.1.2) | [D] LibreDVT breaks both on purpose, as a test, only against `lab` targets and never with `refusals: false`; the reports name these requests as deliberate |
| 4 | [N] "All Attributes shall be created before they can be set" (F.7.2.1.2) | [D] N-CREATE sends the end date, end time and Performed Series Sequence empty; N-SET sets only the status and these three |
| 5 | [S] `mppsscp` refuses an N-SET that holds an attribute Table F.7.2-1 marks "Not allowed" | It checks finding 4 independently |
| 6 | An N-CREATE without a response leaves it open whether the instance exists | [D] DVT-SRS-225 also cleans up then, and after a deliberate request that was accepted by mistake. 0x0112 and a refusal because of the final state count as "not open" |
| 7 | [N] The SCU sends all codes it knows; Scheduled Protocol Code Sequence is Type 2 | [D] With `from_worklist` the codes of the item are copied, not left empty |

None of these changes a decision of the decision log.
