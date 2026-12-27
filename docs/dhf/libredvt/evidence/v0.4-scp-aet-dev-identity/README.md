# Evidence: called AE title of the Storage SCP, identity of development builds

Requirements approved 2026-12-27 (decision-log entry 74). Recorded 2026-12-27 by Claude for DVT-SRS-030 (new)
and DVT-SRS-158 (changed). LibreDVT was built from `8a025e6`.

| File | What it shows |
|---|---|
| `peer.log` | The recording peer of `v0.4-dcs/scripts/`. The Storage SCP rejects a wrong Calling AE Title (reason 3) and a wrong Called AE Title (reason 7); before the fix it accepted the second (`v0.4-dcs/peer.log`). Version `0.4.0-dev-8a025e6` identifies itself as `LIBREDVT_DEV`; before, such a build sent `LIBREDVT_0_4` |
| `mutation.log` | Six faults put into the code one at a time; the tests catch all six |
| `move-regression.log` | C-MOVE with LibreDCM and Orthanc 1.13.1, which use the right AE title: both still pass |

In `peer.log` the `move` step fails, as it must: the peer called LibreDVT by a
wrong AE title on purpose, although all three objects arrived afterwards.

**Behaviour.** A wrong Called AE Title fails the step when the caller used the
target's AE title. Another Calling AE Title may be a different system on the
network, so it is reported only; if the target's objects are then missing, the
step fails for that reason.
