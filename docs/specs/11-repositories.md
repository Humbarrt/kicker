# Spec 11: Repositories and generic firmware (M8)

Status: **Approved** (2026-11-27). Replaces the central marketplace index of D6 (owner, 2026-11-27: "a full blown marketplace with a central ledger is unnecessary – add repos for custom integrations"). Builds on D5, D6, spec 01 (§5 announce, §10 third-party capabilities), spec 04 §10 (wiring vs behaviour) and spec 10 (§3 releases, §4 firmware updates).

Owner's answers (2026-11-27): **A1** module integrations only (no server plugins yet), **B1 + B2** GitHub repos and any HTTPS address, **C1** the repo's key is pinned when it is added, **D** admins only, with a warning and the audit log, **E1** generic firmware with a stored pin map is part of M8, **F1** the first repository that claims a module wins.

## 1. Goals
- Anyone can publish modules for the kicker – their description, firmware for each board and their own capabilities – without asking anybody: a repository is a set of files on GitHub or any web server.
- An admin adds a repository by its GitHub name or address. From then on the kicker names its modules properly, offers their firmware updates like its own (spec 10 §4), and understands their capabilities well enough to validate, show and configure them.
- Firmware from a repository is as trustworthy as its key: every release is signed, and the key is pinned when the repository is added.
- With the generic firmware, a module can be built without writing code: flash one prebuilt file for the board, then tell the kicker in the UI which pins the sensors are on.

Not in M8 (D6.3, later): server plugins (WASM) that use third-party capabilities in games. Without them, third-party capabilities are validated, shown and configurable, but the game engine doesn't use them (spec 01 §10).

## 2. What a repository is
Two kinds of address, the same files:

| Kind | Given as | `kicker-repository.json` | The newest release |
|---|---|---|---|
| GitHub | `owner/name` | `https://raw.githubusercontent.com/owner/name/HEAD/kicker-repository.json` | `https://github.com/owner/name/releases/latest/download/release.json` (+ `.minisig`) |
| Address | `https://example.org/kicker` | `<base>/kicker-repository.json` | `<base>/latest/release.json` (+ `.minisig`) |

- GitHub's `latest` skips drafts and pre-releases. Neither kind uses the GitHub API, so its 60-calls-an-hour limit doesn't apply.
- Addresses must be `https://`, except in the local network (private and link-local addresses, `*.local`): there `http://` is allowed, for a laptop serving builds while a module is being developed. The signature protects the files either way.
- `release.json` lists every file with its full URL, size and sha256 (spec 10 §3), so the files can live anywhere.

### `kicker-repository.json` (unsigned, read once when the repository is added)
```json
{
  "format": 1,
  "name": "Acme kicker modules",
  "author": "Acme Ltd",
  "description": "LED strips and sound for kicker tables",
  "homepage": "https://github.com/acme/kicker-modules",
  "public_key": "RWQJOo3GQ+ZLl5llqUrO/3LnlAKpfUNUXbn/Ki03qfMnAbs126ZtqRZA"
}
```
- Only what is needed to decide whether to trust it, plus its **minisign public key**. Everything else comes from the signed `release.json`.
- Read again on every refresh: a different `public_key` is a **key change** (§4).

### `release.json` gains three sections (format stays 1: older readers ignore them)
Our own releases carry them too, generated in CI.
```json
{
  "format": 1, "version": "0.3.0", "date": "…", "notes": "…",
  "min_server": "0.7.0",
  "server": [],
  "firmware": [ { "name": "acme-led-strip-0.3.0-waveshare_rp2040_zero.uf2", "mf": "acme/led-strip", "hw": "waveshare_rp2040_zero", "fw": "acme-led-strip", "fw_ver": "0.3.0", "upd": "uf2", "url": "…", "sha256": "…", "size": 123456 } ],
  "modules": [
    { "mf": "acme/led-strip", "name": "LED strip", "description": "Lights up in the scoring team's color.",
      "docs": "https://github.com/acme/kicker-modules/tree/main/led-strip", "capabilities": ["acme.led/strip@1"] }
  ],
  "capabilities": {
    "acme.led/strip@1": { "…": "the capability's schema file, as generated for the catalog (spec 01 §10)" }
  },
  "components": [], "boards": {}
}
```
- `min_server`: the oldest kicker server that can use this release (optional). An older kicker shows "needs kicker X.Y.Z" and offers nothing from it.
- `modules`: what the modules page shows for a module announcing this `mf`.
- `capabilities`: one schema per third-party capability (`vendor.name/thing@N`, spec 01 §10), in the format of `catalog/*.schema.json`: `$defs` with `config`, `params`, `event.<name>` and `command.<name>`. Catalog capability ids (`goal_sensor@1`, …) can't be redefined by a repository.
- `components` and `boards`: for the generic firmware (§6); only in repositories that ship one.
- **Schema subset:** the server validates payloads itself and understands what our generator emits: `type` (object, string, integer, number, boolean, array), `properties`, `required`, `additionalProperties`, `enum`, `const`, `minimum`, `maximum`, `minItems`, `maxItems`, `items`, `title`, `description`. A schema using anything else is refused when the release is loaded, with the keyword named.

