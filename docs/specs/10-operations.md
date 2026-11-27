# Spec 10: Operations (M7)

Status: **Approved v1** (2026-11-25, decisions in §9). Progress: tasks 1–8 ✓ (open: 6 on the bench rig; 7 on a Pi 4: the image boots to the wizard and USB backups work, a real update is still to be tried). Builds on D14 (backups), D15 (updates), D18 + spec 03 §8 and §12 (emergency kit, onboarding), spec 01 §9 (module updates) and spec 04 §5–6 (releases, deployment).

## 1. Scope
- The full onboarding wizard (spec 03 §12, steps 1–9).
- Encrypted backups: scheduled, on demand, download, restore (settings and onboarding), changing the passphrase.
- Automatic backup before database migrations and before updates.
- Signed updates of the server, with health check and rollback.
- Module firmware updates over USB (UF2).
- A ready-made SD card image.

Not in scope: network shares built into the server (SMB/NFS clients), WebDAV/S3 (D14: later), ESP firmware (`esptool`) updates – no ESP module exists yet.

## 2. Backups
### Content and format (D14, spec 03 §8)
- `kicker-backup-<name>-<YYYY-MM-DD-HHMMSS>.tar.gz.age`: a tar.gz, encrypted with age (scrypt, the backup passphrase).
- Inside:
  - `manifest.json`: format version, kicker name, `server_id`, server version, schema version, created at, file list with sha256
  - `kicker.db`: a `VACUUM INTO` snapshot (consistent, taken while the server runs)
  - `media/`: profile pictures
  - `identity/`: `ca.key`, `ca.crt` (the server certificate is not needed: it is reissued from the CA)
  - `backup.passphrase` (so scheduled backups keep running after a restore)
- A backup never leaves the Pi unencrypted, also not as a download.

### Backup cycle (owner, 2026-11-26: like Home Assistant's)
- **Schedule:** daily (default), on chosen weekdays, or only by hand.
- **Time:** automatic (default) – a fixed time between 03:00 and 05:00 picked from the kicker's id, so kickers on one network don't all back up at once – or a set time. If a game is on then, the backup waits until the table is free.
- **Retention** of automatic backups: the newest N (default 7), or the ones younger than N days. Backups made by hand, uploaded ones and the ones before updates and migrations stay until deleted (the latter: the last 3 each).
- **Back up now** makes a manual backup. The page shows the last successful backup and the next scheduled one.
- **Before a database migration** (in `store.migrate`): if an existing database has pending migrations, a backup goes to `<data>/backups/pre-migration/` first. No passphrase yet (before onboarding) means no data worth saving: skipped.
- **Before an update** (§3): to `<data>/backups/pre-update/`.
- File name: `kicker-backup-<name>-<YYYY-MM-DD-HHMMSS>-<kind>.tar.gz.age`, kind `auto`, `manual`, `pre-update`, `pre-migration` or `uploaded`: the list shows a backup's date and kind without opening it (opening one takes a second or more – the passphrase is deliberately slow to try).

