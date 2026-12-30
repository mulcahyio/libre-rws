# Scan entries of 0.4.0 (final build) not rated HIGH

Made by `assess.py` from the full Trivy report: 200 entries, 128 different vulnerabilities.

| Vulnerability | Rating | Packages | Assessment |
|---|---|---|---|
| CVE-2011-3374 | LOW | apt, libapt-pkg7.0 | Not started and not loaded by LibreDVT |
| TEMP-0841856-B18BAF | LOW | bash | Not started and not loaded by LibreDVT |
| CVE-2022-0563 | LOW | bsdutils, libblkid1, liblastlog2-2, libmount1, libsmartcols1, libuuid1, login, mount, util-linux | Flaw in the programs `chfn` and `chsh`; not started. Only `libuuid1` of this group is loaded |
| CVE-2026-3184 | MEDIUM | bsdutils, libblkid1, liblastlog2-2, libmount1, libsmartcols1, libuuid1, login, mount, util-linux | Flaw in the `login` program; not started. Only `libuuid1` of this group is loaded |
| CVE-2017-18018 | LOW | coreutils | Not started and not loaded by LibreDVT |
| CVE-2025-5278 | LOW | coreutils | Not started and not loaded by LibreDVT |
| CVE-2026-56391 | LOW | coreutils | Not started and not loaded by LibreDVT |
| CVE-2026-56392 | LOW | coreutils | Not started and not loaded by LibreDVT |
| CVE-2026-102473 | LOW | dash | Not started and not loaded by LibreDVT |
| CVE-2026-102474 | LOW | dash | Not started and not loaded by LibreDVT |
| CVE-2026-53910 | LOW | diffutils | Not started and not loaded by LibreDVT |
| CVE-2026-102010 | MEDIUM | gcc-14-base, libgcc-s1, libstdc++6 | Code of this kind is compiled into a program, so the image cannot show whether the validators have it. See README, *What remains* |
| CVE-2026-114690 | MEDIUM | gcc-14-base, libgcc-s1, libstdc++6 | Only in programs built in parallel mode, which need `libgomp`; the validators do not link it |
| CVE-2026-114691 | MEDIUM | gcc-14-base, libgcc-s1, libstdc++6 | Code of this kind is compiled into a program, so the image cannot show whether the validators have it. See README, *What remains* |
| CVE-2026-115455 | MEDIUM | gcc-14-base, libgcc-s1, libstdc++6 | Code of this kind is compiled into a program, so the image cannot show whether the validators have it. See README, *What remains* |
| CVE-2026-115456 | LOW | gcc-14-base, libgcc-s1, libstdc++6 | Code of this kind is compiled into a program, so the image cannot show whether the validators have it. See README, *What remains* |
| CVE-2026-125709 | MEDIUM | gcc-14-base, libgcc-s1, libstdc++6 | Needs failing writes to a file; the validators only read (they work in a read-only container) |
| CVE-2026-95619 | MEDIUM | gcc-14-base, libgcc-s1, libstdc++6 | Aligned `operator new`; not imported by the validators |
| CVE-2026-54370 | MEDIUM | libacl1 | Not started and not loaded by LibreDVT |
| CVE-2026-54371 | MEDIUM | libattr1 | Not started and not loaded by LibreDVT |
| CVE-2026-42250 | MEDIUM | libbz2-1.0 | Flaw in the program `bzip2recover`; not started |
| CVE-2010-4756 | LOW | libc-bin, libc6 | `glob`: not called by the worker, its libraries or the validators |
| CVE-2018-20796 | LOW | libc-bin, libc6 | `regexec`: not called by the worker, its libraries or the validators |
| CVE-2019-1010022 | LOW | libc-bin, libc6 | Makes another flaw easier to use; no flaw by itself (glibc developers) |
| CVE-2019-1010023 | LOW | libc-bin, libc6 | Needs `ldd` on a hostile program; LibreDVT does not run `ldd` |
| CVE-2019-1010024 | LOW | libc-bin, libc6 | Makes another flaw easier to use; no flaw by itself (glibc developers) |
| CVE-2019-1010025 | LOW | libc-bin, libc6 | Makes another flaw easier to use; no flaw by itself (glibc developers) |
| CVE-2019-9192 | LOW | libc-bin, libc6 | `regexec`: not called by the worker, its libraries or the validators |
| CVE-2026-145112 | MEDIUM | libc-bin, libc6 | `regcomp`, `regexec`: not called by the worker, its libraries or the validators |
| CVE-2026-146837 | MEDIUM | libc-bin, libc6 | `catopen`: not called by the worker, its libraries or the validators |
| CVE-2026-148716 | MEDIUM | libc-bin, libc6 | Needs the resolver option `no-aaaa`, which only the administrator can set, and a hostile DNS server. Effect: the worker crashes and the step fails |
| TEMP-0000000-071C74 | UNKNOWN | liblzma5 | Flaw in xz compression; LibreDVT does not compress with xz |
| TEMP-0000000-6EAC3E | UNKNOWN | liblzma5 | Flaw in an xz filter; LibreDVT does not use xz |
| TEMP-0000000-BA0480 | UNKNOWN | liblzma5 | Flaw in xz compression; LibreDVT does not compress with xz |
| CVE-2025-6141 | LOW | libncursesw6, libtinfo6, ncurses-base, ncurses-bin | Not started and not loaded by LibreDVT |
| CVE-2026-137898 | LOW | libpam-modules, libpam-modules-bin, libpam-runtime, libpam0g | Not started and not loaded by LibreDVT |
| CVE-2026-54411 | MEDIUM | libpam-modules, libpam-modules-bin, libpam-runtime, libpam0g | Not started and not loaded by LibreDVT |
| TEMP-0000000-402D17 | UNKNOWN | libseccomp2 | Not started and not loaded by LibreDVT |
| TEMP-0000000-414660 | UNKNOWN | libseccomp2 | Not started and not loaded by LibreDVT |
| TEMP-0000000-43231F | UNKNOWN | libseccomp2 | Not started and not loaded by LibreDVT |
| TEMP-0000000-AE2C66 | UNKNOWN | libseccomp2 | Not started and not loaded by LibreDVT |
| TEMP-0000000-ED49F3 | UNKNOWN | libseccomp2 | Not started and not loaded by LibreDVT |
| TEMP-0000000-F88C7E | UNKNOWN | libseccomp2 | Not started and not loaded by LibreDVT |
| TEMP-0000000-FCA4C0 | UNKNOWN | libseccomp2 | Not started and not loaded by LibreDVT |
| CVE-2021-45346 | LOW | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2025-70873 | LOW | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-119371 | MEDIUM | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-119372 | MEDIUM | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-119375 | MEDIUM | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-119376 | MEDIUM | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-119377 | LOW | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-119378 | MEDIUM | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-119591 | MEDIUM | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-145576 | MEDIUM | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-145577 | MEDIUM | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-152923 | MEDIUM | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-154741 | MEDIUM | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-154742 | MEDIUM | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-156327 | MEDIUM | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-156328 | MEDIUM | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-156329 | MEDIUM | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-156330 | MEDIUM | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-156331 | MEDIUM | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-156332 | MEDIUM | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-156333 | MEDIUM | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-156334 | MEDIUM | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-156335 | MEDIUM | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-159445 | UNKNOWN | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-159446 | UNKNOWN | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-159447 | MEDIUM | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-159448 | UNKNOWN | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-159449 | UNKNOWN | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-159450 | MEDIUM | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-159451 | UNKNOWN | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-159452 | UNKNOWN | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-159453 | MEDIUM | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-159454 | MEDIUM | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-159455 | MEDIUM | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-159456 | UNKNOWN | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-159457 | MEDIUM | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-159458 | MEDIUM | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-159459 | UNKNOWN | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-159460 | UNKNOWN | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-159502 | UNKNOWN | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-159503 | UNKNOWN | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-159504 | UNKNOWN | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-161338 | UNKNOWN | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-161339 | UNKNOWN | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-162305 | UNKNOWN | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-162306 | UNKNOWN | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-162307 | UNKNOWN | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-162312 | UNKNOWN | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-50812 | MEDIUM | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-50813 | MEDIUM | libsqlite3-0 | Not started and not loaded by LibreDVT |
| CVE-2026-107495 | UNKNOWN | libssl3t64, openssl, openssl-provider-legacy | CCM with associated data in several calls; OpenSSL's TLS uses one call. LibreDVT does not call CCM itself |
| CVE-2026-120664 | LOW | libssl3t64, openssl, openssl-provider-legacy | Needs a program that goes on after a certificate error. Every `openssl s_client` call has `-verify_return_error`; the worker's own TLS has no callback that accepts errors |
| CVE-2026-121481 | LOW | libssl3t64, openssl, openssl-provider-legacy | Needs about 2 GB of input to one base64 call; OpenSSL limits a certificate chain to about 100 KB |
| CVE-2026-133887 | UNKNOWN | libssl3t64, openssl, openssl-provider-legacy | RSA with X9.31 padding; TLS does not select it by default. LibreDVT does not select it either |
| CVE-2026-136763 | UNKNOWN | libssl3t64, openssl, openssl-provider-legacy | TLS server with the GOST engine; the image has no such engine |
| CVE-2026-72896 | UNKNOWN | libssl3t64, openssl, openssl-provider-legacy | CCM with the key set before the parameters; cannot be reached through TLS. LibreDVT does not call CCM itself |
| CVE-2026-95690 | MEDIUM | libssl3t64, openssl, openssl-provider-legacy | DTLS only; LibreDVT uses TLS over TCP |
| CVE-2013-4392 | LOW | libsystemd0, libudev1 | Not started and not loaded by LibreDVT |
| CVE-2023-31437 | LOW | libsystemd0, libudev1 | Not started and not loaded by LibreDVT |
| CVE-2023-31438 | LOW | libsystemd0, libudev1 | Not started and not loaded by LibreDVT |
| CVE-2023-31439 | LOW | libsystemd0, libudev1 | Not started and not loaded by LibreDVT |
| CVE-2026-15059 | MEDIUM | libsystemd0, libudev1 | Not started and not loaded by LibreDVT |
| CVE-2007-5686 | LOW | login.defs, passwd | Not started and not loaded by LibreDVT |
| CVE-2024-56433 | LOW | login.defs, passwd | Not started and not loaded by LibreDVT |
| TEMP-0628843-DBAD28 | LOW | login.defs, passwd | Not started and not loaded by LibreDVT |
| CVE-2011-4116 | LOW | perl-base | Not started and not loaded by LibreDVT |
| CVE-2026-139841 | MEDIUM | perl-base | Not started and not loaded by LibreDVT |
| CVE-2026-139842 | MEDIUM | perl-base | Not started and not loaded by LibreDVT |
| CVE-2026-139843 | MEDIUM | perl-base | Not started and not loaded by LibreDVT |
| CVE-2026-139845 | MEDIUM | perl-base | Not started and not loaded by LibreDVT |
| CVE-2026-147836 | UNKNOWN | perl-base | Not started and not loaded by LibreDVT |
| CVE-2026-147837 | UNKNOWN | perl-base | Not started and not loaded by LibreDVT |
| CVE-2026-148636 | MEDIUM | perl-base | Not started and not loaded by LibreDVT |
| CVE-2026-151128 | MEDIUM | perl-base | Not started and not loaded by LibreDVT |
| CVE-2026-151129 | MEDIUM | perl-base | Not started and not loaded by LibreDVT |
| CVE-2026-15534 | MEDIUM | perl-base | Not started and not loaded by LibreDVT |
| CVE-2026-40558 | MEDIUM | perl-base | Not started and not loaded by LibreDVT |
| CVE-2026-82560 | MEDIUM | perl-base | Not started and not loaded by LibreDVT |
| TEMP-0517018-A83CE6 | LOW | sysvinit-utils | Not started and not loaded by LibreDVT |
| CVE-2005-2541 | LOW | tar | Not started and not loaded by LibreDVT |
| CVE-2026-18477 | MEDIUM | tar | Not started and not loaded by LibreDVT |
| CVE-2026-18508 | MEDIUM | tar | Not started and not loaded by LibreDVT |
| CVE-2026-5704 | MEDIUM | tar | Not started and not loaded by LibreDVT |
| TEMP-0290435-0B57B5 | LOW | tar | Not started and not loaded by LibreDVT |