### Built for authors
- `kicker release manifest` reads `name`, `description`, `docs` and `capabilities` from a module's `platformio.ini` `[kicker]` section (next to `manifest` and `version`), and the capability schemas from `<module>/capabilities/*.schema.json` (the file name is the key with `/` written as `~`, e.g. `acme.led~strip@1.schema.json`).
- `docs/repositories.md`: making a repository – the layout, signing with `kicker release keygen`/`sign`, a GitHub Actions workflow to copy, hosting the files yourself.

## 3. The repositories on a kicker
- **Built in:** `Humbarrt/kicker`, always first, can't be removed. Its key is the one built into the binary, and its release is the **running version's** (spec 10 §4): the firmware made for this server. Its `modules`, `capabilities` (the catalog), `components` and `boards` come from there too.
- **Added** repositories: their **newest** release.
- **Which repository a module belongs to:** the first one, in the order they were added (the built-in one first), whose `release.json` lists the module's `mf` (F1). A later repository claiming the same `mf` or capability id is shown as "conflicts with <repo>" for it and is ignored for it. Modules named `kicker/…` always belong to the built-in repository, even before its release is loaded: a release from another repository that lists one is refused, so no repository can offer firmware for the kicker project's own modules.
- **Refresh:** daily (with the update check, if that is on) and by "Refresh" on the repositories page; at most hourly per repository otherwise. A repository that can't be reached keeps its last verified release and shows the error. A release older than the one in use is refused, so an old signed release can't be replayed (plain `http://` in the local network has no other protection against that).
- **Stored:** the repository list in the settings (kind, address, name, author, pinned key, who added it and when), the last verified `release.json` + signature per repository (verified again on every read), downloaded firmware in `<data>/firmware` (spec 10 §4). Backups include them (they are in the database).

## 4. Trust (C1, D)
- Only **admins** add, refresh, remove repositories and accept key changes (spec 03 §4: a system permission).
- **Adding** shows what the kicker found – name, author, description, homepage, the key's fingerprint, the modules of its newest release – and a warning:
  > Firmware and descriptions from this repository come from **Acme Ltd**, not from the kicker project. Firmware from it runs on modules connected to your table. Only add repositories you trust.

  The admin confirms; no password prompt (H). The key is pinned.
- **Every release** must verify with the pinned key; one that doesn't is refused and reported (the last good one stays in use).
- **Key change:** the repository is marked "key changed – not used". Its last verified release stays visible but nothing new is offered from it. The admin can accept the new key (a second warning: "If you didn't expect this, the repository may have been taken over") or remove the repository.
- **Removing** a repository keeps the firmware on the modules; its offers, descriptions and schemas go away.
- **Audit log:** `repository_added`, `repository_removed`, `repository_key_accepted` (with both fingerprints), and `firmware_update` names the repository.
- A repository can't install anything by itself: firmware is only written when an admin starts it (spec 10 §4).

## 5. What repositories add to the kicker
- **Modules page:** a module shows its repository's name and description ("LED strip · Acme kicker modules"), a link to its docs, and firmware offers from its repository. A module whose `mf` no repository claims shows "No repository describes this module" with a link to the repositories page.
- **Firmware updates** (spec 10 §4): offers from every repository – a module's only from the repository it belongs to, and none while that repository's key change waits; "Update all" spans them. Files of an added repository are cached in `<data>/firmware/<repository id>/`. The audit entry `firmware_update` names the module, both versions and the repository. Flashing a module in its bootloader offers the files of all repositories.
- **Third-party capabilities:** with a schema from the module's repository, the server
  - validates params, events, command arguments and config like the catalog's (spec 01 §6), with the same console messages
  - shows a **device panel** on the module card: the instance's status, its last events (with their data), a **config form** generated from the config schema (saved on the server and sent like catalog config), and a button per command with a form for its arguments
  - doesn't give them roles and doesn't use them in games (no plugins, §1).
  The schema is looked up for every announce and event, so a repository added later applies without reconnecting the module. The panel keeps the last 10 events per instance. Config and commands need an adopted module; config is checked as a whole (the stored config merged with the change), commands before they are sent. The panel sends commands only to third-party capabilities a repository describes – catalog capabilities are driven by the table. `kicker serve --sim --sim-third-party` adds a simulated LED strip (`example/led-strip`, `example.kicker/led_strip@1`) to try it.
  Without a schema, as now: unsupported, events only in the console.

