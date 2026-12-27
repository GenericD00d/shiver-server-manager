# Decisions

Decisions made with the owner, places this build differs from the
[implementation guide](design/implementation-guide.md), and bugs found along the way, oldest first.
The guide and [checklist](design/checklist.md) stay as written; this file records what changed.

## 2026-11-09: Names, defaults and where releases come from

- **Name:** "Shiver Server Manager". The binary, package, log and manager folders use `shiver-server-manager` everywhere the guide says `sharkord-manager`. All names live in `internal/paths/paths.go`.

  | Guide | This build |
  | --- | --- |
  | `sharkord-manager` (binary, package, PAM service, sudoers file) | `shiver-server-manager` |
  | `/etc/sharkord-manager/`, `/var/lib/sharkord-manager/` | `/etc/shiver-server-manager/`, `/var/lib/shiver-server-manager/` |
  | `/run/sharkord-manager.lock`, `/var/log/sharkord-manager.log` | `/run/shiver-server-manager.lock`, `/var/log/shiver-server-manager.log` |
  | `/etc/caddy/sharkord-manager/global.caddy` | `/etc/caddy/shiver-server-manager/global.caddy` |
  | `sharkord-admins` group | `shiver-admins` |
  | "Managed by sharkord-manager" | "Managed by shiver-server-manager" |

  Names that describe Sharkord itself keep Sharkord's name: `sharkord@.service`, `sharkord-<id>` users, `/opt/sharkord`, `/var/lib/sharkord`, `/var/backups/sharkord`, `sharkord:<id>` firewall labels.
- **Backups:** by default twice a day, at 00:00 and 12:00, keeping 14 (one week). Since 0.1.5 each server has its own schedule (times and days, local time), retention (count and/or age) or none, in `state.Instance.Backups`. The timer runs `backup --scheduled` every 5 minutes; it backs up a server when its latest scheduled time has passed since its newest backup, so a missed slot (machine off) is caught up once, not once per slot. It looks without the lock first so it only waits when a backup is owed. Age retention never drops the newest backup.
- **Other defaults:** 10 GiB containers, health check every 5 minutes (unchanged from the guide).
- **Releases:** GitHub repository `GenericD00d/shiver-server-manager`.
- **Sharkord versions:** only v0.0.30 on the tested list to start (plugin SDK 2).
- **Development:** Go on Windows. Linux-only code sits behind build tags, with stand-ins so it builds and tests on Windows; CI runs the real thing on Ubuntu 24.04, amd64 and arm64.

## 2026-11-09: Where this build differs from the guide

