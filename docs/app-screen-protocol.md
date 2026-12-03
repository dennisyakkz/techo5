# The app screen protocol

**Protocol version 1.**

The Show can run one app of your own beside the daemon. It is a single program kept on the data
partition. It draws the screen's Dashboard page and takes the touches and keys on it. The daemon
starts the app and keeps it running. The app can replace itself with a newer version, and the daemon
goes back to the version before if the newer one does not run. Because the app sits on the data
partition, it is updated without a system update and without a reboot.

This document is the whole contract between the daemon (`echod`, in this repository) and an app (in
its own repository). An app may count on what is written here and on nothing else. The daemon keeps to
it for as long as it speaks this version.

- **The daemon side:**
  - `echod/internal/feature/app` keeps the app running.
  - `echod/internal/feature/dashboard/stream.go` (`appOnce`) talks to it.
  - The page is the Dashboard page in its **App** mode (`config.DashboardApp`).
- **The app side:** `echod/cmd/techo5-app-demo` is the smallest app there is.
- **Without a device:** `echod/cmd/techo5-app-fake` stands in for the daemon (see
  [Developing without a device](#developing-without-a-device)).

## Which devices

Only the Show runs an app. The Spot, a panel and the Dot have no App mode. The build an app is made
for is the daemon's own:

```
GOOS=linux GOARCH=arm GOARM=7 CGO_ENABLED=0 go build
```

That build runs on every Show, the 2nd gen Show 8 (athena) included, whose kernel is 32-bit. The
screen is 1280×800 on a Show 8 and 960×480 on a Show 5. An app takes the size from the hello and does
not assume it.

## Files

Everything the app has lives under one directory on the data partition, `/data/techo5-app/`. A
system update and a switch of system slots leave it alone.

| Path | What it is |
|---|---|
| `bin/app` | The app that runs. |
| `bin/app.new` | A newer version the app put there itself, waiting to be put in place (see [Updating](#updating)). |
| `bin/app.prev` | The version before `bin/app`, kept to go back to. |
| `bin/app.bad` | A version that did not run and was put by, kept to be looked at. |
| `data/` | The app's own: its settings, its cache, anything kept between runs. It is the app's working directory and `$HOME`. Nothing else writes there. |
| `app.log` | What the app writes to standard output and standard error. At 1 MB it is moved to `app.log.1` and started again. |

The socket the app listens on is `/run/techo5-app.sock`. It is in `/run`, so it goes with every
reboot. An app reads the socket's path from its environment and never hard-codes it.

To install an app the first time, copy it to `bin/app`. The daemon looks for one every 10 seconds, so
no restart is needed:

```
ssh root@$DEVICE 'mkdir -p /data/techo5-app/bin'
scp -O app root@$DEVICE:/data/techo5-app/bin/app.part
ssh root@$DEVICE 'chmod 755 /data/techo5-app/bin/app.part && mv /data/techo5-app/bin/app.part /data/techo5-app/bin/app'
```

Then choose **App** as the Dashboard on the device's setup page (Screen tab). Turn on "Show it in place
of the clock when idle" there to make it the page the screen rests on.

## Running

The daemon starts `bin/app` with no arguments. It runs as root, in `data/`, with this environment
added to the daemon's own:

| Variable | Value |
|---|---|
| `TECHO5_APP_PROTOCOL` | This protocol's version: `1`. |
| `TECHO5_APP_SOCKET` | The socket to listen on. |
| `TECHO5_APP_DATA` | The app's data directory (also `$HOME` and the working directory). |
| `TECHO5_APP_NEW` | Where to put a newer version (see [Updating](#updating)). |
| `TECHO5_OS_VERSION` | The daemon's version, as `v1.6.62`, or `v0.0.0-dev` for a development build. |
| `TECHO5_APP_ROLLED_BACK` | Set only after a rollback: the SHA-256, in hex, of the version that was put by. |

What the daemon does when the app stops:

- **Exit code 75:** the app has put a newer version at `TECHO5_APP_NEW`. The daemon puts it in place
  and starts it at once. With nothing at `TECHO5_APP_NEW`, the same version is started again.
- **Any other exit:** the app is started again. The wait between starts doubles, from 1 second up to
  a minute. After a run that lasted a minute, it starts over from 1 second.

When the daemon itself stops, it sends the app `SIGTERM` and kills it 5 seconds later. The app runs in
its own process group, and the whole group gets the signal.

The app must remove a socket file left at its path before it listens. The daemon removes it too, before
each start.

## The connection

The app listens on the socket. The daemon connects:

- when the page is about to be shown;
- again whenever the connection drops, after a second or two;
- and lets go about a minute after the page stops being shown.

There is one connection at a time. An app keeps running, and syncing, while nothing is connected. It
draws only while connected.

**On every new connection the app sends the whole screen.** The daemon keeps nothing of an earlier
connection's pictures.

What the daemon sends is lines of JSON, one object per line, ending in `\n`. What the app sends is
messages, each one:

```
4-byte big-endian length (of what follows) | 1-byte kind | payload
```

A message is at most `9 + 1280*800*4` bytes, the length counting the kind and the payload. A larger
one ends the connection.

### The hello

The connection's first line, from the daemon:

```json
{"protocol": 1, "name": "Kitchen", "w": 1280, "h": 800}
```

- `protocol` is this document's version. An app that does not speak it sends a kind 2 problem and
  closes the connection.
- `name` is the device's name.
- `w` and `h` are the page's size in pixels: the screen's.

The app does not answer the hello. It sends its first picture.

### What the app sends

| Kind | Name | Payload |
|---|---|---|
| 1 | picture | 2-byte x, 2-byte y, then a JPEG to draw with its top left there |
| 2 | problem | UTF-8 text: one sentence the page shows while there is no picture, or along its foot over the last one |
| 3 | half picture | 2-byte x, 2-byte y, then a JPEG at half size, drawn doubled. It is soft, for something moving. |
| 5 | keyboard | JSON: a text field got or lost focus (see [The keyboard](#the-keyboard)) |
| 6 | alive | Nothing. The daemon ignores it, so an app has no need to send it. |
| 7 | raw | 2-byte x, 2-byte y, 2-byte width, 2-byte height, then width × height pixels, 4 bytes each: red, green, blue and a byte that is not looked at, row by row from the top left |

All numbers are big-endian.

The usual way to draw is **kind 7, raw**. It is exact, needs no encoding, and is fast over a local
socket.

- Send only the rectangles that changed, or the whole screen when that is simpler (4 MB on a Show 8).
- A raw rectangle that is not entirely on the screen, or whose pixels do not fill it exactly, is not
  drawn at all.
- Pixels are opaque: the fourth byte is ignored.
- What arrives is painted at once into the page's picture, and the screen shows the latest at its own
  pace. Nothing queues, so sending faster than the screen draws only wastes work. About 30 updates a
  second is the most worth sending.

### What the daemon sends

**Touches:**

```json
{"t": "tap",  "x": 412, "y": 300}
{"t": "down", "x": 412, "y": 300}
{"t": "move", "x": 420, "y": 340}
{"t": "up",   "x": 425, "y": 360}
```

- A quick touch that does not move is a single `tap`, with no `down` or `up`.
- A finger that stays down for a moment, or moves, is a `down`, any number of `move`s, and an `up`.
- So a swipe is `down`, `move`s and `up`. An app that wants only presses treats an `up` close to its
  `down` as a tap too.
- Coordinates are pixels of the page, from its top left.

**Keys,** while the keyboard is up:

```json
{"t": "text", "s": "a"}
{"t": "key",  "k": "Backspace"}
{"t": "key",  "k": "Enter"}
{"t": "key",  "k": "done"}
```

**The screen's own edges are the daemon's.** A swipe in from the left edge takes the page away, back
to the clock. A swipe down from the top brings the settings, and a swipe in from the right brings the
drawer. A tap on the handle at the middle of the left edge also takes the page away. None of these
reach the app, so it keeps its own controls clear of the outer 20 or so pixels.

### The keyboard

The app has no keyboard of its own. When one of its text fields is tapped, it sends kind 5:

```json
{"up": true, "kind": "text", "value": "what is in the field", "label": "Server address"}
```

- `kind` is `text`, `password`, `url`, `number`, `search` or `textarea`.
- For a password, send `"value": ""`, and empty the field yourself. The keyboard starts empty for a
  password.

The daemon puts its keyboard over the whole page, with the label and the typing at the top. Each key
is sent as it is pressed:

- A character is `{"t":"text","s":"…"}`, to add at the end.
- **⌫** is `{"t":"key","k":"Backspace"}`.
- **Done** (or Enter) is `{"t":"key","k":"Enter"}` and then `{"t":"key","k":"done"}`. The typing is
  finished and the keyboard goes away.
- **Cancel** is `{"t":"key","k":"done"}` alone. The keyboard goes away, and the app keeps or drops the
  typing as it likes.
- A keyboard left untouched for a while goes away as Cancel does.
- In a `textarea`, Enter is a new line (`{"t":"key","k":"Enter"}` without `done`). Only Done finishes.

The app keeps the field's text from these and draws it when the keyboard goes. To take the keyboard
away itself, it sends `{"up": false}`.

## Updating

The app updates itself. The daemon only swaps the files and keeps a way back. To update, the app:

1. downloads the new version, wherever it gets it from;
2. checks it before doing anything else: its size, and a signature or hash the app trusts. **The
   daemon does not check where a version came from.** It checks only that it is an ELF program of at
   most 128 MB;
3. writes it next to `TECHO5_APP_NEW` and renames it there, so the daemon never finds half a file;
4. exits with code **75**.

The daemon then:

- puts the new version in place: `bin/app` becomes `bin/app.prev`, and `bin/app.new` becomes
  `bin/app`;
- starts it, **on trial**. If it stops in its first 2 minutes, for any reason but exit code 75, it is
  moved to `bin/app.bad`, `bin/app.prev` goes back in place, and that version is started with
  `TECHO5_APP_ROLLED_BACK` set to the bad version's SHA-256;
- throws away what is at `bin/app.new` if it is no program, and starts the old version again.

So that it does not download the same broken version over and over, an app that finds
`TECHO5_APP_ROLLED_BACK` set does not install a version with that SHA-256 again.

A version left at `bin/app.new` when the daemon starts, after a power cut say, is put in place then,
on trial like any other.

## What version 1 does not have

These are not there yet. An app must not depend on them:

- being told when the screen is off, dimmed for the night, or showing something else. The connection
  only says whether the page is up or about to be;
- keeping the screen on;
- sound, the microphone, Wi-Fi settings, or the device's other settings. These stay the daemon's,
  on its setup page;
- more than one app.

## Changing this protocol

This file in the TECHO5 repository is the contract. The app's repository keeps a copy, with the version
it was copied at. A change an app could notice goes like this:

1. The change is written here first, with the version raised by one (`app.Protocol` in
   `echod/internal/feature/app/files.go`), and the old version's behavior kept where that is possible.
2. The daemon is changed to match.
3. The copy in the app's repository is replaced.

The app's side never changes the protocol on its own. When it needs something new, it asks for it.

## Developing without a device

`techo5-app-fake` runs an app with the daemon's own supervisor, so starting, exit code 75, the trial
and the rollback all behave as on the device. It connects to the app as the device does and shows the
screen in a browser:

```
go build -o techo5-app-fake ./echod/cmd/techo5-app-fake    # in the TECHO5 repository
techo5-app-fake -app ./path/to/app                         # then open http://127.0.0.1:8080
```

- A click is a tap. A press held or dragged is `down`, `move`s and `up`.
- The browser's keyboard stands in for the device's.
- The app runs from `./app-fake/bin/app`, copied there at every start. Its data is in
  `./app-fake/data` and its output in `./app-fake/app.log`.
- `-size 960x480` is a Show 5.
- `-socket path` connects to an app started by hand, for example under a debugger with
  `TECHO5_APP_SOCKET=path`.

The fake checks what the app sends as the device does, and logs what the device would refuse.