## 6. Generic firmware (E1)
One prebuilt firmware per board: `kicker/generic`, from our repository. The wiring – which component is on which pins – is set in the UI and **stored on the module** (spec 04 §10: wiring stays with the hardware, never in the game config).
- **Components** are the library's ready-made capabilities with their pins and wiring options. `release.json` describes them so the UI can offer them:
  ```json
  "components": [
    { "type": "goal_gate", "fw": "kicker-generic", "capability": "goal_sensor@1", "name": "Light gate",
      "pins": [ { "name": "in", "kind": "input" } ],
      "options": { "type": "object", "properties": { "level": { "enum": ["low", "high"], "description": "pin level while the beam is broken" } } } }
  ]
  ```
  In M8: `goal_gate`. The others (coin slot, corner sensor, dispenser, display) join with their milestones. Kept by hand in `firmware/components.json`, next to `firmware/boards.json`.
- **Boards** list the usable pins, so the UI never offers a pin that is wired to something else on the board:
  ```json
  "boards": { "waveshare_rp2040_zero": { "name": "RP2040-Zero", "pins": [ { "gpio": 0, "label": "GP0", "kinds": ["input", "output", "pwm"] } ] } }
  ```
  Kept by hand in `firmware/boards.json`: only the pins on the board's edge, without the ones the board itself uses (the RP2040-Zero's RGB LED on GP16, the Pico W's radio on GP23–25 and 29).
