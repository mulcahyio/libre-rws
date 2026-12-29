# Assessment of the 180 scan entries of 0.4.0-rc.3 not rated HIGH

| | |
|---|---|
| Status | **Approved by Patrick Mulcahy on 2026-12-28** (decision-log entry 98) |
| Written | 2026-12-28 by Claude, after the approval of the remaining risk (decision-log entry 84), which covered the 16 vulnerabilities rated HIGH only |
| Scan | [`11-trivy-full.log`](../v0.4-rc3/system/11-trivy-full.log): 83 MEDIUM, 68 LOW, 29 UNKNOWN (not rated yet); 116 different vulnerabilities; none has a fix in Debian 13 |
| Every entry | [`table.md`](table.md), made by [`assess.py`](assess.py), which stops at an entry without an assessment |

## Result

| Group | Vulnerabilities | Entries | Assessment |
|---|---|---|---|
| In programs and libraries LibreDVT does not use (sqlite, perl, tar, systemd, PAM, libseccomp, ncurses and others) | 90 | 108 | Not reachable through LibreDVT |
| In packages of which LibreDVT uses a part (glibc, OpenSSL, C++ library, util-linux, xz, bzip2) | 22 | 60 | The affected function is not used, or a condition is missing |
| In C++ code that is compiled into programs | 4 | 12 | **Not ruled out** for `dciodvfy` and `dcentvfy`; see below |

## How it was checked

On 2026-12-28, on an image built from `master` at `3f9b2c5`. Its program code is
that of rc.3 (`79c4526`), and its 87 Debian packages have the versions of the rc.3 SBOM.
The rc.3 image itself was not kept.

- **Loaded libraries:** the worker and its libraries were loaded, and a C-ECHO was sent
  between two pynetdicom ends in the same process. The list of loaded files has no sqlite,
  ncurses, PAM, libseccomp, systemd, acl or attr.
- **Called functions:** no loaded library, neither validator nor the `openssl` program
  imports `glob`, `regcomp`, `regexec` or `catopen`.
- **`openssl s_client`:** both calls in the worker have `-verify_return_error`, so the
  connection ends at the first certificate error. Both have a time limit.
- **Validators:** `dciodvfy` works in a container with a read-only file system. Neither
  validator links `libgomp` or imports the aligned `operator new`.
- **Started programs:** the worker, the validators and `openssl` only
  ([`cybersecurity.md`](../../cybersecurity.md), intake of 0.4.0-rc.1).

## What remains

CVE-2026-102010, CVE-2026-114691, CVE-2026-115455 and CVE-2026-115456 are in C++ headers. If
the validators' source uses these functions, the flaw is in the validators themselves,
and an update of the Debian package would not remove it. Their source was not searched.

A crafted DICOM file could then crash a validator or corrupt its memory. A crash gives an
engine error, never a pass. The validator runs as uid 10001; the provided Compose file adds a
read-only file system, no capabilities and `no-new-privileges`. It can still write to
LibreDVT's data directory.

## Limits

- Ratings and descriptions are those of 2026-12-28; many entries are new and may change.
- Not every type of test step was run for the list of loaded libraries.
- LibreDVT was not attacked with these vulnerabilities.

## Decision

The 180 entries are accepted for 0.4.0. Scan and assess again at each release and update a package
when Debian has a fix. For the four C++ entries, search the dicom3tools source for the next version.
