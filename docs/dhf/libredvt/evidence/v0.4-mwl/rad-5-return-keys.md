# IHE RAD-5 return keys: what `profile: ihe-rad-5` would check (DVT-SRS-207)

**OPEN, for Patrick Mulcahy to decide.** Written 2026-12-24 by Claude (card
W1, issue #107). Nothing here is implemented: a step with
`profile: ihe-rad-5` fails and sends nothing, and DVT-SRS-207 stays `Draft`.

## Source

IHE Radiology Technical Framework, Volume 2, **Revision 23.0, Final Text,
2025-08-08**, transaction RAD-5: Table 4.5-3 (return keys, SCP column) with
its notes [IHE-1] to [IHE-7], Table 4.5-3a, and §2.2 (what the letters mean).
`IHE_RAD_TF_Vol2.pdf` from ihe.net, read 2026-12-24, SHA-256
`23b6e028b038ac7cedd0af958057b9be07c342d4ea42866d463189ec982e35ad`.

How §2.2 says an SCP's required return keys are to be read: a key that DICOM
has as Type 1 or 2 keeps its DICOM type; a key that DICOM has as Type 3 is
treated as Type 2. A row for a sequence is only a heading; the requirements
are on the attributes of its items.

## What the profile adds to the checks of every `mwl` step

Most rows marked `R` are already checked as DVT-SRS-202 (PS3.4 Table K.6-1).
These are not:

| # | Rule | From | Without the profile |
|---|---|---|---|
| A | Accession Number has a value | R+ with note [IHE-3] | may be empty (Type 2) |
| B | Code Meaning is present in every returned item of the Requested Procedure Code Sequence and the Scheduled Protocol Code Sequence; it may be empty | R+; Type 3 in PS3.4 Table 8-2b | not requested |
| C | The Referenced Study Sequence holds one reference, and its SOP Instance UID is the Study Instance UID | note [IHE-6] | only that both UIDs have a value |
| D | Code Meaning is present in every returned item of the Reason for Requested Procedure Code Sequence | R+, in the row without a profile note | not requested |

Not part of plain RAD-5, so not in the list: the keys that note [IHE-7]
limits to the REM-NM Profile (patient age and size, admitting diagnosis,
reason for the procedure) and those of the Enterprise Identity Option
(Table 4.5-3a, note [IHE-5]).

## Questions

1. **Is the list A to D?** Proposed: yes.
2. **Description or code sequence.** The table marks both the descriptions
   and the codes `R`, but by §2.2 they keep their DICOM type, and there one
   of each pair is enough. Proposed: keep the pair rule of DVT-SRS-202; do
   not demand both.
3. **Empty Referenced Study Sequence.** DICOM allows it (Type 2); [IHE-6]
   says what the sequence shall contain, not that it must have an item.
   Proposed: apply C only when it has an item.

Until these are answered a report could call a worklist server wrong only on
LibreDVT's own reading of the framework, so the profile stays
refused.
