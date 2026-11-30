# Firmware

- `lib/KickerModule/` – Arduino library implementing the module protocol (spec 01). Works on any board with
  an Arduino core and USB serial; reference boards are the RP2040-Zero and RP2350 (D13).
- `modules/<name>/` – one PlatformIO project per reference module.
- `modules/generic/` – the generic firmware (spec 11 §6): one build per board, wired in the kicker's modules
  page instead of in code. The usable pins of each board are in `boards.json`, the components it can be
  wired with in `components.json`; `make generate` turns both into `lib/KickerModule/src/kicker/Generated.h`
  and the server's tables – edit the JSON, never the generated files.

```sh
pio run -d modules/goal-sensor                 # build
pio run -d modules/goal-sensor -t upload       # flash (hold BOOT while plugging in the first time)
pio device monitor -d modules/goal-sensor      # raw serial monitor
```

To talk to a module like the server would, without a Pi: `kicker monitor <port>` (M1, task 4). On a generic module,
`wiring` shows its wiring and `wiring {"c":[{"type":"goal_gate","i":"a","pins":{"in":2}}]}` sets it.
