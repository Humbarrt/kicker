# Module repositories

A **repository** lets anyone ship modules for kicker tables without changing the kicker:
firmware updates, a name and description on the modules page, and a device panel for the
module's own capabilities (spec 11). This guide makes one, from the example in
[`examples/repository`](../examples/repository): an RGB LED strip.

What a repository can't do: it can't install anything on its own (an admin starts every firmware
update), it can't touch the kicker project's own modules (`kicker/…`), and its capabilities aren't
used in games yet (no plugins). Its capabilities show up in the device panel, where an admin can
change their settings and send commands.

## The layout

```
kicker-repository.json                 name, author, public key – read when an admin adds the repository
kicker-release.pub                     your public key, checked by the workflow
modules/led-strip/                     one PlatformIO project per module
  platformio.ini                       [kicker]: manifest, version, name, description, docs, capabilities
  capabilities/example.kicker~led_strip@1.schema.json
  src/main.cpp
.github/workflows/release.yml          builds, writes and signs release.json on a tag
```

Copy the folder to a repository of your own, then change the names (next section).

## 1. Name your modules and capabilities

- **Module** (`manifest` in `[kicker]`): `<vendor>/<module>`, e.g. `acme/led-strip`. The modules
  page shows it, and firmware updates match on it. `kicker/…` names are reserved: a release that
  lists one is refused.
- **Capability**: `<vendor>.<domain>/<name>@<major>`, e.g. `acme.led/strip@1`. The dot keeps it
  apart from the kicker's catalog (`goal_sensor@1`, …), which a repository can't redefine. Raise
  the major version for a change that breaks old modules or old schemas.
- If two repositories claim the same module or capability, **the one added first wins**. The
  other shows "conflicts with …" for it and is ignored for it. Pick names nobody else is likely to
  use: your GitHub name as the vendor is a good start.

`platformio.ini`'s `[kicker]` section is what `kicker release manifest` reads:

```ini
[kicker]
manifest = example/led-strip
version = 1.0.0
name = LED strip
description = A 12 V RGB strip on three MOSFET channels; color and brightness from the kicker.
docs = https://github.com/example/kicker-modules/tree/main/modules/led-strip
capabilities = example.kicker/led_strip@1

[env:rp2040-zero]
board = waveshare_rp2040_zero
[env:pico-w]
board = rpipicow
```

Each `[env:…]` is a build for one board. The firmware reports the board as its hardware (`hw`),
and the kicker offers each module the file built for its board. `name` is required.

## 2. Describe each capability

One JSON Schema per capability in `capabilities/`. The file name is the capability with `/`
written as `~`: `example.kicker~led_strip@1.schema.json`. It has the same shape as the kicker's
own `catalog/*.schema.json` (spec 01 §10). Shortened from the example:

```json
{
  "$defs": {
    "params": { "type": "object", "properties": { "leds": { "type": "integer", "minimum": 1 } } },
    "config": { "type": "object", "additionalProperties": false, "properties": {
      "brightness": { "type": "integer", "minimum": 0, "maximum": 100, "title": "Brightness (%)" },
      "effect": { "type": "string", "enum": ["solid", "pulse", "rainbow"], "title": "Goal effect" } } },
    "event.changed": { "type": "object", "properties": { "col": { "type": "string" } } },
    "command.color": { "type": "object", "required": ["col"], "properties": {
      "col": { "type": "string", "title": "Color", "description": "#rrggbb" } } },
    "command.off": { "description": "no data" }
  }
}
```

- `params`: what the module announces about the instance (here the number of LEDs).
- `config`: the settings. The device panel makes a form from it, saves the values on the server
  and sends them to the module.
- `event.<name>` and `command.<name>`: one per event and command. The panel shows the last events
  and a button with a form for each command.
- `title` and `description` label the form fields.

The kicker validates everything a module sends or is sent against the schema, and it understands
these keywords: `type` (object, string, integer, number, boolean, array), `properties`,
`required`, `additionalProperties`, `enum`, `const`, `minimum`, `maximum`, `minItems`,
`maxItems`, `items`, `title`, `description`. A release with a schema that uses anything else is
refused, and the error names the keyword.

## 3. Write the firmware

Modules use the kicker's firmware library `KickerModule` (the protocol, spec 01) straight from
the kicker repository. Pin the kicker version you tested with:

```ini
lib_deps =
    https://github.com/Humbarrt/kicker.git#v0.7.0
    bblanchon/ArduinoJson@^7
```

A capability is a class derived from `kicker::Capability`: announce params in `writeParams`,
take settings in `onConfig`, answer commands in `onCommand`, and report with `status(…)` and
`emit(…)`. `modules/led-strip/src/main.cpp` is a complete one. Try it:

