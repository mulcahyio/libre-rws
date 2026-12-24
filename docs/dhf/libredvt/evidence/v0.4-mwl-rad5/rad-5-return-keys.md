# IHE RAD-5 return keys checked by `profile: ihe-rad-5` (DVT-SRS-207)

Decided by Patrick Mulcahy on 2026-12-24 (decision-log entries 63–65,
issue #107), on the proposal in
[`../v0.4-mwl/rad-5-return-keys.md`](../v0.4-mwl/rad-5-return-keys.md), which
stays as it was when he answered it.

Source: IHE Radiology Technical Framework, Volume 2, **Revision 23.0, Final
Text, 2025-08-08**, transaction RAD-5, Table 4.5-3 (return keys, SCP column)
and §2.2. `IHE_RAD_TF_Vol2.pdf` from ihe.net, read 2026-12-24, SHA-256
`23b6e028b038ac7cedd0af958057b9be07c342d4ea42866d463189ec982e35ad`.

| Rule | From | Fails when |
|---|---|---|
| Accession Number has a value | R+, note [IHE-3]: "if the field was requested by the MWL SCU"; LibreDVT always requests it | absent or empty |
| Code Meaning in the Requested Procedure Code Sequence, the Scheduled Protocol Code Sequence and the Reason for Requested Procedure Code Sequence | R+; Type 3 in DICOM, so by §2.2 checked as Type 2 | a returned item lacks the element (an empty one passes) |
| Referenced Study Sequence | note [IHE-6] | it has more than one item, or its SOP Instance UID is not the Study Instance UID (an empty or absent sequence is judged by DVT-SRS-202 only) |

A sequence without an item, or with items that hold no value, has no returned
item. The rules come on top of the checks of every `mwl` step; the
description/code pair rule of DVT-SRS-202 is unchanged (entry 64). Not
included: the keys of the REM-NM Profile ([IHE-7]) and of the Enterprise
Identity Option ([IHE-5]).
