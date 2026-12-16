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

## What a new Show starts with

A Show on the fork that is still in first run (just installed, or reset for someone else) gets the
app's settings once, at its first start, so the app works without setting anything by hand:

- **Dashboard** in **App** mode, and a tap on the clock opens it (Screen, Tap on the clock).
- **Realtime voice** from **The app's server**, for the first wake word. It answers once the app is
  signed in and has shared its login; until then the wake word says it cannot answer.
- The app's look: **Buddyplan Light** as the theme, with **Buddyplan Dark** as the dark one (Theme
  mode *Light*), in the app's fonts.
- The **weather art** behind the clock (the slideshow in Background mode, showing weather art), with the
  Dutch **Village** as its land. The weather needs the device's place, which first run asks for.
- **Updates install by themselves** overnight (2 to 5 AM), never while first run is still to do.

Its first run is the fork's own, for a Show on its own with the app. In the Buddyplan look its steps
are drawn straight on the screen in the panel color, with no card around them:

1. **Language and time**: the language (a list, *Nederlands* to start with), the clock (24 or 12
   hours, 24 to start with) and the time zone (a list, *Europe/Amsterdam* to start with, unless one was
   chosen on the device already), with the time it gives. The lists are the settings' own, opened over
   first run; a choice, or the list put away, comes back to the step. There is no time zone step of its
   own.
2. Wi-Fi, as the project's.
3. **Name and place**: two fields, the device's name and the place the weather is for. A tap on the
   name opens the keyboard; a tap on the place opens the weather's own search, and a place found, or the
   search put away, comes back to the step. There are no rooms to choose. *Next* goes on only with both
   filled, and says which is still empty.
4. **Updates**, only when an update is ready: *Install now* installs it and restarts the device, which
   comes back to first run after it; *Not now* leaves it to install overnight once first run is done.
   With nothing ready the step is passed by and not counted.
5. The sound check, then the done card.

There is no Home Assistant step: the Show runs on its own. It can still be added to Home Assistant
afterwards, as any device can: Home Assistant finds it on the network (ESPHome), with the key on the
setup page. The setup page's own first run follows the same steps, but still asks for a room and has no
*Install now*.

A Show that has finished first run, or was in use before it moved to the fork, keeps its own settings,
and anything changed after that first start stays as it was set.

## Replacing the key

A Show accepts only manifests signed with the key its running daemon was built with. To replace the
key, or after losing it:

1. Put the new public key in `firmwareKey`.
2. Make the next release with the new key.
3. Install that release on every Show by hand, as above.
