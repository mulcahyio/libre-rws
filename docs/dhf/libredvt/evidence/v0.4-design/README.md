# LibreDVT 0.4 design spike: workflow services against real peers (2026-12-23)

Card W0, run by Hermes (Claude) before the workflow-service requirements
were written, to see how independent products behave and whether pynetdicom
can do what the design needs. Throw-away prototypes with synthetic data; none
of this is product code. The standard was read in its 2026e edition (PS3.4
Annexes F, J and K).

| File | What it is |
|---|---|
| `run.sh` | Starts every peer in its own container and runs all checks; output in `run.log` |
| `fixtures.py` | Two small CT-like images and three worklist items; item 3 has no Scheduled Procedure Step ID (Type 1) on purpose |
| `scu.py` | Modality side: worklist queries, MPPS with wrong requests, Storage Commitment |
| `emu.py` | PACS/RIS side: prototype of the emulator |
| `rawrq.py` | Prints the presentation context IDs of an association request |

Peers: `libre/dvt:0.3.0` (pynetdicom 3.0.4, pydicom 3.0.2), DCMTK 3.6.9
(Debian trixie), `orthancteam/orthanc:26.11.1` (Orthanc 1.13.1) and
`dcm4che/dcm4che-tools:5.35.1`, the last two pinned by digest in `run.sh`.
The DCMTK image is a local build (`TK=` in `run.sh`).

## Results

| Question | Result |
|---|---|
| `wlmscpfs`: return keys | All requested keys returned, missing Type 2 sequences added empty. It ignores the incomplete item 3 |
| Orthanc Worklists plugin: return keys | Leaves out requested attributes its file does not hold: three Type 2 keys on every item, and the Type 1 Scheduled Procedure Step ID on item 3 |
| Query without a matching key | Both return the whole worklist. PS3.4 K.4.1.3.1 says there are no matches |
| `mppsscp`: requests it must refuse | Not IN PROGRESS: 0x0106. Known UID: 0x0111. Unknown UID: 0x0112. Missing Type 1 attribute: 0x0120. After COMPLETED: 0x0110 with Error ID 0xA710 and the comment of PS3.4 Table F.7.2-2 |
| Commitment report, Orthanc | Always on a new association, also while the first is still open; proposes the SCP role |
| Commitment report, `dcmqrscp` | On a new association, or on the same one with `--stgcmt-same-assoc` |
| Commitment for an instance never sent | Both report it as failed with 0x0112 and the stored one as committed, Event Type 2 |
| Report before the N-ACTION response | pynetdicom receives both (pynetdicom on both sides, so this one is not independent) |
| Emulator prototype | Serves `findscu` of DCMTK and dcm4che, and MPPS and storage of dcm4che `modality`; Orthanc as commitment SCU gets the right success and failure |
| dcm4che `stgcmtscu`, `modality --stgcmt` | Send presentation context ID 2; PS3.8 allows only odd IDs. The ID is fixed in `StgCmtSCU.java` (5.35.1). pynetdicom's reactor thread ends with a `ValueError`, the client gets no answer until it is stopped, and the server reports nothing |

## Limits

One run per case and no TLS. A first run failed for Orthanc, because this
image does not start without a user or an explicit setting for no
authentication; `run.sh` sets that for the test network only. The design
effects are in `architecture.md` §9.2.
