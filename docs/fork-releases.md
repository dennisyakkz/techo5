# This fork's releases

A Show running this fork's daemon updates from **this fork's GitHub releases**, not the project's. A
project release does not carry the fork's changes (the App dashboard, see
[app-screen-protocol.md](app-screen-protocol.md)), so a Show that followed the project would lose them
at its first update.

- **Where a Show looks:** `releases` in `echod/internal/update/releases_cronos.go`. That is
  `https://github.com/<fork>/releases/latest/download/manifest.json` for the stable channel.
- **What it believes:** a manifest signed with the fork's own key. The public half is `firmwareKey` in
  `echod/internal/update/trust.go`. The private half is a file on the machine that publishes, by
  default `~/.config/techo5-fork/sign.key`, and never goes in the repository.
- **What is still the project's:** the add-on catalog, fonts, models and the other downloads that name
  the project's releases. These are checked against the project's key (`releaseKey`), as before.
- **Which devices:** the Shows. A fork release carries the Show 8 2nd gen's root filesystem
  (athena, `arm-athena`), the other Shows' (the Show 5s and the 1st gen Show 8, `arm`) and the Shows'
  `arm` daemon. It has no installer images: a first install is made with the project's installer,
  with the fork's root filesystem or moved onto the fork afterwards (see below).

## Versions

A fork release is the project release the fork is merged up to, with a fourth number: `v1.6.63.1`,
`v1.6.63.2`, then `v1.6.64.1` after merging `v1.6.64`. The fourth number ranks the way it reads:
`v1.6.63.2` is past `v1.6.63.1` and `v1.6.63`, and before `v1.6.64`. So an add-on that needs `v1.6.63`
of the project runs on `v1.6.63.1`, and one that needs `v1.6.64` does not.

## Making a release

A fork release is the project release's two Show rootfs, athena's and the other Shows', with the
fork's daemon in place of the project's. The rest of the system (kernel, drivers, programs) is the project's, exactly as it was
released, so nothing but the daemon has to be built.

1. Merge the project release into `main`: `git fetch upstream --tags && git merge vX.Y.Z`.
2. Run the checks in [CLAUDE.md](../CLAUDE.md), then push.
3. Publish it:

   ```
   tools/fork-release.sh v1.6.63.1 "What changed"
   ```

   With `DRY_RUN=1` it builds and signs into `build/fork-<version>/` without publishing.

What the script does:

- builds the daemon for the Show, stamped with the version;
- fetches the project release's manifest and checks it against the project's key;
- downloads both rootfs and checks them against that manifest;
- replaces `usr/local/bin/techo5` and `etc/techo5-release` in each, and keeps every other entry as it is;
- writes `manifest.json` and signs it, and refuses a key the daemon would not accept;
- publishes the five files with `gh release create` as the repository's latest release, tagged at
  HEAD.

A Show checks for updates regularly and offers what it finds. It installs it by itself only
with **Install updates automatically** on. The update goes into the spare slot, on trial, as any
update does.

## Moving a Show onto the fork's releases

A Show follows whichever releases its running daemon was built for. A Show on a project release is
moved once, by installing a fork release into its spare slot by hand:

```
scp -O build/fork-v1.6.63.1/techo5-rootfs-athena-v1.6.63.1.tar.gz root@$DEVICE:/data/techo5-linux/
ssh root@$DEVICE '/usr/local/sbin/slotctl install /data/techo5-linux/techo5-rootfs-athena-v1.6.63.1.tar.gz && reboot'
```

On a Show 5 or a 1st gen Show 8 the file is `techo5-rootfs-arm-<version>.tar.gz`. From then on it
updates from the fork. Switching back to the project is the same, with a project release.

A Show 5 or a 1st gen Show 8 can also get the fork at its first install: the project's installer with
the fork's rootfs and the boot image of the project release the fork is built on.

```
python3 tools/install-show.py --release v1.6.63 --rootfs build/fork-v1.6.63.6/techo5-rootfs-arm-v1.6.63.6.tar.gz ...
```

## Replacing the key

A Show accepts only manifests signed with the key its running daemon was built with. To replace the
key, or after losing it:

1. Put the new public key in `firmwareKey`.
2. Make the next release with the new key.
3. Install that release on every Show by hand, as above.
