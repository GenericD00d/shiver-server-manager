# Tested versions

Updated with each release. The manager offers every published Sharkord release; these are the ones checked. The manager pins each checked version's Linux builds by SHA-256 (`internal/sharkord/tested.go`) and refuses one that has changed since. "CI" means the automated tests ran there on every change; "manual" means it was checked by hand for the release.

| Manager | Sharkord | Plugin SDK | Shiver plugin | Caddy | Systems |
| --- | --- | --- | --- | --- | --- |
| Unreleased | 0.0.35 (CI; first start, owner token, `/healthz`, stop signals, plugin switches and the update from 0.0.34 also run by hand); 0.0.34 as 0.4.1 | 3 from 0.0.35; 2 before | needs a release built for SDK 3 on 0.0.35 | as 0.2.0 | as 0.2.0 |
| 0.4.1 | 0.0.34 (CI) and 0.0.30 (CI); 0.0.33 as 0.3.5 | 2 | 0.3.2 (Shiver 0.2.7) | as 0.2.0 | as 0.2.0 |
| 0.3.5 | 0.0.33 (CI) and 0.0.30 (CI); 0.0.31 and 0.0.32 stop measured by hand | 2 | 0.3.2 (Shiver 0.2.7) | as 0.2.0 | as 0.2.0 |
| 0.3.4 | 0.0.33 (source checked; expected not to stop on SIGTERM, see below), 0.0.31 (source checked) and 0.0.30 (CI) | 2 | 0.3.2 (Shiver 0.2.7) | as 0.2.0 | as 0.2.0 |
| 0.3.2 | 0.0.31 (source checked; doesn't stop on SIGTERM, see below) and 0.0.30 (CI) | 2 | 0.3.2 (Shiver 0.2.7) | as 0.2.0 | as 0.2.0 |
| 0.2.0 | 0.0.30 | 2 | 0.3.2 (Shiver 0.2.7) | 2.11.7 (COPR), 2.11.x (apt), 2.11.4 (Tumbleweed), 2.10.0 (Leap 16) | Full tests: Ubuntu 24.04 amd64 and arm64, Debian 13, Fedora 44, AlmaLinux 9 and 10, openSUSE Tumbleweed and Leap 16 (CI; VMs amd64, SELinux enforcing on Fedora, AlmaLinux and Tumbleweed). Package install: Ubuntu 24.04 and 26.04, Debian 12 and 13, Fedora 43 and 44, AlmaLinux and Rocky Linux 9 and 10, openSUSE Leap 16 and Tumbleweed (CI, containers) |
| 0.1.0 | 0.0.30 | 2 | 0.3.2 (Shiver 0.2.7) | 2.11.9 | Ubuntu 24.04 amd64 and arm64 (CI); package install on Ubuntu 26.04 (CI, container) |

Still to be checked by hand before 0.1.0 is called done (see [docs/decisions.md](decisions.md), Open items): Ubuntu 26.04 and Linux Mint 22 on VMs, a real reboot with encrypted servers, the Sharkord desktop app against both certificate types, root certificates on an iPhone and an Android phone, UPnP on a real home router, firewalld, and a voice call between two machines.

**Sharkord 0.0.31 and newer ignore SIGTERM.** Measured under systemd on 2026-12-04: 0.0.30 stops in
0.02 seconds; 0.0.31, 0.0.32 and 0.0.33 (and 0.0.34, from its source, and 0.0.35, run by hand) wait out systemd's 90 seconds and are killed, with SIGINT
too. SIGHUP stops them at once, so `sharkord@.service` stops with `KillSignal=SIGHUP` (0.3.5;
with 0.3.4 and earlier, a stop on 0.0.31 and newer takes 90 seconds and ends with a SIGKILL). The
end-to-end tests run on 0.0.35.

**Sharkord 0.0.35 speaks plugin SDK 3** and refuses plugins built for SDK 2 (0.0.34 and older refuse
SDK 3). Plugins need a release built for SDK 3 before they run on it; see the admin guide, "Plugin
SDK changes".
