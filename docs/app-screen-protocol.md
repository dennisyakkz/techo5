# The app screen protocol

**Protocol version 7.** What changed since earlier versions is under [Versions](#versions).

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
| `share/` | What the app publishes for the daemon to read. Only the app writes here and the daemon only reads, except in `share/announce/`. The daemon creates it, mode 0755, before each start. |
| `share/glance.json` | The app's glance file (see [The glance file](#the-glance-file)). May be missing. |
| `share/auth.json` | The logins the app shares with the device, mode 0600 (see [The auth file](#the-auth-file)). May be missing. |
| `share/access.json` | Whether the device's SSH server runs and with which keys, mode 0600 (see [The access file](#the-access-file)). May be missing. |
| `share/announce/` | Announcements for the device to play, their audio, and the daemon's result files (see [Announcements](#announcements)). The daemon creates it, mode 0755, before each start, and deletes each announcement when it is done. |
| `alive`, `access-void` | The daemon's own (see [The access file](#the-access-file)). The app leaves them alone. |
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
| `TECHO5_APP_PROTOCOL` | This protocol's version: `3`. |
| `TECHO5_APP_SOCKET` | The socket to listen on. |
| `TECHO5_APP_DATA` | The app's data directory (also `$HOME` and the working directory). |
| `TECHO5_APP_SHARE` | The `share/` directory. An app reads the path from here and never hard-codes it. |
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
{"protocol": 2, "name": "Kitchen", "w": 1280, "h": 800}
```

- `protocol` is this document's version. An app that does not speak it sends a kind 2 problem and
  closes the connection, before any picture. The daemon then connects again with the hello of the
  version before, down to version 1, and keeps greeting this run of the app with that version until
  the app is started again. So an app written for an older version keeps running. It gets this
  version's environment all the same, and what it does not know of, such as `share/`, it leaves alone.
  A problem the app sends first while it stays connected is only a problem to show.
- `name` is the device's name.
- `w` and `h` are the page's size in pixels: the screen's.
- `look` is from version 6: `"light"` or `"dark"`, the look the device's screen wears now (see
  [The look](#the-look)).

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

**The look,** from version 6, whenever the screen's look changes while the app is connected:

```json
{"t": "look", "mode": "dark"}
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

## The glance file

The app may write `share/glance.json`: what it wants the device to show of it outside its own page,
on the home screen's agenda and task cards. The home screen's agenda and tasks come from here and
nowhere else; the device has no calendar or to-do list of its own.

**Writing (the app):**

- Write it beside its place (for example `glance.json.part` in the same directory), fsync, then
  rename it into place, so the daemon never reads half a file. Write it as mode 0644.
- At most 256 KB, UTF-8 JSON.
- Write it when its content changes, at the start of a new day (local time), and at least every 10
  minutes while the app's own data is fresh, so `updated_at` moves.
- Remove it when the app has nothing to show (not set up, logged out).

**Reading (the daemon):**

- It looks at the file at most once a second while it draws, and reads it again when it changed.
- No file, a file that does not parse or breaks a rule below, or a `format` it does not know: the
  home screen shows nothing of the app, never older data from before.
- Fields it does not know are ignored. New fields may be added without a new `format`.
- **Stale:** a file whose `updated_at` is more than 30 minutes ago is from an app that is not running
  or is stuck. The home screen shows nothing of it. When `offline` is true the app is running but has
  not reached its server since `synced_at`; the data is still the best there is, so it is shown, with
  a mark that there is no connection.
- It finds a day by `days[].date`, and never takes `days[0]` for today: the file may be from before
  midnight.
- A tap on one of the app's items, or on the date under the clock, opens the App page. Nothing goes
  back to the app: a task is not ticked off from the home screen.

**Format 1:**

```json
{
  "format": 1,
  "app": "Buddyplan",
  "updated_at": "2026-12-06T14:03:00+01:00",
  "synced_at": "2026-12-06T14:02:41+01:00",
  "offline": false,
  "days": [
    {
      "date": "2026-12-06",
      "tasks": [
        {"id": "17", "title": "Empty the dishwasher", "state": "open", "icon": "kitchen", "color": "#4E9A8B", "color_dark": "#81C7B8", "person": null},
        {"id": "23", "title": "Tidy the room", "state": "waiting", "icon": "bed", "color": "#E07A5F", "person": "Person B"}
      ],
      "agenda": [
        {"title": "Football at home against FC Club JO15-2", "start": "10:30", "end": "12:00", "person": "Person A", "color": "#3D5A80", "color_dark": "#98C1D9"},
        {"title": "Weekend away", "start": null, "end": "16:00", "person": "Person A", "color": "#3D5A80", "color_dark": "#98C1D9"},
        {"title": "Grandma's birthday", "start": null, "end": null, "person": "Person B", "color": null}
      ]
    }
  ]
}
```

| Field | Meaning |
|---|---|
| `format` | The glance format's version. Only a change that breaks a reader raises it (a field removed, renamed or meaning something else). |
| `app` | The name to show with the cards. |
| `updated_at` | When the app wrote the file: RFC 3339, with the local offset. Required. |
| `synced_at` | When the app last had fresh data from its server, or `null` if never. |
| `offline` | The app's last try to reach its server failed. |
| `days` | Today and the next days, ascending, at most 7. A day without data is left out. A day present with empty lists means "nothing". |
| `days[].date` | The local date, `YYYY-MM-DD`. |
| `days[].tasks` | That day's tasks, in the order the app shows them. |
| `tasks[].id` | Opaque and stable for the task. |
| `tasks[].title` | The text to show. |
| `tasks[].state` | `open`, `done`, or `waiting` (reported, waiting for a parent's approval: shown neither as done nor as open). Any other state makes the file unreadable. |
| `tasks[].icon` | A Material Symbols name, as a hint. The device may draw a plain bullet instead. |
| `tasks[].color` | The person's color in the app's light mode, `#RRGGBB`, or `null`. |
| `tasks[].color_dark` | The person's color in the app's dark mode, `#RRGGBB`, or `null` (or left out) for `color` in both. |
| `tasks[].person` | The person's name, or `null` when the app does not know it. |
| `days[].agenda` | That day's agenda items: items without a time first, then by start time. |
| `agenda[].title` | The text to show. |
| `agenda[].start`, `agenda[].end` | Local `HH:MM`, or `null`. Both `null`: the item is all day (or has no time). A `start` and no `end`: the item has no end time (on its first day, one of more than a day). An `end` and no `start`: the last day of an item that began on an earlier day, on until `end` ("until 16:00"). An `end` before the `start` is the next day's. |
| `agenda[].person` | Whose agenda row it is in, or `null`. |
| `agenda[].color` | The person's color in the app's light mode, `#RRGGBB`, or `null` for the device's own. |
| `agenda[].color_dark` | The person's color in the app's dark mode, `#RRGGBB`, or `null` (or left out) for `color` in both. |

**Colors.** The device draws a person's tasks and items in the app's own color for that person, so the
home screen matches the app. Write the colors the app itself shows for the person (its text or accent
color, not a pale chip background), one for each of the app's modes. The device takes `color` while its
light theme is on and `color_dark` while a dark one is; without a `color_dark` it uses `color` on a
dark theme too, made lighter where it would not read. A color given for the mode in force is drawn as it
is.

An item of more than one day is written on every date it covers: on the first `start` and no `end`, on
the dates between neither, on the last `end` and no `start`. Only items of a day or longer are split;
a shorter one is on the day it starts only, also when it ends after midnight.

The file holds only what is meant to be seen on the wall: no tokens, URLs or settings.

`techo5-app-fake` reads the file as the device does and logs what it makes of it each time it
changes: what it would show, or why it would show nothing.

## The auth file

From version 3 the app may write `share/auth.json`: the logins it shares with the device for services
of its own server. The device uses them in place of a key typed on its setup page, so the person signs in
once, in the app. The one service now is **voice**: the device's realtime voice, answered by the app's
server (see the device's setup guide, "Realtime voice").

**Writing (the app):**

- Write it whole to a temporary file in `share/`, mode **0600**, and rename it into place. The device
  does not read a file others than its owner can read: a token in it may have been seen.
- At most 16 KB, UTF-8 JSON.
- Share a token made for the device, never the app's own login: one that only the service it is for
  takes, for this device and the person the app is signed in as, that the server can revoke, and that
  expires within hours. Renew it well before it expires (at half its life, say) and write the file again.
- Remove the service, or the file, when there is none to give: signed out, another server, or the
  service off at the server.
- An app on version 1 or 2 writes no auth file.

**Reading (the daemon):**

- It reads the file when it needs a service, so a renewed token is used from the next turn on. It never
  writes it, and never logs, shows or exports a token from it: its setup page says only until when the
  login is good.
- No file, one that others can read, one that does not parse, a `format` it does not know, or a service
  that breaks a rule below: that service is not there. Fields it does not know are ignored.
- A token that expires within 30 seconds is taken as expired: a turn has to be able to open with it.

**Format 1:**

```json
{
  "format": 1,
  "app": "Buddyplan",
  "voice": {
    "url": "wss://planner.example/api/voice/realtime",
    "token": "opaque",
    "expires_at": "2026-12-08T15:00:00+01:00"
  }
}
```

| Field | Meaning |
|---|---|
| `format` | The auth format's version. Only a change that breaks a reader raises it. |
| `app` | The app's name. |
| `voice` | The voice service, or `null` (or left out) for none. |
| `voice.url` | Where the device connects: a `wss://` address with no user or password in it. |
| `voice.token` | Sent as `Authorization: Bearer <token>` when the device connects. One line, at most 4 KB, no spaces or control characters. |
| `voice.expires_at` | When the token stops working: RFC 3339. Required. |

**The voice service** speaks a subset of OpenAI's Realtime API over the WebSocket, one connection per
conversation:

- **Device to server:**
  - `session.update` once, first: the device's instructions (facts about the device, for the server to
    add after its own), `audio/pcm` at 24 kHz both ways, `turn_detection: null`, and the device's tools
    as `type: function`, each named `device_...` (and, where the device has a token for Home
    Assistant's MCP server, Home Assistant's tools under their own names, `Hass...` and the like). No
    model, voice or transcription is named: those are the server's.
  - `input_audio_buffer.append` with base64 16-bit mono PCM, as the person speaks.
  - `input_audio_buffer.commit` and `response.create` when the device decides the person has finished.
  - `conversation.item.create` with a `function_call_output`, and `response.create` once every call of
    a response is answered.
  - `response.cancel` when the answer is stopped (the stop word, the button, another wake word), just
    before the connection closes.
- **Server to device:**
  - `conversation.item.input_audio_transcription.completed`: what was heard.
  - `response.output_audio.delta`: the answer's speech, as it is made.
  - `response.output_audio_transcript.delta` and `.done`: the answer's words.
  - `response.output_item.done` with a `function_call` for one of the device's tools.
  - `response.done` with status `completed`, `cancelled` or `failed`, and `error`. From version 4 it may
    carry `bp_voice` (see [Waiting for an answer](#waiting-for-an-answer)).
- A follow-up the device listens for after an answer goes on the same connection: another commit and
  response. The device closes the connection when the conversation ends.
- A server that will not serve the connection says so in one of two ways, and the device then says it
  cannot answer, as for any assistant that fails:
  - at the handshake, with HTTP 401 for a token it does not take and 503 while the service is off;
  - or, once it has taken the connection, with an `error` (`invalid_token` or `voice_unavailable`) and
    a close code of 4401 or 4503.
- An `error` `no_audio` (an answer asked for with no audio) is taken as nothing heard. Any other
  `error` ends the conversation.

### Waiting for an answer

From version 4. When an answer asks something, the device can listen again
without the wake word, so the person can just answer. The server says whether it waits for an answer in
the `response.done` that ends the answer, next to `response`:

```json
{"type": "response.done", "response": {"status": "completed", "output": []},
 "bp_voice": {"expect_reply": true, "listen_seconds": 5}}
```

| Field | Meaning |
|---|---|
| `bp_voice.expect_reply` | `true`: listen for an answer once this answer has been spoken. `false`: do not listen for one, even if the answer ends in a question mark. Left out: the device decides, as below. |
| `bp_voice.listen_seconds` | How long the person has to start answering, 2 to 15 seconds; a number outside that is taken as the nearest end of it. Left out: the device's own setting (**Wait for an answer**, 4 seconds unless changed). |

- Only the `response.done` of the answer itself counts, not one of a response that only called
  functions. Without `bp_voice` (and from a server written for version 3), the device listens when the
  answer's words end in a question mark.
- Listening again goes on the same connection, as any follow-up does: once the person has started to
  speak, the turn runs as a turn after the wake word does, then a commit and a `response.create`. Nobody
  speaking within the time ends the conversation: the device closes the connection, and nothing more is
  sent.
- It is a request, not an order. The device does not listen when the answer was stopped, when somebody
  said only a closing phrase ("thank you", "never mind"), while it is muted, or when **Wait for an
  answer** is off. `false` switches off only the waiting for this answer: a device set to listen after
  every answer (its **Follow-up time**) still does.
- Unknown fields in `bp_voice` are ignored.

## The access file

From version 5, the app may write `share/access.json`: whether the device's SSH server runs, and which
public keys may log in as root. It is for a server of the app's that manages its devices. The app writes
it mode 0600, beside its place and then renamed. The daemon reads it at start and within a few seconds
of every change.

```json
{
  "format": 1,
  "revision": "7",
  "ssh": {
    "enabled": true,
    "authorized_keys": [
      "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIExampleExampleExampleExampleExampleExample laptop"
    ]
  }
}
```

| Field | Meaning |
|---|---|
| `format` | `1`. A file in another format is taken as `ssh.enabled` false. |
| `revision` | An opaque string that changes with every change. The daemon logs it. |
| `ssh.enabled` | `true`: the SSH server runs. `false`: it is stopped, nothing listens on port 22, and the sessions that are open are closed. |
| `ssh.authorized_keys` | Public keys in `authorized_keys` form, without options. Empty when `enabled` is false. |

While the file is followed:

- it alone decides whether SSH runs. The device's own SSH switch (on its screen and in Home Assistant)
  shows what the file says and cannot change it, Home Assistant's `ssh_keys` action is refused, and the
  setup page says the app sets it;
- root's `authorized_keys` is exactly the file's list. Keys set earlier on the device are taken out;
- password logins stay off;
- the device does not need Home Assistant's encryption key for SSH, which it otherwise does, since the
  keys come from the app's server and not over Home Assistant's link.

The keys the daemon takes are those of `ssh-ed25519`, `ssh-rsa`, `ecdsa-sha2-nistp256`, `-nistp384`,
`-nistp521`, `sk-ssh-ed25519@openssh.com` and `sk-ecdsa-sha2-nistp256@openssh.com`. A line with
options, of another type, whose key does not match its type, or after the first 10 keys is logged
and left out; the others are taken. The daemon does not check the length of an RSA key: the app's
server does.

A file that cannot be read or parsed counts as `ssh.enabled` false, so an error closes the device
rather than opening it.

The file is no longer followed, as if it were gone:

- when the app removes it, as it does when it is logged out or moves to another server;
- when the app has not run for a day. The daemon keeps `alive` beside `bin/`, touched every minute
  while the app runs, for this;
- when the daemon has gone back to the app's version before (see [Updating](#updating)). The file the
  rolled-back version left is set aside (`access-void` holds its SHA-256) until the app writes another.

Then the SSH server is stopped, the sessions that are open stay, root's `authorized_keys` stays as the
file last set it, and the device's own SSH switch works again, starting off. So a device whose app no
longer starts can be reached again from its own screen. When there has never been a file, the device's
own setting applies, as before version 5.

## The look

From version 6. The device's settings decide whether its screen is light or dark: **Theme mode** on its
screen and setup page (light, dark, or following the room's light), with a light and a dark theme. The
app follows it and has no switch of its own for it on the device, so the page it draws matches the
settings screens around it.

- `look` in the hello is the look in force when the app is greeted: `"light"` or `"dark"`.
- `{"t": "look", "mode": ...}` comes whenever it changes while the app is connected: the setting is
  changed, or, on Theme mode's automatic setting, the room's light changes it. The app redraws its page
  in the new look and sends it.
- It is the look itself, not the setting: an automatic Theme mode sends `"light"` or `"dark"` as the
  room has it. On the Buddyplan themes the device's colors are the app's own (light and dark), so the
  app draws in its own light or dark colors.
- An unknown `mode` is taken as `"light"`.

This is how the device and the app share a setting: the device's settings screens hold it, and the app
is told. A setting the app needs from the device comes the same way, in a later version.

## Announcements

From version 7, the app may have the device play a short sound, play a spoken message the app supplies,
and bring the app's page up. It works whether or not the page is shown, so also while nothing is
connected to the app. It is for reminders and task guidance, where the person is often not looking at
the screen.

### Writing one

The app writes an announcement file in `share/announce/`: beside its place first, then renamed to
`<id>.json`. `<id>` is the app's own unique name for it: letters, digits, `-` and `_`, at most 64. A file
ending in `.json` whose name is not like that is deleted unplayed and gets no result file. Files with
other names are left alone while the app writes them.

```json
{
  "format": 1,
  "sound": "reminder",
  "speech": "speech-7f3a.wav",
  "page": true,
  "priority": "normal",
  "expires_at": "2026-12-22T07:31:00+01:00"
}
```

| Field | Meaning |
|---|---|
| `format` | `1`. A file in another format is refused. |
| `sound` | Optional. One of the device's own sounds, played first: `attention` (the announcement chime), `reminder` (a notification's two falling notes), `done` (two rising notes) or `timer` (the timer sound). Where somebody chose their own sound for the announcement chime or the timer on the setup page, that one plays. |
| `speech` | Optional. The name of an audio file beside the announcement in `share/announce/`, played after the sound: WAV, 16-bit PCM, mono, 16 or 24 kHz, at most 60 seconds and 3 MB. Write it, and rename it into place, before the announcement. The daemon deletes it with the announcement, whatever became of it. |
| `page` | Optional, default `false`. `true`: wake the screen and show the app's page, as if the person had opened it. The clock comes back once the page has been left untouched for as long as a Dashboard opened by hand stays up (ten minutes unless set otherwise). Only where the Dashboard is in App mode; elsewhere it is left out and the result says so. |
| `priority` | Optional: `low`, `normal` (the default) or `alarm`. See below. |
| `expires_at` | Optional. RFC 3339. Not played from this time on, for example when the device was busy or off. |

Fields the daemon does not know are ignored, so a later version can add some to format 1. An
announcement with neither `sound`, `speech` nor `page` is refused.

### How it plays

- The daemon looks at the directory every half second while nothing plays, and plays announcements
  one at a time, oldest first (by modification time, then by name). It looks again between two.
- At most 10 may wait. Beyond that the newest are dropped (`queue_full`).
- An announcement waits while the assistant is listening, thinking or speaking, and while something
  else holds the speaker: an answer, an alarm or timer ringing, a call, another announcement. Music
  is not waited for: it stands aside while the announcement plays. It waits until `expires_at`, or
  10 minutes when there is none, and then expires.
- When its turn comes, the page comes up first (with `page`), then the sound, then the speech.
- It plays at the device's volume, but no lower than the floor a notification's chime has, so it is
  heard with the volume turned nearly down. Nothing louder than that.
- A wake word, the stop word or an alarm that starts while it plays stops it: it is dropped
  (`interrupted`) and not played again.
- If the daemon stops while one waits or plays, its file stays and it is played when the daemon is
  back, unless it has expired by then.

| `priority` | While something else plays | In quiet hours |
|---|---|---|
| `low` | dropped (`busy`) | dropped (`quiet_hours`), the page too |
| `normal` | waits | dropped (`quiet_hours`). With `page` the page still comes up, without sound. One with only `page` is played. |
| `alarm` | waits | played, as alarms and timers are |

`alarm` is for what somebody explicitly chose to sound in the night, such as a medication reminder a
caregiver set; not for ordinary reminders. Quiet hours are the device's own setting (**Quiet hours**,
on its setup page).

### The result file

When an announcement is done, the daemon deletes it and its speech file, and writes
`share/announce/<id>.result.json` (beside its place, then renamed):

```json
{"format": 1, "id": "r-118", "status": "played", "reason": "", "page": true, "at": "2026-12-22T07:30:04+01:00"}
```

| Field | Meaning |
|---|---|
| `status` | `played`: it was heard (or, with only `page`, the page came up). `dropped`: it was not played, and will not be. `expired`: its time ran out before it could play. `refused`: something in it was wrong. |
| `reason` | Empty when played; otherwise one of the codes below. |
| `page` | Whether the page was brought up for it. |
| `at` | When it was done, RFC 3339. |

| `reason` | Status | When |
|---|---|---|
| `quiet_hours` | dropped | in quiet hours, and not `alarm` |
| `busy` | dropped | `low`, while something else played |
| `queue_full` | dropped | more than 10 waiting |
| `interrupted` | dropped | stopped while it played |
| `no_speaker` | dropped | the speaker failed |
| `past_expires_at` | expired | `expires_at` reached |
| `waited_too_long` | expired | no `expires_at`, and its turn did not come in 10 minutes |
| `bad_json`, `bad_format`, `too_large` | refused | the file is no format 1 announcement, or is over 64 KB |
| `unknown_sound`, `unknown_priority`, `bad_expires_at` | refused | that field has a value the daemon does not know |
| `bad_speech_name`, `no_speech_file` | refused | `speech` is not a plain file name in the directory, or there is no such file |
| `bad_speech`, `speech_too_long` | refused | the audio is not 16 or 24 kHz mono 16-bit WAV, is empty or over 3 MB, or runs over 60 seconds |
| `nothing_to_do` | refused | no `sound`, `speech` or `page` |

The app reads the result and deletes it. The daemon deletes a result file after a day, and any other file
in the directory that no announcement names after an hour.

The daemon's log has a line for every announcement: its id, what it was, and what became of it.

## What version 7 does not have

These are not there yet. An app must not depend on them:

- the device opening a conversation because the app asks it to, the assistant speaking first; an
  announcement does not listen for an answer afterwards (a later version may add that to format 1);

- acting on the home screen's cards, such as ticking off a task there;
- being told when the screen is off, dimmed for the night, or showing something else. The connection
  only says whether the page is up or about to be;
- keeping the screen on;
- sound other than [announcements](#announcements), the microphone, Wi-Fi settings, or the device's
  other settings. These stay the daemon's, on its setup page;
- more than one app.

## Changing this protocol

This file in the TECHO5 repository is the contract. The app's repository keeps a copy, with the version
it was copied at. A change an app could notice goes like this:

1. The change is written here first, with the version raised by one (`app.Protocol` in
   `echod/internal/feature/app/files.go`), and the old version's behavior kept where that is possible.
2. The daemon is changed to match.
3. The change is in a tag of this repository, from which the app's repository takes its copy over.

The app's side never changes the protocol on its own. When it needs something new, it asks for it.

## Versions

- **7:** [announcements](#announcements): `share/announce/`, where the app has the device play a sound or
  a spoken message and bring its page up, and the daemon's result files. Nothing else changed. An app on
  version 6 or before still runs: it refuses the version 7 hello, is greeted with the version before,
  and writes no announcements.
- **6:** [the look](#the-look): `look` in the hello and `{"t": "look"}` when it changes. Nothing else
  changed. An app on version 5 or before still runs: it refuses the version 6 hello, is greeted with
  the version before, and is not told the look.
- **5:** [the access file](#the-access-file), `share/access.json`, for the device's SSH server and its
  keys. Nothing else changed. An app on version 4 or before still runs: it refuses the version 5 hello,
  and is greeted with the version before. It writes no access file, and the device's own SSH switch
  works as before.
- **4:** [waiting for an answer](#waiting-for-an-answer): `bp_voice` in the voice service's
  `response.done`. Nothing else changed. An app on version 3 or before still runs: it refuses the
  version 4 hello, and is greeted with the version before. Its voice server, which sends no `bp_voice`,
  gets the question mark rule.
- **3:** [the auth file](#the-auth-file), `share/auth.json`, with the login for the voice service. Nothing
  else changed. An app on version 2 or 1 still runs: it refuses the version 3 hello, and is greeted with
  the version before.
- **2:** the `share/` directory, `TECHO5_APP_SHARE` and [the glance file](#the-glance-file). The socket
  did not change. An app on version 1 still runs: it refuses the version 2 hello, and is greeted with
  version 1's.
- **1:** the first.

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
- `-protocol 2` (or `1`) says that version in the hello, as to an app that refused the newer one.
- `-socket path` connects to an app started by hand, for example under a debugger with
  `TECHO5_APP_SOCKET=path`.

The fake checks what the app sends as the device does, and logs what the device would refuse. It also
logs what the device makes of `share/glance.json` and `share/auth.json` each time they change (never the
token).
