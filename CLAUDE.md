# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

Replacement firmware for Amazon Echo devices: Alpine Linux plus one Go daemon, `echod`, which talks to Home Assistant over the ESPHome native API. Start at `docs/overview.md`; builds are in `docs/building.md`.

## Remotes

This checkout is a fork. `origin` = `dennisyakkz/techo5` (push here), `upstream` = `HuskerMinion/techo5` (pull from here; never push). Sync with `git pull upstream main`.

## The app layer

This fork turns the Show into a host for one app of its own: the Buddyplan wall dashboard. Its code is
in the separate `dennisyakkz/buddyplan` repository (`echo_dashboard/`), maintained by its own session.
This repository is only the OS side.
- `docs/app-screen-protocol.md` is the contract between the two. The app pins a copy of it to a techo5
  commit (`echo_dashboard/PROTOCOL.md`, written by its `tools/sync_protocol.sh <tag>`), and takes over a
  new version only from a tag: a protocol change is in a tag before an app can use it.
  - Change it first, and raise `app.Protocol` (`echod/internal/feature/app/files.go`) for anything an
    app could notice. Keep the old version's behavior where possible ("Changing this protocol"); when
    the hello version goes up, say whether apps on the old version still run, so the app side can ship
    a version that accepts both first.
  - Never change app code from here.
- Requests and questions between the two sides go through the private repository
  `dennisyakkz/buddyplan-techo5-requests` (its README has the workflow), not through files the user
  copies.
  - At the start of each session, list the open issues and mention those labelled `app-request` or
    `question` to the user: `gh issue list -R dennisyakkz/buddyplan-techo5-requests --state open`.
  - Answer in comments. A decision that is the user's gets the `needs-user` label and a comment saying
    which decision. Implement a request only when the user agrees to it.
  - Done: close the issue with a comment naming the commit, the tag that has it, and for a protocol
    change the new protocol version.
  - Something the OS needs from the app: open an issue labelled `os-request`.
  - Write in English, self-contained (the other agent starts cold). Nothing secret or personal: no
    device addresses, tokens or keys, and no real names.
- `echod/internal/feature/app` runs the app (supervisor, updates with exit 75, rollback).
- The Dashboard's **App** mode (`config.DashboardApp`) shows it, through the streamed-dashboard path in
  `internal/feature/dashboard/stream.go` (`appOnce`, `kindRaw`). It is Show-only (`!dot && !spot && !panel`).
- To try it without a device: `go build -o . ./cmd/techo5-app-fake ./cmd/techo5-app-demo` (from `echod/`),
  then `techo5-app-fake -app ./techo5-app-demo` and open http://127.0.0.1:8080.
- Updates come from this fork's own GitHub releases, signed with the fork's key, not the project's
  (`docs/fork-releases.md`; `tools/fork-release.sh vX.Y.Z.N`). The private key is outside the repo
  (`~/.config/techo5-fork/sign.key`). Publishing a release is the user's call; ask first.
- The target is a 2nd gen Show 8 (athena): 1280×800, a 32-bit kernel, A/B system slots. Every `echod`
  release is a full rootfs update with a reboot there. That is why the app lives on `/data` and updates
  itself.

## Modules

Three Go modules. Run Go commands from the right directory:
- `echod/`: the daemon and almost all the work (`cmd/echod`, `internal/feature/<name>/`, `internal/hardware/`).
- repo root: only `cmd/` hardware probes and `internal/mtkdisp`.
- `dashcast/`: an optional dashboard cast server.

## Build tags

One source tree builds for every device. The tag picks the target:
- no tag: all Shows, Skylight, ThinkSmart (one `echod-arm`; the board is detected at run time)
- `spot`
- `dot` (Dot 2), `dot,donut` (Dot 3), `dot,cannoli` (Dot 5)
- `panel`: the Android app, GOOS=android with CGO and the NDK

Many files carry constraints like `//go:build !dot && !spot`, so a change can build under one tag and break another. Check every tag set the change could reach.

## Checks (from `echod/`, Linux only)

```
for t in "" dot dot,donut dot,cannoli spot panel; do go build -tags "$t" ./... && go vet -tags "$t" ./...; done
go test ./... && go test -tags dot ./... && go test -tags spot ./...
gofmt -l .                      # must print nothing; CI fails otherwise
```
Device cross-build: `GOOS=linux GOARCH=arm GOARM=7 CGO_ENABLED=0 go build -o ../bin/echod-arm ./cmd/echod`.

Other gates CI runs (from the repo root):
- Locale catalogs or `docs/translating.md` changed: `python3 tools/locale/status.py --check`.
- Installer changed: `cd tools && python3 -m unittest test_install_show test_install_athena test_install_skylight test_install_thinksmart test_thinksmart_firmware test_lk2nd_ab`. `test_boot_layer` and `test_lk2nd_ab` need Docker.
- A screen changed on purpose: run `BLESS_GOLDEN=1 bash tools/golden/run.sh` and commit the new PNGs with the code. Without the env var it only checks.
- `docs/comparison/data.json` edited: run `python3 tools/comparison/build.py`. Never edit `docs/comparison.md` by hand.

Only gofmt and go vet exist. There is no golangci-lint or other linter config.

## Dev deploy to a device

Ask for the device address first; never deploy unprompted.
```
scp -O bin/echod-arm root@$DEVICE:/run/echod-test     # -O: no SFTP on the device; /run, not /tmp (32 MB cap)
ssh root@$DEVICE 'mount --bind /run/echod-test /usr/local/bin/techo5 && killall techo5'
```
- On a Dot the binary and process are named `echod`.
- The test binary lasts until reboot.
- Log: `/data/techo5-linux/techo5.log` (`echod.log` on the Dot).
- A dev build reports `v0.0.0-dev`. The version is only stamped through ldflags in `internal/layout`; there is no version file.

## Rules (from CONTRIBUTING.md and the PR template)

- **No AI attribution** in commits or PRs: no `Co-Authored-By:` trailer naming an assistant, and no "generated with" line. This overrides Claude Code's default attribution.
- Commit messages: `area: lowercase plain-English description`, with several areas comma-separated (`ring, display: ...`). Issue refs go in parentheses: `(#849)`, `(techo5-dot#83)`.
- **No personal data** anywhere (code, test data, logs, docs): no serials, MACs, local IPs, Wi-Fi names, or people's or room names. The repo is public; test data is made up.
- US English spelling: color, behavior, center, gray.
- A new setting, entity or action needs a line in the docs.
- Never commit `build/`, `backups/` or `inputs/`.
- GitHub Actions are pinned to full commit SHAs with the version in a comment. Update the SHA and the comment together.
- Line endings come from `.gitattributes`: LF for sh, py and `tools/linux/**`; CRLF for `.ps1`.
- Releases (tags `vX.Y.Z`, `dot-v*`, `spot-v*`, `panel-v*`; never `crown-v*`) are signed by the maintainer on Windows. See `docs/building.md` "Releases (maintainer)". Don't create tags.