```sh
pio run -d modules/led-strip -e rp2040-zero -t upload
pio device monitor
```

Plug the module into a kicker and it shows up on the modules page as an unknown module. Once
the repository is added, it has a name, a description and a device panel.

No hardware yet? `kicker serve --sim --sim-third-party` adds a simulated LED strip with this very
capability, so you can try the device panel in a browser.

## 4. Make a signing key

The kicker trusts only releases signed with the key it pinned when the repository was added.

```sh
kicker release keygen --out ~/my-repo-key
```

It asks for a password and writes `kicker-release.key` (private, encrypted with the password) and
`kicker-release.pub`. The `minisign` tool makes the same files.

- Put the public key's **second line** into `kicker-repository.json` as `public_key`, and commit
  the `.pub` file as `kicker-release.pub` (the workflow checks the signature with it).
- Never commit the `.key` file. Keep it and its password somewhere safe and offline: a lost key
  means every kicker has to accept a new one.

`kicker-repository.json` is what an admin sees before trusting you:

```json
{
  "format": 1,
  "name": "Example kicker modules",
  "author": "Example Ltd",
  "description": "An RGB LED strip for kicker tables",
  "homepage": "https://github.com/example/kicker-modules",
  "public_key": "RWQ…"
}
```

## 5. Release with GitHub Actions

1. Add the secrets (GitHub → Settings → Secrets and variables → Actions):

   ```sh
   gh secret set RELEASE_KEY < ~/my-repo-key/kicker-release.key
   gh secret set RELEASE_KEY_PASSWORD
   ```

2. Raise `version` in each changed module's `platformio.ini`, commit, and push a tag:

   ```sh
   git tag v1.1.0 && git push origin v1.1.0
   ```

The workflow builds every module for every board, writes `release.json` with
`kicker release manifest`, signs it, checks the signature with `kicker-release.pub`, and
publishes a GitHub release with `release.json`, `release.json.minisig` and the `.uf2` files.
The kicker reads the newest release from
`https://github.com/<owner>/<name>/releases/latest/download/release.json` (drafts and
pre-releases are skipped).

A module's firmware is offered only when its version is newer than the one on the module. A
release older than the one a kicker already has is refused, so you can't go back by re-publishing
an old release: release a newer version with the old code instead.

## 6. Or host the files yourself

Any web server works. Give the admin the base address, e.g. `https://example.org/kicker`:

```
<base>/kicker-repository.json
<base>/latest/release.json
<base>/latest/release.json.minisig
```

`release.json` names every file with its full URL, size and sha256, so the `.uf2` files can live
anywhere (`--url` of `kicker release manifest`). Build and sign by hand:

```sh
pio run -d modules/led-strip
kicker release manifest --version 1.1.0 --firmware modules --out dist --url https://example.org/kicker/files/1.1.0
kicker release sign --key ~/my-repo-key/kicker-release.key --dir dist
kicker release verify --pub kicker-release.pub --dir dist
```

Addresses must be `https://`. Plain `http://` works only in the local network (private
addresses, `*.local`), e.g. a laptop serving builds while you develop a module. The signature
protects the files either way.

## 7. Adding it to a kicker

An admin opens **Settings → Repositories → Add**, enters `owner/name` (or the GitHub link, or the
address) and sees the name, author, the key's fingerprint and the modules of the newest release,
with a warning that the firmware comes from you and not from the kicker project.

After that:

- **Refresh:** daily, and with "Refresh" on the repositories page. A repository that can't be
  reached keeps its last verified release and shows the error.
- **A release that doesn't verify** (wrong signature, a file that doesn't match) is refused and
  shown as an error. The last good release stays in use.
- **A new key** (a different `public_key` in `kicker-repository.json`) stops the repository: it
  shows "key changed – not used" and offers nothing until an admin accepts the new key. Tell your
  users before you change it, and why.
- **Removing** the repository keeps the firmware on the modules. Its offers, descriptions and
  schemas go away.

The audit log records adding, removing, accepting a new key and every firmware update with the
repository it came from.

## Checklist

- [ ] module names `<vendor>/<module>`, capabilities `<vendor>.<domain>/<name>@N`, no `kicker/`
- [ ] `[kicker]` has `manifest`, `version`, `name`, and `capabilities` if there are any
- [ ] one schema per capability in `capabilities/`, named with `~`
- [ ] `public_key` in `kicker-repository.json`; `kicker-release.pub` committed; the `.key` not
- [ ] `RELEASE_KEY` and `RELEASE_KEY_PASSWORD` set as secrets
- [ ] version raised before tagging

The end-to-end test `server/e2e/repositories_test.go` publishes this example as a repository and
runs a kicker against it: adding it, a firmware update, a tampered release, a key change and a
second repository with a conflict.
