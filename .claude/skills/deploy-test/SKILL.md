---
name: deploy-test
description: Build echod for an Echo device and run it there as a temporary test binary (until reboot). Usage: /deploy-test <device-address> [show|spot|dot|donut|cannoli]
disable-model-invocation: true
---

Deploy a test build of echod to a device. Arguments: $ARGUMENTS

1. Parse the arguments: the first is the device address (required; ask if missing). The second is the target, default `show` (covers all Shows, Skylight and ThinkSmart). Tags: show = none, spot = `spot`, dot = `dot`, donut = `dot,donut`, cannoli = `dot,cannoli`.
2. Build from `echod/`:
   `GOOS=linux GOARCH=arm GOARM=7 CGO_ENABLED=0 go build -tags "<tags>" -o ../bin/echod-arm ./cmd/echod`
   Stop and report on a build error.
3. The binary and process name is `techo5`, or `echod` for any Dot target (dot, donut, cannoli).
4. Copy and swap it in (`-O` because the device has no SFTP; use `/run`, because `/tmp` is capped at 32 MB):
   ```
   scp -O bin/echod-arm root@<device>:/run/echod-test
   ssh root@<device> 'mount --bind /run/echod-test /usr/local/bin/<name> && killall <name>'
   ```
   If SSH is refused, tell the user to turn SSH on from Home Assistant (the `ssh_keys` action plus the SSH switch).
5. Wait a few seconds, then show the tail of the log: `ssh root@<device> 'tail -n 40 /data/techo5-linux/<name>.log'`.
6. Remind the user:
   - The test binary lasts until reboot.
   - It reports `v0.0.0-dev`, so Home Assistant will offer an update. Don't take it while testing.
   - Don't paste the device address into commits, docs or test data.