- **Port check:** the guide's test bind is used, not the checklist's `ss -lntu`.
- **UPnP:** the `goupnp` library is used, not `upnpc`, so the package doesn't need to suggest `miniupnpc`.
- **Operation record:** the instance's `operation` field is an object (`name`, `lastStep`, `failedStep`, `error`, `startedAt`) rather than just a name, so repair knows where to resume.
- **State file:** it also stores `fixedPublicIPv4`, for when the admin sets the address by hand, `upnp`, the test CA, and each operation's `params` (a move's source and target).
- **systemctl instead of D-Bus:** units are controlled through `systemctl` via the runner (testable with the fake), not go-systemd's D-Bus client.
- **Secret settings:** `SHARKORD_OIDC_CLIENT_SECRET` stays out of the records; it lives only in the env file and is carried over when the file is rewritten.
- **Alert settings:** email and webhook settings (including an SMTP password) are in `/etc/shiver-server-manager/alerts.json` (root, 600), not the vault, because the health timer runs without unlocking it.
- **Self-signed root name:** "Shiver Server Manager Root" rather than "Sharkord Manager Root".
- **Packaging with nfpm directly:** the guide names GoReleaser (with nfpm). Since cgo means building each architecture on its own runner anyway, CI and the release workflow call nfpm directly with `packaging/nfpm.yaml`. `miniupnpc` isn't suggested (the manager uses goupnp); `util-linux`, `iproute2` and `e2fsprogs` are listed as dependencies.
- **Commands added for the menu:** `instance domain`, `instance limits`, `instance grow`, `remove-everything`, `backup list`, `storage backup-location`, `firewall upnp`, `health alerts`.
- **Prototype answered:** a digits-only `SHARKORD_OIDC_CLIENT_ID` written as `'"12345"'` passes through systemd and Sharkord reads it as text (CI checks this). The unit's hardening, as written, runs Sharkord and voice fine.
- **Who may run setup:** while `shiver-admins` has no members, anyone with root through sudo can run setup (they're setting the server up) and becomes the first admin. Once it has members, setup needs an admin login like everything else.
- **Admins:** removing the last admin is refused, since nobody could then log in except root without sudo.
- **Passphrases:** vault (and later export) passphrases need at least 12 characters.
- **Scripted answers:** with `--password-stdin` and `--passphrase-stdin`, answers are read one per line in the order asked: the login password first, then passphrases. On stdin a new passphrase is read once, not twice. Setup's recovery-key confirmation is the next stdin line.
- **Secrets in memory:** age takes passphrases and keys as Go strings, which can't be wiped. Byte slices are cleared where the code owns them; `Key.Forget` drops the vault key. Everything typed in secret is added to the runner's redaction list.
- **Exit code 3** also covers a wrong vault passphrase or recovery key, a paused login, and no terminal to ask on.

## 2026-11-09: A web page, at the owner's request

- **Reach:** a root service (`shiver-server-manager-web`, off until `web enable`) listening on `127.0.0.1:8443` only. Admins use an SSH tunnel, or opt in to an admin domain that Caddy proxies (`/etc/caddy/sites/_admin.caddy`).
- **One code path:** each web action runs the same CLI command as a child process (root, no sudo user, `--yes --passphrase-stdin --acting-user <admin>`), so the web page reuses everything the e2e tests cover. The browser never sends a command line: `internal/web/actions.go` maps named actions to fixed commands, validating every input (IDs, domains, absolute paths, no leading `-`). A test checks every action builds a command the CLI accepts.
- **Security:** PAM login (a second hidden prompt becomes a code field), the same throttle and group check; in-memory sessions (HttpOnly, SameSite=Strict, Secure behind Caddy), 10-minute idle and 24-hour limits; password again for tokens, deletes, restores, vault changes and remove-everything; changes need an app header and same origin; unknown Host headers are refused (DNS rebinding); strict CSP. Secrets passed on stdin are blanked out of job output; the secret token is returned once and kept nowhere.
- **Front end:** React 19, Vite, Tailwind 4, with components copied from Sharkord's `packages/ui` (MIT) and its theme tokens, following the guide's "a web interface should use Sharkord's own stack". The built files in `internal/web/dist` are committed (the binary embeds them) and rebuilt in CI and releases.

## 2026-11-09: Verified against Sharkord v0.0.30 source

Env variable names; first-start token output (chalk-coloured, printed after the "access token" lines); `randomUUIDv7()` tokens hashed with `js-sha256` (lowercase hex) into `settings.secret_token`; `/healthz` returns `{"status":"ok",...}`; `PLUGIN_SDK_VERSION = 2`; the log lines `Plugin loaded: <id>@v<version> by <author>` and `Failed to load plugin <id>: <error>`; `settings.enable_plugins` and the `plugin_data` table; release assets `sharkord-linux-x64`, `sharkord-linux-arm64`, `release.json`. Shiver v0.2.7 ships `shiver-plugin-0.3.2.zip` and `SHA256SUMS.txt`.

## 2026-11-10: Verified on the owner's server

- **Self-update from the web page, 0.1.4 to 0.1.5**, with a GitHub token for the private repository: installed, the web page restarted on the new version.
- **Voice through a home router (Telia F1):** works with each voice port forwarded on its own; the router accepted a 40000-40999 range rule and silently ignored it.

## 2026-11-12: Other distributions, at the owner's request

The guide targets Ubuntu. The manager now also runs on Debian 12 and 13, Fedora 43+, RHEL/AlmaLinux/Rocky 9 and 10, and openSUSE Tumbleweed and Leap 16 (`internal/distro`). Arch is left out: it no longer packages Caddy.

- **One build:** binaries are built inside AlmaLinux 8 (glibc 2.28, older than any supported system's; `packaging/build.sh`), with `-D_GNU_SOURCE` for the PAM library's `RTLD_NEXT`. One `.deb` and one `.rpm` per architecture.
- **Caddy:** Debian's, Ubuntu's, Fedora's and EPEL's own Caddy is too old; it comes from the Caddy project's apt repository or COPR (a `.repo` file written directly, no dnf plugin). openSUSE's own is used. The minimum is now 2.10.0 (Leap 16's, which CI runs); `renewal_window_ratio` is left out below 2.11, which doesn't know it.
- **openSUSE's Caddy unit** starts with `--resume` and reloads without `--force`; a drop-in (`caddy.service.d/shiver-server-manager.conf`) makes it behave like Caddy's own.
- **SELinux:** on Fedora and RHEL, Caddy from COPR and Sharkord run unconfined; nothing extra is needed (CI runs them enforcing). openSUSE Tumbleweed labels `/usr/bin/caddy` `httpd_exec_t`, so Caddy runs as `httpd_t`: it may not create its admin socket in `/var/lib/caddy` (`httpd_var_lib_t`) nor connect out. Where Caddy is labelled that way, the socket moves to `/run/caddy/admin.sock` (a `RuntimeDirectory` in the drop-in; httpd_t's sockets in /run get their own type) and setup switches on `httpd_can_network_connect`.
- **PAM file:** the `.deb` ships it (`common-auth`); the `.rpm`'s postinst writes it for the system's stack (`password-auth` on Fedora/RHEL, `common-auth`/`common-account` on openSUSE) and removes it on erase.
- **Firewall:** setup offers ufw on Debian and Ubuntu, firewalld elsewhere (SSH ports opened with `firewall-offline-cmd` before it starts).
- **Self-update** picks the `.deb` or `.rpm` and runs apt, dnf or zypper (`--allow-unsigned-rpm`: the packages aren't signed; SHA256SUMS over HTTPS vouches for them).
- **CI:** package installs on 12 distribution containers; the full end-to-end tests inside Debian 13, Fedora 44, AlmaLinux 9 and 10, openSUSE Tumbleweed and Leap 16 cloud images under KVM (`test/vm`), amd64 only. The browser tests (voice, web page) still run on Ubuntu only.

## 2026-11-13: Follow the Shiver standard

**Why:** the four Shiver repos share one maintainer, and agents do most of the writing, so they keep the same files, checks and security baseline ([standards.md](standards.md)).

**Consequences:** AGENTS.md, ARCHITECTURE.md, SECURITY.md and RELEASING.md are new. This file was `NOTES.md`, and the guide and checklist moved under `docs/design/`. `scripts/check-docs.py` checks the structure in CI.

## 2026-11-13: Pin CI's actions and build image; leave the test images current

**Why:** a moved tag must not change what CI runs or what a release is built in. The distribution images in the `install-scripts` job are different: they are there to catch each distribution's current image breaking the install scripts, and that job holds no secrets.

**Consequences:** every action is pinned to a commit SHA, `almalinux:8` (the release build image) by digest, and the browser tests install from a lockfile. Dependabot proposes action updates monthly. The test images stay unpinned, with a comment in `ci.yml` saying why.

## 2026-11-13: Root works in a server's data folder only through os.Root

**Why:** the data folder belongs to the server's own user, so a path root builds into it can't be trusted to stay inside it. Stopping the server first narrows the window but doesn't close it; `os.Root`, which never follows a link out of its folder, does.

**Consequences:** `backup.Read`, `backup.Write` and the plugin unpacker all go through a root on the folder they work in. Unpack staging folders stay root-owned (`stagingDir`); only the database copy's folder is the server user's (`vacuumDir`). `swapPlugin` walks and changes modes through a root, and refuses any link. Each has a test that plants a link and checks nothing outside is touched.

## 2026-11-13: Offer every published Sharkord release, at the owner's request

The manager offered only the versions in `internal/sharkord/tested.go`, so a new Sharkord release stayed hidden until a manager release added it. It now offers every published release (drafts and pre-releases left out), and creates, updates and imports with the newest by default. `tested.go` keeps the facts the manager relies on for the versions checked by hand; a newer release takes the newest entry's facts (`FactsFor`). A wrong guess is contained: plugin manifests are checked against the SDK, Sharkord refuses a plugin built for another, a plugin that doesn't load and an update that doesn't start both roll back, and every change is backed up first. The health check announces a new release when it runs online.

## 2026-11-13: Verified against Sharkord v0.0.31 source

Compared with v0.0.30: `PLUGIN_SDK_VERSION` is still 2; no database migrations, data paths, `/healthz`, token or first-start changes; the plugin log lines are the same; env names only gained `SHARKORD_WEBRTC_ANNOUNCED_ADDRESS_V6` and `SHARKORD_WEBRTC_INTERNAL_ANNOUNCED_ADDRESS`; the release assets are the same. New: plugins can be uploaded from Sharkord's own settings page (`POST /plugin-upload`), which the manager doesn't use.

## 2026-11-14: Pick the Sharkord version, newest by default, at the owner's request

Creating, importing and updating a server each offer a list of the published Sharkord releases,
newest first and chosen unless another is picked: a dropdown on the web page, a choice in the
terminal menu, and `--version` on the commands (`import` gained it). `instance versions` lists
them; the page reads it as `versions`. An update lists only releases newer than the server's own.
The list comes from GitHub's API, which limits unauthenticated calls per address, so when it doesn't
answer a picked version is taken as given (the download is still checked against its release's
`release.json`) and the default is the newest checked version (`Client.Offered`).

The end-to-end tests, run on 0.0.31 for the first time, showed it doesn't exit on SIGTERM: every
stop waits out systemd's 90 seconds and is killed. The tests now create and import on 0.0.30
(`e2eSharkord`), since what they check is the manager; docs/tested-versions.md records the problem
for admins.

## 2026-12-03: Verified against Sharkord v0.0.33 source

Compared with v0.0.31 (0.0.32 is covered by the same diff): `PLUGIN_SDK_VERSION` is still 2 (the SDK only gained `users.update`, plugin pages and multi-value settings); env names, data paths, `/healthz`, the first-start token output, the token hash and the plugin log lines are the same; the release assets are the same. Four database migrations (0041 to 0044: settings for link previews, the media proxy and signed asset URLs, and a `metrics_samples` table). Sharkord runs them on start; an update that doesn't start rolls back to the pre-update backup, so the older version never sees the migrated database. The interface folder now holds `.br` and `.gz` copies, which backups already skip with the rest of `interface/`. mediasoup is still 3.32.2 and there is still no signal handler, so 0.0.33 is expected to stop as slowly as 0.0.31; not yet run, since no Linux machine was to hand. `e2eSharkord` stays on 0.0.30.

## 2026-12-04: Stop Sharkord with SIGHUP

**Why:** measured on GitHub's Ubuntu 24.04 runners, each Sharkord release run as a transient systemd
unit (`systemd-run`, its own user and `HOME`, autoupdate off), started, `/healthz` answering, then
`systemctl stop` timed: 0.0.30 stops in 0.02 seconds; 0.0.31, 0.0.32 and 0.0.33 all time out at 90
seconds and are killed (`Result=timeout`). On 0.0.33, `KillSignal=SIGINT`, `KillMode=mixed` and
both together time out the same way; `KillSignal=SIGHUP` stops it in 0.02 seconds with
`Result=success`. By the time systemd kills, only the main process is left, so the mediasoup worker
does exit. Sharkord has no signal handler of its own, so up to 0.0.30 SIGTERM ended it by default;
from 0.0.31 something in the process listens for SIGTERM and SIGINT, which turns off that default
without exiting. The likely source is 0.0.31's mediasoup update (3.19.19 to 3.32.2); the worker also
went from several threads to one, as `disableLiburing: true` was dropped.

**Consequences:** `sharkord@.service` sets `KillSignal=SIGHUP`. It ends Sharkord as abruptly as
SIGTERM did on 0.0.30, and far sooner than the SIGKILL it got before; SQLite's journal keeps the
database whole either way. The end-to-end tests move to 0.0.33.

Moving them showed one more thing: on CI's runners, Chromium reports its language as `en-US@posix` (the
runner's POSIX locale), and Sharkord 0.0.33 throws `Invalid language tag: en-US@posix` at start, so
the voice test saw a blank page; 0.0.30 doesn't. Real browsers report tags like `en-US`, so this
only touches the test, which now sets `locale: 'en-US'` and logs uncaught page errors.

## 2026-12-10: Count login attempts before PAM, and the web page's apart from the terminal's

**Why:** a review found the pause could be outrun. Attempts were counted only after PAM failed, the
web page built a new throttle for each request, and nothing locked the counts file between the CLI
and the web page. With the page on a domain, guesses in parallel got far more than 5 tries, and
failures on the page could keep an admin's terminal login paused.

**What:** an attempt counts when it starts, under a mutex and a flock on the counts file; a success
clears the username's count. The web page shares one throttle and runs at most 4 password checks at
once (a 429 past that). At the owner's choice, web attempts are counted by client address and
username, and by address alone at 20, apart from the terminal's per-username count. The address is
the rightmost `X-Forwarded-For` entry when the request comes from Caddy on loopback; an IPv6 client
counts by its /64. A success forgets only its own attempt from the per-address count, so logging in
neither adds up nor wipes other failures. Every save drops expired entries, and the file keeps at
most 10,000 keys.

**Tested by:** `TestThrottleHoldsUnderParallelAttempts` (failed before the change: all 50 parallel
attempts reached PAM), `TestParallelLoginsShareTheThrottle`, `TestLoginsAtOnceAreCapped`,
`TestWebFailuresDontPauseTheTerminal`, `TestClientLimitSpansUsernames`,
`TestSuccessForgetsOnlyItsOwnClientAttempt`, `TestStaleKeysArePruned`, `TestKeysAreCapped`,
`TestClientAddr`.

## 2026-12-10: Log in once, before any command runs

**Why:** a review found that, although AGENTS.md said the login was enforced in `PersistentPreRunE`,
that hook only checked Linux, root and file ownership; each command logged in itself. Every command
did, but sudoers lets admins run any command as root with no password, so one that forgot would
have skipped the login. `noRootNeeded` also matched a command's own name, so a future subcommand
called `version` or `help` would have skipped the root checks.

**What:** `PersistentPreRunE` now logs in for every command, by full path, except `version`, `help`,
`completion` and `internal-*` (no root needed) and the menu and `web serve` (their own login).
`login` does nothing once the run has a session, so commands run from the menu don't ask again.
`TestEveryCommandLogsIn` walks the whole command tree.

## 2026-12-10: Cap what a restore unpacks

**Why:** a review found that restores and imports unpacked with no size limit, although SECURITY.md
and AGENTS.md said archives were unpacked under size caps. A small archive that decompresses to a
huge file could fill the disk and stop every server on the machine.

**What:** `backup.Read` refuses an entry whose size would take the total past the lower of 1 TiB and
the destination's free space less a margin: 1 GiB, or a twentieth of a smaller file system, since
an encrypted server's container can be 1 GiB in all (the end-to-end import into one failed with a
flat 1 GiB). The size comes from the tar header, which is all the
reader will give for that entry, so it's checked before anything is written; the caller removes the
staging folder. `TestReadStopsAtSizeCap`.

## 2026-12-10: Name the programs run outside internal/run, and check Docker names

**Why:** a review found six direct `os/exec` calls, though AGENTS.md said every program ran through
`internal/run`, and that the container name after `docker:` reached `docker inspect` and `docker
stop` unchecked. All the calls used fixed programs and argument lists, so nothing was injectable,
but the rule and the code disagreed.

**What:** `docker stop` now runs through `internal/run`. The other five run as another user or
stream output, which `internal/run` doesn't do, so AGENTS.md names them, and
`TestNoOtherFileImportsOSExec` fails if any other file imports `os/exec`. Container names are
checked against Docker's own pattern and passed after `--`.

## 2026-12-10: Build the plugin list in, at the owner's request

**Why:** the manager read `plugins.json` from the repository's main branch at run time, and accepted
any repository it named. A commit to main changed, within the hour, where every installed manager
took plugins from, with no release involved; plugins run inside Sharkord with a server's data.

**What:** at the owner's choice (bundled rather than live), `plugins.json` is embedded with
`go:embed` (`plugins.go`), so the list changes only with a release, and `Catalog.Check` refuses
repositories outside `GenericD00d/`. Plugins' releases are still read live. The live list existed so
a token could read it while the repository was private; that's no longer needed.

## 2026-12-10: Pin the tested Sharkord builds

**Why:** a review found that Sharkord binaries were checked only against the `release.json` in the
same upstream release, so a changed upstream release of a tested version would install without
notice.

**What:** each `Tested` entry now holds both Linux builds' SHA-256, and `Install` refuses a tested
version whose `release.json` gives anything else. Versions not on the list keep the release's own
check. The hashes for 0.0.30, 0.0.31 and 0.0.33 were taken from each `release.json` on 2026-12-10
and matched against the downloaded files. `TestInstallChecksTestedChecksum`,
`TestTestedVersionsPinBothBuilds`.

## 2026-12-11: Releases are signed with Shiver's update key, at the owner's request

**Decision:** the manager refuses its own packages, the plugins in `plugins.json` and the companion
plugin unless their checksum file carries a minisign signature from the Shiver key. That is the key
Shiver's desktop updater already checks, so the family has one key, already kept offline with two
backups. Signing happens on the owner's machine; CI publishes releases as drafts.

**Why:** checksums from the same release prove a download is intact, not who made it. Anyone with
the GitHub account or a release token could publish a release installed managers would run as root.

**Consequences:** the first release that checks needs the latest plugin and Shiver releases signed
first (RELEASING.md). A lost or leaked key is replaced only by a manager release admins install by
hand. `.deb` and `.rpm` packages stay unsigned; the signed `SHA256SUMS` covers them.
A release cached (for an hour) by a manager from before this change has no signature address, so
it is looked up again instead of refused as unsigned.

## 2026-12-13: Verified against Sharkord v0.0.34 source

Compared with v0.0.33: `PLUGIN_SDK_VERSION` is still 2 (the SDK gained a slot beside channel names); env names, data paths, `/healthz`, the first-start token output, the token hash, the plugin log lines and the release assets are the same, and there are no database migrations. mediasoup is unchanged and there is still no signal handler, so `KillSignal=SIGHUP` still applies. Its server changes are security fixes (role and channel permission checks, the media proxy's SSRF, OIDC linking, secret plugin settings in the log). Both Linux builds' SHA-256 were taken from `release.json` and matched the downloaded files. The end-to-end tests move to 0.0.34.

## 2026-12-20: Verified against Sharkord v0.0.35, the first plugin SDK change

Compared with v0.0.34, from the source and the x64 build run by hand (as root, outside systemd):

- **`PLUGIN_SDK_VERSION` is 3**, still an exact match: 0.0.35 logs `Failed to load plugin <id>: This
  plugin was built for SDK v2, but this server runs SDK v3. ...` and starts without it; 0.0.34 and
  older refuse SDK 3 the same way. The plugin log lines are otherwise the same.
- **Database switches still work:** `settings.enable_plugins` and `plugin_data (plugin_id, enabled,
  settings)` are unchanged, and switching a plugin on in Settings does nothing more than set
  `enabled` before loading it. A plugin switched on with `EnableInDB` while stopped loaded on start.
- **Migrations 0045 to 0053.** 0046 switches off every plugin with a row in `plugin_capabilities`
  for a command, action or route (an admin had changed who may use it) and deletes those rows, so
  the admin reviews the plugin's new permission keys before switching it back on. The manager
  switches plugins on only on a first install, so it leaves these off; it now says a plugin may be
  switched off when Sharkord says nothing about it after an install, since a switched-off plugin is
  skipped without a word (at debug level). Run for real: a 0.0.34 database with two SDK 2 plugins,
  one with an action override, started on 0.0.35: `/healthz` answered, one plugin failed to load
  on its SDK, the other was off. The rest add plugin DMs, indexes, `messages.command_plugin_id`,
  password recovery codes and two permission grants; an update that doesn't start still rolls back
  to the pre-update backup.
- **The same:** env names (`config.ts` and `utils/env.ts` unchanged), data paths (`helpers/paths.ts`
  unchanged; the folder holds the same entries), `/healthz` (`{"status":"ok",...}`), the
  first-start output (`FirstStart` captured the token and `CheckToken` matched it in
  `settings.secret_token`), and the release assets and `release.json`. New: `POST /reset-password`
  and recovery codes, which the manager doesn't use.
- **Stop:** still no signal handler and mediasoup is unchanged; SIGTERM was ignored for 15 seconds
  until stopped by hand, SIGHUP stopped it and its mediasoup worker in under 2 seconds, so
  `KillSignal=SIGHUP` still applies.

Both Linux builds' SHA-256 were taken from `release.json` and matched the downloaded files. The
end-to-end tests move to 0.0.35; `TestE2EShiver` installs Shiver's latest release, so it needs a
Shiver release with the plugin built for SDK 3.

**The cutover:** the manager installs a plugin only when its manifest's SDK matches the server's
(`FactsFor`), so on 0.0.35 a plugin is refused before anything changes until its release built for
SDK 3 is out, and on 0.0.34 a release built for SDK 3 is refused with "update Sharkord first". A
server updated to 0.0.35 keeps its SDK 2 plugins, which Sharkord won't load: the update still
succeeds, since the server itself is healthy and members can still talk, and `instance update`,
`import` and the health check name the plugins. Refusing the update instead would hold back
Sharkord's security fixes until every plugin had a new release.

## 2026-12-27: The manager no longer refuses a plugin for its plugin SDK

This replaces "The cutover" above. The manager took a plugin only when its manifest's SDK matched
the one it had on file for the server's Sharkord. For a Sharkord newer than `tested.go` that is a
guess from the newest entry, and it was wrong: 0.4.1 took 0.0.35 for SDK 2, refused every plugin
built for SDK 3, and said the server spoke SDK 2.

Sharkord makes the same check itself when it loads a plugin, and is always right about it. So the
manager installs any plugin, and when Sharkord logs that it couldn't load it, passes on the reason
and puts the previous copy back, as for any other failure to load. A mismatch now costs a backup
and a restart before it's refused.

The warnings about installed plugins the server's Sharkord won't load stay, since they stop
nothing, but only for versions on the tested list, whose SDK is known.

## Open items

- **Report to Sharkord that 0.0.31 and newer ignore SIGTERM and SIGINT** (2026-12-04 below), with
  the reproduction there. Once a release exits on SIGTERM again, `KillSignal=SIGHUP` can go.

Manual checks still to do:

- **A real reboot with encrypted servers:** CI simulates it (service stopped, container closed); try a real reboot on a VM.
- **A second VM for the voice test:** CI runs the browsers on the same machine, so traffic doesn't cross a real firewall.
- **Import from a running Docker container:** CI covers a plain data folder and exports; try `import docker:<name>` with the official image.
- **Sharkord update and rollback:** only one Sharkord version is tested, so `instance update` and its rollback haven't run against two real versions.
- **UPnP on a real home router:** covered by unit tests only. (firewalld is now covered by the Fedora, AlmaLinux and openSUSE VMs in CI.)
- **Shiver's statuses and role colours in a browser:** CI checks the plugin loads and its client bundle is served.
- **Interactive login on a real terminal:** CI checks logins through stdin only.
- **Two-factor login** (guide's "Prototype first"): try `libpam-google-authenticator`; the code forwards every PAM prompt, but it hasn't been tried.
- **sudo-rs on Ubuntu 26.04:** run the sudoers check there; CI only covers 24.04.

## Bug log

Problems found in the guide's design while building, and what was done.

### ExecStart can't reach the version link (fixed)

The unit runs `ExecStart=/var/lib/<manager>/bin/%i` as the instance's user, but the guide makes that folder root-only (700), so exec fails with permission denied. The state folder is now 711 (others can pass through, not list) and `bin/` 755; every file inside stays 600 or 700.

### ext4 labels are 16 bytes (fixed)

`mkfs.ext4 -L sharkord-<id>` is too long for IDs over 7 characters; the label is cut to 16.

### The 077 umask hid Caddy's folders (fixed)

Folders the manager creates under `/etc/caddy` came out 0700, so Caddy's own user couldn't read its config. Folders are now created with explicit modes.

### Opening a stopped WAL database as root (fixed)

A design change. Opening `db.sqlite` read-only as root when Sharkord is stopped makes SQLite create root-owned `-shm`/`-wal` files Sharkord then can't open. Database reads for token checks use a private copy; `VACUUM INTO` and the plugin switches run as the instance's own user, through hidden `internal-*` commands of the same binary.

### `findmnt --verify` and existing fstab problems (fixed)

A server's fstab can already have errors (GitHub's runners do), so the check compares error counts before and after adding the line.

### Restore and encrypted data (fixed)

A design change. Restoring "beside the current folder" would put an encrypted server's data on the bare disk. Restores and imports unpack into a staging folder inside the data folder, then swap with renames.

### Removing the package removes the unit template (documented)

`sharkord@.service` lives in `/usr/lib`, so `apt remove` takes it away: running servers carry on, but don't start after a reboot until the package is reinstalled. The admin guide says so; changing it would mean the manager writing the unit into `/etc/systemd/system` itself.

### udev may not record a freshly formatted drive (fixed)

`lsblk` can show no file system for a drive formatted moments before (always, for loop devices on some kernels). The manager waits for udev, and reads a named drive directly with `blkid -p` if it's still missing.

### New members get a welcome dialog (fixed)

In the tests only: the voice test presses Skip before joining.

### Voice channel rows are aria-disabled (fixed)

In the tests only: Sharkord marks channel rows aria-disabled when a member can't drag them; the voice test clicks with force.

### Hidden commands reachable through sudo (fixed)

`internal-vacuum` and `internal-enable-plugins` skipped the login and took any paths, and the sudoers rule lets admins run the binary as root with any arguments, so they were a way past the login. They now refuse root (`refuseRoot` in `internal/cli/cli.go`); the manager only starts them as a server's own user. Any future hidden command needs the same check.

### Root could be led outside a server's data folder (fixed)

Restores and plugin installs unpacked as root into a staging folder the server's own user could change, and backups read that folder by path. All three now go through `os.Root`, and the staging folders stay root's. Found by the 2026-11-13 review.

### The web login confirmed passwords for accounts outside the admins group (fixed)

PAM checks the password before the group, and the page named the group only when the password was right. It now gives one message for both, and logs the real reason. Found by the 2026-11-13 review.

### Releases were built with a Go whose HTTP server could crash (fixed)

Go 1.27.3's `net/http` has a race in `MaxBytesReader` that can crash an HTTP/1 server (GO-2026-6859), and the web page is one. The `govulncheck` step added on 2026-11-13 found it on its first run. `go.mod` now asks for Go 1.27.4, which every CI and release build reads.

### Two unit tests depended on where they ran (fixed)

`TestNonLinuxOrNonRootRefused` expected a refusal that only happens when the tests aren't root, and `TestHealth` read the real free space, so both failed in a root container or on a nearly full disk. The first now skips as root; the health check reads space through `Sys.DiskSpace`, which the test harness sets to a roomy disk, and `TestHealth` checks the low-space warning with numbers of its own.

### The e2e tests raced the health timer (fixed)

CI stops the health and backup timers before the end-to-end tests, but `setup` (the first test)
starts them again, and the health timer's boot delay has passed by then, so it fires at once. Its
run holds the manager's lock, which made the next commands fail with "another run of the manager
holds the lock", on whichever systems the run was slow. The tests now stop the timers again after
every `setup` and wait for a run they started to finish (`quietTimers`). Admins aren't affected:
their commands wait for the lock.
