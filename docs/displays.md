# Side displays

A side display is a small screen above a goal, where an analog score counter would sit
(spec 12). It shows its side's view of the game: the score, the players or the side's name, the
clock, messages ("Golden goal", "Waiting for players"). It also plays the animations: goals,
wins, a shutout, kickoff, sleep. Two displays (home and away), or more per side as mirrors.

The drawing code is the same everywhere. The firmware, the simulator and the display lab in the
browser all run **KickerDisplay** (`firmware/lib/KickerDisplay`), so what the browser shows is,
pixel for pixel, what the screen shows. Any rectangular screen works, monochrome or colour, from
128×32 up.

This guide covers:
- building a display and setting it up
- other screens
- trying it without any hardware
- the display core, if you want to change how it looks or add an animation

## 1. Build one

### Parts

| | Monochrome (reference) | Colour |
|---|---|---|
| Board | RP2040-Zero (or a Pico / Pico W) | RP2350-Zero or Pico 2 (a colour frame needs the RP2350's RAM) |
| Screen | 0.96" 128×64 OLED, SSD1306, I²C | 2.0"–2.4" 320×240 TFT, ST7789, SPI |
| Firmware env | `rp2040-zero` (default), `pico-w` | `rp2350-zero`, `pico2` |

### Wiring

OLED (I²C):

| OLED | Board |
|---|---|
| VCC | 3V3 |
| GND | GND |
| SDA | GP4 |
| SCL | GP5 |

Most OLED boards have their own pull-ups. The bus runs at 1 MHz. On long wires, or if the screen
shows garbage, build with `-D KD_I2C_HZ=400000`.

ST7789 (SPI):

| TFT | Board |
|---|---|
| VCC | 3V3 |
| GND | GND |
| SCL / SCK | GP2 |
| SDA / MOSI | GP3 |
| CS | GP5 |
| DC | GP6 |
| RES / RST | GP7 |
| BLK / BL | GP8 (backlight, dimmed with PWM) |

### Flash it

```sh
cd firmware/modules/display
pio run -t upload                 # RP2040-Zero + OLED
pio run -e pico2 -t upload        # Pico 2 + ST7789
```

Or flash the release's `.uf2`: hold BOOTSEL while plugging the board in, then copy the file onto the
drive that appears. After that, updates come from the modules page.

### Set it up

1. Plug it into the Pi. It shows up on the **modules page** (Settings → Modules) within a few
   seconds. Until a server answers, the screen shows what it knew last (its config is kept in
   flash); after 10 s without one it shows "No server", in the last language it was told.
2. **Adopt** it and give its instance `screen` the role **home** or **away**. A side can have
   several displays; they all show the same.
3. The display gets its config straight away: the side's name and colour, the language, the
   texts and the look. Then it shows the side's view, and the animations play.

### Change what it shows

- **Settings → Table → Side displays → Look**, for all displays:

  | Setting | What it changes |
  |---|---|
  | Font | pixel (sharp) or smooth (anti-aliased on colour screens) |
  | Top and bottom line | what each line shows, by preference: messages, clock, side name, players, nothing. The first one that has something to show wins |
  | Scores | both, or only the own score |
  | Important messages | on a filled bar or as plain text |
  | Two players | together (if they fit) or taking turns |
  | Long names | shortened ("Anna P."), only when too long, or in full |
  | Side colour | colour screens: a ring around the screen, a strip at the top, or not shown. Text always stays white on black |
  | Between two names | any separator up to 5 characters: ` & `, ` • `, ` - ` |
  | Turns every | seconds between things that take turns |

- **A display's own look:** on its module card, under Settings, "Own look for this display". For a
  mirror that is smaller, say.
- **Texts:** Settings → Table → Display texts. Every text can be overridden per language. The page
  measures each text with the display core. It warns when a connected display would have to
  shorten it.

## 2. Other screens

The screen is a build setting (`src/Config.h`), set in the env's `build_flags` in
`firmware/modules/display/platformio.ini`:

| Flag | Default | |
|---|---|---|
| `KD_SCREEN` | `KD_SSD1306` | `KD_SSD1306`, `KD_SH1106` (1.3" OLEDs: 132 columns), `KD_ST7789` |
| `KD_W`, `KD_H` | 128, 64 | the size in pixels, landscape |
| `KD_SDA`, `KD_SCL` | 4, 5 | I²C pins |
| `KD_I2C_ADDR`, `KD_I2C_HZ` | `0x3C`, 1 MHz | some OLEDs are at `0x3D` |
| `KD_SCK`, `KD_MOSI`, `KD_CS`, `KD_DC`, `KD_RST`, `KD_BL` | 2, 3, 5, 6, 7, 8 | SPI pins; `-1` = not connected |
| `KD_SPI_HZ` | 62.5 MHz | lower it on long wires |
| `KD_XOFF`, `KD_YOFF` | 0, 0 | where the visible area starts in the controller's memory |
| `KD_MADCTL` | `0x60` | rotation and mirroring of TFTs |
| `KD_INVERT` | 1 | most IPS panels need inverted colours |

Common screens:

```ini
-D KD_SCREEN=KD_SH1106                                     ; 1.3" OLED
-D KD_W=128 -D KD_H=32                                      ; 0.91" OLED
-D KD_SCREEN=KD_ST7789 -D KD_W=320 -D KD_H=170 -D KD_YOFF=35 ; 1.9" TFT
-D KD_SCREEN=KD_ST7789 -D KD_W=240 -D KD_H=135 -D KD_XOFF=40 -D KD_YOFF=53 ; 1.14" TFT
```

If the picture is mirrored or upside down, try `KD_MADCTL` `0xA0`, `0x20` or `0xE0`. If colours are
wrong (blue for red, or a negative image), flip `KD_INVERT`.

Planned (owner, 2026-12-04): the display moves into the **generic firmware** (spec 11 §6). The screen
and its pins then become a setting in the wiring editor, like a light gate's pin. One firmware per
board then drives any supported screen, also on a board that does other things too.

## 3. Without hardware

- `kicker serve --sim` adds two simulated 128×64 mono displays. The simulator panel draws them
  with the display core as the game goes on.
  - `--sim-display 320x240` (or `128x32:mono`, …) simulates another screen, to try one before
    buying it.
- **The display lab** (`/lab/display`, admins, with `--sim` or in a development build; linked from
  the simulator panel) shows any number of screen sizes side by side.
  - Set the phase, score, players, clock, message, language, side colours and the look.
  - Play every animation, a random variant or a chosen one. Pause, step frame by frame, or slow
    down to ×0.1.
  - It shows the slowest frame in the browser and a rough estimate for the RP2350.

## 4. The display core

`firmware/lib/KickerDisplay` is plain C++17 plus ArduinoJson: no Arduino, no screen. It holds the
display's state and draws frames into a framebuffer. The firmware pushes them to the screen; the
browser draws them on a canvas.

```
src/kicker_display/
  Canvas.h/.cpp     framebuffers: MonoCanvas (SSD1306 page format), Rgb565Canvas; drawing primitives
  Font.h, fonts.cpp the fonts (generated by tools/fontgen.py – don't edit fonts.cpp)
  Text.h/.cpp       UTF-8 text: measuring, shortening with "…", wrapping, big text
  Display.h/.cpp    the protocol side, the look, the layouts
  Anim.cpp          the animations; AnimMore.cpp more variants; AnimUtil.h their helpers
wasm/kd_wasm.cpp    the C functions the browser calls
test/test_display/  tests and PNG snapshots
tools/              fontgen.py, build-wasm.sh
```

### Using it

```cpp
#include "Display.h"

kd::MonoCanvas canvas(128, 64);      // or kd::Rgb565Canvas
kd::Display display(canvas);

display.config(cfg);                 // a cfg (JsonObjectConst): merged
display.state(st, millis());         // a state command
display.anim("goal_for", millis());  // an anim command; false = unknown name
display.animPick("kickoff", millis(), pick); // with the server's pick: the same variant on every display
display.setAsleep(true, millis());   // plays sleep, then nothing until setAsleep(false)
display.setConnected(false, millis()); // shows "no server" in the last language

display.render(millis());            // draws the frame for this time
push(canvas);                        // your screen driver: canvas.buffer()
```

- **Time:** the core gets the time from outside (milliseconds, wrapping like `millis()`). Tests and
  the lab use fixed steps, so every frame can be drawn again exactly.
- **Threads:** the core is not thread-safe. The firmware feeds it on core 0 and draws on core 1,
  with a mutex around both (`firmware/modules/display/src/main.cpp`).

### A screen driver of your own

Implement `Screen` (`firmware/modules/display/src/Screen.h`):

```cpp
class Screen {
public:
	virtual bool begin() = 0;                       // false: the panel doesn't answer
	virtual void push(const kd::Canvas& c) = 0;     // the changed parts of the frame
	virtual void power(bool on) = 0;
	virtual void brightness(uint8_t percent) = 0;
};
Screen* makeScreen();
```

`Oled.cpp` and `St7789.cpp` are the examples. A mono canvas is already in SSD1306 page format: a
byte is 8 pixels down, bit 0 on top, rows of pages. An RGB565 canvas is one `uint16_t` per pixel,
row by row; most panels want it high byte first. Push only what changed (the OLED compares
pages, the TFT a checksum per row): the score changing shouldn't resend the whole screen.

### Changing a layout

The layouts are in `Display.cpp`:
- `drawTiny`: under 48 px tall. One thing at a time; the score takes turns with the top line.
- `drawBands`: a top line, the score, a bottom line.

What goes on the lines comes from the look (`slot()`). Keep to the rules the owner set
(spec 12 §9):

- **Text is white on black.** Colours are for effects (rings, sparks, confetti), never for text: a
  side colour can be unreadable.
- **The colon and the separator stay in the middle** (`pivotX`), whatever the numbers or names.
- **Nothing is fixed to one size.** Boxes come from the screen size, fonts are the biggest that fit
  (`textFont`, `digitFont`, `bigText`).

### Adding an animation

An animation is a function of the time since it started. It draws over the layout or instead of
it. To add a variant:

1. Write it as a `Display` method, in `AnimMore.cpp` or a file of your own, and declare it in
   `Display.h`.
2. Add its length to the name's row in `kInfo` (`Anim.cpp`, up to 4 variants a name), and call it
   from `drawAnim`.
3. A new **name** also needs the protocol: the server must send it (spec 01 §10, `engine/display.go`),
   and displays without it get a fallback (`displays.go`).

The helpers, in `AnimUtil.h` and the methods:

| | |
|---|---|
| `span(t, a, b)` | 0 → 1 between ms `a` and `b` |
| `easeOut`, `easeIn`, `easeInOut` | easing curves |
| `drawBase(now)` | the normal layout for the phase |
| `scoreLayout(score, both)` | where the score is: font, box, the own and opponent's parts |
| `hideScore_ = true` | the layout without the score (draw it yourself) |
| `View` | a shifted and clipped window onto the canvas (rolling digits, shaking) |
| `fadeTo(level)`, `fadeRect(…)` | dither to black (0–16), works on mono too |
| `drawSprite(c, rows, n, x, y, sc, col)` | pixel art from rows of `#` and `.` |
| `drawBigText(y, h, text, col)` | the biggest text that fits, on one or two lines |
| `palette(c, i)`, `team_`, `opp_` | colours (white on mono) |

Rules:
- **No randomness.** Place things by hand, or use the fixed `kSeed`. An animation looks the same
  every time; only which variant plays is random. Both sides get the same variant of a shared
  animation through the server's pick.
- **Mono and colour.** Check it at 128×32, 128×64 and 320×240 in the lab.
- **Fast:** a frame must take well under 33 ms on the RP2040/RP2350. `test_anim_bench` prints the
  worst frame on the PC (the boards are very roughly 30–50× slower).

### Tests

```sh
cd firmware/lib/KickerDisplay
pio test -e native                         # or: make firmware-test from the top
KD_UPDATE_SNAPSHOTS=1 pio test -e native   # after an intended change: rewrite the snapshots
```

Each layout case and three frames of every animation variant are rendered at 128×64 and
128×32, then compared with the PNGs in `test/test_display/snapshots/`. A change shows up as
changed pictures in the review.

### The browser build

After changing the core, rebuild the WebAssembly file the simulator and the lab use, and commit it:

```sh
pip install ziglang==0.17.1                # once
make wasm                                  # → web/static/display/kicker-display.wasm
```

CI rebuilds it and fails if the committed file differs: the pinned Zig and ArduinoJson versions
give the same bytes everywhere.

### Fonts

`tools/fontgen.py` writes `fonts.cpp`:
- the pixel look: Spleen 5×8 to 16×32
- the smooth look: Inter SemiBold at line heights 8–48, 4-bit anti-aliased
- the score: Inter Bold tabular digits at 19 heights

Glyphs cover Latin-1, Latin Extended-A, `•` and `…`; anything else shows as `?`. Both fonts are
under open licences (`fonts/LICENSE-*.txt`). To add a size or characters, change the lists at the
top of the script, run it, and update the snapshots.

## 5. Troubleshooting

| What you see | What to check |
|---|---|
| Nothing; the module card shows a fault "the screen doesn't answer" | I²C wiring and address (`KD_I2C_ADDR` `0x3D`) |
| Garbage or stripes on an OLED | `KD_I2C_HZ=400000`; a 1.3" OLED needs `KD_SCREEN=KD_SH1106` |
| A 2-pixel stripe on the left | it's an SH1106: `KD_SCREEN=KD_SH1106` |
| TFT: white or black screen | the SPI pins; `KD_RST`; backlight on `KD_BL` |
| TFT: wrong colours or a negative image | `KD_INVERT` |
| TFT: picture shifted, mirrored or upside down | `KD_XOFF`/`KD_YOFF`, `KD_MADCTL` |
| "No server" | the display isn't adopted or has no role; the Pi isn't running |
| A text is cut short | Display texts warns which screen shortens it; shorten the text or change the look |
| Animations stutter on a big colour screen | expected for now on full-screen animations at 320×240 (spec 12 §5); the colour layouts task speeds this up |

The protocol (what the server sends): spec 01 §10, `display@1`. The design and its decisions:
spec 12.
