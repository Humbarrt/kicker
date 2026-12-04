# Spec 12: Side displays (M2)

Status: **Approved** (2026-12-02: owner's answers in §9 – rectangular screens of any size, monochrome first, then color). Builds on D12 (side displays), D13 (RP2350 for display modules), D17 (sides, names, language), spec 01 (`display@1`, §10), spec 02 §10 (what the displays show) and spec 04 §3 (development without hardware).

## 1. Goals
- Each side of the table has a small screen with the score, the side's players and its messages, and plays animations: goal, win, loss, shutout ("destruction"), golden goal, kickoff, wake, sleep.
- **Everything can be built and judged without a screen.** The drawing code is the firmware's own, and the same code runs in the browser: what the simulator shows is, pixel for pixel, what the screen will show.
- Designing a layout or an animation is quick: a "display lab" page shows every phase and animation with sample data, at every size, in every language.
- **Any rectangular screen works**, small or large, monochrome or color: the software is published, and builders use whatever screen they have. Nothing is drawn for one fixed size; layouts adapt to the size (§4.2).
- **Monochrome first:** M2 starts with small black-and-white screens (128×64 OLED), then adds color and makes use of more pixels.
- The display stays a `display@1` module like any other: other builders can make their own display (another screen, an LED matrix) against the protocol.
- **Where:** one display above each goal, where an analog score counter would be (spec 05: display location), in landscape.

Not in M2: touch input, the TV scoreboard (already the web scoreboard page), displays in the table centre.

## 2. How it fits together
```
engine (spec 02 §10) ──effects──▶ table ──state / anim / config──▶ display@1 instances (by role home/away)
                                                                     │
                           ┌─────────────────────────────────────────┴──────────────┐
                           ▼                                                        ▼
               real module: RP2350 + screen                       virtual module (--sim): records the
               display core (C++) → framebuffer → SPI             commands, the browser runs the display
                                                                  core compiled to WebAssembly
```
- **Display core** (`firmware/lib/KickerDisplay`): plain C++ without Arduino, like the protocol core. It holds the display's state (the last `state`, config, texts, pictures), runs the local countdown, picks animation variants and draws every frame into a framebuffer in the screen's pixel format (§4.1). Input: protocol commands and the time. Output: pixels.
- **Firmware** (`firmware/modules/display`): `KickerModule` + the display core + a screen driver that pushes the framebuffer to the screen (I²C for small OLEDs, SPI with DMA for color screens; only what changed). Texts and pictures are cached in flash. One environment per supported screen; the screen type, size and pins are build settings.
- **Browser:** the same core compiled with Emscripten to a small `.wasm` (no Arduino, no driver), drawing into a `<canvas>`. The virtual display module in the server forwards the commands it gets to the browser over SSE; the browser feeds them to the core.
- **Native tests:** the core also builds for the PC (`pio test -e native`): snapshot tests render chosen states and animation frames to PNG and compare them with checked-in images.

## 3. The server side
### 3.0 Protocol addition
- `display@1` params gain **`px`**: the pixel format, `mono` (1 bit) or `rgb565`. Optional, default `rgb565`, so the capability stays version 1 (no display module exists yet).
- A `mono` display announces `img: 0`: it gets no pictures (players are shown by name or initial), and it ignores colors.
- Config gains **`look`**: how the display shows things. Every field is optional; a missing one keeps the display's default (owner, 2026-12-02: "there are so many variables on real displays that maybe we should just leave everything configurable"):

  | Field | Values | Default |
  |---|---|---|
  | `font` | `pixel` (sharp Spleen bitmap font) or `smooth` (Inter SemiBold, rendered for the size) | `pixel` |
  | `top`, `bottom` | what the line above / below the score shows, as a preference list of `msg`, `clock`, `team`, `players`, `none`: the first that has something to show wins (`clock` not before the game; `none` = an empty line) | `top` = msg, clock, team; `bottom` = players |
  | `score` | `both` (own score first) or `own` | `both` |
  | `alerts` | important messages (`ball_on_field`, `golden_goal`, …) on a filled `bar` or as `plain` text | `bar` |
  | `names` | two players `together` (if they fit, else taking turns) or always `turns` | `together` |
  | `sep` | between two names, up to 5 characters (`" & "`, `" • "`, `" - "`, …) | `" & "` |
  | `turn_s` | seconds between things that take turns, 1–10 | 3 |
  | `abbrev` | names with more words: `always` shortened ("Anna Peterson" → "Anna P.", "Jens Kurt Rowling" → "Jens K. R."), only when they don't `fit`, or `never` | `always` |
  | `frame` | the side's colour on colour screens: `ring` around the picture, a `strip` above it, or `none` | `ring` |

  One look for all displays (Settings → Table → Side displays, setting `display_look`), and optionally an own one per display on its module card (setting `display_look_own`, by `uid/instance`; API `GET/PUT/DELETE /api/settings/display-look/{uid}/{instance}`).

### 3.1 What is sent when (spec 02 §10, made exact)
- The table keeps one **display view per side** (`engine.DisplayView`: phase, score from that side's point of view, players, clock, message key) and sends `state` to every display of that role **only when it changed** (spec 01: idempotent, full state).
- `msg` priority when several apply: `unknown_coin` > `return_ball` > `golden_goal` > `paused` > `kickoff_in` > `winner`/`draw` > `waiting`.
- Animations (`anim`), sent once per event to every display of the side:

  | Event | home | away |
  |---|---|---|
  | goal for home | `goal_for` | `goal_against` |
  | game won by home, loser had 0 | `shutout_win` (falls back to `win`) | `shutout_lose` (falls back to `lose`) |
  | game won by home | `win` | `lose` |
  | draw | `draw` | `draw` |
  | golden goal starts | `golden_goal` | `golden_goal` |
  | kickoff | `kickoff` | `kickoff` |
  | wake / sleep | – (the display plays `wake` / `sleep` itself on the protocol's `wake` / `sleep`) | same |

  A display that doesn't list an animation in `p.anims` doesn't get it (and gets `win`/`lose` instead of the shutout ones).
- Live corrections (+1/−1/undo) only send `state`, no animation.
- **Config** (`team`, `opp`, `lang`, `txt`) is sent on adoption, on every (re)connect and when the table settings, the language or a text override change.

- **As built (task 1):**
  - `engine.State.Display(side, now)` is the view (phase, score from the side's point of view, players as ids or unknown coins, clock as an end time or time left, message key); `engine.Animate` effects come with the events of the game on the table (`flush`): `game_started` → kickoff, a goal from a sensor → goal for/against, `golden_goal`, `finished` → win/lose/draw or shutout. A goal that ends the game plays only the end. Scenario `15-displays.txt`.
  - Package `displays`: the table hands it both views after every change (`OnDisplays`), the animations come as effects. For each adopted display with role home/away it keeps the config (`team`, `opp`, `lang`, `txt`) through the host's stored module config (so it is sent again on every reconnect), sends `state` only when the view changed or the module announced again (`modules.Instance.Gen`), and the newest animation – config first, then the animation, then the state; one worker per display, a failed display is tried again after 4 s. Missing shutout animations become win/lose; nothing is sent while the table sleeps. Players: the stored name and color, the guest and unknown coins (`?`, grey) translated.
  - Texts: `GET/PUT /api/settings/display-texts` (admins, audit `display_texts_changed`), setting `display_texts`, at most 40 characters (the exact fit per display comes with task 5); Settings → Table → Display texts.
  - `display@1` params `px` (catalog regenerated). `--sim` adds two 128×64 mono displays (`sim-display-home/away`); `/api/sim` lists what they were sent, and the simulator panel shows it as text until task 5 draws it. e2e `12-displays.spec.ts`.

### 3.2 Texts
- The standard keys of spec 01 come from the server's translations (`display.*` in English and German).
- **Overrides** in Settings → Table → Display texts: any key, per language. Empty = the translation.
- Display texts are short: the settings page shows how long a text may be for the smallest connected display (measured by the display core, §5).

### 3.3 Pictures
- A player's picture becomes a square `p.img`×`p.img` RGB565 image (a round display crops it to a circle itself), named by the first 8 hex digits of the sha256 of the converted bytes.
- `state` carries the hash; a display without it answers `img_missing`, the server sends `img` pieces and `img_end` (spec 01). The server keeps the converted pictures in memory (LRU, 2 MB).
- Players without a picture: `img: null`, the display shows a circle in the player's color with the initial.
- **As built (task 2):** RGB565 **big-endian** (high byte first), row by row from the top left, the centred square scaled down with an area average, from the stored 128 px profile picture. Hash: the first 8 hex digits of the sha256 of the converted bytes. Only displays with `img > 0` and not `mono` get hashes. `img_missing` puts the picture on the display's list; its worker sends the pieces (600 bytes each, `img_end` with the CRC-32) after anything else it has to send. A picture that isn't cached any more is skipped – the next `state` converts it again, and the display asks again. A changed name, color or picture sends every display its state again (`players` `OnChange`). The simulated display assembles the pieces, checks size and CRC (nack otherwise) and keeps 32 pictures; `/api/sim` lists them.

### 3.4 The virtual display (`--sim`)
- `kicker serve --sim` adds two virtual displays (`sim-display-home`, `sim-display-away`): 128×64 `mono`, all animations, no pictures. `--sim-display 320x240` (or `--sim-display 128x32:mono`, …) chooses another size and format for both, so any screen can be tried before buying it; color displays take 64 px pictures.
- The virtual module stores the last config, texts, state and the pictures it has, answers `img_missing` like a real one, and publishes every command it gets on the SSE topic `sim_display` (with `--sim` only).
- The simulator panel and the scoreboard page (dev builds) show both displays as canvases running the WASM core.

### 3.5 Display lab (`/lab/display`, admins, `--sim` or dev builds)
- Pick size (presets for common screens plus any width × height), pixel format, language, side, phase, players (0–2, with and without pictures), score, clock, message; play every animation and every variant, slowed down or frame by frame.
- Shows the frame time measured in the browser and the estimated time on an RP2350 (from the native benchmark, §6).

### 3.6 As built (task 5)
- **WebAssembly:** `firmware/lib/KickerDisplay/wasm/kd_wasm.cpp` (C functions around `kd::Display`: screens, config, state, anim, sleep, connected, `textFits`, render to RGBA, the animation list), built with **Zig** as the compiler (`tools/build-wasm.sh`, `make wasm`; `pip install ziglang==0.17.1` brings clang, libc++ and the WASI libc – simpler to install than Emscripten, and the output is the same byte for byte with the pinned Zig and ArduinoJson 7.4.2). The file is checked in at `web/static/display/kicker-display.wasm` (about 270 KB, 90 KB gzipped); CI rebuilds it and fails if it differs. `web/src/lib/display/core.ts` loads it (three WASI calls stubbed); the page's CSP allows `'wasm-unsafe-eval'` (compiling WebAssembly only, no JavaScript eval).
- **Simulated displays:** the virtual module reports every cfg, command and sleep/wake (`virtual.Module.Observe`); the simulator publishes them on the SSE topic `sim_display` (`{uid, c, d}`, pictures left out; only with `--sim`). The simulator panel starts each display's core from `/api/sim` (config, state, asleep) and feeds it every message after that, drawn on a canvas every frame (`DisplayCanvas.svelte`, sharp pixels, in a dark bezel); the line below keeps the score, phase and last animation as text.
- **Display lab** `/lab/display` (admins, with `--sim` or in a dev build; linked from the simulator panel): screens side by side (presets 128×32 and 128×64 mono, 160×80, 240×135, 320×170, 320×240, 480×320 color, and an own size), language with the stored texts, side and opponent with colors, phase, score, players (0–2), clock (running or not), message, the look (only for trying), every animation with its variant or at random, sleep, wake, no server; play, pause, a frame back or forward, speeds down to ×0.1. It shows the slowest frame of the last second in the browser and, very roughly, ×40 for the RP2350.
- **Text length check:** the display texts form measures each text with the core for every connected side display (its size and its look, `/api/modules` caps now carry their `params`) and says on which sizes it would be shortened.
- Not yet: the scoreboard page's canvases (dev builds) and pictures on the simulated color displays' canvases (they come with the color layouts).

## 4. Display core (C++)
### 4.1 Drawing
- **Pixel formats:** `mono` (1 bit per pixel: 128×64 = 1 KB) and `rgb565` (2 bytes: 320×240 = 150 KB). The drawing code is written once against a small canvas interface; each format implements it. Colors are given as roles – background, text, dim, accent (the side color), opponent – and a mono canvas maps them to on/off (dim becomes a dither pattern, accent becomes text).
- Only what changed is pushed to the screen (dirty rows or pages).
- Primitives: fill, rounded rectangle, circle/ring, line, images (RGB565 with an optional alpha mask; not on mono), text. On color screens edges are anti-aliased.
- **Fonts:** bitmap fonts generated at build time from open fonts by a small generator, in many pixel sizes: anti-aliased (4-bit alpha) for color, crisp 1-bit for mono (a pixel font for the smallest sizes). Latin-1 + common extras (German, French, Spanish, Polish, Turkish letters); unknown characters show as `?`. A firmware only includes the sizes its screen needs.
- Long names are shortened with "…"; messages wrap onto at most two lines.

### 4.2 Layouts
- One layout per phase, computed from `w`, `h` (and `shape`), never for one fixed size: the boxes come from the size, the font sizes are the largest that fit.
- **Size classes** decide what is shown, since a 128×32 screen can't show what a 320×240 one can:

  | Class | Example | Shows |
  |---|---|---|
  | tiny (height < 48) | 128×32 | score, taking turns with the first top choice (message, clock, …) |
  | small (< 100) | 128×64, 160×80 | a top line, the score, a bottom line (what the lines show: the look, §3.0) |
  | medium (< 200) | 240×135, 320×170 | score, both players' names, message, clock |
  | large | 320×240, 480×320 | adds pictures (color), side name, bigger effects |

- Example, small 128×64 mono (default look): "3 : 2" in large digits across the middle, the message or the clock on a line above, the players' names below ("Anna & Ben", or taking turns if they don't fit).
- Example, large 320×240 color: score large in the middle (own score in the side color), the players as pictures with names below, message on a band above, clock below the score.
- Side color and name come from `team`; the opponent's color from `opp`.
- `idle` without players: side name and `waiting`. `no_server` (no connection for 10 s) and `sleeping` are drawn by the core too.

- **As built (task 3, mono):** `firmware/lib/KickerDisplay` (plain C++17 + ArduinoJson). `Canvas` with `MonoCanvas` (SSD1306 page format) and `Rgb565Canvas`; `tools/fontgen.py` generates `fonts.cpp` from Spleen 5×8–16×32 (pixel, with a made-up `•` where Spleen has none), Inter SemiBold at line heights 8–32 (smooth, 1-bit for mono) and Inter Bold tabular digits at 19 heights (OFL licences next to the fonts). `Display::config()` / `state()` / `render(now)`; tiny (< 48 px tall) and band layouts (top line, score, bottom line). Tests: `pio test -e native` – UTF-8 and fitting, every font fits its line, and 24 cases × 128×64 and 128×32 compared with PNG snapshots in `test/test_display/snapshots` (`KD_UPDATE_SNAPSHOTS=1` rewrites them). Color layouts and anti-aliased fonts follow with the color screens.

### 4.3 Animations
- An animation is a function of time (0…duration) that draws over or instead of the layout; the core runs one at a time, a new one replaces the running one, `state` changes during an animation apply when it ends.
- Variants: several per name, picked at random but never the same twice in a row (spec 01).
- Planned set for M2 (2–3 s each, 30 fps target): `goal_for` (2 variants: burst in the side color, the score flipping), `goal_against` (1: score flipping, dimmed), `win`/`lose`/`draw`, `shutout_win`/`shutout_lose` (the "destruction": the opponent's 0 cracks and falls apart), `golden_goal`, `kickoff` (3-2-1 countdown style), `wake`/`sleep` (fade).

- **As built (task 4):** `Anim.cpp`. `Display::anim(name, now)` picks a variant (seeded xorshift, never the last one again), `anim(name, now, variant)` for the lab and tests; `false` for an unknown name (the firmware nacks). The animation remembers the score before (the server sends `anim` first, then the new `state`; a `state` up to 500 ms earlier counts too) and draws from both; after it ends the layout shows the current state. `setAsleep(true/false, now)` plays `sleep` / `wake` itself. The set (mono first, colours by role):

  | Name | Length | What happens |
  |---|---|---|
  | `goal_for` burst | 2.2 s | a flash, three rings out of the own score, the new number blinks |
  | `goal_for` flip | 1.6 s | the own number rolls up to the new one, then sparks |
  | `goal_for` slot machine | 1.8 s | the own number spins like a reel through random numbers and stops on the new one; the reel's window flashes |
  | `goal_for` net | 2 s | a ball flies into a net, the net bulges back and springs, then fades over the new score |
  | `goal_against` | 1.5 s | the screen shakes under a dimmed flash, then the opponent's number rolls in |
  | `goal_against` jelly | 1.7 s | the opponent's new number drops in (pushing the old one out below), the score squashes and wobbles like jelly, two sweat drops fly off the own number |
  | `golden_goal` | 2.5 s | a gold frame pulsing on an even beat, the words big and white (two lines when that's bigger) |
  | `golden_goal` heartbeat | 2.5 s | an ECG line is written across the bottom, the gold frame beats on its peaks |
  | `win` | 3 s | a flash, then confetti over the final score |
  | `win` fireworks | 3 s | rockets rise and burst over the dimmed final score |
  | `win` trophy | 3 s | a gold trophy rises, a shine sweeps over it, stars twinkle |
  | `lose` | 2 s | only the score sinks, dithering to black, all the way down behind the bottom line (which keeps its text), and comes back in from above |
  | `lose` rain | 2.4 s | a small cloud drifts over the own number and rains on it; the number dims while it's wet |
  | `draw` rainbow | 2.4 s | a rainbow washes over the screen; behind it the word appears |
  | `draw` dove | 3.2 s | the screen dithers to black, a white dove flies across pulling the word (as big as the rainbow's) on a string, lets it go in the middle |
  | `shutout_win` / `shutout_lose` | 3 s | the 0 (the opponent's / the own one) cracks and falls apart in pieces |
  | `kickoff` | 1.2 s | a ball bounces in and opens into a ring that uncovers the score |
  | `kickoff` whistle | 1.2 s | a whistle shakes and sends out sound rings, the score fades in under them |
  | `wake` / `sleep` | 0.8 s | an old TV: a line opens to the screen and it fades in / the other way round |
  | `sleep` Zzz | 1.4 s | the layout fades while three growing z's float up |
  | `comeback` | 2 s | speed lines whizz past, "Comeback!" shoots in, then the levelled score (spec 01: a goal that levels after being 2 or more behind; text key `comeback`) |
  | `shutout_win` bowling | 2.6 s | a bowling ball rolls in and knocks the 0 away, spinning |

  Canvas gained `line`, `circle` (ring), `disc`, `invert`, a `View` (shifted and clipped drawing) and a 4×4 dither (`bayer`, fades on mono). Tests: variants, the end of an animation, sleep and wake, and 3 frames (15/45/75 %) of every animation and variant as snapshots at 128×64 and 128×32 (120 snapshots in all). Benchmark (`test_anim_bench`, the best of 3 per frame, -O1 on x86): worst frame 0.03 ms at 128×64 mono, about 0.7 ms at 320×240 RGB565 – on the RP2350 (very roughly 30–50× slower) the colour sizes would be at the 33 ms edge, so the colour task gets fast paths (direct `fillRect`/`clear`, no virtual call per pixel).

### 4.4 Time
- The core gets the time from outside (`millis()` on the board, `performance.now()` in the browser, fixed steps in tests), so snapshot tests are deterministic. Random variant picks use a seeded generator.

## 5. Firmware
- **Reference hardware**, in steps:
  1. **Monochrome:** a 0.96" or 1.3" **128×64 OLED** (SSD1306 or SH1106, I²C) on an **RP2040-Zero** – 1 KB of framebuffer fits easily.
  2. **Color:** an **RP2350** board with an ST7789 screen (e.g. 320×240 or 320×170, SPI). Large color framebuffers need the RP2350's RAM (D13).
  Other screens: a driver for each controller (SSD1306/SH1106, ST7789, ILI9341 first); the core doesn't care.
- `firmware/modules/display`: `KickerModule` + `KickerDisplay` + the screen driver. Announces one `display@1` instance with `p` from the screen (`w`, `h`, `shape: rect`, `px`, `img` – 0 on mono, 64 on color –, `anims`).
- Core 0 runs the protocol, core 1 draws and pushes frames.
- **Flash:** the last texts and team config (so `no_server` is in the right language) and up to 32 pictures (LRU) in a LittleFS partition.
- `brightness` command → backlight PWM; `sleep` → backlight off, drawing stops; `wake` → `wake` animation.
- **Measuring texts** (used by §3.2): the core exports a `measure(text, font)` used by the server's settings page through the WASM build, so the length warning is exact.

- **As built (task 6):** `firmware/modules/display` (manifest `kicker/display` 0.1.0), one instance `screen`. Envs: `rp2040-zero` (default) and `pico-w` with a 128×64 SSD1306 on I²C (SDA GP4, SCL GP5, 1 MHz), `rp2350-zero` with a 320×240 ST7789 on SPI (SCK GP2, MOSI GP3, CS GP5, DC GP6, RST GP7, backlight GP8). Every screen setting is a build flag (`src/Config.h`: `KD_SCREEN` SSD1306 / SH1106 / ST7789, `KD_W`, `KD_H`, pins, I²C address and clock, SPI clock, offsets, rotation, colour inversion) – a release has one firmware per board, so other screens are a local build for now.
  - Core 0: the protocol (`KickerModule`); core 1: draws every 33 ms and pushes only what changed (OLED: changed pages; ST7789: runs of rows with a changed checksum). A mutex guards the display core; core 1 holds it while drawing and pushing (at most ~10 ms on the OLED).
  - Commands: `state`, `anim` (an unknown name → nack `bad_args`), `brightness` (OLED contrast, TFT backlight PWM); `img`/`img_end` → `unknown_command` (it announces `img: 0`; pictures come with the colour layouts). `sleep` plays the sleep animation and then turns the panel off; `wake` turns it on and plays wake. `identify` blinks the screen inverted. Without a server for 10 s after boot, or when orphaned (no ping for 5 s), it shows `no_server`.
  - Flash: LittleFS (64 KB) keeps the config as the server sent it (merged by key), written 2 s after the last change. Pictures: not yet.
  - The screen not answering on I²C reports status `fault` after every ready.
  - Size: 307 KB flash, 13 KB RAM (+ 1 KB framebuffer) on the RP2040-Zero; the RP2350 build allocates its 150 KB framebuffer at start. Rough frame budget: 128×64 mono ~2 ms drawing + ≤ 10 ms I²C; 320×240 colour drawing (~30 ms estimated) + up to 20 ms SPI for a full frame – the colour task gets the fast paths (and DMA).
  - Not tested on hardware yet (task 8).

## 6. Tests
- Core: native unit tests (layout boxes, text shortening, variant picks, countdown) and **snapshot tests**: a list of cases (phase × shape × players × language) rendered to PNG and compared with `firmware/lib/KickerDisplay/test/snapshots/*.png`. `make snapshots` rewrites them after an intended change, so the diff shows up in review.
- A native benchmark renders every animation and reports the worst frame time (scaled to the RP2350 by a factor measured once on the board).
- Server: engine scenarios with `expect display home playing 3:2 msg=golden_goal` and `expect anim away goal_against`; the virtual display in Go tests (img_missing flow, config on reconnect).
- Browser: Playwright with `--sim`: a goal plays `goal_for`/`goal_against` on the two canvases and the score changes; the display lab renders every animation without errors.
- On the bench (owner, with the screen): the M2 acceptance list (§8).

## 7. Tasks
1. Engine and table: `DisplayView` per side, `msg` priority, animation effects, config on (re)connect, text overrides; scenario tests.
2. Pictures: RGB565 conversion, hashes, `img_missing` → pieces.
3. Display core: canvas for `mono` and `rgb565`, primitives, font generator and fonts, layouts for every phase and size class – mono first –, native and snapshot tests.
4. Animations with variants, benchmark.
5. WASM build of the core; virtual display module and SSE topic; canvases in the simulator panel; display lab page; text length check in the settings.
6. Firmware `firmware/modules/display`: the SSD1306/SH1106 driver on the RP2040-Zero first, then ST7789 on the RP2350; flash cache, brightness, sleep; CI builds.
7. Docs (`docs/displays.md`: building a display, the core's API for own designs) and e2e tests.
8. Bench test on the real screen (owner). **Postponed** (2026-12-04): the screens haven't arrived.

## 8. Done when
1. In `kicker serve --sim`, both virtual displays follow a whole game – waiting, kickoff countdown, goals with animations, golden goal, win and shutout, pause, sleep, wake.
2. The display lab shows every phase and animation for 128×32 and 128×64 mono and 320×170 and 320×240 color, in English and German; color sizes show the players' pictures.
3. The snapshot tests pass in CI; the benchmark stays under 33 ms per frame on the RP2350 estimate.
4. On the bench (owner): the reference OLED (and later the color screen) shows the same as the browser, a goal animation starts within 100 ms of the beam break, and the display survives replugging and a server restart.

## 9. Decisions (owner, 2026-12-02)
- **A. Screens:** rectangular, size and resolution not fixed yet – the software must work with any (it's published for others too). Mounted above each goal, where an analog score counter would be. Reference hardware in steps (§5).
- **B. Drawing library:** our own small renderer (§4). Approved.
- **C. Look:** dark background, the side color as the accent, the score huge; bold, short animations. Approved, for rectangular screens.
- **D. Monochrome first:** get it working on small black-and-white screens, then add color and make use of more pixels. Pictures 64 px on color screens, none on mono.
- **E. Display text overrides** (§3.2): in M2. Approved.
- **K. Towards the generic firmware** (owner, 2026-12-04): "I do want to move more to general/generic firmware overall. Since it makes batching multiple functions into a single esp/pi possible." The display becomes a component of the generic firmware (spec 11 §6): the screen type, size and pins are set in the wiring editor, so one firmware per board drives any supported screen – also on a board that does other things (a goal gate and a display on one RP2040). `firmware/modules/display` stays as the fixed build until then. A later task, after the hardware tests.
- **J. Both sides play the same variant** (2026-12-04): animations both sides play for one event (kickoff, draw, golden goal; sleep and wake) show the same variant on every display. The engine sends a pick with the animation (the event's seq + 1, the same for both sides); for sleep / wake the displays service sends `anim sleep` / `anim wake` with a counted pick when the table falls asleep / wakes up. The display core: `animPick` (spec 01 §10).
- **H. Nothing left to chance** (2026-12-04): what an animation shows doesn't depend on a random draw. Few elements are placed by hand (the trophy's stars, the rain's drops, the fireworks show, the comeback's speed lines, the flip's sparks); many small ones (confetti, the shatter's pieces, the slot machine's numbers) come from one fixed seed that was checked once. Only *which* variant plays is random.
- **I. Anti-aliased text, only with the smooth look** (2026-12-04): the Inter fonts (smooth text, the score digits) are stored with 4-bit coverage. With the look `font: smooth` they are blended on colour screens; with `pixel` (and on mono screens) they are drawn hard – coverage 8 and up, the same pixels as before. Smooth text goes up to 48 px; bigger text is scaled up from the 48 px font only, interpolated and sharpened back to about one pixel of soft edge (small fonts scaled up looked washed out and lumpy). The pixel font stays blocky on purpose. Flash: about 750 KB on the RP2040 (2 MB), the browser build 725 KB (176 KB gzipped).
- **G. Text is always white on black** (2026-12-04): side colours made text unreadable for some colours. The side's colour goes around the picture or above it (look `frame`), and animations use colours for effects only (rings, sparks, confetti, panels). The score and the clock keep their colon in the middle, whatever the numbers, and two names keep their separator in the middle when both sides fit. Big texts (golden goal, draw, the side's name) grow with the screen: the fonts end at 32 px, so they are drawn 2–6× (pixel doubling) on large screens – anti-aliased large fonts come with the colour layouts.
- **F. Look options** (§3.0): font, what the lines show, scores, alerts, names, separator and turn time are configurable, for all displays and per display. Approved.