- **Protocol** (additive, protocol version stays 1):
  - `announce` gains `wr:1`: the module takes wiring.
  - Server → module `wiring` `{id}`: the module answers with its current wiring – `{"t":"wiring","id":7,"d":{"c":[{"type":"goal_gate","i":"a","pins":{"in":2},"o":{"level":"low"}}]}}` (up to 16 entries, under 1 KB).
  - Server → module `wiring` `{id, d:{c:[…]}}`: the module checks it (known component, pins exist and aren't used twice, instance names unique), stores it in flash, answers `ack` and reboots; it announces the new capabilities. Otherwise `nack` with `unknown_component`, `bad_pin`, `pin_in_use`, `too_many` or `bad_option`.
  - A module without stored wiring announces no capabilities; the modules page shows "Not wired yet".
- **Wiring editor** (modules page, admins, modules with `wr:1`): add a component, pick its pins from the board's list (pins already used are greyed out), set its options and instance name; "Save and restart". After the reboot the instances appear for adoption with their roles as usual.
- **Remembered wiring:** the server keeps a copy of the last wiring it read from each module (by `uid`), so a module flashed again can get its wiring back with one click ("Restore the wiring from 27 Nov"). The module's own copy is the one that counts.
- `kicker monitor` gets a `wiring` command (show, set from a JSON line).
- **Library:** a component registry and the wiring store (flash, arduino-pico `EEPROM`/LittleFS), `firmware/modules/generic` with one environment per board; module projects with fixed wiring (like `goal-sensor`) keep working.
- **Simulator:** a virtual generic module that takes wiring and announces the matching virtual capabilities.
- **As built (task 6):**
  - One source for pins and components: `go generate` turns `firmware/boards.json` and `firmware/components.json` into the library's `kicker/Generated.h` and the server's `wiring` tables; a test fails if they are out of date. The server's `wiring.Check` applies the firmware's rules (same cases in both test suites), so the server can refuse a wrong wiring before a module does.
  - Instance names: a–z, 0–9 and `_`, starting with a letter, at most 16 characters, unique; otherwise `nack bad_args`. A wiring over 1 KB of JSON is `too_many`.
  - The firmware finds its board's pins by `BOARD_NAME` (the PlatformIO board id, the same as `hw`); an unknown board can't be wired and logs an error.
  - The wiring lives in the flash sector of arduino-pico's `EEPROM` (4 KB at the end of flash). A UF2 only writes the blocks of its image, so the wiring survives firmware updates; a module erased completely ("nuke" UF2) loses it – that is what "restore" is for.
  - A stored wiring that no longer fits (e.g. a component an older firmware had) makes no capabilities; the module logs why once the server listens, and still reports it, so it can be fixed in the editor.
  - Asking again with the same `id` gets the same answer without storing again (spec 01 §7). The module reboots only after a stored wiring.
  - `kicker serve --sim --sim-generic` adds a virtual generic module (`sim-generic`, board RP2040-Zero, not wired).
- **As built (task 7):**
  - The remembered wiring is kept in the setting `module_wirings` (by `uid`, with the date it was set). The host reads a generic module's wiring whenever it connects and after every successful change; an **empty wiring is never remembered**, so a module flashed from scratch doesn't overwrite the copy it needs, and the date only changes when the wiring does.
  - Wiring needs no adoption: a new module can be wired first, its instances then get their roles.
  - The editor offers only the pins of the right kind, greys out pins in use ("used by home"), checks instance names while typing, and shows "Restore the wiring from …" when the remembered wiring differs from the module's.

## 7. API (admins)
- `GET /api/repositories` – the list with status (name, author, key fingerprint, version of the release in use, last refresh, error, key changed, conflicts, modules).
- `POST /api/repositories/preview` `{source}` – reads `kicker-repository.json` and the newest release, verifies the signature with the key it found: everything the confirmation shows. Adds nothing.
- `POST /api/repositories` `{source, fingerprint}` – adds it (pins the key). `fingerprint` is the key the admin confirmed in the preview: if the repository's key changed in between, nothing is added (`key_mismatch`); `DELETE /api/repositories/:id`; `POST /api/repositories/:id/refresh`; `POST /api/repositories/:id/accept-key`.
- `GET /api/modules/:uid/wiring` – the module's wiring (asked live), the remembered one (`{c, at}`), the components and the board's pins (from the release of the module's repository; for `kicker/generic` the tables built in when the release lacks them). `PUT /api/modules/:uid/wiring` `{c}` – checked by the server first (`wiring.Check`, the firmware's rules), then sent; refusals answer with the nack code (`bad_pin`, …) and its message. `POST /api/modules/:uid/wiring/restore`. Audit `module_wiring` / `module_wiring_restored` with the wiring in one line. `/api/modules` gives `wireable` per module.
- Device panel: config through the existing `PATCH /api/modules/:uid/config/:instance` (checked against the schema), `POST /api/modules/:uid/commands/:instance/:name` `{d}` (audit `module_command`), `GET /api/capabilities?key=…` (the schema and its repository, for the forms). `/api/modules` gives each instance `third_party`, `described` and `recent`.
- SSE topic `repositories` (admins).

## 8. Milestone tasks (proposed order)
1. Release format: `modules`, `capabilities`, `components`, `boards`, `min_server`; `[kicker]` name/description/docs/capabilities and the schema files in `kicker release manifest`; our CI emits them (catalog schemas, `firmware/boards.json`). Schema subset validator.
2. Repositories service: GitHub and address sources, local-network `http`, preview, add with the pinned key, refresh, conflicts (F1), key change; settings, cache, audit; API.
3. Settings → Repositories: list, add (preview, warning), refresh, remove, accept a key change.
4. Modules page: descriptions and docs from repositories; firmware offers from all repositories (the `firmware` service gets its files from them).
5. Third-party capabilities: validation against repository schemas; the device panel (status, events, config form, commands).
6. Generic firmware: the library's component registry and wiring store, the `wiring` messages, `firmware/modules/generic` for every board, `boards.json`; session and `kicker monitor` support; the virtual generic module.
7. Wiring editor and remembered wiring.
8. `docs/repositories.md` with an example repository; end-to-end: a test repository (GitHub-style and address, served locally) – add, firmware offer and update of a virtual module, a tampered release, a key change; wiring a virtual generic module; the generic firmware on the bench rig.
   *As built:* the guide is `docs/repositories.md`, the example `examples/repository` (the simulated LED strip is its module); the end-to-end test `server/e2e/repositories_test.go` runs the real binary against the example published GitHub-style and a second repository by address. A refresh that finds a bad release answers 200 with the repository's `error` set (the failure is kept with it). The simulated strip reports the RP2040-Zero board and `uf2` updates, so the example's releases offer it firmware. The generic firmware ran on a Pico W (spec 04); the bench-rig light gate is the owner's open hardware test.

## 9. Decisions (owner, 2026-11-27)
- **G.** `kicker-repository.json` stays minimal and unsigned (name, author, key); everything that matters comes from the signed `release.json`. Approved.
- **H.** Adding a repository and accepting a key change need an admin, but no password prompt; the warning and the audit entry stay. Owner's choice (the password variant was not taken).
- **I.** Our own repository follows the running version; added repositories their newest release (with `min_server`). Approved.
- **J.** The server remembers each module's last wiring for "restore". Approved.
- **K.** Third-party capabilities get a config form and command buttons in M8 (§5). Approved.