### Locations (owner, 2026-11-25: several at once)
- Every backup is written to each **enabled location**. A location is a folder:
  - **This kicker:** `<data>/backups` – always there, can be switched off.
  - **USB drive:** a drive under `/media/kicker/<label>` (mounted by the image's udev rule, §5). Not plugged in at backup time: skipped and reported.
  - **Folder or network share:** a path the admin enters, e.g. an SMB/NFS share mounted by the OS (`/etc/fstab`); the docs explain how. The server only writes files.
- Per location: name, path, on/off (a switch), its last result. Admins get a badge when a location failed or – with a schedule – has no backup younger than 48 h (weekdays: 8 days).

### My backups
- A list of the backups in all enabled locations (plus the kicker's own pre-update, pre-migration and uploaded ones): created, size, kind, the locations it is in; filters by kind. A backup of another kicker (by its name) is marked.
- Per backup: **restore**, **download** (from each location), **delete** (from all locations).
- **Restore from the list tries the current passphrase**: a backup made since the last passphrase change restores without asking. Otherwise the dialog asks for the passphrase that was valid back then.
- **Upload a backup:** it joins the list (kept in `<data>/backups/uploads`), and the restore dialog opens right away – with the same rule: the current passphrase first, then asking.

### Restore
- From the list or an upload (settings), or upload + passphrase (onboarding step 2). Wrong passphrase, a damaged file, a backup of a newer schema than the server: reported **before anything is replaced**.
- The upload is unpacked and checked into `<data>/restore/` (sha256 of every file, `PRAGMA integrity_check`), then the server **restarts itself** (re-exec) and swaps the files in before opening the database: the current state goes to `<data>/backups/before-restore/` (unencrypted is fine: it doesn't leave the Pi), then the restored files take its place, then migrations run as usual.
- A restore brings back everything: identity, accounts, games, settings. Everybody logs in again (sessions are not restored).

### Passphrase
- Settings → Security: show the emergency kit (exists), **change the passphrase** (8 new words, or own ≥ 16 characters). Only new backups use it; the UI warns that older backups need the old one and offers "Back up now".

## 3. Server updates (D15)
### Releases
- A tag `vX.Y.Z` builds the release (spec 04 §5, `.github/workflows/release.yml`, `docs/releasing.md`) with **one signed file**: `release.json` + `release.json.minisig`.
  - `release.json` (format 1): `version`, `date`, `notes` (markdown, from the tag message), `min_version` (optional: older kickers update to an intermediate release first), `server[]`: `{name, url, sha256, size, os, arch}` for `kicker-linux-arm64` and `kicker-linux-amd64`, `firmware[]`: `{name, url, sha256, size, mf, hw, fw, fw_ver, upd}` – one `.uf2` per module and board, named `<fw>-<fw_ver>-<hw>.uf2`.
  - A module's identity comes from its `platformio.ini`: `[kicker] manifest` and `version` (passed to the firmware as build flags, so the release and the announce never differ), and `board` of each `[env:…]` is its `hw`.
  - Only `release.json` is signed (minisign, Ed25519, prehashed like the minisign tool; `aead.dev/minisign`); the trusted comment names the version. The public key is `deploy/release.pub` in the repo and is built into release binaries as `version.UpdatePubKey`; the private key, encrypted with a password, is in the repo secrets. Every other file is checked by its sha256 from `release.json`.
  - CI checks the new signature with the key built into the new binary before publishing. Tags with a pre-release part (`v1.2.0-rc.1`) become GitHub pre-releases.
  - `kicker release keygen | manifest | sign | verify` do each step by hand; `keygen --test` makes a key without a password for local test releases.
- **Check:** daily (if enabled in onboarding step 8 / settings) and "Check now": the newest release of `version.UpdateRepo` via the GitHub API. The repo is public (owner, 2026-11-26), so the check and the downloads need no token. Unauthenticated GitHub API calls are limited to 60 per hour per IP address: one check a day plus "Check now" stays far below that; a `403`/`429` is shown as "GitHub is busy, try again later".
- **Install automatically** (setting, default off): an available server update is installed at the backup time when the table is idle. **Off: admins get the same alert as for firmware** – a badge and "Update to X.Y.Z" with the notes – and install it by hand.

### Install (package `update`, Settings → Updates)
1. Refused while a game or a tournament game is being played (the button says why), while another installation runs, if the kicker doesn't run from `<data>/bin/current`, or if the running version is older than the release's `min_version`.
2. Backup to `backups/pre-update/` (the last 3 are kept).
3. Download the server binary for this OS/architecture, check size and sha256 against the verified `release.json`.
4. **Pre-flight:** run `<binary> version`; it must answer with the release's version. A file that can't run here (wrong architecture, damaged) is never switched to – systemd would otherwise restart a binary that never gets as far as rolling itself back.
5. Install it as `<data>/bin/kicker-X.Y.Z`; `<data>/bin/current` and `<data>/bin/previous` are symlinks, switched atomically. systemd runs `<data>/bin/current` (the install script and the image set this up, task 7).
6. Write `<data>/update.json` (from, to, the previous binary, the pre-update backup, attempt 0), switch `previous` → what runs now and `current` → the new version, **re-exec** `<data>/bin/current` (same process id, systemd keeps watching).
7. **Health check:** the new version counts its start (attempt 1) before it opens the database; it is healthy once the database is open and migrated, the table runs and it has stayed up for 60 s (or ≥ 10 s before a planned restart or stop). Then it records "Updated from A to B", deletes `update.json` and keeps only the binaries `current` and `previous` point to. The page shows the steps (backup, download, check, restart, health check) and reloads into the new version.
8. **Rollback:** if the new version exits or crashes before it is healthy, systemd starts `current` again; the start finds `update.json` with an attempt already used and rolls back before opening the database: the pre-update backup is staged, `current` → the previous binary, re-exec. The old version swaps the backup in at its start (the old binary refuses a migrated database) and shows "The update to X.Y.Z failed" with the reason. The data since the backup – a few seconds to minutes – is lost, and everybody logs in again (sessions are not in backups). A version that failed is not installed automatically again; an admin can retry it by hand.
- `kicker update [--check]` does the check and the installation from a shell (without the table check – it warns); the service is restarted by hand (`sudo systemctl restart kicker`) and the new version is health-checked as usual. `kicker update --rollback` goes back to `previous` and the newest pre-update backup by hand (refused if `previous` is what runs).
- Development builds and forks without `UpdateRepo` or the key show "Updates are disabled in this build".
- Testing: `--update-api` points `serve` and `kicker update` at a fake GitHub; `version.CrashAfterStart` (ldflags, never in a release) makes a build fail after opening the database, to force a rollback.
- v0.5.0, the first release, has no updater yet: it is updated by hand (task 7's install script); every later version updates itself.

## 4. Module firmware updates (spec 01 §9, package `firmware`)
- **Which firmware:** the release of the **running** server version (its `release.json`, fetched by tag, verified and cached; reloaded at most hourly and on "Check now"). Firmware always comes with the server it was built for; a server update brings the next firmware. A module whose `mf` and `hw` match an entry with a newer `fw_ver` than its `fw.ver` (and that announces `upd: uf2`) shows "Firmware X.Y.Z available" on the modules page, and admins get a badge (Settings → Modules); "Update all" updates them one after the other. **Always by hand** (owner, 2026-11-25): a module update makes the table unusable for a moment.
- Only while the table is idle or asleep (not while a game is played or about to start).
- **Flow (`upd: uf2`):**
  1. Download into `<data>/firmware/` + size/sha256 check (kept for the next module of the same kind); the file is checked as UF2 (magic numbers, block numbering, one chip family).
  2. Note the module's USB port (sysfs, e.g. `1-1.2`), send `update`; the module acks and reboots into the RP2040/RP2350 bootloader.
  3. The boot drive appears (`2e8a:0003` RP2040, `2e8a:000f` RP2350) – the one on the same USB port, or else the only new one, within 20 s. The file's chip family must match the drive's chip.
  4. The server writes the UF2 blocks straight to the block device (§9, decision C; the udev rules of `kicker install` (§5) let the `kicker` group write RP2 boot drives and nothing else). Without permission it mounts the drive with `udisksctl` and copies the file.
  5. The module reboots and announces the new `fw.ver` within 30 s → done. Otherwise "The firmware update failed" with the reason and the log.
- **A module waiting in its bootloader** (a failed update, a wrong file, or the BOOTSEL button) is listed on the modules page with its chip and USB port and can be written with a firmware file of the release or an uploaded one – it needs no firmware to accept a `.uf2`.
- A module can also be updated with an uploaded `.uf2` (own builds), admins only, with a warning.
- The simulator's goal sensor (`upd: uf2`, `hw: virtual`) runs the same steps without USB, for the UI and tests.
- To be confirmed on the bench rig (Pico W / RP2040-Zero on the Pi): the raw write (decision C) and the USB-port match.

## 5. SD card image and installation (`kicker install`, `docs/install.md`)
- **`kicker install [--root DIR] [--binary F --version V] [--hostname H] [--no-start]`** sets a system up; everything else calls it:
  - the `kicker` system user and group (`useradd --root`, so it also works on a mounted image), member of `dialout`
  - `/var/lib/kicker` (0750, kicker) with `bin/kicker-<version>`, `bin/current` → it, `bin/previous` → the version before (when installing again)
  - the systemd unit, enabled: runs `/var/lib/kicker/bin/current serve --addr :80 --tls-addr :443 --data /var/lib/kicker`, `Restart=always` and `StartLimitIntervalSec=0` (a failed update is rolled back by the next start, so systemd never gives up), port binding without root, `ProtectSystem=strict` with `/var/lib/kicker`, `/media/kicker` and `/mnt` writable (data, USB drives, shares)
  - the udev rules (`99-kicker.rules`, embedded in the binary): RP2 boot drives writable by the `kicker` group (firmware, §4), never mounted; USB drives with FAT, exFAT or NTFS mounted by `systemd-mount` at `/media/kicker/<label>` (the kernel name without a label), owned by kicker, unmounted when pulled
  - the host name (`/etc/hostname`, the `127.0.1.1` line of `/etc/hosts`; `hostnamectl` on the running system): `kicker` on an image and on a Raspberry Pi OS still called `raspberrypi`, otherwise kept
  - removes the layout before M7 (`/opt/kicker`); the data stays
  - on the running system: reloads systemd and udev, (re)starts the service, warns if avahi is missing
- The backup service only uses a folder under `/media/kicker` that is a mount point, so a pulled drive's empty folder never gets backups on the SD card.
- **The image** (decision D): CI's `image` job runs `deploy/image/build.sh` after the release: the newest official Raspberry Pi OS Lite (64-bit), checked against its published sha256, partitions loop-mounted by offset, `kicker-linux-amd64 install --root … --binary kicker-linux-arm64` (nothing runs inside the image, no emulation), compressed with xz, uploaded as `kicker-<version>-rpi-arm64.img.xz` + `.sha256` (Pi 4 and 5). Not listed in `release.json` – it is not an update. `PIOS_URL` pins another base image, `PIOS_IMAGE` uses a local file (testing).
- Wi-Fi, user and SSH are set with Raspberry Pi Imager's settings as for any Raspberry Pi OS image; the host name `kicker` is preset; nothing else listens on the network.
- **`deploy/install.sh`** (`curl … | sudo bash`): downloads the newest release (or takes a binary), checks the sha256 from `release.json` (and its signature if `minisign` is installed), installs `avahi-daemon` if missing, runs `kicker install`. Also the way to move a Pi from v0.5.0 – which can't update itself – to the updatable layout.
- Tested on a Pi 4 (2026-11-26/27): v0.6.0's image boots to the setup wizard; a USB stick appears as a backup location, gets the backups and is reported as not plugged in when pulled. 2026-11-27: v0.6.0 → v0.6.1 installed from Settings → Updates under systemd. Still to try: the install script on a fresh Raspberry Pi OS and on the old layout, a rollback under systemd.

## 6. Onboarding wizard (spec 03 §12)
| Step | Status | What |
|---|---|---|
| 1. Language | ✓ | – |
| 2. Fresh or restore | ✓ M7 | "Start fresh" or "Restore a backup": file + passphrase (§2), open to whoever holds the wizard (`POST /api/onboarding/restore`); the kicker restarts with the backup, which ends the wizard |
| 3. Admin account | ✓ | – |
| 4. Emergency kit | ✓ | "Finish setup" ends onboarding and leads on to `/setup/more` |
| 5. Table | ✓ M7 | side names + colors (the settings form) |
| 6. Game defaults | ✓ M7 | preset and game defaults, inactivity (the settings form) |
| 7. Modules | ✓ M7 | discovered modules with the live console: identify, adopt, roles (the modules page) |
| 8. Backups + updates | ✓ M7 | the backup cycle and locations (the settings component); update check on/off, install automatically on/off |
| 9. Done | ✓ M7 | the kicker's address, a link to the CA help page (`/trust`), then the scoreboard. The QR code for the app comes with M4 |
- Steps 5–8 have "Back" and "Skip"; they reuse the settings components (`TableSettingsForm`, `ModulesPanel`, `BackupConfigForm`), so the wizard and the settings never differ. Onboarding is already finished there (admin only); the step survives a reload.

## 7. Permissions
All of this is Admin-only (spec 03 §4: backups and updates are system permissions). Restore during onboarding is open to whoever holds the wizard.

## 8. Milestone tasks (proposed order)
1. ✓ Backups: format, `VACUUM INTO` snapshot, encrypt/decrypt, restore with re-exec and swap, retention, scheduler, before migrations; `kicker backup` / `kicker restore` CLI.
2. ✓ Backups UI: Settings → Backups (cycle, locations, the list with restore/download/delete, upload), change passphrase; admin badge.
3. ✓ Onboarding steps 2, 5–9 (the update toggles of step 8 come with task 5).
4. ✓ Releases: `release.json` + minisign in CI, `kicker release` (keygen, manifest, sign, verify) for local test releases.
5. ✓ Server updates: check, install, health check, rollback; Settings → Updates (and setup step 8); `kicker update`.
6. ✓ Firmware updates over USB: bootloader drive detection and UF2 writing, the flow, modules page; open: the test on the bench rig with a Pico W / RP2040-Zero.
7. ✓ SD card image + udev rules + install script changes (`kicker install`); open: the test on a Pi 4.
8. ✓ End-to-end: backup → restore on a fresh server through the setup wizard (`web/e2e/06-backup.spec.ts`); an update from a locally signed test release and a forced rollback, with a test-side "systemd" restarting `bin/current` (`server/e2e`, skipped with `go test -short`; `serve --update-health-delay` shortens the health check).

## 9. Decisions (owner, 2026-11-25)
- **A. The binary lives in the data folder** (`<data>/bin/current`, set up by `kicker install`, §5), so the service updates itself without root. A compromised service already has all the data.
- **B. Releases come from `Humbarrt/kicker`, a public repo** (owner, 2026-11-26: published before 1.0 – no token needed; replaces "private until 1.0 with a read-only token").
- **C. Writing the `.uf2`:** straight to the bootloader's block device (a udev rule gives `kicker` access; no mounting, no root) – confirmed on the bench rig; if that fails, mounting the drive (udisks2 + polkit) and copying the file.
- **D. The image is the official Raspberry Pi OS Lite image, modified in CI** (loop-mounted, files copied, unit enabled, compressed).
- **E. Firmware updates are always by hand**, announced with a badge. Server updates are installed automatically only if that setting is on; otherwise the same alert.
- **F. A failed update rolls back automatically and restores the pre-update backup.**
- **Several backup locations** at once (§2); the backup page is laid out like Home Assistant's (cycle, locations, list, upload; 2026-11-26).
