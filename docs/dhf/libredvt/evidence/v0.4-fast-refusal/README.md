# Evidence: fast rejections shown as rejections (0.4.0)

**Merge approved 2026-12-28** (PR #132, decision-log entry 88). Written 2026-12-28 by Claude. Source:
decision-log entry 87.

**Fault.** When a server rejected or aborted an association at once, a step could
report "association aborted" or "no response" instead. Found when
`TestWorkerSendsLibreDVTIdentification` failed once in CI (PR #131, run
52331455897).

**Cause.** A race in pynetdicom 3.0.4, `ACSE._negotiate_as_requestor`: the network
thread has already read the answer and closed the socket when the requesting
thread checks whether the connection is up. The library takes this for a failed
connection.

**Effect.** Wrong reason in the report. The step failed either way, so there was no
false pass. `reject` has its own network code and was right.

**Fix.** The worker keeps a received A-ASSOCIATE-RJ or A-ABORT itself
(`_associate` in `libredvt_worker.py`). No requirement changes (DVT-SRS-143, -196).

| Check | Before | After |
|---|---|---|
| `TestFastRefusalReportedAsReceived`, which makes this order certain; `echo` and `mwl`, rejected and aborted | 3 of 4 answers wrong | all right, with the reject values |
| The same test with the normal worker, and with no server listening | right | right |
| `echo` through the worker, server that rejects at once, processor overloaded | 2 of 60 wrong | 0 of 150 wrong |
| pynetdicom alone, processor overloaded | 73 of 1200 wrong | not changed |
