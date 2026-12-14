# Releasing

Releases are built by CI from a tag. Pushing `v<version>` runs `.github/workflows/release.yml`,
which builds the packages on one runner per architecture and publishes them as a GitHub release.
Installed managers find it through self-update.

## Versions

- **The tag is the version.** Nothing in the tree carries it. `release.yml` passes it to
  `packaging/build.sh`, which builds it in with `-X main.version`, and to nfpm, which names the
  packages as `selfupdate.PackageName` expects.
- **Before tagging**, turn `## Unreleased` in CHANGELOG.md into `## <version> (<YYYY-MM-DD>)`.
- **Versions compare** as `selfupdate.ValidVersion` and `selfupdate.Newer` read them: `v1.2.3`, with
  an optional pre-release part.
- **A published version is never deleted or replaced.** A bad release is fixed by the next version.
  Checksums only prove a download matches its own release, so "same version, same bytes" is the one
  guarantee left; reusing a number breaks it. A tag ruleset on `v*` (Settings, Rules) blocks
  deleting or moving a release tag.

## Keys

**One minisign key signs every Shiver release**: the desktop update key in Shiver's
[RELEASING.md](https://github.com/GenericD00d/Shiver/blob/main/RELEASING.md#keys), made and kept on
the owner's machine with two backups. Its public half is compiled into the manager as
`signing.PublicKey` (key id `1F229AF049A15B10`), and the manager refuses any download whose
checksum file doesn't carry a signature from it:

| What the manager downloads | Checksum file | Signature |
| --- | --- | --- |
| Its own packages (self-update) | `SHA256SUMS` | `SHA256SUMS.minisig` |
| A Shiver plugin from `plugins.json` | its `checksums` file, such as `<version>.json` | `<version>.json.minisig` |
| The companion plugin, from Shiver's releases | `SHA256SUMS.txt` | `SHA256SUMS.txt.minisig` |

The `.deb` and `.rpm` packages themselves aren't signed, which is why openSUSE needs
`--allow-unsigned-rpm`; the signed `SHA256SUMS` is what vouches for them.

Where it is on the owner's machine is in `KEYS.local.md`, which is git-ignored: a map with no key material, kept only in the owner's checkout.

The other secret is the optional **self-update token**: a GitHub token, stored by the manager, for
reading a private repository's releases.

## Building

`release.yml` runs these for each architecture (amd64 and arm64), each on its own runner because
PAM needs cgo:

```bash
cd internal/web/ui && npm ci && npm run build && cd -   # the binary embeds internal/web/dist
go test ./...
sudo visudo -cf packaging/sudoers
docker run --rm -v "$PWD:/src" -v "$(go env GOROOT):/goroot:ro" -v "$(go env GOMODCACHE):/gomod" \
  almalinux:8 sh /src/packaging/build.sh "$VERSION"
ARCH=amd64 VERSION=$VERSION nfpm package -f packaging/nfpm.yaml -p deb -t dist/
ARCH=amd64 VERSION=$VERSION nfpm package -f packaging/nfpm.yaml -p rpm -t dist/
```

Building inside AlmaLinux 8, whose glibc is 2.28, makes one binary that runs on every supported
system. The same commands work by hand.

## Signing and publishing

The publish job collects both architectures' packages, writes `SHA256SUMS` over them, and creates
a **draft** GitHub release, its notes taken from CHANGELOG.md. Signing happens on the owner's
machine, never in CI, so a stolen GitHub token can't sign:

```bash
gh release download v<version> -p SHA256SUMS
sha256sum -c SHA256SUMS --ignore-missing   # after downloading the packages, as in Verifying
# from Shiver's desktop/ folder, with the key as Shiver's RELEASING.md describes:
bun x tauri signer sign -f /path/to/shiver.key SHA256SUMS   # writes SHA256SUMS.sig
mv SHA256SUMS.sig SHA256SUMS.minisig
gh release upload v<version> SHA256SUMS.minisig
gh release edit v<version> --draft=false
```

`minisign -S -m SHA256SUMS -x SHA256SUMS.minisig` with the same key does the same; the manager reads
either file. The plugins and Shiver sign their checksum files the same way (their RELEASING.md).

**Before the first release that checks signatures**, sign the checksum file of the latest release
of each plugin in `plugins.json` and of Shiver, and upload each signature to its release. Adding an
asset doesn't change the release. Until then those plugins can't be installed or updated.

## Verifying a release

Before announcing it, download the release's files and check them:

```bash
minisign -Vm SHA256SUMS -P RWQQW6FJ8JoiH9OCzoylrzR48Teh+rcwG584ewgR/vhCwlb80ViRxFAB   # signed with the Shiver key
sha256sum -c SHA256SUMS
dpkg-deb --field shiver-server-manager_<version>_amd64.deb Version   # the tag, without the v
rpm -qp --queryformat '%{VERSION}\n' shiver-server-manager-<version>-1.x86_64.rpm
```

Then install one on a fresh VM, run `sudo shiver-server-manager version`, and try self-update from
the previous release. `test/install-check.sh` does the install, check and remove part.

## If a key is lost or leaked

- **The GitHub account or a token that can push tags.** Anyone holding it can publish a release,
  but installed managers refuse it without a signature from the Shiver key. Revoke the token and
  remove the release.
- **The self-update token.** Revoke it on GitHub, and save a new one in the manager.
- **The signing key.** If it is lost, no installed manager can accept a release signed by a new
  one; if it leaks, anyone can sign. Either way the fix is a manager release with a new
  `signing.PublicKey`, which admins install by hand. Shiver's RELEASING.md covers the backups.
